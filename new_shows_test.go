package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	cliamp "github.com/cliamp/provider-mixcloud/sdk"
)

func feedNode(slug, name, date string) map[string]any {
	return map[string]any{"slug": slug, "name": name, "audio_length": 3600, "is_exclusive": false, "created_time": date,
		"user": map[string]any{"username": "Sam_Maclaren", "name": "Broadcasting"}}
}

func feedPage(username string, nodes []any, cursor string, next bool) map[string]any {
	edges := make([]any, len(nodes))
	for i, node := range nodes {
		edges[i] = map[string]any{"node": node}
	}
	return map[string]any{"data": map[string]any{"viewer": map[string]any{
		"me":                  map[string]any{"username": username},
		"uploadNotifications": map[string]any{"edges": edges, "pageInfo": map[string]any{"endCursor": cursor, "hasNextPage": next}},
	}}}
}

func providerWithFeed(t *testing.T, handler http.HandlerFunc) (*Provider, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	session := server.Client()
	session.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	withNewShowsHost(t, settings{
		"username": "configured-public-user", "access_token": "rest-secret", "cookies_from": "firefox", "max_items": "3",
	}, func(req *http.Request) (any, error) {
		endpoint, _ := url.Parse(server.URL)
		req.URL.Scheme, req.URL.Host = endpoint.Scheme, endpoint.Host
		response, err := session.Do(req)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, maxErrorBody+1))
		if err != nil {
			return nil, err
		}
		headers := response.Header.Clone()
		headers.Del("Set-Cookie")
		headers.Del("Set-Cookie2")
		headers.Del("Cookie")
		return map[string]any{"status": response.StatusCode, "body": body, "headers": headers}, nil
	})
	connected, err := connect()
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	p := connected.(*Provider)
	p.client.httpClient = server.Client()
	p.client.baseURL = server.URL + "/rest"
	return p, server
}

func TestNewShowsPreservesWebsiteOrderAndCursorPagination(t *testing.T) {
	var cursors []string
	var counts []int
	p, server := providerWithFeed(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/graphql" {
			t.Errorf("unexpected request: %s %s (no aggregation or mutations allowed)", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Cookie") != "" || r.URL.Query().Get("access_token") != "" || r.Header.Get("Authorization") != "" {
			t.Error("guest exposed browser cookies or OAuth credentials to its page adapter")
		}
		var variables struct {
			Count  int     `json:"count"`
			Cursor *string `json:"cursor"`
		}
		if err := json.Unmarshal([]byte(r.URL.Query().Get("variables")), &variables); err != nil {
			t.Error(err)
		}
		counts = append(counts, variables.Count)
		cursor := ""
		if variables.Cursor != nil {
			cursor = *variables.Cursor
		}
		cursors = append(cursors, cursor)
		if cursor == "" {
			// The first item is intentionally older: a date-sort shortcut fails.
			nodes := []any{
				feedNode("electric-drift-6", "Electric Drift 6", "2026-09-01T00:00:00Z"),
				feedNode("newer", "Newer but second", "2026-10-01T00:00:00Z"),
			}
			for i := len(nodes); i < newShowsPageSize; i++ {
				nodes = append(nodes, feedNode(strconv.Itoa(i), strconv.Itoa(i), "2026-10-01T00:00:00Z"))
			}
			writeJSON(t, w, feedPage("browser-user", nodes, "opaque+/cursor=", true))
		} else {
			writeJSON(t, w, feedPage("browser-user", []any{
				feedNode("third", "Third", "2026-10-02T00:00:00Z"),
				feedNode("extra", "Beyond limit", "2026-10-03T00:00:00Z"),
			}, "end", true))
		}
	})
	defer server.Close()
	p.maxItems = newShowsPageSize + 1

	tracks, err := p.Tracks(streamID)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, track := range tracks {
		titles = append(titles, track.Title)
	}
	wantTitles := []string{"Electric Drift 6", "Newer but second"}
	for i := 2; i < newShowsPageSize; i++ {
		wantTitles = append(wantTitles, strconv.Itoa(i))
	}
	wantTitles = append(wantTitles, "Third")
	if !slices.Equal(titles, wantTitles) {
		t.Fatalf("titles = %v, want website edge order", titles)
	}
	if tracks[0].Artist != "Broadcasting" || tracks[0].Path != "https://www.mixcloud.com/Sam_Maclaren/electric-drift-6/" || tracks[0].DurationSecs != 3600 || tracks[0].Year != 2026 {
		t.Fatalf("first track metadata = %+v", tracks[0])
	}
	if !slices.Equal(cursors, []string{"", "opaque+/cursor="}) || !slices.Equal(counts, []int{20, 1}) {
		t.Fatalf("cursors = %v, counts = %v", cursors, counts)
	}
	if p.client.httpClient.Jar != nil {
		t.Error("REST HTTP client was changed to carry website cookies")
	}
}

