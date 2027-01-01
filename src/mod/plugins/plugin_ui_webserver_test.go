package plugins

import (
	"embed"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sofyan48/connector/mod/plugins/connector_plugin"
)

// These tests live outside connector_plugin because that folder is copied as is into every plugin.

//go:embed testdata/plugin_ui/index.html
var pluginUITestFS embed.FS

func requestPluginUI(handler http.Handler, path string, csrfToken string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/ui/", nil)
	request.URL.Path = path
	request.RequestURI = path
	if csrfToken != "" {
		request.Header.Set("X-Connector-Csrf", csrfToken)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestPluginUIEscapesCSRFToken(t *testing.T) {
	handlers := map[string]http.Handler{
		"embed":       connector_plugin.NewPluginEmbedUIRouter("test", &pluginUITestFS, "/testdata/plugin_ui", "/ui").Handler(),
		"file system": connector_plugin.NewPluginFileSystemUIRouter("test", "./testdata/plugin_ui", "/ui").Handler(),
	}
	tokens := map[string]string{
		`"><script>alert(1)</script>`: `content="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;"`,
		"abcDEF123+/=":                `content="abcDEF123+/="`,
		"":                            `content="missing-csrf-token"`,
	}
	for name, handler := range handlers {
		for _, path := range []string{"/ui/", "/ui/index.html"} {
			for token, want := range tokens {
				response := requestPluginUI(handler, path, token)
				if response.Code != http.StatusOK {
					t.Errorf("%s %s: got status %d, want 200", name, path, response.Code)
				}
				if !strings.Contains(response.Body.String(), want) {
					t.Errorf("%s %s with token %q: got %q, want it to contain %q", name, path, token, response.Body.String(), want)
				}
			}
		}
	}
}

func TestPluginFileSystemUIBlocksPathTraversal(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"www/page.html":         "inside",
		"www/sub/index.html":    "inside",
		"www/..notes.html":      "inside",
		"secret.html":           "secret",
		"private/index.html":    "secret",
		"www-other/secret.html": "secret",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A relative target folder, such as ./www, is how plugins use this router
	t.Chdir(root)

	for _, targetDir := range []string{"./www", filepath.Join(root, "www")} {
		handler := connector_plugin.NewPluginFileSystemUIRouter("test", targetDir, "/ui").Handler()
		for path, wantStatus := range map[string]int{
			"/ui/page.html":                http.StatusOK,
			"/ui/sub/":                     http.StatusOK,
			"/ui/sub/../page.html":         http.StatusOK,
			"/ui/..notes.html":             http.StatusOK,
			"/ui/missing.html":             http.StatusNotFound,
			"/ui/../secret.html":           http.StatusBadRequest,
			"/ui/sub/../../secret.html":    http.StatusBadRequest,
			"/ui/../www-other/secret.html": http.StatusBadRequest,
			"/ui/../private/":              http.StatusBadRequest,
		} {
			response := requestPluginUI(handler, path, "")
			if response.Code != wantStatus {
				t.Errorf("%s in %s: got status %d, want %d", path, targetDir, response.Code, wantStatus)
			}
			if strings.Contains(response.Body.String(), "secret") {
				t.Errorf("%s in %s: served a file outside the target folder", path, targetDir)
			}
		}
	}
}
