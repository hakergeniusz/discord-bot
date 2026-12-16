// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package music

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/godave"
	"github.com/disgoorg/snowflake/v2"
)

const (
	testGuildID    = snowflake.ID(111)
	testVoiceID    = snowflake.ID(222)
	testTextID     = snowflake.ID(333)
	testUserID     = snowflake.ID(1001)
	testOtherUID   = snowflake.ID(1002)
	testMissingFFM = "/nonexistent/ffmpeg-does-not-exist-music-test"
)

// --- synthetic Ogg builder ---

type oggBuilder struct{ seq uint32 }

func (b *oggBuilder) page(headerType byte, segments [][]byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("OggS")
	buf.WriteByte(0) // version
	buf.WriteByte(headerType)
	buf.Write(make([]byte, 8)) // granule position (ignored by demux)
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], 0x1234)
	buf.Write(tmp[:]) // serial
	binary.LittleEndian.PutUint32(tmp[:], b.seq)
	b.seq++
	buf.Write(tmp[:])                  // sequence
	buf.Write(make([]byte, 4))         // CRC (ignored by demux)
	buf.WriteByte(byte(len(segments))) // segment count
	for _, s := range segments {
		buf.WriteByte(byte(len(s)))
	}
	for _, s := range segments {
		buf.Write(s)
	}
	return buf.Bytes()
}

func collectFrames(t *testing.T, stream []byte) [][]byte {
	t.Helper()
	out := make(chan []byte, 64)
	go func() {
		DemuxOgg(bytes.NewReader(stream), out)
		close(out)
	}()
	var frames [][]byte
	timeout := time.After(5 * time.Second)
	for {
		select {
		case frame, ok := <-out:
			if !ok {
				return frames
			}
			frames = append(frames, frame)
		case <-timeout:
			t.Fatal("timed out waiting for DemuxOgg to finish")
		}
	}
}

func assertFrames(t *testing.T, got, want [][]byte) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d frames, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("frame %d = %q (%d bytes), want %q (%d bytes)", i, got[i], len(got[i]), want[i], len(want[i]))
		}
	}
}

func TestDemuxOggPacketsAndHeaders(t *testing.T) {
	b := &oggBuilder{}

	packetA := []byte("audio-frame-a")
	packetB := bytes.Repeat([]byte("b"), 300) // 255 + 45 in one page
	packetC := bytes.Repeat([]byte("c"), 400) // 255 on one page, 145 on next
	packetD := []byte("tail-frame")

	var stream []byte
	stream = append(stream, b.page(0x02, [][]byte{[]byte("OpusHead\x01\x02xxxxxxx")})...) // BOS, skipped
	stream = append(stream, b.page(0x00, [][]byte{packetA})...)
	stream = append(stream, b.page(0x00, [][]byte{packetB[:255], packetB[255:]})...)
	stream = append(stream, b.page(0x01, [][]byte{packetC[:255]})...) // continued packet starts
	stream = append(stream, b.page(0x00, [][]byte{
		packetC[255:],                         // rest of packet C
		[]byte("OpusTags vendor string here"), // skipped
		packetD,
	})...)

	assertFrames(t, collectFrames(t, stream), [][]byte{packetA, packetB, packetC, packetD})
}

func TestDemuxOggTruncatedAndEmpty(t *testing.T) {
	b := &oggBuilder{}
	packetA := []byte("good-frame")

	stream := b.page(0x00, [][]byte{packetA})
	stream = append(stream, []byte("OggS\x00\x02partial-header")...) // EOF mid-page

	assertFrames(t, collectFrames(t, stream), [][]byte{packetA})

	if frames := collectFrames(t, nil); len(frames) != 0 {
		t.Fatalf("empty stream: got %d frames, want 0", len(frames))
	}
}

// --- chanProvider ---

