package stacks

import "testing"

func TestNginxArchiveDigestIsPinned(t *testing.T) {
	if _, err := nginxArchiveSHA256(NginxVersion); err != nil {
		t.Fatalf("pinned nginx version %s has no checksum: %v", NginxVersion, err)
	}
	if _, err := nginxArchiveSHA256("0.0.0"); err == nil {
		t.Fatal("unpinned nginx version must be refused")
	}
}

func TestDownloadArchiveRefusesMissingDigest(t *testing.T) {
	if _, err := downloadArchive("nginx", nginxDownloadURLs(NginxVersion), "", maxNginxArchiveBytes); err == nil {
		t.Fatal("downloadArchive must refuse an empty checksum")
	}
}
