package sysopen

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateRejectsDangerousSchemes(t *testing.T) {
	bad := []string{
		"javascript:alert(1)",
		"file:///C:/Windows/System32/calc.exe",
		"ms-msdt:/id PCWDiagnostic",
		"search-ms:query=secret",
		"mailto:someone@example.com",
		"http://",
		"https://",
		"httpx://example.com",
		"",
	}
	for _, target := range bad {
		if got, err := Validate(target); err == nil {
			t.Fatalf("expected %q to be rejected, got %q", target, got)
		}
	}
}

func TestValidateAllowsHTTPAndHTTPS(t *testing.T) {
	good := []string{
		"https://example.com/path?q=1",
		"http://localhost:8090/index.php",
		"HTTPS://EXAMPLE.COM",
	}
	for _, target := range good {
		got, err := Validate(target)
		if err != nil {
			t.Fatalf("expected %q to be allowed: %v", target, err)
		}
		if got != target {
			t.Fatalf("Validate(%q) = %q", target, got)
		}
	}
}

func TestValidateLocalPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Validate(file)
	if err != nil {
		t.Fatalf("existing file should be allowed: %v", err)
	}
	if got != file {
		t.Fatalf("Validate(%q) = %q", file, got)
	}

	if _, err := Validate(filepath.Join(dir, "missing.txt")); err == nil {
		t.Fatal("nonexistent path should be rejected")
	}
}
