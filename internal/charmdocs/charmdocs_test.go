package charmdocs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadDiscoversExpectedDocs(t *testing.T) {
	t.Parallel()

	catalog := loadTestCatalog(t)
	slugs := catalog.Slugs()

	require.Contains(t, slugs, "bubbletea")
	require.Contains(t, slugs, "x")
}

func TestLoadFindsDocsFromNestedDirectory(t *testing.T) {
	t.Parallel()

	root := testRoot(t)
	catalog, err := Load(filepath.Join(root, "internal", "cmd"))
	require.NoError(t, err)
	require.Equal(t, root, catalog.Root())
}

func TestPreviewAndRenderAreNonEmpty(t *testing.T) {
	t.Parallel()

	catalog := loadTestCatalog(t)

	preview, err := catalog.Preview("bubbletea", 72, 8)
	require.NoError(t, err)
	require.NotEmpty(t, preview)

	rendered, err := catalog.Render("x", 72)
	require.NoError(t, err)
	require.NotEmpty(t, rendered)
}

func TestSlugsAreSorted(t *testing.T) {
	t.Parallel()

	catalog := loadTestCatalog(t)
	slugs := catalog.Slugs()

	require.Len(t, slugs, len(catalog.docs))
	sorted := slices.Clone(slugs)
	slices.Sort(sorted)
	require.Equal(t, sorted, slugs)
}

func TestLoadErrorsWhenDocsDirectoryIsMissing(t *testing.T) {
	t.Parallel()

	_, err := Load(t.TempDir())
	require.Error(t, err)
	require.ErrorContains(t, err, "could not find docs/charm")
}

func TestLoadRemoteFetchesMarkdownCatalog(t *testing.T) {
	t.Parallel()

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index":
			if err := json.NewEncoder(w).Encode([]remoteEntry{
				{Name: "forge.md", Type: "file", DownloadURL: server.URL + "/forge.md"},
			}); err != nil {
				t.Errorf("encode remote index: %v", err)
			}
		case "/forge.md":
			if _, err := w.Write([]byte("# Forge\n\nLive docs.")); err != nil {
				t.Errorf("write remote document: %v", err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	catalog, err := LoadRemote(context.Background(), server.URL+"/index")
	require.NoError(t, err)
	require.Equal(t, []string{"forge"}, catalog.Slugs())
	require.Equal(t, "Forge", catalog.Title("forge"))
	require.Contains(t, catalog.DocsDir(), server.URL)
	doc, ok := catalog.Document("forge")
	require.True(t, ok)
	require.Equal(t, server.URL+"/forge.md", doc.Path)
}

func TestLoadRemoteReportsHTTPAndContextErrors(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	_, err := LoadRemote(context.Background(), server.URL)
	require.Error(t, err)
	require.ErrorContains(t, err, "fetch remote docs index")
	require.ErrorContains(t, err, "404")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = LoadRemote(ctx, server.URL)
	require.Error(t, err)
}

func loadTestCatalog(t *testing.T) Catalog {
	t.Helper()

	catalog, err := Load(testRoot(t))
	require.NoError(t, err)

	return catalog
}

func testRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