func TestChanProviderEOFOnce(t *testing.T) {
	var ends atomic.Int32
	var cancels atomic.Int32
	ch := make(chan []byte, 1)
	ch <- []byte("frame-1")
	p := &chanProvider{
		ch:     ch,
		done:   make(chan struct{}), // never closed
		cancel: func() { cancels.Add(1) },
		onEnd:  func() { ends.Add(1) },
	}

	frame, err := p.ProvideOpusFrame()
	if err != nil || string(frame) != "frame-1" {
		t.Fatalf("first frame = %q, %v; want frame-1, nil", frame, err)
	}
	if ends.Load() != 0 {
		t.Fatalf("onEnd fired %d times before EOF", ends.Load())
	}

	close(ch)
	if _, err := p.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("closed channel err = %v, want io.EOF", err)
	}
	if _, err := p.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("second EOF err = %v, want io.EOF", err)
	}
	p.Close()
	p.Close()
	if ends.Load() != 1 {
		t.Fatalf("onEnd fired %d times, want exactly 1", ends.Load())
	}
	if cancels.Load() == 0 {
		t.Fatal("cancel was never called")
	}
}

func TestChanProviderCancelledDone(t *testing.T) {
	var ends atomic.Int32
	ch := make(chan []byte, 1)
	done := make(chan struct{})
	close(done)
	p := &chanProvider{
		ch:     ch,
		done:   done,
		cancel: func() {},
		onEnd:  func() { ends.Add(1) },
	}
	defer close(ch) // releases the drain goroutine started by finish

	if _, err := p.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("cancelled err = %v, want io.EOF", err)
	}
	if _, err := p.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("second cancelled err = %v, want io.EOF", err)
	}
	if ends.Load() != 1 {
		t.Fatalf("onEnd fired %d times, want exactly 1", ends.Load())
	}
}

// --- manager queue/state helpers (no voice) ---

