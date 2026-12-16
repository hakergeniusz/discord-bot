// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

// Package music plays queued songs into Discord voice channels.
//
// The bot client must be constructed with a voice manager. To enable
// DAVE (Discord audio E2EE) with the pure-Go dave-go implementation,
// wire it at client construction time (see the dave-go v0.6.0 README):
//
//	client, err := disgo.New(token,
//		bot.WithVoiceManagerConfigOpts(
//			voice.WithDaveSessionCreateFunc(session.CreateFunc()),
//		),
//	)
//
// with imports "github.com/disgoorg/disgo/bot",
// "github.com/disgoorg/disgo/voice" and
// "github.com/thomas-vilte/dave-go/session". This package only uses
// client.VoiceManager and works with any configured DAVE session.
package music

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
)

// Song is a single playable item. Path is handed to ffmpeg as the input.
type Song struct {
	Path        string
	Title       string
	Duration    string
	Thumbnail   string
	RequesterID int64
	VideoID     string
	// TimeStarted is set by the Manager (Unix seconds) when the song
	// becomes the current track.
	TimeStarted int64
}

// Announcer is called (in the player goroutine) when a song starts
// playing, including auto-advanced next songs. Song.TimeStarted is
// already set when the call happens. The feature layer typically uses
// it to send a "now playing" embed to the text channel.
type Announcer func(guildID, channelID snowflake.ID, song Song)

// Manager owns per-guild queues, current tracks and voice conns.
//
// Concurrency: all maps are guarded by mu. The lock is never held
// while opening a voice conn, running ffmpeg, or calling Announcer.
type Manager struct {
	client   *bot.Client
	announce Announcer

	mu      sync.Mutex
	queues  map[snowflake.ID][]Song
	current map[snowflake.ID]*Song
	conns   map[snowflake.ID]voice.Conn
	cancels map[snowflake.ID]context.CancelFunc
	textCh  map[snowflake.ID]snowflake.ID
}

// NewManager creates a Manager for the given client. A nil Announcer
// is replaced with a no-op.
func NewManager(client *bot.Client, announce Announcer) *Manager {
	if announce == nil {
		announce = func(snowflake.ID, snowflake.ID, Song) {}
	}
	return &Manager{
		client:   client,
		announce: announce,
		queues:   make(map[snowflake.ID][]Song),
		current:  make(map[snowflake.ID]*Song),
		conns:    make(map[snowflake.ID]voice.Conn),
		cancels:  make(map[snowflake.ID]context.CancelFunc),
		textCh:   make(map[snowflake.ID]snowflake.ID),
	}
}

func (m *Manager) initLocked() {
	if m.queues == nil {
		m.queues = make(map[snowflake.ID][]Song)
	}
	if m.current == nil {
		m.current = make(map[snowflake.ID]*Song)
	}
	if m.conns == nil {
		m.conns = make(map[snowflake.ID]voice.Conn)
	}
	if m.cancels == nil {
		m.cancels = make(map[snowflake.ID]context.CancelFunc)
	}
	if m.textCh == nil {
		m.textCh = make(map[snowflake.ID]snowflake.ID)
	}
}

// Queue returns a copy of the pending (not yet playing) songs for the
// guild, or nil if there are none.
func (m *Manager) Queue(guildID snowflake.ID) []Song {
	m.mu.Lock()
	defer m.mu.Unlock()
	q := m.queues[guildID]
	if len(q) == 0 {
		return nil
	}
	out := make([]Song, len(q))
	copy(out, q)
	return out
}

// Current returns a copy of the currently playing song, or nil.
func (m *Manager) Current(guildID snowflake.ID) *Song {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.current[guildID]
	if cur == nil {
		return nil
	}
	cp := *cur
	return &cp
}

// HasQueuedBy reports whether userID has a song pending in the queue.
func (m *Manager) HasQueuedBy(guildID, userID snowflake.ID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return queueHasRequester(m.queues[guildID], userID)
}

// IsCurrentBy reports whether the currently playing song was
// requested by userID.
func (m *Manager) IsCurrentBy(guildID, userID snowflake.ID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.current[guildID]
	return cur != nil && cur.RequesterID == int64(userID)
}

// IsPlaying reports whether a song is currently playing in the guild.
func (m *Manager) IsPlaying(guildID snowflake.ID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current[guildID] != nil
}

// IsConnected reports whether the manager holds an opened voice conn
// for the guild.
func (m *Manager) IsConnected(guildID snowflake.ID) bool {
	m.mu.Lock()
	conn := m.conns[guildID]
	m.mu.Unlock()
	if conn != nil {
		return true
	}
	if m.client != nil && m.client.VoiceManager != nil {
		if c := m.client.VoiceManager.GetConn(guildID); c != nil {
			return c.ChannelID() != nil
		}
	}
	return false
}

