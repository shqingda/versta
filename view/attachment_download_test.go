package view

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestDownloadAttachment(t *testing.T) {
	v, dir := s3Service(t)
	c := v.s.c
	c.Settings.BrowserDownloads = dir
	e := &client.Entry{Key: 4, Role: client.User, Images: []proto.Image{
		{ID: "img", Name: "../photo.png", MediaType: "image/png", Data: bytes.Repeat([]byte{9}, 513<<10)},
		{Name: "clip.mov", MediaType: "video/quicktime", Data: []byte("sample video")},
		{ID: "missing", Name: "lost.mov", MediaType: "video/quicktime"},
	}}
	c.Entries = []*client.Entry{e}
	tr := transcript{s: v.s, c: c}
	item := tr.entry(e, "")
	if item.SentImages[0].Preview != "" || item.SentFiles[0].Kind != "video" || item.SentFiles[1].DownloadKey != "" {
		t.Fatal("unexpected attachment metadata")
	}
	for i, file := range []Attachment{item.SentImages[0], item.SentFiles[0]} {
		path, err := v.DownloadAttachment(file.DownloadKey)
		if err != nil || filepath.Dir(path) != dir {
			t.Fatalf("path %q %v", path, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, e.Images[i].Data) {
			t.Fatal("different contents")
		}
		other, err := v.DownloadAttachment(file.DownloadKey)
		if err != nil || other == path {
			t.Fatal("name collision")
		}
	}
	c.Current.ID = "another"
	for _, key := range []string{"", item.SentImages[0].DownloadKey} {
		if path, err := v.DownloadAttachment(key); err != nil || path != "" {
			t.Fatalf("unavailable: %q %v", path, err)
		}
	}
}