func titles(songs []Song) []string {
	out := make([]string, len(songs))
	for i, s := range songs {
		out[i] = s.Title
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestManagerQueueStateHelpers(t *testing.T) {
	g := testGuildID

	// Pure helper.
	next, rest, ok := popFront([]Song{{Title: "x"}, {Title: "y"}})
	if !ok || next.Title != "x" || len(rest) != 1 || rest[0].Title != "y" {
		t.Fatalf("popFront = %v, %v, %v", next, rest, ok)
	}
	if _, _, ok := popFront(nil); ok {
		t.Fatal("popFront(nil) ok = true, want false")
	}

	m := NewManager(nil, nil)
	m.mu.Lock()
	m.beginLocked(g, Song{Title: "first", RequesterID: int64(testUserID)})
	m.enqueueLocked(g, Song{Title: "second", RequesterID: int64(testOtherUID)})
	m.enqueueLocked(g, Song{Title: "third", RequesterID: int64(testUserID)})
	m.mu.Unlock()

	// StartOrQueue appends while playing, without needing a client.
	queued, err := m.StartOrQueue(context.Background(), g, testVoiceID, testTextID,
		Song{Title: "fourth", RequesterID: int64(testOtherUID)})
	if err != nil || !queued {
		t.Fatalf("StartOrQueue queued = %v, %v; want true, nil", queued, err)
	}

	if got := titles(m.Queue(g)); !equalStrings(got, []string{"second", "third", "fourth"}) {
		t.Fatalf("Queue = %v", got)
	}
	// Queue returns a copy.
	q := m.Queue(g)
	q[0].Title = "mutated"
	if m.Queue(g)[0].Title != "second" {
		t.Fatal("Queue did not return a copy")
	}
	cur := m.Current(g)
	if cur == nil || cur.Title != "first" || cur.TimeStarted == 0 {
		t.Fatalf("Current = %+v", cur)
	}
	cur.Title = "mutated"
	if m.Current(g).Title != "first" {
		t.Fatal("Current did not return a copy")
	}
	if !m.HasQueuedBy(g, testUserID) || !m.HasQueuedBy(g, testOtherUID) || m.HasQueuedBy(g, snowflake.ID(9)) {
		t.Fatal("HasQueuedBy mismatch")
	}
	if !m.IsCurrentBy(g, testUserID) || m.IsCurrentBy(g, testOtherUID) {
		t.Fatal("IsCurrentBy mismatch")
	}
	if !m.IsPlaying(g) || m.IsConnected(g) {
		t.Fatal("IsPlaying/IsConnected mismatch")
	}
	if m.Queue(snowflake.ID(999)) != nil || m.Current(snowflake.ID(999)) != nil {
		t.Fatal("empty guild should have nil queue/current")
	}

	// Advance chain through production advanceLocked.
	for _, want := range []string{"second", "third", "fourth"} {
		m.mu.Lock()
		nextSong, ok := m.advanceLocked(g)
		m.mu.Unlock()
		if !ok || nextSong.Title != want || nextSong.TimeStarted == 0 {
			t.Fatalf("advanceLocked = %+v, %v; want %s", nextSong, ok, want)
		}
		if m.Current(g).Title != want {
			t.Fatalf("Current after advance = %+v, want %s", m.Current(g), want)
		}
	}
	m.mu.Lock()
	nextSong, ok := m.advanceLocked(g)
	m.mu.Unlock()
	if ok || nextSong != nil || m.Current(g) != nil || m.IsPlaying(g) {
		t.Fatalf("drained advance = %+v, %v; Current=%+v", nextSong, ok, m.Current(g))
	}
	// Advancing with no current is a no-op.
	m.mu.Lock()
	if _, ok := m.advanceLocked(g); ok {
		m.mu.Unlock()
		t.Fatal("advanceLocked with nil current returned ok")
	}
	m.mu.Unlock()
}

func TestManagerLeaveClearsStateAndOnTrackEndNoops(t *testing.T) {
	g := testGuildID
	m := NewManager(nil, nil)

	var cancels atomic.Int32
	m.mu.Lock()
	m.beginLocked(g, Song{Title: "playing", RequesterID: int64(testUserID)})
	m.enqueueLocked(g, Song{Title: "next", RequesterID: int64(testUserID)})
	m.cancels[g] = func() { cancels.Add(1) }
	m.mu.Unlock()

	if !m.Leave(g) {
		t.Fatal("Leave = false, want true")
	}
	if cancels.Load() != 1 {
		t.Fatalf("cancel called %d times, want 1", cancels.Load())
	}
	if m.Current(g) != nil || m.Queue(g) != nil || m.IsPlaying(g) || m.IsConnected(g) {
		t.Fatal("state not cleared after Leave")
	}

	// The cancelled track's provider fires onTrackEnd; it must no-op.
	m.onTrackEnd(g)
	if m.Current(g) != nil || m.Queue(g) != nil {
		t.Fatal("onTrackEnd after Leave resurrected state")
	}
	if m.Leave(g) {
		t.Fatal("second Leave = true, want false")
	}
	if m.Skip(g) {
		t.Fatal("Skip after Leave = true, want false")
	}
}

func TestManagerSkipCancelsAndPreservesQueue(t *testing.T) {
	g := testGuildID
	m := NewManager(nil, nil)

	var cancels atomic.Int32
	m.mu.Lock()
	m.beginLocked(g, Song{Title: "playing", RequesterID: int64(testUserID)})
	m.enqueueLocked(g, Song{Title: "next", RequesterID: int64(testUserID)})
	m.cancels[g] = func() { cancels.Add(1) }
	m.mu.Unlock()

	if !m.Skip(g) {
		t.Fatal("Skip = false, want true")
	}
	if cancels.Load() != 1 {
		t.Fatalf("cancel called %d times, want 1", cancels.Load())
	}
	if got := titles(m.Queue(g)); !equalStrings(got, []string{"next"}) {
		t.Fatalf("queue after Skip = %v, want [next]", got)
	}
	if m.Current(g) == nil || m.Current(g).Title != "playing" {
		t.Fatalf("current after Skip = %+v (advance happens via provider in production)", m.Current(g))
	}
	if m.Skip(snowflake.ID(424242)) {
		t.Fatal("Skip on idle guild = true, want false")
	}
}

// --- fake voice conn / manager ---

type fakeConn struct {
	mu         sync.Mutex
	guildID    snowflake.ID
	channelID  snowflake.ID
	hasChannel bool
	openErr    error
	provider   voice.OpusFrameProvider
	speaking   voice.SpeakingFlags
	closeCalls int
}

var _ voice.Conn = (*fakeConn)(nil)

func (c *fakeConn) Gateway() voice.Gateway                                 { return nil }
func (c *fakeConn) UDP() voice.UDPConn                                     { return nil }
func (c *fakeConn) DAVE() godave.Session                                   { return nil }
func (c *fakeConn) SetOpusFrameReceiver(voice.OpusFrameReceiver)           {}
func (c *fakeConn) HandleVoiceStateUpdate(gateway.EventVoiceStateUpdate)   {}
func (c *fakeConn) HandleVoiceServerUpdate(gateway.EventVoiceServerUpdate) {}

func (c *fakeConn) ChannelID() *snowflake.ID {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasChannel {
		return nil
	}
	id := c.channelID
	return &id
}

func (c *fakeConn) GuildID() snowflake.ID { return c.guildID }

func (c *fakeConn) UserIDBySSRC(uint32) snowflake.ID { return 0 }

func (c *fakeConn) SetSpeaking(_ context.Context, flags voice.SpeakingFlags) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.speaking = flags
	return nil
}

func (c *fakeConn) SetOpusFrameProvider(p voice.OpusFrameProvider) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.provider = p
}

