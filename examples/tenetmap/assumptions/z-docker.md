---
id: z-docker
title: "Całość działa w kontenerach z Linuksem"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Całość działa w kontenerach z Linuksem

Aplikacja razem z serwerem MCP działa w Dockerze, w obrazach z Linuksem. Dane projektu i konfiguracja kont dostawców mają osobne wolumeny. Windows nie jest obsługiwany: nie budujemy ani nie testujemy wersji dla niego.

## Co obowiązuje

- **Uruchomienie**: `docker compose up --build -d --wait` (Docker Compose v2). Pierwsze budowanie pobiera obrazy Node.js, Go i Debiana. Gotowy kontener uruchamia serwer w Go, SQLite, interfejs i endpoint MCP; lokalny tryb demonstracyjny działa offline. Gotowość pokazuje `/healthz`, a kontener ma `HEALTHCHECK` z `tenetmap-server health`.
- **Obraz** (`Dockerfile`) ma etapy: `frontend` (node:22-bookworm-slim; uruchamia testy JS i buduje `web/`), `server` (golang:1.26-bookworm; buduje programy z `CGO_ENABLED=0`), `runtime` (debian:bookworm-slim), `providers` i `agents` (Codex CLI 0.174.0 i Claude Code 2.1.336) oraz `standalone`, czyli domyślne demo offline.
- **Runtime na Debianie**, a nie pustym obrazie: agenci w panelu potrzebują powłoki, a przywrócenie kopii zapasowej potrzebuje `sh` i `tar`.
- **`compose.yaml`**: usługa `tenetmap` z celem `standalone`, port `127.0.0.1:8765:8765` (tylko pętla zwrotna hosta), wolumen `data:/data` (w projekcie Compose `tenetmap_data`), system plików tylko do odczytu, `tmpfs` na `/tmp`, `init`, `no-new-privileges`. Proces działa jako użytkownik `tenetmap` (UID 10001); baza to `/data/map.sqlite3`, kod i zbudowany frontend są w obrazie.
- **`compose.agents.yaml`** (dokładany przez `-f`): obraz `tenetmap-agents:local` z celem `agents` i osobny wolumen `agent-home` (`tenetmap_agent-home`) w `/home/tenetmap` z prawami `0700`. Tam CLI dostawców trzymają swoje logowania; mapy zostają w wolumenie danych.
- **Windows**: nie jest obsługiwany. CI buduje programy tylko dla linux/amd64, linux/arm64 i darwin/arm64, a ze źródeł uruchamia się na Linuksie albo macOS.

## Dlaczego

Jedno polecenie daje identyczne środowisko z serwerem, bazą i (opcjonalnie) CLI dostawców, a osobne wolumeny pozwalają przebudować obraz bez utraty map i logowań. Rozdzielenie danych od kont dostawców oznacza, że powrót do obrazu demo (`docker compose up --build -d --wait`) zachowuje i mapy, i sesje CLI. Ograniczenie do Linuksa (i macOS dla CLI) zmniejsza powierzchnię testów; decyzja zapadła przy przejściu na Go 2026-12-05.

## Skutki dla kodu i agentów

- Po zmianie kodu: `docker compose up --build -d --wait`; budowanie obrazu uruchamia `npm ci`, testy JS i build frontendu, więc nieprzechodzący test JS zatrzymuje obraz.
- Kod nie może zakładać zapisu poza `/data` i `/tmp` (system plików tylko do odczytu).
- Drugie, czyste demo: `docker compose -p tenetmap-drugie up --build -d --wait` (po zatrzymaniu pierwszej usługi, bo port jest ten sam).
- Nie dodajemy ścieżek, skryptów ani testów specyficznych dla Windows.

## Granice i wyjątki

- Praca bez kontenera jest możliwa (Node.js 22, Go 1.26+, Linux albo macOS): `npm ci`, `npm run build`, `go run ./cmd/tenetmap-server --root .`; dane trafiają wtedy do `.local/` (`MAP_STATE_DIR`, `MAP_DB`).
- Kod ma pliki z ograniczeniami kompilacji dla systemów spoza Uniksa (`owner_other.go`, `term_other.go`), ale nie oznacza to obsługi Windows.
- Opublikowanego obrazu (GHCR, amd64 i arm64) jeszcze nie ma; to etap E planu rozwoju.

## W kodzie

- `compose.yaml:9` – port tylko na `127.0.0.1`
- `compose.yaml:11` – wolumen danych `data:/data`
- `compose.yaml:12` – `read_only: true`
- `compose.agents.yaml:8` – wolumen `agent-home:/home/tenetmap`
- `Dockerfile:31` – etap `runtime` na debian:bookworm-slim
- `Dockerfile:46` – `HEALTHCHECK` z `tenetmap-server health`
- `Dockerfile:53` – etap `agents` z CLI dostawców
- `Dockerfile:59` – etap `standalone` (domyślne demo)
