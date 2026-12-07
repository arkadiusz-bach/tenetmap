---
id: U-srv-4
title: "Serwer jest w Go (go.mod, Go 1.26). docs/roadmap.md:110 nadal mówi o Pythonie, a internal/py/py.go to pozostałość przeniesienia; roadmapę trzeba poprawić."
status: accepted
level: service
element: u-srv
place: "Serwer tenetmap"
state: in the code
source: "Kod a901e2c"
---

# Serwer jest w Go (go.mod, Go 1.26). docs/roadmap.md:110 nadal mówi o Pythonie, a internal/py/py.go to pozostałość przeniesienia; roadmapę trzeba poprawić.

Service [Serwer tenetmap](../system/srv.md)

Serwer i wiersz poleceń są w Go (moduł `github.com/arkadiusz-bach/tenetmap`, Go 1.26); Pythona nie ma już ani w kodzie, ani w obrazie. Część dokumentów nadal mówi o Pythonie i trzeba je poprawić.

## Co obowiązuje
- `go.mod` deklaruje `go 1.26.0`; obraz buduje programy na `golang:1.26-bookworm` i uruchamia je na Debianie slim bez Pythona.
- Przejście opisuje docs/go.pl.md: decyzja właściciela z 5 grudnia 2026, praca w zadaniu `t-backend-go`. Krok 4 (przełączenie obrazu) i krok 5 (usunięcie serwera w Pythonie, `scripts/*.py`, `tests/*.py`) są gotowe 2026-12-05. Obraz z Pythonem został jako `tenetmap-agents:python-20261205` do powrotu.
- Zgodność pilnują testy zgodności: odpowiedzi programu w Pythonie leżą w `testdata/` obok testów, a `PARITY_UPDATE=1 go test ./...` zapisuje nowe przy zamierzonej zmianie.

## Dlaczego
- Wydajność i stabilność: statyczne typy, jeden plik binarny i wiersz poleceń bez python3 u użytkownika (docs/go.pl.md).

## Skutki dla kodu i agentów
- Nowy kod serwera i CLI pisze się w Go; nie dodaje się skryptów w Pythonie.
- `internal/py` nie jest pozostałością do usunięcia: to aktywnie używany pakiet (importuje go 37 plików produkcyjnych, m.in. `internal/store`, `internal/server`, `internal/mcp`), który daje semantykę wartości JSON tak, jak porównywał je i wypisywał Python. Mapa, szkice i zadania są dokumentami JSON o zmiennych polach, więc serwer pracuje na tych wartościach. Usunięcie go wymagałoby przepisania całego magazynu.
- Podobnie `internal/ojson`, `internal/pydiff` i `internal/toml` odtwarzają formaty Pythona i są sprawdzane z `testdata/python.json`.

## Granice i wyjątki
- Stan na HEAD: `docs/roadmap.md:110` i `docs/roadmap.pl.md:110` nadal mówią, że „serwer korzysta tylko z biblioteki standardowej Pythona” — to nieprawda, serwer używa Go i `modernc.org/sqlite`.
- `docs/roadmap.md:118` i `docs/roadmap.pl.md:118` planują wydanie `tenetmap connect`, `doctor`, `impact` jako pakiet `pipx`, czyli pythonowy; dziś te narzędzia to binaria Go z `/download/` i `install.sh`.
- `docs/go.pl.md:22` wymienia `internal/paritytest/run.py`, którego w repozytorium już nie ma (jest tylko `paritytest.go`).
- Wzmianki o Pythonie w README (testy zgodności nagrane z Pythona, próba z Python MCP SDK) są historyczne i poprawne.

## W kodzie
- `go.mod:3` `go 1.26.0`
- `Dockerfile:11` etap budowy `golang:1.26-bookworm`; `:31` obraz Debian slim bez Pythona
- `internal/py/py.go:1` opis pakietu: semantyka wartości Pythona dla JSON
- `docs/roadmap.md:110` nieaktualne zdanie o bibliotece standardowej Pythona
- `docs/roadmap.md:118` `pipx` w planie wydań