func (c *fakeConn) providerSnapshot() voice.OpusFrameProvider {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.provider
}

func (c *fakeConn) Open(_ context.Context, channelID snowflake.ID, _, _ bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.openErr != nil {
		return c.openErr
	}
	c.channelID = channelID
	c.hasChannel = true
	return nil
}

func (c *fakeConn) Close(context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeCalls++
	c.hasChannel = false
}

type fakeVoiceManager struct {
	mu      sync.Mutex
	conn    *fakeConn
	openErr error
}

var _ voice.Manager = (*fakeVoiceManager)(nil)

func (vm *fakeVoiceManager) HandleVoiceStateUpdate(gateway.EventVoiceStateUpdate)   {}
func (vm *fakeVoiceManager) HandleVoiceServerUpdate(gateway.EventVoiceServerUpdate) {}
func (vm *fakeVoiceManager) Close(context.Context)                                  {}

func (vm *fakeVoiceManager) CreateConn(guildID snowflake.ID) voice.Conn {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.conn == nil {
		vm.conn = &fakeConn{guildID: guildID, openErr: vm.openErr}
	}
	return vm.conn
}

func (vm *fakeVoiceManager) GetConn(guildID snowflake.ID) voice.Conn {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.conn != nil && vm.conn.guildID == guildID {
		return vm.conn
	}
	return nil
}

func (vm *fakeVoiceManager) Conns() iter.Seq[voice.Conn] {
	return func(yield func(voice.Conn) bool) {
		if c := vm.GetConn(testGuildID); c != nil {
			yield(c)
		}
	}
}

func (vm *fakeVoiceManager) RemoveConn(guildID snowflake.ID) {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.conn != nil && vm.conn.guildID == guildID {
		vm.conn = nil
	}
}

func (vm *fakeVoiceManager) connSnapshot() *fakeConn {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	return vm.conn
}

type announceRecorder struct {
	mu       sync.Mutex
	guilds   []snowflake.ID
	channels []snowflake.ID
	songs    []Song
}

func (r *announceRecorder) announce(guildID, channelID snowflake.ID, song Song) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.guilds = append(r.guilds, guildID)
	r.channels = append(r.channels, channelID)
	r.songs = append(r.songs, song)
}

func (r *announceRecorder) snapshot() ([]snowflake.ID, []snowflake.ID, []Song) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]snowflake.ID(nil), r.guilds...),
		append([]snowflake.ID(nil), r.channels...),
		append([]Song(nil), r.songs...)
}

