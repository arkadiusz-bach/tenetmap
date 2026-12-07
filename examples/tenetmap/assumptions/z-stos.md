---
id: z-stos
title: "React, jeden serwer Go, SQLite"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# React, jeden serwer Go, SQLite

Jeden serwer w Go (jeden plik binarny) udostępnia aplikację oraz endpoint MCP pod /mcp. Serwer, CLI (tenetmap, mcp-headers) i narzędzia (mcp-client, testy end-to-end) są w Go i korzystają z biblioteki standardowej; wyjątkiem jest sterownik SQLite (czysty Go, bez cgo). Pythona w projekcie nie używamy.

## Co obowiązuje

- **Interfejs** jest aplikacją React. `npm run build` (esbuild) składa `src/app.jsx` w `web/app.js` i `web/app.css`. Diagram rysuje React Flow (`@xyflow/react`), edytor tekstu to Tiptap.
- **Serwer** `tenetmap-server` to jeden plik binarny w Go. Udostępnia pliki interfejsu z `web/`, API interfejsu pod `/api/…` oraz endpoint MCP przez Streamable HTTP pod ścieżką `/mcp`. Domyślnie słucha na `127.0.0.1:8765`; `--host` przyjmuje tylko `127.0.0.1` albo `0.0.0.0`. Ma też podpolecenia `health` (sprawdzenie zdrowia kontenera) i `backup` (folder stanu jako tar.gz ze spójnymi bazami).
- **Programy w Go**: `cmd/tenetmap` (CLI: `connect`, `doctor`, `export`, `import`), `cmd/mcp-headers`, `cmd/mcp-client` (klient testowy, m.in. `large-map`) oraz scenariusz end-to-end `go run ./tests/e2e`. Serwer rozdaje `tenetmap` i `mcp-headers` dla Linuksa (amd64, arm64) i macOS (arm64) pod `/download/`, a `/install.sh` je instaluje.
- **SQLite** przechowuje mapy, wersje szkiców, zadania, historię i decyzje. Każdy projekt (mapa z zadaniami i historią) jest jednym dokumentem JSON w tabeli `projects`. Sterownik to `modernc.org/sqlite`, w czystym Go; obraz buduje programy z `CGO_ENABLED=0`.
- W repozytorium nie ma żadnego pliku `.py`.

## Dlaczego

Do 2026-12-05 serwer i wiersz poleceń były w Pythonie. Właściciel zdecydował 5 grudnia 2026 r. o przejściu na Go dla wydajności i stabilności: statyczne typy, jeden plik binarny i wiersz poleceń, który nie wymaga python3 na komputerze użytkownika. Zgodził się też na sterownik SQLite spoza biblioteki standardowej (bez cgo). Plik bazy i jej schemat zostały bez zmian, więc żywe dane nie wymagały migracji.

Przejście odbyło się „za testami”: testy zgodności uruchamiają kod w Go na danych, które dostał Python, i wymagają tych samych odpowiedzi (zapisanych w `testdata/`), a testy kontraktowe w `contract/` rozmawiają z serwerem tylko po HTTP i MCP. Obraz Dockera od 2026-12-05 uruchamia serwer w Go na Debianie slim, bez Pythona; serwer w Pythonie, `scripts/*.py` i `tests/*.py` usunięto tego samego dnia.

## Skutki dla kodu i agentów

- Nowy kod serwera i narzędzi piszemy w Go, nie w Pythonie; skrypty pomocnicze też (np. `mcp-client` zastąpił `scripts/mcp_client.py` i `scripts/large_map.py`).
- Testy: `go test ./...` (Go 1.26+) i `node --test tests/*.test.mjs` (Node.js 22). Przy zamierzonej zmianie zachowania `PARITY_UPDATE=1 go test ./...` zapisuje nowe odpowiedzi testów zgodności; różnice trzeba przejrzeć.
- Pakiety `internal/py`, `internal/ojson`, `internal/pydiff` i `internal/toml` odtwarzają semantykę i formaty Pythona (kolejność kluczy JSON, zapis liczb, `difflib`, `tomllib`), żeby odpowiedzi zostały identyczne. Dane projektu są dokumentami JSON o zmiennych polach, więc serwer pracuje na wartościach `py.Dict`, a nie na stałych strukturach.
- Agent dodający zależność Go powinien pamiętać, że założenie dopuszcza tylko sterownik SQLite (zob. niżej wyjątek).

## Granice i wyjątki

- Biblioteka standardowa nie jest jedyną zależnością: `internal/team/members.go` importuje `golang.org/x/text/unicode/norm` (normalizacja NFKD nazw). To odstępstwo od opisu założenia.
- Frontend korzysta z pakietów npm (React, React Flow, Tiptap, lucide-react, react-markdown, remark-gfm); założenie o bibliotece standardowej dotyczy części w Go. Test w przeglądarce `tests/e2e/browser.mjs` jest w Node.js.
- PostgreSQL jako docelowa baza to osobny, późniejszy krok (zob. założenie o PostgreSQL).

## W kodzie

- `cmd/tenetmap-server/main.go:29` – `main`: podpolecenia `health` i `backup`, flagi `--port`, `--host`, `--root`
- `cmd/tenetmap-server/main.go:50` – `--host` tylko `127.0.0.1` albo `0.0.0.0`
- `internal/server/server.go:389` – `route`: `/mcp` i API interfejsu w jednym serwerze
- `internal/store/db.go:22` – import sterownika `modernc.org/sqlite`
- `internal/team/members.go:26` – import `golang.org/x/text/unicode/norm` (wyjątek od biblioteki standardowej)
- `go.mod:3` – `go 1.26.0`
- `Dockerfile:19` – `CGO_ENABLED=0` przy budowaniu programów
- `Dockerfile:23` – programy dla linux/amd64, linux/arm64, darwin/arm64 do `/download/`
- `package.json:6` – skrypt `build` (esbuild)
