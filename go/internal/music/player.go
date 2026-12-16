// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package music

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
)

// ffmpegBin returns the ffmpeg executable: $FFMPEG_BIN if set,
// otherwise "ffmpeg" from PATH.
func ffmpegBin() string {
	if bin := os.Getenv("FFMPEG_BIN"); bin != "" {
		return bin
	}
	return "ffmpeg"
}

// startPlayback launches ffmpeg for song (which must already be the
// guild's current track), pipes its Ogg/Opus output through DemuxOgg
// into a chanProvider installed on conn, and announces the song.
//
// The track context is derived from ctx without cancellation: ctx is
// typically the short-lived command/voice-open context that may be
// cancelled as soon as StartOrQueue returns, and that must not kill
// playback. Skip/Leave cancel the stored track context instead.
func (m *Manager) startPlayback(ctx context.Context, guildID snowflake.ID, conn voice.Conn, song *Song) error {
	if conn == nil {
		return errors.New("music: start playback with nil voice conn")
	}
	if song == nil {
		return errors.New("music: start playback with nil song")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	trackCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	m.mu.Lock()
	m.initLocked()
	m.cancels[guildID] = cancel
	m.mu.Unlock()

	cmd := exec.CommandContext(trackCtx, ffmpegBin(),
		"-v", "error",
		"-i", song.Path,
		"-f", "ogg",
		"-acodec", "libopus",
		"-ar", "48000",
		"-ac", "2",
		"-b:a", "128k",
		"pipe:1",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		m.mu.Lock()
		if m.current[guildID] == song {
			delete(m.cancels, guildID)
		}
		m.mu.Unlock()
		return fmt.Errorf("music: ffmpeg stdout pipe for %q: %w", song.Path, err)
	}
	stderrBuf := &limitedBuffer{max: 4096}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		cancel()
		m.mu.Lock()
		if m.current[guildID] == song {
			delete(m.cancels, guildID)
		}
		m.mu.Unlock()
		return fmt.Errorf("music: start ffmpeg for %q: %w", song.Path, err)
	}

	frames := make(chan []byte, 200)
	go func() {
		DemuxOgg(stdout, frames)
		close(frames)
		// Wait only after DemuxOgg is done: cmd.Wait closes the
		// stdout pipe, which could otherwise discard buffered
		// frames ffmpeg already wrote. A non-nil error here is
		// expected when the track context was cancelled (skip /
		// leave kills ffmpeg).
		if err := cmd.Wait(); err != nil {
			slog.Debug("music: ffmpeg exited",
				slog.Int64("guild_id", int64(guildID)),
				slog.String("path", song.Path),
				slog.Any("err", err),
				slog.String("stderr", strings.TrimSpace(stderrBuf.String())),
			)
		} else if s := strings.TrimSpace(stderrBuf.String()); s != "" {
			slog.Debug("music: ffmpeg stderr",
				slog.Int64("guild_id", int64(guildID)),
				slog.String("path", song.Path),
				slog.String("stderr", s),
			)
		}
	}()

	provider := &chanProvider{
		ch:     frames,
		done:   trackCtx.Done(),
		cancel: cancel,
		onEnd:  func() { m.onTrackEnd(guildID) },
	}
	conn.SetOpusFrameProvider(provider)

	// disgo's audio sender also toggles the speaking flag itself on
	// the first frame / after trailing silence; setting it here is
	// harmless and marks speech starting promptly. A failure is not
	// fatal: the sender retries on its first real frame.
	speakCtx, speakCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := conn.SetSpeaking(speakCtx, voice.SpeakingFlagMicrophone); err != nil {
		slog.Warn("music: set speaking flag",
			slog.Any("err", err),
			slog.Int64("guild_id", int64(guildID)),
		)
	}
	speakCancel()

	m.mu.Lock()
	textChannelID := m.textCh[guildID]
	snapshot := *song
	m.mu.Unlock()
	if m.announce != nil {
		m.announce(guildID, textChannelID, snapshot)
	}
	return nil
}

// chanProvider adapts a frame channel to voice.OpusFrameProvider.
// Track end (channel closed by EOF, or the track context cancelled
// by Skip) fires onEnd exactly once via sync.Once, even when EOF and
// cancellation race; onEnd drives Manager.onTrackEnd, which advances
// the queue (Leave pre-clears state, so its onEnd no-ops).
type chanProvider struct {
	ch     <-chan []byte
	done   <-chan struct{}
	cancel context.CancelFunc
	onEnd  func()

	once sync.Once
}

var _ voice.OpusFrameProvider = (*chanProvider)(nil)

func (p *chanProvider) ProvideOpusFrame() ([]byte, error) {
	select {
	case frame, ok := <-p.ch:
		if !ok {
			p.finish()
			return nil, io.EOF
		}
		return frame, nil
	case <-p.done:
		p.finish()
		return nil, io.EOF
	}
}

// Close cancels the track context (killing ffmpeg via
// exec.CommandContext). It deliberately does not fire onEnd: the
// audio sender observes the cancelled done channel on its next
// ProvideOpusFrame and finishes there. When disgo replaces this
// provider, onEnd has already fired; on Leave the cleared state
// makes onEnd a no-op.
func (p *chanProvider) Close() {
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *chanProvider) finish() {
	p.once.Do(func() {
		// Unblock DemuxOgg if it is blocked sending on a full
		// frames channel and nobody will read again.
		go func() {
			for range p.ch {
			}
		}()
		if p.cancel != nil {
			p.cancel()
		}
		if p.onEnd != nil {
			p.onEnd()
		}
	})
}

// limitedBuffer is a mutex-guarded, size-capped buffer for ffmpeg
// stderr (exec.Cmd copies stderr to it from its own goroutine).
type limitedBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := b.max - len(b.buf); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		b.buf = append(b.buf, p...)
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
