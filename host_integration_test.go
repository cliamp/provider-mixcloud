//go:build cliamp_host_integration

// Compile in a cliamp checkout with -tags cliamp_host_integration and an
// -overlay mapping plugin/provider_browser_integration_test.go to this file.
// Set CLIAMP_TEST_MIXCLOUD_WASM to the rebuilt provider module.
// Provider-specific fixtures deliberately live outside the host repository.
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bjarneo/cliamp/internal/wasm"
	"github.com/bjarneo/cliamp/playlist"
)

// Exercise the distribution's real connect, SDK, reactor and Source boundary.
// Every host response is synthetic; this needs no approval, account or network.
func TestProviderMixcloudNewShowsDistribution(t *testing.T) {
	path := os.Getenv("CLIAMP_TEST_MIXCLOUD_WASM")
	if path == "" {
		t.Skip("set CLIAMP_TEST_MIXCLOUD_WASM to a staged Mixcloud module")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	i, err := wasm.Compile(data, nil, "mixcloud")
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	if !slices.Equal(i.Manifest.Permissions, []string{"provider", "http", "credentials", "catalog"}) {
		t.Fatalf("unexpected session permissions: %v", i.Manifest.Permissions)
	}
	page := 0
	var counts []int
	err = i.Start(t.Context(), func(_ context.Context, method string, raw json.RawMessage) (any, error) {
		switch method {
		case "config":
			return map[string]string{"username": "public-user", "cookies_from": "firefox", "max_items": "3"}, nil
		case "credentials.get", "store.get", "log":
			return nil, nil
		case "http.request":
			return args{"status": 200, "body": []byte(`{"data":[{"key":"/public-user/playlists/one/","name":"One","cloudcast_count":7}]}`)}, nil
		case "http.get":
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				return nil, err
			}
			if len(fields) != 5 || fields["url"] == nil || fields["headers"] == nil || fields["reload"] == nil || fields["browser_cookies"] == nil || fields["binary"] == nil {
				return nil, fmt.Errorf("unexpected browser HTTP parameters: %s", raw)
			}
			var request struct {
				URL            string            `json:"url"`
				Headers        map[string]string `json:"headers"`
				Reload         bool              `json:"reload"`
				BrowserCookies bool              `json:"browser_cookies"`
				Binary         bool              `json:"binary"`
			}
			if err := json.Unmarshal(raw, &request); err != nil {
				return nil, err
			}
			u, err := url.Parse(request.URL)
			if err != nil {
				return nil, err
			}
			if u.Scheme != "https" || u.Host != "app.mixcloud.com" || u.Path != "/graphql" || u.Query().Get("operationName") != "CliampNewShows" || !strings.Contains(u.Query().Get("query"), "uploadNotifications") {
				return nil, fmt.Errorf("incorrect provider-owned feed query: %s", request.URL)
			}
			for key := range request.Headers {
				if strings.EqualFold(key, "Cookie") || strings.EqualFold(key, "Authorization") {
					return nil, errors.New("provider supplied browser or REST credentials")
				}
			}
			var p struct {
				Count  int
				Cursor *string
			}
			if err := json.Unmarshal([]byte(u.Query().Get("variables")), &p); err != nil {
				return nil, err
			}
			if !request.BrowserCookies || !request.Binary || request.Reload != (p.Cursor == nil) {
				return nil, errors.New("incorrect browser-cookie HTTP flags")
			}
			counts = append(counts, p.Count)
			if page == 0 && p.Cursor != nil || page == 1 && (p.Cursor == nil || *p.Cursor != "next-page") {
				return nil, errors.New("incorrect production cursor")
			}
			names := []string{"First", "Second"}
			if page == 1 {
				names = []string{"Third"}
			}
			edges := make([]any, 0, len(names))
			for _, name := range names {
				edges = append(edges, args{"node": args{"slug": strings.ToLower(name), "name": name, "audio_length": 60, "user": args{"username": "creator", "name": "Creator"}}})
			}
			body, err := json.Marshal(args{"data": args{"viewer": args{"me": args{"username": "signed-in-user"}, "uploadNotifications": args{"edges": edges, "pageInfo": args{"endCursor": "next-page", "hasNextPage": page == 0}}}}})
			page++
			return args{"status": 200, "body": body, "headers": http.Header{}}, err
		}
		return nil, fmt.Errorf("unexpected host method %s", method)
	})
	if err != nil {
		t.Fatal(err)
	}
	g := &guest{Manifest: i.Manifest, instance: i, manager: &Manager{ctx: t.Context(), requests: t.Context()}, queue: make(chan func(), 1)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for job := range g.queue {
			job()
		}
	}()
	defer func() { close(g.queue); <-done }()
	s := &Source{guest: g}
	lists, err := s.Playlists()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lists, func(row playlist.PlaylistInfo) bool { return row.ID == "account:stream" }) {
		t.Fatalf("configured cookies did not expose New Shows: %+v", lists)
	}
	tracks, err := s.Tracks("account:stream")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, track := range tracks {
		titles = append(titles, track.Title)
	}
	if !slices.Equal(titles, []string{"First", "Second", "Third"}) || !slices.Equal(counts, []int{3, 1}) {
		t.Fatalf("feed = %v, counts = %v", titles, counts)
	}
}