func TestNewShowsRejectsPartialOrInvalidFeed(t *testing.T) {
	for _, mode := range []string{"graphql-error", "logged-out", "null-feed", "cursor-cycle", "missing-cursor", "account-changed", "bad-identity", "missing-edges", "missing-page-info", "malformed-json", "rate-limit", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			requests := 0
			p, server := providerWithFeed(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				page := feedPage("browser-user", []any{feedNode("one", "One", "2026-10-01T00:00:00Z")}, "same", true)
				viewer := page["data"].(map[string]any)["viewer"].(map[string]any)
				switch mode {
				case "graphql-error":
					if requests > 1 {
						page["errors"] = []any{map[string]any{"message": "session-secret"}}
					}
				case "logged-out":
					viewer["me"] = nil
				case "null-feed":
					viewer["uploadNotifications"] = nil
				case "missing-cursor":
					viewer["uploadNotifications"].(map[string]any)["pageInfo"] = map[string]any{"hasNextPage": true}
				case "account-changed":
					if requests > 1 {
						viewer["me"] = map[string]any{"username": "other"}
					}
				case "bad-identity":
					page = feedPage("browser-user", []any{feedNode("../hidden", "Invalid", "2026-10-01T00:00:00Z")}, "", false)
				case "missing-edges":
					delete(viewer["uploadNotifications"].(map[string]any), "edges")
				case "missing-page-info":
					delete(viewer["uploadNotifications"].(map[string]any), "pageInfo")
				case "malformed-json":
					w.Write([]byte(`{"data":`))
					return
				case "rate-limit":
					w.Header().Set("Retry-After", "12")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				case "redirect":
					w.Header().Set("Location", "/unexpected")
					w.WriteHeader(http.StatusFound)
					return
				}
				writeJSON(t, w, page)
			})
			defer server.Close()
			tracks, err := p.Tracks(streamID)
			if err == nil || len(tracks) != 0 {
				t.Fatalf("tracks=%v error=%v, want no partial feed", tracks, err)
			}
			if strings.Contains(err.Error(), "session-secret") {
				t.Error("server error text exposed session data")
			}
			if mode == "rate-limit" {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.RetryAfter != 12*time.Second {
					t.Fatalf("rate-limit error = %v", err)
				}
			}
			if mode == "redirect" && requests != 1 {
				t.Fatalf("followed redirect: %d requests", requests)
			}
		})
	}
}

func TestNewShowsRequiresSessionWithoutPublicFallback(t *testing.T) {
	allowFeed := false
	withNewShowsHost(t, settings{"username": "alice", "access_token": "token"}, func(*http.Request) (any, error) {
		if !allowFeed {
			t.Fatal("unexpected host session request without a browser")
		}
		return nil, context.Canceled
	})
	connected, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	p := connected.(*Provider)
	_, err = p.Tracks(streamID)
	if !errors.Is(err, errNewShowsSession) {
		t.Fatalf("error = %v", err)
	}

	allowFeed = true
	p.cookiesFrom = "firefox"
	_, err = p.Tracks(streamID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}

func TestNewShowsEmptyAndNullNodes(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(strconv.FormatBool(empty), func(t *testing.T) {
			requests := 0
			p, server := providerWithFeed(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if empty {
					writeJSON(t, w, feedPage("browser-user", []any{}, "", false))
				} else if requests == 1 {
					writeJSON(t, w, feedPage("browser-user", []any{nil}, "null-node-page", true))
				} else {
					node := feedNode("same", "Same", "2026-10-01T00:00:00Z")
					writeJSON(t, w, feedPage("browser-user", []any{node, node}, "", false))
				}
			})
			defer server.Close()
			tracks, err := p.Tracks(streamID)
			want := 2
			if empty {
				want = 0
			}
			if err != nil || len(tracks) != want {
				t.Fatalf("tracks=%v error=%v", tracks, err)
			}
			if !empty && requests != 2 {
				t.Fatalf("requests=%d, stopped on null-node page", requests)
			}
		})
	}
}

