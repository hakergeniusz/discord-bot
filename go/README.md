# discord-bot (Go)

Go rewrite of the Discord bot living alongside the Python code in `src/`, using [`disgo`](https://github.com/disgoorg/disgo) (with DAVE E2EE voice via `dave-go`), `google.golang.org/genai`, `ffmpeg`, and [`yt-dlp-rs`](https://github.com/hakergeniusz/yt-dlp-rs).

## Layout

- `cmd/bot/` - Entry point (`disgo` client, gateway intents, DAVE voice manager, slash/component router, prefix/ready listeners).
- `internal/config/` - `.env`, `config.yaml`, admin snowflakes, constants.
- `internal/bot/` - Unified `Ctx` + prefix/slash hybrid command dispatcher, cooldowns, admin checks.
- `internal/core/` - Pure logic (`ai`, `cowsay`, `f1`, `howmany`, `imagechecker`, `youtube` wrapping `yt-dlp-rs`).
- `internal/music/` - Per-guild voice queue, `ffmpeg` Ogg/Opus demuxer and `OpusFrameProvider`.
- `internal/features/` - Command handlers (`admin`, `music`, `f1`, `fun`, `utility`, `other`).

## Requirements

- Go 1.26+
- `ffmpeg` on `PATH` (or `FFMPEG_BIN`)
- `yt-dlp-rs` binary on `PATH` (or `YT_DLP_BIN`; falls back to `yt-dlp` if absent)
- `.env` (see `.env.example`) and optional `config.yaml` (see `config.example.yaml`)

## Commands

```sh
cd go
go test ./...
go vet ./...
go build ./cmd/bot
```

Container build (from repo root, builds `yt-dlp-rs` v0.6.2 + the Go binary):

```sh
podman build -f go/Containerfile -t discord-bot-go .
```