// StartOrQueue starts playing song immediately if nothing is playing
// in the guild, or appends it to the queue otherwise.
//
// It returns queued=true when the song was appended. On immediate
// start failure (voice open or ffmpeg start) it returns false and the
// error, and leaves no current track (matching the Python bot, which
// clears current only on initial play failure).
func (m *Manager) StartOrQueue(ctx context.Context, guildID, voiceChannelID, textChannelID snowflake.ID, song Song) (queued bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	m.initLocked()
	m.textCh[guildID] = textChannelID
	if m.current[guildID] != nil {
		m.enqueueLocked(guildID, song)
		m.mu.Unlock()
		return true, nil
	}
	// Reserve current before unlocking so a concurrent StartOrQueue
	// queues behind us instead of double-starting playback.
	reserved := m.beginLocked(guildID, song)
	m.mu.Unlock()

	conn, err := m.ensureConn(ctx, guildID, voiceChannelID)
	if err != nil {
		m.clearCurrentIf(guildID, reserved)
		return false, err
	}

	// A Leave racing the (slow) voice open above clears current;
	// drop the song and the conn we just opened instead of playing
	// into a guild that asked to stop.
	m.mu.Lock()
	stillCurrent := m.current[guildID] == reserved
	m.mu.Unlock()
	if !stillCurrent {
		closeConn(conn)
		m.mu.Lock()
		if m.conns[guildID] == conn {
			delete(m.conns, guildID)
		}
		m.mu.Unlock()
		return false, context.Canceled
	}

	if err := m.startPlayback(context.Background(), guildID, conn, reserved); err != nil {
		m.clearCurrentIf(guildID, reserved)
		return false, err
	}
	return false, nil
}

// Skip stops the current track. Cancelling the track context kills
// ffmpeg; the frame provider then reports EOF and onTrackEnd advances
// the queue. The queue itself is preserved.
func (m *Manager) Skip(guildID snowflake.ID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current[guildID] == nil {
		return false
	}
	if cancel := m.cancels[guildID]; cancel != nil {
		cancel()
	}
	return true
}

// Leave stops playback, clears queue and current, and disconnects
// from voice. State is cleared before cancelling so the resulting
// onTrackEnd call no-ops instead of advancing the (cleared) queue.
func (m *Manager) Leave(guildID snowflake.ID) bool {
	m.mu.Lock()
	m.initLocked()
	conn := m.conns[guildID]
	cancel := m.cancels[guildID]
	hasCurrent := m.current[guildID] != nil
	hasQueued := len(m.queues[guildID]) > 0
	if conn == nil && !hasCurrent && !hasQueued {
		m.mu.Unlock()
		return false
	}
	delete(m.queues, guildID)
	delete(m.current, guildID)
	delete(m.cancels, guildID)
	delete(m.textCh, guildID)
	delete(m.conns, guildID)
	if cancel != nil {
		cancel()
	}
	m.mu.Unlock()

	if conn != nil {
		closeConn(conn)
	}
	return true
}

// onTrackEnd advances the guild queue after a track finishes, is
// skipped, or fails mid-playback. It is driven exactly once per track
// by the frame provider (see player.go).
func (m *Manager) onTrackEnd(guildID snowflake.ID) {
	m.mu.Lock()
	next, ok := m.advanceLocked(guildID)
	conn := m.conns[guildID]
	m.mu.Unlock()
	if !ok {
		return
	}

	if conn == nil && m.client != nil && m.client.VoiceManager != nil {
		conn = m.client.VoiceManager.GetConn(guildID)
		if conn != nil {
			m.storeConn(guildID, conn)
		}
	}
	if conn == nil {
		slog.Error("music: no voice conn to play next track",
			slog.Int64("guild_id", int64(guildID)),
			slog.String("title", next.Title),
		)
		m.clearCurrentIf(guildID, next)
		return
	}

	if err := m.startPlayback(context.Background(), guildID, conn, next); err != nil {
		slog.Error("music: failed to start next track",
			slog.Any("err", err),
			slog.Int64("guild_id", int64(guildID)),
			slog.String("title", next.Title),
		)
		// Deviation from the Python bot: _play_next failures there
		// leave current set, which wedges the guild until manual
		// intervention. Here current is cleared so the guild is not
		// stuck "playing" a dead track; the rest of the queue is
		// preserved for the next StartOrQueue.
		m.clearCurrentIf(guildID, next)
	}
}

