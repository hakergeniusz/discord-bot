// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		seconds int
		want    string
	}{
		{0, "0 seconds"},
		{1, "1 seconds"},
		{45, "45 seconds"},
		{59, "59 seconds"},
		{60, "1 minute"},
		{100, "1 minute 40 seconds"},
		{120, "2 minutes"},
		{212, "3 minutes 32 seconds"},
		{3600, "1 hour"},
		{3661, "1 hour 1 minute 1 second"},
		{7200, "2 hours"},
		{7321, "2 hours 2 minutes 1 second"},
	}
	for _, tc := range cases {
		if got := FormatDuration(tc.seconds); got != tc.want {
			t.Errorf("FormatDuration(%d) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

func TestParseVideoID(t *testing.T) {
	cases := []struct {
		url string
		id  string
		ok  bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"http://youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://m.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://youtu.be/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"www.youtube.com/watch?v=dQw4w9WgXcQ&list=PL123", "dQw4w9WgXcQ", true},
		{"https://www.discord.com/robots.txt", "", false},
		{"https://www.youtube.com/watch?v=short", "", false},
		{"not a url", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		id, ok := ParseVideoID(tc.url)
		if id != tc.id || ok != tc.ok {
			t.Errorf("ParseVideoID(%q) = (%q, %v), want (%q, %v)", tc.url, id, ok, tc.id, tc.ok)
		}
	}
}

func TestGetYTVideoID(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://www.youtube.com/watch?v=NonExisting", "NonExisting"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://youtu.be/dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://www.youtube.com/embed/dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://www.youtube.com/v/dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://www.discord.com/robots.txt", ""},
		{"not a url", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := GetYTVideoID(tc.url); got != tc.want {
			t.Errorf("GetYTVideoID(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}

func TestBestThumbnail(t *testing.T) {
	info := Info{Thumbnails: []Thumbnail{
		{URL: "small", Width: 120, Height: 90, Preference: 0},
		{URL: "big-low-pref", Width: 1280, Height: 720, Preference: 0},
		{URL: "preferred", Width: 480, Height: 360, Preference: 5},
	}}
	if got := info.BestThumbnail(); got != "preferred" {
		t.Errorf("BestThumbnail = %q, want %q (preference wins)", got, "preferred")
	}

	info2 := Info{Thumbnails: []Thumbnail{
		{URL: "a", Width: 100, Height: 100, Preference: 0},
		{URL: "b", Width: 200, Height: 50, Preference: 0},
	}}
	if got := info2.BestThumbnail(); got != "a" {
		t.Errorf("BestThumbnail area tie width*height equal, height wins: got %q, want %q", got, "a")
	}

	if got := (Info{}).BestThumbnail(); got != "" {
		t.Errorf("BestThumbnail empty = %q, want %q", got, "")
	}
}

func writeFakeYTDLP(t *testing.T, dir, id, fixturePath string) string {
	t.Helper()
	script := fmt.Sprintf(`#!/bin/sh
prev=""
for a in "$@"; do
  if [ "$prev" = "-P" ]; then outdir="$a"; fi
  if [ "$a" = "-j" ]; then cat %s; exit 0; fi
  prev="$a"
done
: > "$outdir/%s.opus"
printf "%%s\n" "$outdir/%s.opus"
`, shellQuote(fixturePath), id, id)
	path := filepath.Join(dir, "fake-yt-dlp")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake yt-dlp: %v", err)
	}
	return path
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func TestDownloadYouTubeVideoCacheHit(t *testing.T) {
	setupTmp(t)
	base := config.TmpBase()
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	id := "dQw4w9WgXcQ"
	if err := os.WriteFile(filepath.Join(base, id+".opus"), []byte("fake audio"), 0o644); err != nil {
		t.Fatalf("write opus: %v", err)
	}
	meta := `{"title":"Never Gonna Give You Up","duration":"3 minutes 32 seconds","thumbnail":"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"}`
	if err := os.WriteFile(filepath.Join(base, id+".metadata.json"), []byte(meta), 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}

	// Binary must not be called on a cache hit.
	failBin := filepath.Join(t.TempDir(), "fail-bin")
	if err := os.WriteFile(failBin, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write fail bin: %v", err)
	}
	prev := YTDLPBin
	YTDLPBin = failBin
	defer func() { YTDLPBin = prev }()

	info, ok := DownloadYouTubeVideo(context.Background(), "https://www.youtube.com/watch?v="+id)
	if !ok {
		t.Fatal("DownloadYouTubeVideo cache hit = false, want true")
	}
	want := VideoInfo{
		Path:      filepath.Join(base, id+".opus"),
		Title:     "Never Gonna Give You Up",
		Duration:  "3 minutes 32 seconds",
		Thumbnail: "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg",
		VideoID:   id,
	}
	if info != want {
		t.Errorf("cache hit info = %+v, want %+v", info, want)
	}
}

func TestDownloadYouTubeVideoDownloadPath(t *testing.T) {
	setupTmp(t)
	base := config.TmpBase()
	id := "dQw4w9WgXcQ"
	dir := t.TempDir()
	fixture := filepath.Join(dir, "info.json")
	infoJSON := `{"id":"dQw4w9WgXcQ","title":"Never Gonna Give You Up","duration":212,` +
		`"thumbnails":[{"url":"https://example.com/small.jpg","width":120,"height":90,"preference":0},` +
		`{"url":"https://example.com/big.jpg","width":1280,"height":720,"preference":1}]}`
	if err := os.WriteFile(fixture, []byte(infoJSON), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	bin := writeFakeYTDLP(t, dir, id, fixture)
	prev := YTDLPBin
	YTDLPBin = bin
	defer func() { YTDLPBin = prev }()

	info, ok := DownloadYouTubeVideo(context.Background(), "https://www.youtube.com/watch?v="+id)
	if !ok {
		t.Fatal("DownloadYouTubeVideo download path = false, want true")
	}
	want := VideoInfo{
		Path:      filepath.Join(base, id+".opus"),
		Title:     "Never Gonna Give You Up",
		Duration:  "3 minutes 32 seconds",
		Thumbnail: "https://example.com/big.jpg",
		VideoID:   id,
	}
	if info != want {
		t.Errorf("download info = %+v, want %+v", info, want)
	}
	if _, err := os.Stat(filepath.Join(base, id+".opus")); err != nil {
		t.Errorf("expected downloaded opus file: %v", err)
	}

	metaData, err := os.ReadFile(filepath.Join(base, id+".metadata.json"))
	if err != nil {
		t.Fatalf("read written metadata: %v", err)
	}
	var meta map[string]string
	if err := json.Unmarshal(metaData, &meta); err != nil {
		t.Fatalf("parse written metadata: %v", err)
	}
	if meta["duration"] != "3 minutes 32 seconds" || meta["thumbnail"] != "https://example.com/big.jpg" {
		t.Errorf("written metadata = %v, want formatted duration and best thumbnail", meta)
	}
}

func TestDownloadYouTubeVideoInvalidURL(t *testing.T) {
	setupTmp(t)
	if _, ok := DownloadYouTubeVideo(context.Background(), "https://www.discord.com/robots.txt"); ok {
		t.Error("DownloadYouTubeVideo(discord) = true, want false")
	}
}

func TestDownloadYouTubeVideoInfoFailure(t *testing.T) {
	setupTmp(t)
	bin := filepath.Join(t.TempDir(), "fail-bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho boom >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write fail bin: %v", err)
	}
	prev := YTDLPBin
	YTDLPBin = bin
	defer func() { YTDLPBin = prev }()

	if _, ok := DownloadYouTubeVideo(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ"); ok {
		t.Error("DownloadYouTubeVideo with failing yt-dlp = true, want false")
	}
}