// Exercise connect and the production host-call seam rather than injecting a
// browser cookie jar into the provider. Cookies must remain in the host.
func withNewShowsHost(t *testing.T, config settings, feed func(*http.Request) (any, error)) {
	t.Helper()
	previousCall, previousService := cliamp.Call, service
	service = nil
	t.Cleanup(func() { cliamp.Call, service = previousCall, previousService })
	cliamp.Call = func(method string, params, result any) error {
		var value any
		switch method {
		case "config":
			value = config
		case "credentials.get":
			value = ""
		case "store.get":
			value = nil
		case "http.get":
			data, err := json.Marshal(params)
			if err != nil {
				return err
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				return err
			}
			if len(fields) != 5 || fields["url"] == nil || fields["headers"] == nil || fields["reload"] == nil || fields["browser_cookies"] == nil || fields["binary"] == nil {
				t.Fatalf("unexpected browser HTTP parameters: %s", data)
			}
			var request struct {
				URL            string            `json:"url"`
				Headers        map[string]string `json:"headers"`
				Reload         bool              `json:"reload"`
				BrowserCookies bool              `json:"browser_cookies"`
				Binary         bool              `json:"binary"`
			}
			if err := json.Unmarshal(data, &request); err != nil {
				return err
			}
			req, err := http.NewRequest(http.MethodGet, request.URL, nil)
			if err != nil {
				return err
			}
			if req.URL.Scheme != "https" || req.URL.Host != "app.mixcloud.com" || req.URL.Path != "/graphql" || req.URL.Query().Get("operationName") != "CliampNewShows" || req.URL.Query().Get("query") != newShowsQuery {
				t.Fatalf("provider changed the New Shows query: %s", request.URL)
			}
			var variables struct {
				Cursor *string `json:"cursor"`
			}
			if err := json.Unmarshal([]byte(req.URL.Query().Get("variables")), &variables); err != nil {
				return err
			}
			if !request.BrowserCookies || !request.Binary || request.Reload != (variables.Cursor == nil) {
				t.Fatalf("browser HTTP flags = %+v, cursor = %v", request, variables.Cursor)
			}
			for key, value := range request.Headers {
				if strings.EqualFold(key, "Cookie") || strings.EqualFold(key, "Authorization") {
					t.Fatalf("provider supplied a credential header: %s", key)
				}
				req.Header.Set(key, value)
			}
			if feed == nil {
				t.Fatal("unexpected New Shows host request")
			}
			value, err = feed(req)
			if err != nil {
				return err
			}
		default:
			t.Fatalf("unexpected host operation: %s", method)
		}
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, result)
	}
}

func TestNewShowsProductionConfiguration(t *testing.T) {
	withNewShowsHost(t, settings{"cookies_from": "firefox"}, nil)
	connected, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	if got := connected.(*Provider).cookiesFrom; got != "firefox" {
		t.Fatalf("browser source = %q, want firefox", got)
	}
}

func TestNewShowsProductionLookup(t *testing.T) {
	calls := 0
	withNewShowsHost(t, settings{"cookies_from": "firefox", "max_items": "3"}, func(req *http.Request) (any, error) {
		calls++
		var variables struct {
			Count  int     `json:"count"`
			Cursor *string `json:"cursor"`
		}
		if err := json.Unmarshal([]byte(req.URL.Query().Get("variables")), &variables); err != nil {
			return nil, err
		}
		if variables.Count != 3 || variables.Cursor != nil {
			t.Fatalf("initial page variables=%+v", variables)
		}
		body, err := json.Marshal(feedPage("browser-user", []any{feedNode("one", "One", "2026-10-01T00:00:00Z")}, "", false))
		// Preserve upstream's single-value streaming decoder behaviour.
		body = append(body, []byte("\n{}")...)
		return map[string]any{"status": http.StatusOK, "body": body, "headers": http.Header{}}, err
	})
	params, _ := json.Marshal(map[string]string{"id": streamID})
	result, err := handle("provider.tracks", params)
	if err != nil {
		t.Fatal(err)
	}
	tracks := result.([]map[string]any)
	if calls != 1 || len(tracks) != 1 || tracks[0]["title"] != "One" {
		t.Fatalf("calls=%d tracks=%v", calls, tracks)
	}
}