// --- playback-level tests with fake ffmpeg ---

func writeFakeFFmpeg(t *testing.T, oggPath string) string {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-ffmpeg")
	content := "#!/bin/sh\ncat \"$FAKE_FFMPEG_OGG\"\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FFMPEG_BIN", script)
	t.Setenv("FAKE_FFMPEG_OGG", oggPath)
	return script
}

func writeOggFile(t *testing.T, packets [][]byte) string {
	t.Helper()
	b := &oggBuilder{}
	var stream []byte
	stream = append(stream, b.page(0x02, [][]byte{[]byte("OpusHead\x01\x02xxxxxxx")})...)
	for _, p := range packets {
		stream = append(stream, b.page(0x00, [][]byte{p})...)
	}
	path := filepath.Join(t.TempDir(), "song.ogg")
	if err := os.WriteFile(path, stream, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustProvide(t *testing.T, p voice.OpusFrameProvider) []byte {
	t.Helper()
	if p == nil {
		t.Fatal("provider is nil")
	}
	frame, err := p.ProvideOpusFrame()
	if err != nil {
		t.Fatalf("ProvideOpusFrame err = %v, want a frame", err)
	}
	return frame
}

func TestStartOrQueueWithFakeVoiceAndFFmpeg(t *testing.T) {
	payload := []byte{0xF8, 0xFF, 0xFE, 1, 2, 3}
	songPath := writeOggFile(t, [][]byte{payload})
	writeFakeFFmpeg(t, songPath)

	vm := &fakeVoiceManager{}
	rec := &announceRecorder{}
	m := NewManager(&bot.Client{VoiceManager: vm}, rec.announce)
	g := testGuildID

	queued, err := m.StartOrQueue(context.Background(), g, testVoiceID, testTextID,
		Song{Path: songPath, Title: "one", RequesterID: int64(testUserID)})
	if err != nil || queued {
		t.Fatalf("first StartOrQueue = queued:%v err:%v, want false, nil", queued, err)
	}
	if cur := m.Current(g); cur == nil || cur.Title != "one" || cur.TimeStarted == 0 {
		t.Fatalf("Current = %+v", cur)
	}
	if !m.IsConnected(g) || !m.IsPlaying(g) {
		t.Fatal("expected connected and playing after start")
	}

	queued, err = m.StartOrQueue(context.Background(), g, testVoiceID, testTextID,
		Song{Path: songPath, Title: "two", RequesterID: int64(testOtherUID)})
	if err != nil || !queued {
		t.Fatalf("second StartOrQueue = queued:%v err:%v, want true, nil", queued, err)
	}

	provider1 := vm.connSnapshot().providerSnapshot()
	if frame := mustProvide(t, provider1); !bytes.Equal(frame, payload) {
		t.Fatalf("frame = %v, want %v", frame, payload)
	}
	// EOF triggers onTrackEnd synchronously (sync.Once in finish),
	// which advances to "two" and installs a new provider.
	if _, err := provider1.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("provider1 EOF err = %v, want io.EOF", err)
	}
	if cur := m.Current(g); cur == nil || cur.Title != "two" || cur.TimeStarted == 0 {
		t.Fatalf("Current after EOF = %+v, want two", cur)
	}
	provider2 := vm.connSnapshot().providerSnapshot()
	if provider2 == nil || provider2 == provider1 {
		t.Fatal("second track did not install a new provider")
	}
	if frame := mustProvide(t, provider2); !bytes.Equal(frame, payload) {
		t.Fatalf("second frame = %v, want %v", frame, payload)
	}
	if _, err := provider2.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("provider2 EOF err = %v, want io.EOF", err)
	}
	if m.Current(g) != nil || m.IsPlaying(g) {
		t.Fatalf("Current after final EOF = %+v, want nil", m.Current(g))
	}

	guilds, channels, songs := rec.snapshot()
	if len(songs) != 2 || songs[0].Title != "one" || songs[1].Title != "two" {
		t.Fatalf("announced songs = %+v, want one then two", songs)
	}
	for i := range songs {
		if guilds[i] != g || channels[i] != testTextID || songs[i].TimeStarted == 0 {
			t.Fatalf("announce %d = guild %d channel %d song %+v", i, guilds[i], channels[i], songs[i])
		}
	}
	if vm.connSnapshot().speaking != voice.SpeakingFlagMicrophone {
		t.Fatal("SetSpeaking(SpeakingFlagMicrophone) was not called")
	}
}

