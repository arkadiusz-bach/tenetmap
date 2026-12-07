---
id: U-srv-1
title: "Go, net/http, SQLite; kontener serwera ma tylko wolumen z danymi."
status: accepted
level: service
element: u-srv
place: "Serwer tenetmap"
state: from the plan
source: "Plan wiki, „Skąd treść”"
---

# Go, net/http, SQLite; kontener serwera ma tylko wolumen z danymi.

Service [Serwer tenetmap](../system/srv.md)

Serwer Tenetmap to jeden program w Go: HTTP z biblioteki standardowej (`net/http`) i baza SQLite w pliku. W kontenerze serwera trwałe są tylko dane w wolumenie; repozytoriów projektów tam nie ma.

## Co obowiązuje
- Jeden proces `tenetmap-server` udostępnia aplikację w przeglądarce, API interfejsu, hooki sesji i punkt MCP `/mcp`. Działa na zwykłym `http.Server` z `net/http`, bez frameworka ani routera z zewnątrz.
- Dane trzyma SQLite (`modernc.org/sqlite`, sterownik w czystym Go, budowa z `CGO_ENABLED=0`). Plik bazy leży w `MAP_STATE_DIR`, w obrazie `/data`; poza kontenerem domyślnie `.local/map.sqlite3`, a `MAP_DB` zmienia ścieżkę.
- `compose.yaml` montuje tylko wolumen `data:/data`, system plików kontenera jest tylko do odczytu (`read_only: true`, `/tmp` jako tmpfs), proces działa jako użytkownik `tenetmap` (UID 10001) z `no-new-privileges`, a port jest wystawiony tylko na `127.0.0.1`.
- Obraz z agentami (`compose.agents.yaml`) dokłada drugi wolumen `agent-home` na `/home/tenetmap`: logowania Claude Code i Codex dla Asystenta. To nadal nie jest repozytorium projektu.

## Dlaczego
- Właściciel 5 grudnia 2026 przeniósł serwer i wiersz poleceń z Pythona na Go dla wydajności i stabilności: statyczne typy, jeden plik binarny, brak wymogu python3 u użytkownika.
- Plan wiki (sekcja „Skąd treść”) zakłada, że kontener ma tylko wolumen z danymi „i tak zostaje”: repozytorium czytają czytniki w `tenetmap` na komputerze użytkownika, a serwer dostaje gotowy indeks. Dzięki temu serwer nie potrzebuje dostępu do kodu ani kluczy do repozytoriów.
- Roadmapa: prototyp działa na React, Go i SQLite w kontenerach z Linuksem; docelową bazą jest PostgreSQL w osobnym kontenerze z własnym wolumenem (termin otwarty).

## Skutki dla kodu i agentów
- Nowa funkcja serwera nie może zakładać, że w kontenerze jest checkout repozytorium ani narzędzia budowy; dane z repozytorium muszą przyjść z zewnątrz (np. przez `tenetmap` albo MCP).
- Nowa zależność Go wymaga dobrego powodu (praca na bibliotece standardowej i budowa bez cgo).
- Zmiana schematu bazy idzie z numerowaną migracją (zob. U-db-2).

## Granice i wyjątki
- Stan dziś: Go, `net/http` i SQLite są w kodzie; „plan” dotyczy tego, że tak ma zostać po dodaniu wiki i indeksu z repozytorium.
- Poza kontenerem (serwer uruchomiony ze źródeł albo z `TENETMAP_REPOS`) serwer może znaleźć checkout repozytorium projektu dla przycisku eksportu (zob. U-srv-3).
- Przejście na PostgreSQL zmieni ten układ (osobny kontener i wolumen bazy).

## W kodzie
- `cmd/tenetmap-server/main.go:29` start serwera; `:70` `http.Server` z `net/http`
- `internal/server/server.go:321` `ServeHTTP`, jedno wejście dla wszystkich ścieżek
- `internal/store/db.go:22` import sterownika `modernc.org/sqlite`
- `internal/store/db.go:168` `initialize`: WAL, tabele i migracje
- `compose.yaml:11` jedyny wolumen `data:/data`; `compose.agents.yaml:8` wolumen `agent-home`
- `Dockerfile:19` budowa w Go z `CGO_ENABLED=0`
