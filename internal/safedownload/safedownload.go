// Package safedownload fetches installer archives and metadata over HTTPS with
// redirect, size and digest checks so binaries that Exposely later executes
// are verified before they are extracted or run.
package safedownload

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// NewClient returns a client that bounds the whole request with timeout and
// refuses any redirect whose target is not HTTPS.
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("refusing redirect to non-HTTPS URL %q", req.URL.String())
			}
			return nil
		},
	}
}

// ValidateHTTPS rejects anything that is not an absolute https URL.
func ValidateHTTPS(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", rawURL, err)
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return fmt.Errorf("refusing non-HTTPS URL %q", rawURL)
	}
	return nil
}

// FetchBytes downloads rawURL over HTTPS, capping the body at maxBytes.
func FetchBytes(client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	if err := ValidateHTTPS(rawURL); err != nil {
		return nil, err
	}
	if client == nil {
		client = NewClient(30 * time.Second)
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response from %s exceeds %d bytes", rawURL, maxBytes)
	}
	return data, nil
}

// DownloadToFile streams rawURL into destPath over HTTPS, capping the body at
// maxBytes, and returns the SHA-256 hex digest of the bytes written. destPath
// is removed when the download fails.
func DownloadToFile(client *http.Client, rawURL, destPath string, maxBytes int64) (string, error) {
	if err := ValidateHTTPS(rawURL); err != nil {
		return "", err
	}
	if client == nil {
		client = NewClient(10 * time.Minute)
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(out, hash), io.LimitReader(resp.Body, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return "", closeErr
	}
	if written > maxBytes {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("download from %s exceeds %d bytes", rawURL, maxBytes)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
