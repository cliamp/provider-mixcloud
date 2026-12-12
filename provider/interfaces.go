package provider

import (
	"context"

	"github.com/cliamp/provider-mixcloud/playlist"
)

type BrowseMode uint8

// Searcher is implemented by providers that support searching for tracks.
type Searcher interface {
	SearchTracks(ctx context.Context, query string, limit int) ([]playlist.Track, error)
}

// ArtistBrowser is implemented by providers that support listing artists
// and their albums.
type ArtistBrowser interface {
	Artists() ([]ArtistInfo, error)
	ArtistAlbums(artistID string) ([]AlbumInfo, error)
}

// TrackArtistResolver lets the UI jump from a provider-originated track to
// that track's artist in the hierarchical browser. It should return false for
// tracks the provider does not recognize.
type TrackArtistResolver interface {
	ArtistForTrack(track playlist.Track) (ArtistInfo, bool)
}

const (
	BrowseAlbums BrowseMode = iota + 1
	BrowseArtists
	BrowseArtistAlbums
	BrowseGenres
)

// BrowseEntry is a provider-pane shortcut into the hierarchical browser.
type BrowseEntry struct {
	ID      string
	Name    string
	Section string
	Mode    BrowseMode
	// AfterID places this entry group immediately after a provider list item.
	// AfterSection is used as a fallback when the item is absent.
	AfterID string
	// AfterSection places this entry group after the last provider list in the
	// named section. If that section is absent and Section == AfterSection, the
	// entry is omitted rather than creating a section with no provider content.
	// Other entries with a missing anchor remain at the top.
	AfterSection string
	// OpenInPlaylist makes the route's final track result replace the main
	// playlist and close the browser instead of opening its track screen.
	OpenInPlaylist bool
}

// BrowseEntryProvider is implemented by providers that want their principal
// hierarchical browse routes advertised in the provider playlist pane.
type BrowseEntryProvider interface {
	BrowseEntries() []BrowseEntry
}

// GenreBrowser is implemented by providers that expose a category catalogue.
type GenreBrowser interface {
	Genres() ([]GenreInfo, error)
	GenreSortTypes() []SortType
	GenreTracks(genreID, sortType string) ([]playlist.Track, error)
}

// GenreFavoriteToggler is implemented by genre browsers that can persist
// favorite state in provider-specific configuration or on the remote service.
type GenreFavoriteToggler interface {
	ToggleGenreFavorite(genreID string) (favorite bool, err error)
}

// GenreSearcher extends GenreBrowser with provider-side catalogue search.
// It is useful when the browsable category list is only a curated subset of
// the provider's full tag or genre catalogue.
type GenreSearcher interface {
	GenreBrowser
	SearchGenres(ctx context.Context, query string, limit int) ([]GenreInfo, error)
}

// AlbumBrowser is implemented by providers that support paginated album
// listing with configurable sort order.
type AlbumBrowser interface {
	AlbumList(sortType string, offset, size int) ([]AlbumInfo, error)
	AlbumSortTypes() []SortType
	DefaultAlbumSort() string
}

// AlbumTrackLoader is implemented by providers that can return the tracks
// of a specific album (as opposed to a playlist).
type AlbumTrackLoader interface {
	AlbumTracks(albumID string) ([]playlist.Track, error)
}

// BrowseLabeler is implemented by providers whose catalog is not music, so the
// browse overlay can use the right vocabulary.
type BrowseLabeler interface {
	// BrowseLabels returns the singular nouns for the artist and album levels,
	// e.g. ("Author", "Book").
	BrowseLabels() (artist, album string)
}

// Closer is implemented by providers that hold resources (sessions,
// connections) that should be released on shutdown.
type Closer interface {
	Close()
}
