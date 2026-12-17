package safedownload

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestValidateHTTPS(t *testing.T) {
	if err := ValidateHTTPS("https://example.com/file.zip"); err != nil {
		t.Fatalf("https should be accepted: %v", err)
	}
	for _, bad := range []string{
		"http://example.com/file.zip",
		"ftp://example.com/file.zip",
		"file:///C:/file.zip",
		"https://",
		"not a url",
	} {
		if err := ValidateHTTPS(bad); err == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
}

func TestDownloadToFileHashesAndCapsSize(t *testing.T) {
	payload := []byte("verified installer bytes")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	client := server.Client()
	client.Timeout = 10 * time.Second

	dest := filepath.Join(t.TempDir(), "download.zip")
	digest, err := DownloadToFile(client, server.URL+"/file.zip", dest, int64(len(payload)))
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	want := sha256.Sum256(payload)
	if digest != hex.EncodeToString(want[:]) {
		t.Fatalf("digest mismatch: got %s", digest)
	}

	// One byte over the cap must fail and leave nothing behind.
	over := filepath.Join(t.TempDir(), "over.zip")
	if _, err := DownloadToFile(client, server.URL+"/file.zip", over, int64(len(payload)-1)); err == nil {
		t.Fatal("expected size cap error")
	}
	if _, err := os.Stat(over); !os.IsNotExist(err) {
		t.Fatalf("oversized download should be removed, stat err = %v", err)
	}
}
