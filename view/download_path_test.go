package view

import "testing"

// A download keeps to its folder and never replaces a file there.
func TestDownloadPathAvoidsCollisions(t *testing.T) {
	v, dir := s3Service(t)
	v.s.c.Settings.BrowserDownloads = dir
	s3Write(t, dir+"/file.txt", "keep")
	if got := v.DownloadPath("../file.txt"); got != dir+"/file 2.txt" {
		t.Fatalf("download goes to %q", got)
	}
}
