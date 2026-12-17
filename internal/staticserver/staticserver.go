// Package staticserver serves a shared project folder to the loopback tunnel.
// It blocks dotfiles and source maps and disables directory listings so a
// public URL can only reach files that belong to the built site.
package staticserver

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// IsSensitivePath reports whether a URL path would expose files that belong to
// the project rather than the site: VCS metadata, dotfiles such as .env, and
// source maps. .well-known is allowed because ACME and similar flows serve it
// intentionally. Backslashes are treated as separators so Windows-style paths
// cannot slip past the dotfile check.
func IsSensitivePath(urlPath string) bool {
	normalized := strings.ReplaceAll(urlPath, "\\", "/")
	for _, part := range strings.Split(normalized, "/") {
		if part == "" || part == "." {
			continue
		}
		if strings.HasPrefix(part, ".") && !strings.EqualFold(part, ".well-known") {
			return true
		}
	}
	return strings.HasSuffix(strings.ToLower(normalized), ".map")
}

// NewHandler returns a handler that serves root with sensitive paths blocked
// and directory listings suppressed. onMissing, when non-nil, is called with a
// message when a directory has no index.html or a file does not exist.
func NewHandler(root string, onMissing func(message string)) http.Handler {
	fileServer := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsSensitivePath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}

		relPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		fullPath := filepath.Join(root, filepath.FromSlash(relPath))
		if info, err := os.Stat(fullPath); err == nil && info.IsDir() {
			if _, indexErr := os.Stat(filepath.Join(fullPath, "index.html")); indexErr != nil {
				if onMissing != nil {
					onMissing(fmt.Sprintf("Directory has no index.html: %s", fullPath))
				}
				http.NotFound(w, r)
				return
			}
		} else if err != nil && os.IsNotExist(err) {
			if onMissing != nil {
				onMissing(fmt.Sprintf("File not found: %s", fullPath))
			}
		}

		fileServer.ServeHTTP(w, r)
	})
}
