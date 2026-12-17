package stacks

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/reaksmeykem/exposely/internal/safedownload"
	"github.com/reaksmeykem/exposely/internal/updateverify"
)

// NginxVersion is the nginx release Exposely installs when the user
// asks for a managed nginx. Kept as a variable so tests can pin it.
var NginxVersion = "1.26.3"

// nginxPinnedSHA256 holds the SHA-256 of the official nginx Windows zip for
// each version Exposely installs. nginx.org publishes PGP signatures rather
// than checksum files, so the digest is embedded here; update it whenever
// NginxVersion changes. Versions missing from the map are refused instead of
// being downloaded unverified.
var nginxPinnedSHA256 = map[string]string{
	"1.26.3": "39ca13277b361910f9e463a7e958e11566f7ede8a6f0df08a21b659ca92f3662",
}

const maxNginxArchiveBytes = 100 << 20

func nginxArchiveSHA256(version string) (string, error) {
	digest, ok := nginxPinnedSHA256[version]
	if !ok || digest == "" {
		return "", fmt.Errorf("refusing to install nginx %s: no pinned SHA-256 checksum for this version", version)
	}
	return digest, nil
}

// nginxDownloadURLs lists candidate URLs for the official nginx
// Windows zip in priority order: the mainline directory first, then
// the archives folder where superseded versions are moved. The first
// URL that downloads wins.
func nginxDownloadURLs(version string) []string {
	return []string{
		fmt.Sprintf("https://nginx.org/download/nginx-%s.zip", version),
		fmt.Sprintf("https://nginx.org/download/archive/nginx-%s.zip", version),
	}
}

// NginxInstallDir returns where Exposely installs its own nginx.
func NginxInstallDir(appDataDir string) string {
	return filepath.Join(appDataDir, "stacks", "nginx")
}

// NginxInstalled reports whether the managed nginx looks complete.
func NginxInstalled(appDataDir string) bool {
	dir := NginxInstallDir(appDataDir)
	info, err := os.Stat(filepath.Join(dir, "nginx.exe"))
	return err == nil && !info.IsDir() && info.Size() > 0
}

// InstallNginx downloads and extracts the official nginx Windows zip
// into Exposely's data dir, following the managed-PHP pattern:
//
//  1. Skip when already installed (idempotent).
//  2. Download the archive to a temp file.
//  3. Extract into <appData>/stacks/nginx (cleaning a partial attempt
//     first). The official zip wraps everything in nginx-<version>/,
//     which is flattened so nginx.exe sits at the root.
//  4. Ensure logs/temp dirs exist; nginx creates conf copies itself on
//     first start from the generated conf Exposely passes via -c.
//
// Returns the install directory and the nginx.exe path.
func InstallNginx(appDataDir string) (string, string, error) {
	dir := NginxInstallDir(appDataDir)
	if NginxInstalled(appDataDir) {
		return dir, filepath.Join(dir, "nginx.exe"), nil
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", "", err
	}

	expectedSHA256, err := nginxArchiveSHA256(NginxVersion)
	if err != nil {
		return "", "", err
	}
	zipPath, err := downloadArchive("nginx", nginxDownloadURLs(NginxVersion), expectedSHA256, maxNginxArchiveBytes)
	if err != nil {
		return "", "", err
	}
	defer os.Remove(zipPath)

	// Remove any partial previous attempt.
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	if err := extractZip(zipPath, dir); err != nil {
		return "", "", fmt.Errorf("extract nginx: %w", err)
	}

	// The official archive nests everything inside nginx-<version>/.
	// Flatten it so nginx.exe sits directly in the install dir.
	if !NginxInstalled(appDataDir) {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			return "", "", readErr
		}
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "nginx-") {
				continue
			}
			nested := filepath.Join(dir, entry.Name())
			if err := flattenDir(nested, dir); err != nil {
				return "", "", fmt.Errorf("flatten nginx archive layout: %w", err)
			}
			break
		}
	}

	if !NginxInstalled(appDataDir) {
		return "", "", fmt.Errorf("nginx archive did not contain nginx.exe")
	}

	// nginx expects these relative to the -p prefix; create them up
	// front so a first start never fails on a missing logs dir.
	for _, sub := range []string{"logs", "temp"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return "", "", err
		}
	}
	return dir, filepath.Join(dir, "nginx.exe"), nil
}

// flattenDir moves the contents of src into dst (which must exist),
// then removes the now-empty src. Existing files in dst are replaced.
func flattenDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if _, statErr := os.Stat(to); statErr == nil {
				// Merge directory contents recursively.
				if err := flattenDir(from, to); err != nil {
					return err
				}
				continue
			}
			if err := os.Rename(from, to); err != nil {
				return err
			}
			continue
		}
		if err := os.Remove(to); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			// Cross-device or locked: fall back to a streaming copy
			// (copyFile from phpmyadmin.go reads the whole file, but
			// nginx archives hold no huge files, so either is fine).
			if copyErr := copyFileStreaming(from, to); copyErr != nil {
				return err
			}
			_ = os.Remove(from)
		}
	}
	return os.Remove(src)
}

func copyFileStreaming(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// downloadArchive fetches the first reachable URL into a temp file and
// verifies the archive against expectedSHA256 before returning it. A checksum
// mismatch fails immediately instead of trying other mirrors: a wrong digest
// means the download was tampered with, not that the URL was stale.
func downloadArchive(kind string, urls []string, expectedSHA256 string, maxBytes int64) (string, error) {
	if strings.TrimSpace(expectedSHA256) == "" {
		return "", fmt.Errorf("refusing to install %s: no published SHA-256 checksum", kind)
	}
	client := safedownload.NewClient(10 * time.Minute)
	var lastErr error
	for _, rawURL := range urls {
		tmp, err := os.CreateTemp("", "exposely-"+kind+"-*.zip")
		if err != nil {
			return "", err
		}
		tmpPath := tmp.Name()
		_ = tmp.Close()

		if _, err := safedownload.DownloadToFile(client, rawURL, tmpPath, maxBytes); err != nil {
			_ = os.Remove(tmpPath)
			lastErr = fmt.Errorf("download %s: %w", kind, err)
			continue
		}
		if err := updateverify.VerifyFile(tmpPath, path.Base(rawURL), expectedSHA256); err != nil {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("%s: %w", kind, err)
		}
		return tmpPath, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no download URL for %s", kind)
	}
	return "", lastErr
}
