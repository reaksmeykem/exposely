package staticserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIsSensitivePath(t *testing.T) {
	blocked := []string{
		"/.env",
		"/.git/config",
		"/sub/.htpasswd",
		"/app.js.map",
		"/dir/.hidden/file.html",
		`/sub\..\.env`,
	}
	for _, p := range blocked {
		if !IsSensitivePath(p) {
			t.Fatalf("expected %q to be blocked", p)
		}
	}

	allowed := []string{
		"/",
		"/index.html",
		"/assets/app.js",
		"/.well-known/acme-challenge/token",
	}
	for _, p := range allowed {
		if IsSensitivePath(p) {
			t.Fatalf("expected %q to be served", p)
		}
	}
}

func TestHandlerBlocksDotfilesAndListings(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"index.html":                     "<h1>ok</h1>",
		".env":                           "APP_KEY=secret",
		"assets/app.js":                  "console.log(1)",
		"assets/app.js.map":              "{}",
		"sub/file.txt":                   "hidden by no-listing",
		".well-known/acme-challenge/tok": "token",
	}
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	handler := NewHandler(root, nil)

	cases := []struct {
		path string
		want int
	}{
		{"/", http.StatusOK},
		{"/assets/app.js", http.StatusOK},
		{"/.well-known/acme-challenge/tok", http.StatusOK},
		{"/.env", http.StatusNotFound},
		{"/assets/app.js.map", http.StatusNotFound},
		{"/sub/", http.StatusNotFound},
		{"/sub/file.txt", http.StatusOK},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.want {
			t.Fatalf("GET %s: got status %d, want %d", tc.path, rec.Code, tc.want)
		}
		if tc.path == "/.env" && rec.Body.String() == "APP_KEY=secret" {
			t.Fatalf("GET %s leaked the dotfile contents", tc.path)
		}
	}
}
