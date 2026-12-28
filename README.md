# artex-check

Web UI untuk cek endpoint Ollama (OpenAI-compatible) — apakah model-nya kompatibel dengan ARTEX AI autonomous penetration testing system.

## Fitur

- Test chat + tool-calling support per model
- Deteksi context window via `/api/show`
- Auto-parser URL (domain + IPv4 valid, hapus duplikat & junk)
- Live preview URL saat mengetik
- Batch test banyak endpoint sekaligus
- Verdict jelas: ARTEX-READY / Chat-only / Not compatible

## Build

```sh
go build -o artex-check main.go

# Windows cross-compile
GOOS=windows GOARCH=amd64 go build -o artex-check.exe -ldflags="-H=windowsgui" main.go

# Linux
GOOS=linux GOARCH=amd64 go build -o artex-check-linux -ldflags="-s -w" main.go
```

## Usage

```sh
./artex-check -addr 127.0.0.1:8099
```

Buka URL yang muncul di terminal, paste URL Ollama bebas (banyak sekaligus OK), klik **Test All**. Model dengan **chat + tools OK** = ARTEX-ready.

## Input yang diterima parser

- `foo.com` → `https://foo.com/v1`
- `https://api.example.com/v1/models` → `https://api.example.com/v1`
- `http://1.2.3.4:11434` → `http://1.2.3.4:11434/v1`
- `192.168.1.100:11434` → `https://192.168.1.100:11434/v1`

Reject: bare IP tanpa port/scheme, oktet pertama 0 atau ≥224, link-local 169.254.x, domain tanpa TLD valid.
