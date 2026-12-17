// Package sysopen launches URLs and local paths with the OS default handler.
// URLs are restricted to http/https with a host so untrusted data (for
// example a saved PublicURL) cannot trigger arbitrary protocol handlers such
// as file:, ms-msdt: or search-ms:.
package sysopen

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/reaksmeykem/exposely/internal/sysproc"
)

// Validate returns the value that should be handed to the OS launcher, or an
// error when target is neither an http/https URL nor an existing local path.
func Validate(target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", fmt.Errorf("empty target")
	}

	if hasScheme(target) {
		u, err := url.Parse(target)
		if err != nil {
			return "", fmt.Errorf("invalid URL: %w", err)
		}
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" {
			return "", fmt.Errorf("unsupported URL: %s", target)
		}
		return target, nil
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	return abs, nil
}

// hasScheme reports whether target begins with a URL scheme. A single-letter
// prefix before ':' is treated as a Windows drive letter, not a scheme.
func hasScheme(target string) bool {
	for i := 0; i < len(target); i++ {
		c := target[i]
		switch {
		case c == ':':
			return i > 1
		case c == '/' || c == '\\':
			return false
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			continue
		case i > 0 && ((c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.'):
			continue
		default:
			return false
		}
	}
	return false
}

// Open launches target with the OS default handler after validation.
func Open(target string) error {
	arg, err := Validate(target)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", arg)
		cmd.SysProcAttr = sysproc.Hidden()
		return cmd.Start()
	case "darwin":
		return exec.Command("open", arg).Start()
	default:
		return exec.Command("xdg-open", arg).Start()
	}
}