func TestStartOrQueueOpenFailureLeavesNoCurrent(t *testing.T) {
	t.Setenv("FFMPEG_BIN", testMissingFFM)
	vm := &fakeVoiceManager{openErr: errors.New("voice gateway unreachable")}
	rec := &announceRecorder{}
	m := NewManager(&bot.Client{VoiceManager: vm}, rec.announce)

	queued, err := m.StartOrQueue(context.Background(), testGuildID, testVoiceID, testTextID,
		Song{Path: "whatever.ogg", Title: "one", RequesterID: int64(testUserID)})
	if err == nil || queued {
		t.Fatalf("StartOrQueue = queued:%v err:%v, want false, error", queued, err)
	}
	if !strings.Contains(err.Error(), "open voice conn") {
		t.Fatalf("err = %v, want open voice conn wrap", err)
	}
	if m.Current(testGuildID) != nil || m.IsPlaying(testGuildID) || m.IsConnected(testGuildID) {
		t.Fatal("current/playing/connected must be cleared after open failure")
	}
	if _, _, songs := rec.snapshot(); len(songs) != 0 {
		t.Fatalf("announced %d songs on failure, want 0", len(songs))
	}
}

func TestStartOrQueueFFmpegStartFailureLeavesNoCurrent(t *testing.T) {
	t.Setenv("FFMPEG_BIN", testMissingFFM)
	vm := &fakeVoiceManager{}
	rec := &announceRecorder{}
	m := NewManager(&bot.Client{VoiceManager: vm}, rec.announce)

	queued, err := m.StartOrQueue(context.Background(), testGuildID, testVoiceID, testTextID,
		Song{Path: "whatever.ogg", Title: "one", RequesterID: int64(testUserID)})
	if err == nil || queued {
		t.Fatalf("StartOrQueue = queued:%v err:%v, want false, error", queued, err)
	}
	if !strings.Contains(err.Error(), "ffmpeg") {
		t.Fatalf("err = %v, want ffmpeg wrap", err)
	}
	if m.Current(testGuildID) != nil || m.IsPlaying(testGuildID) {
		t.Fatal("current must be cleared after ffmpeg start failure")
	}
	if _, _, songs := rec.snapshot(); len(songs) != 0 {
		t.Fatalf("announced %d songs on failure, want 0", len(songs))
	}
}

func TestOnTrackEndFailureClearsCurrent(t *testing.T) {
	// Documented deviation: a failed auto-advance clears current
	// (instead of leaving it wedged like the Python bot), preserving
	// the rest of the queue.
	t.Setenv("FFMPEG_BIN", testMissingFFM)
	vm := &fakeVoiceManager{}
	m := NewManager(&bot.Client{VoiceManager: vm}, nil)
	g := testGuildID

	m.mu.Lock()
	m.beginLocked(g, Song{Title: "first", Path: "a.ogg", RequesterID: int64(testUserID)})
	m.enqueueLocked(g, Song{Title: "bad-next", Path: "b.ogg", RequesterID: int64(testUserID)})
	m.enqueueLocked(g, Song{Title: "third", Path: "c.ogg", RequesterID: int64(testUserID)})
	m.conns[g] = vm.CreateConn(g)
	m.mu.Unlock()

	m.onTrackEnd(g)

	if m.Current(g) != nil {
		t.Fatalf("Current = %+v, want nil after failed advance", m.Current(g))
	}
	if got := titles(m.Queue(g)); !equalStrings(got, []string{"third"}) {
		t.Fatalf("Queue = %v, want [third] preserved", got)
	}
}
