# autoGrocery

[![Go Coverage](https://github.com/GRsni/autogrocery/wiki/coverage.svg)](https://raw.githack.com/wiki/GRsni/autogrocery/coverage.html)
[![Build Status](https://github.com/GRsni/AutoGrocery/actions/workflows/go-build-test.yml/badge.svg)](https://github.com/GRsni/AutoGrocery/actions/workflows/go-build-test.yml)

Automated receipt scraping from Spanish supermarkets — parses receipts, deduplicates entries, and uploads them to a Google Spreadsheet.

## Table of Contents

- [What it does](#what-it-does)
- [Quick Start](#quick-start)
- [Configuration](#configuration)
- [Docker](#docker)
- [Deploy](#deploy)
- [Development](#development)
- [Project Structure](#project-structure)
- [CI/CD](#cicd)
- [Security](#security)
- [Test Coverage](#test-coverage)

## What it does

autoGrocery fetches receipts from **five** Spanish retailers and stores them in a single Google Sheet:

| Store | Method |
|---|---|
| **Mercadona** | Gmail API → PDF parsing |
| **Dia** | Browser automation (Rod + stealth) with cookie refresh |
| **Carrefour** | Browser automation (Rod) with Gigya 2FA handling |
| **Alcampo** | OCR from Gmail attachment |
| **Butcher (Carniceria)** | OCR from Gmail attachment |

All parsed receipts are deduplicated against existing sheet entries and uploaded row-by-row.

## Quick Start

```bash
# Build and run (requires config/credentials/*)
go build -o autogrocery ./cmd/autogrocery && ./autogrocery

# Cookie refresh + full flow (handles Dia cookies before scraping)
python scripts/full-flow.py
```

Run with custom date range: `./autogrocery -start DD-MM-YYYY`

## Configuration

Credentials live in `config/` (gitignored). See `.gitignore` for the full list.

| File | Purpose |
|---|---|
| `credentials/secrets.json` | Google OAuth2 client, Sheets ID, store login credentials |
| `credentials/token.json` | OAuth2 tokens (auto-generated, mode 0600) |
| `credentials/cookies-www-dia-es.txt` | Dia session cookies (~55 min TTL) |
| `excluded.json` | Ticket IDs to skip per store |

## Docker

**Local development:**

```bash
docker compose -f docker/docker-compose.yml run --rm autogrocery
# Debug mode:
docker compose -f docker/docker-compose.debug.yml up
```

**Production** — the app runs on a Raspberry Pi via systemd timer (daily at 3:00 AM). See [Deploy](#deploy) for one-command deployment.

## Deploy

Cross-compile, transfer, and deploy to the Raspberry Pi in one step:

```bash
./scripts/deploy.sh user@192.168.1.x                          # defaults to ~/autogrocery/ on remote
./scripts/deploy.sh user@192.168.1.x autogrocery:v1.2         # custom tag
./scripts/deploy.sh user@192.168.1.x --force                  # force rebuild
```

**Features:** source-hash caching, remote disk-space check, SCP retry (3 attempts), and automatic systemd setup.

Check logs: `ssh user@192.168.1.x 'journalctl --unit=autogrocery.service -e'`

## Development

```bash
# Build
go build -o autogrocery ./cmd/autogrocery

# Test
cd go && go test ./...

# Cookie refresh + scrape
python scripts/full-flow.py
```

Set `constants.TestMode = true` to use test sheet pages.

## Project Structure

```
go/                     # Go service — scraping, parsing, Sheets upload
  cmd/autogrocery/      # Entry point
  internal/stores/      # Per-store scrapers (mercadona, dia, carrefour, alcampo, butcher)
  internal/google/      # Gmail + Sheets API clients
  internal/token/       # OAuth2 token lifecycle
scripts/                # full-flow.py (cookie refresh), deploy.sh, ocr.py
docker/                 # Multi-stage Dockerfile + compose files
systemd/                # .service and .timer unit files
```

## CI/CD

[`.github/workflows/go-build-test.yml`](.github/workflows/go-build-test.yml) runs on every push/PR to `develop`:
1. **build-and-test** — verify `go.sum`, build, test, coverage report
2. **release** — semantic versioning from tag count, builds ARM64 binary, creates GitHub Release

## Security

- Credentials in `config/credentials/secrets.json` — never committed
- Token file has 0600 permissions
- Uses read-only Sheets scope + full Gmail scope (for 2FA codes)
- Browser automation runs headless with stealth settings
- Cookie files contain session data — handle with care

## Test Coverage

![Test Coverage](https://github.com/GRsni/autogrocery/wiki/coverage-chart.svg)