// enqueueLocked appends song to the guild queue. Caller holds mu.
func (m *Manager) enqueueLocked(guildID snowflake.ID, song Song) {
	m.initLocked()
	m.queues[guildID] = append(m.queues[guildID], song)
}

// beginLocked makes song the current track (stamping TimeStarted)
// and returns the stored pointer, used as an identity token for
// race-safe clears. Caller holds mu.
func (m *Manager) beginLocked(guildID snowflake.ID, song Song) *Song {
	m.initLocked()
	song.TimeStarted = time.Now().Unix()
	cp := song
	m.current[guildID] = &cp
	return &cp
}

// advanceLocked moves the queue front into current, or clears
// current when the queue is empty. Caller holds mu.
func (m *Manager) advanceLocked(guildID snowflake.ID) (*Song, bool) {
	m.initLocked()
	if m.current[guildID] == nil {
		return nil, false
	}
	next, rest, ok := popFront(m.queues[guildID])
	if !ok {
		delete(m.current, guildID)
		delete(m.cancels, guildID)
		delete(m.queues, guildID)
		return nil, false
	}
	next.TimeStarted = time.Now().Unix()
	cp := next
	m.current[guildID] = &cp
	if rest == nil {
		delete(m.queues, guildID)
	} else {
		m.queues[guildID] = rest
	}
	return &cp, true
}

// clearCurrentIf clears current (and its cancel) only if expected is
// still the current track pointer.
func (m *Manager) clearCurrentIf(guildID snowflake.ID, expected *Song) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current[guildID] == expected {
		delete(m.current, guildID)
		delete(m.cancels, guildID)
	}
}

func (m *Manager) storeConn(guildID snowflake.ID, conn voice.Conn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.initLocked()
	m.conns[guildID] = conn
}

// popFront removes and returns the front song. Pure helper shared by
// advanceLocked and the tests.
func popFront(queue []Song) (Song, []Song, bool) {
	if len(queue) == 0 {
		return Song{}, queue, false
	}
	next := queue[0]
	if len(queue) == 1 {
		return next, nil, true
	}
	rest := make([]Song, len(queue)-1)
	copy(rest, queue[1:])
	return next, rest, true
}

func queueHasRequester(queue []Song, userID snowflake.ID) bool {
	for _, s := range queue {
		if s.RequesterID == int64(userID) {
			return true
		}
	}
	return false
}

func closeConn(conn voice.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn.Close(ctx)
}

// ensureConn returns an opened voice conn for the guild on
// voiceChannelID, reusing and (if needed) reopening/moving an
// existing conn, or creating a fresh one. The manager lock is not
// held while opening.
func (m *Manager) ensureConn(ctx context.Context, guildID, voiceChannelID snowflake.ID) (voice.Conn, error) {
	if m.client == nil || m.client.VoiceManager == nil {
		return nil, errors.New("music: bot client has no voice manager")
	}
	vm := m.client.VoiceManager

	openCtx := ctx
	if _, ok := openCtx.Deadline(); !ok {
		var cancel context.CancelFunc
		openCtx, cancel = context.WithTimeout(openCtx, 30*time.Second)
		defer cancel()
	}

	m.mu.Lock()
	conn := m.conns[guildID]
	m.mu.Unlock()
	if conn == nil {
		conn = vm.GetConn(guildID)
	}

	if conn != nil {
		if ch := conn.ChannelID(); ch != nil && *ch == voiceChannelID {
			m.storeConn(guildID, conn)
			return conn, nil
		}
		// Open on an existing conn (re)sends the voice state update
		// for the new channel and waits for a fresh session, which
		// is how disgo itself reconnects/moves conns.
		if err := conn.Open(openCtx, voiceChannelID, false, false); err == nil {
			m.storeConn(guildID, conn)
			return conn, nil
		}
		// Stale conn: close it and fall through to a fresh one.
		closeConn(conn)
		m.mu.Lock()
		if m.conns[guildID] == conn {
			delete(m.conns, guildID)
		}
		m.mu.Unlock()
		conn = nil
	}

	conn = vm.CreateConn(guildID)
	if err := conn.Open(openCtx, voiceChannelID, false, false); err != nil {
		closeConn(conn)
		m.mu.Lock()
		if m.conns[guildID] == conn {
			delete(m.conns, guildID)
		}
		m.mu.Unlock()
		return nil, fmt.Errorf("music: open voice conn for guild %d: %w", int64(guildID), err)
	}
	m.storeConn(guildID, conn)
	return conn, nil
}
