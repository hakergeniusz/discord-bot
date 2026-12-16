// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

var (
	strictVideoIDRe = regexp.MustCompile(`(https?://)?(www\.|m\.)?(youtube\.com/watch\?v=|youtu\.be/|youtube\.com/shorts/)([\w-]{11})`)
	broadVideoIDRe  = regexp.MustCompile(`(?:youtube\.com\/(?:[^\/]+\/.+\/|(?:v|e(?:mbed)?)\/|.*[?&]v=)|youtu\.be\/)([^\"&?\/\s]{11})`)
)

// YTDLPBin is the yt-dlp binary to use. When empty it is resolved from the
// YT_DLP_BIN env var, else "yt-dlp-rs" on PATH, else "yt-dlp".
var YTDLPBin string

func ytDLPBin() string {
	if YTDLPBin != "" {
		return YTDLPBin
	}
	if bin := os.Getenv("YT_DLP_BIN"); bin != "" {
		return bin
	}
	if path, err := exec.LookPath("yt-dlp-rs"); err == nil {
		return path
	}
	return "yt-dlp"
}

// FormatDuration formats a duration in seconds as e.g. "2 hours 2 minutes 1 second".
// Durations under a minute are always plural: "1 seconds".
func FormatDuration(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%d seconds", seconds)
	}
	minutes, secs := divmod(seconds, 60)
	hours, minutes := divmod(minutes, 60)

	var parts []string
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", hours, plural(hours, "hour", "hours")))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", minutes, plural(minutes, "minute", "minutes")))
	}
	if secs > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", secs, plural(secs, "second", "seconds")))
	}
	return strings.Join(parts, " ")
}

func divmod(a, b int) (int, int) {
	return a / b, a % b
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}

// ParseVideoID extracts an 11-character video ID from a strict YouTube URL.
func ParseVideoID(url string) (string, bool) {
	m := strictVideoIDRe.FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	return m[4], true
}

// GetYTVideoID extracts a video ID from a broader range of YouTube URLs.
// It returns "" when no ID is found.
func GetYTVideoID(url string) string {
	m := broadVideoIDRe.FindStringSubmatch(url)
	if m == nil {
		return ""
	}
	return m[1]
}

// VideoInfo describes a downloaded (or cached) YouTube video.
type VideoInfo struct {
	Path      string
	Title     string
	Duration  string
	Thumbnail string
	VideoID   string
}

// Info is the subset of yt-dlp -j output used by this package.
type Info struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Duration   float64     `json:"duration"`
	Thumbnails []Thumbnail `json:"thumbnails"`
}

// Thumbnail is a single video thumbnail from yt-dlp output.
type Thumbnail struct {
	URL        string `json:"url"`
	Width      int64  `json:"width"`
	Height     int64  `json:"height"`
	Preference int64  `json:"preference"`
}

// BestThumbnail returns the URL of the best thumbnail: highest preference,
// then largest area, then greatest height. It returns "" when there are none.
func (i Info) BestThumbnail() string {
	var best *Thumbnail
	for idx := range i.Thumbnails {
		t := &i.Thumbnails[idx]
		if best == nil || betterThumbnail(t, best) {
			best = t
		}
	}
	if best == nil {
		return ""
	}
	return best.URL
}

func betterThumbnail(a, b *Thumbnail) bool {
	if a.Preference != b.Preference {
		return a.Preference > b.Preference
	}
	if aArea, bArea := a.Width*a.Height, b.Width*b.Height; aArea != bArea {
		return aArea > bArea
	}
	return a.Height > b.Height
}

type cachedMetadata struct {
	Title     string `json:"title"`
	Duration  string `json:"duration"`
	Thumbnail string `json:"thumbnail"`
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// fetchInfo runs yt-dlp -j for metadata and, when the audio file is missing,
// downloads the audio. The download's stdout is ignored (it is a file path,
// not JSON); its stderr is logged on failure.
func fetchInfo(ctx context.Context, url string, audioExists bool) (Info, bool) {
	bin := ytDLPBin()
	cmd := exec.CommandContext(ctx, bin,
		"--ignore-config", "-j", "--no-playlist", "-f", "bestaudio/best",
		"--no-check-certificates", "--source-address", "0.0.0.0", url)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		slog.Error("yt-dlp info failed", "url", url, "bin", bin, "error", err, "stderr", stderr.String())
		return Info{}, false
	}
	var info Info
	if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
		slog.Error("yt-dlp info parse failed", "url", url, "error", err)
		return Info{}, false
	}

	if !audioExists {
		dl := exec.CommandContext(ctx, bin,
			"--ignore-config", "--no-playlist", "-f", "bestaudio/best",
			"-x", "--audio-format", "opus", "--audio-quality", "192K",
			"-o", "%(id)s.%(ext)s", "-P", config.TmpBase(),
			"--no-check-certificates", "--source-address", "0.0.0.0",
			"--print", "after_dl:%(filepath)s", "--write-thumbnail", url)
		var dlStderr bytes.Buffer
		dl.Stderr = &dlStderr
		if err := dl.Run(); err != nil {
			slog.Error("yt-dlp download failed", "url", url, "bin", bin, "error", err, "stderr", dlStderr.String())
		}
	}
	return info, true
}

// DownloadYouTubeVideo returns metadata for a YouTube video, downloading its
// opus audio to config.TmpBase() when not already cached. It caches metadata
// in <id>.metadata.json next to the audio file.
func DownloadYouTubeVideo(ctx context.Context, url string) (VideoInfo, bool) {
	id, ok := ParseVideoID(url)
	if !ok {
		return VideoInfo{}, false
	}
	base := config.TmpBase()
	audioPath := filepath.Join(base, id+".opus")
	metaPath := filepath.Join(base, id+".metadata.json")
	if err := os.MkdirAll(base, 0o755); err != nil {
		slog.Error("create tmp base failed", "dir", base, "error", err)
		return VideoInfo{}, false
	}

	if fileExists(audioPath) && fileExists(metaPath) {
		if data, err := os.ReadFile(metaPath); err == nil {
			var meta cachedMetadata
			if err := json.Unmarshal(data, &meta); err == nil {
				return VideoInfo{
					Path:      audioPath,
					Title:     meta.Title,
					Duration:  meta.Duration,
					Thumbnail: meta.Thumbnail,
					VideoID:   id,
				}, true
			}
		} else {
			slog.Error("read cached metadata failed", "path", metaPath, "error", err)
		}
	}

	info, ok := fetchInfo(ctx, url, fileExists(audioPath))
	if !ok {
		return VideoInfo{}, false
	}

	formatted := "0 seconds"
	if info.Duration != 0 {
		formatted = FormatDuration(int(info.Duration))
	}
	thumb := info.BestThumbnail()

	meta := cachedMetadata{
		Title:     info.Title,
		Duration:  formatted,
		Thumbnail: thumb,
	}
	metaData, err := json.Marshal(meta)
	if err != nil {
		slog.Error("marshal metadata failed", "error", err)
		return VideoInfo{}, false
	}
	if err := os.WriteFile(metaPath, metaData, 0o644); err != nil {
		slog.Error("write metadata failed", "path", metaPath, "error", err)
		return VideoInfo{}, false
	}

	if !fileExists(audioPath) {
		return VideoInfo{}, false
	}
	videoID := info.ID
	if videoID == "" {
		videoID = id
	}
	return VideoInfo{
		Path:      audioPath,
		Title:     info.Title,
		Duration:  formatted,
		Thumbnail: thumb,
		VideoID:   videoID,
	}, true
}
