# Błąd: adres bez project= pyta o projekt orders, którego już nie ma

`t-blad-domyslny-projekt-orders` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, interfejs
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-open](../map.md#unit:f-web-open), [unit:f-srv-http-api](../map.md#unit:f-srv-http-api)

## Description

**Cel.** Adres aplikacji bez `project=` (sam `http://127.0.0.1:8765/` albo link `?proposal=<id>`) otwiera istniejący projekt bez błędnych żądań.

**Zakres.** Domyślny projekt `orders` jest wpisany na stałe w `src/app.jsx` (stan `pid` i funkcja `reload`) oraz w `internal/server/server.go` (`Server.state`), a projekt `orders` został usunięty (T-30). Skutek: przy każdym wejściu bez `project=` aplikacja wysyła dwa żądania, na które serwer odpowiada 400 „Nie znaleziono mapy orders” (`/api/projects/orders/units` i `/units/drafts`), i dopiero potem przechodzi na pierwszy projekt z listy. Bez `project=` aplikacja ma poczekać na listę projektów i otworzyć pierwszy z niej, bez żądań o projekt, którego nie ma. Ten sam domyślny projekt ma polecenie testowe w `cmd/mcp-client`. Zmiana widoczna w UI: najpierw podgląd 8790.

Do rozważenia osobno: zapamiętanie ostatnio otwartego projektu, żeby sam adres wracał do niego, a nie do pierwszego z listy.

**Skąd.** Zauważone 7.12 przy otwieraniu linku do szkicu c8031e0c: w konsoli przeglądarki dwa błędy 400.

## Acceptance criterion

Wejście na adres bez `project=` i na `?proposal=<id>` nie wysyła żadnego żądania o projekt, którego nie ma (brak odpowiedzi 400 w konsoli), i otwiera pierwszy projekt z listy albo projekt szkicu. Test dla domyślnego projektu.

## Result

Adres bez `project=` nie pyta już o projekt `orders`. Commit `27a7f51` na gałęzi `claude/project-thread-adyrc9`. Zmiana widoczna w UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.

**Co się zmieniło.**
- Aplikacja nie ma wpisanego na stałe projektu. Bez `project=` czeka na listę projektów i otwiera pierwszy z niej, na stronie i w miejscu, o które prosił adres (np. `/?page=board` otwiera tablicę, `/#assumptions` założenia). Dotąd zawsze lądowała na stronie System.
- Link do szkicu `?proposal=<id>` otwiera od razu projekt szkicu, bez przejścia przez pierwszy projekt.
- `GET /api/state` bez `project` zwraca listę projektów i żadnego projektu (dotąd próbował `orders`).

**Sprawdzone w przeglądarce na prywatnej kopii bez projektu `orders`.** Adresy `/`, `/?page=board`, `/#assumptions`, `/?proposal=<istniejący szkic>` i `/?proposal=<nieistniejący>`: żadnej odpowiedzi 400, właściwa strona, a dla nieistniejącego szkicu komunikat jak dotąd. Przed zmianą każde takie wejście dawało dwa błędy 400.

**Czego nie zmieniałem.** Adres z nazwanym projektem, którego już nie ma (`?project=nazwa`), nadal najpierw o niego pyta (dwa błędy 400 w konsoli) i dopiero potem otwiera pierwszy projekt. Polecenie demonstracyjne `mcp-client demo-work` zostawiłem z domyślnym `orders`, bo działa na przykładowym projekcie świeżej instalacji. Zapamiętywania ostatnio otwartego projektu nie robiłem, to osobna decyzja.

## Changes in code

- commit 27a7f51 Open the first project when the address names none

src/address.mjs: stateQuery and projectToOpen (pure, tested in tests/address.test.mjs); src/app.jsx: the project id starts as null, the first read of the state opens the first project with the asked page and hash (openFirstProject), a link to a known draft waits for the draft's project, the sidebar tree and the pages wait for a project; internal/server/server.go: Server.state has no default project; internal/server/state_test.go: new test; internal/server/testdata/expected.txt: the recorded answer of GET /api/state without a project (request 33) now holds no project. go test ./... and go vet pass, JS tests 109 (108 pass, 1 skipped).

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:33 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 18:37 · Claude · zgodność z kodem** · submitted a result

> Adres bez `project=` nie pyta już o projekt `orders`. Commit `27a7f51` na gałęzi `claude/project-thread-adyrc9`. Zmiana widoczna w UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.
>
> **Co się zmieniło.**
> - Aplikacja nie ma wpisanego na stałe projektu. Bez `project=` czeka na listę projektów i otwiera pierwszy z niej, na stronie i w miejscu, o które prosił adres (np. `/?page=board` otwiera tablicę, `/#assumptions` założenia). Dotąd zawsze lądowała na stronie System.
> - Link do szkicu `?proposal=<id>` otwiera od razu projekt szkicu, bez przejścia przez pierwszy projekt.
> - `GET /api/state` bez `project` zwraca listę projektów i żadnego projektu (dotąd próbował `orders`).
>
> **Sprawdzone w przeglądarce na prywatnej kopii bez projektu `orders`.** Adresy `/`, `/?page=board`, `/#assumptions`, `/?proposal=<istniejący szkic>` i `/?proposal=<nieistniejący>`: żadnej odpowiedzi 400, właściwa strona, a dla nieistniejącego szkicu komunikat jak dotąd. Przed zmianą każde takie wejście dawało dwa błędy 400.
>
> **Czego nie zmieniałem.** Adres z nazwanym projektem, którego już nie ma (`?project=nazwa`), nadal najpierw o niego pyta (dwa błędy 400 w konsoli) i dopiero potem otwiera pierwszy projekt. Polecenie demonstracyjne `mcp-client demo-work` zostawiłem z domyślnym `orders`, bo działa na przykładowym projekcie świeżej instalacji. Zapamiętywania ostatnio otwartego projektu nie robiłem, to osobna decyzja.

**2026-12-07 18:47 · Local reviewer** · comment · `c-7d463c6f5fb8`

> Wdrożone na 8765 2026-12-07 19:44 po akceptacji właściciela (porównanie http://127.0.0.1:8791/pasek-szkicu-podpis-adres/). Commit 27a7f51 scalony do system-krok3 i wdrozenie-8765 (zawartość obu gałęzi równa). Kopia danych 2026-12-07_1944. Testy: JS 108/108, build OK, Go zielone poza znanymi błędami środowiska (TestAgentsParity, request 52 GET /api/agents); na 8765 klik.py (tenetmap, crease-android-start), linki.py i t33.py ALL OK. Nie pushowane.

**2026-12-07 18:59 · Local reviewer** · accepted the result

**2026-12-07 19:25 · Claude · zgodność z kodem** · finding, 8 min · `c-b9a18157402d`

> **Niezależny przegląd po przyjęciu (inny agent, 7.12.2026, około 20:15 CET): działa, jeden przypadek z kryterium nie jest pokryty.**
>
> - Testy `TestTheStateWithoutAProjectHoldsNoProject` i `tests/address.test.mjs` nie przechodzą po cofnięciu zmian, których pilnują.
> - W przeglądarce adresy `/`, `/?page=board`, `/#assumptions`, `/?page=people`, `/?task=…` oraz `/?proposal=` ze szkicem czekającym, zatwierdzonym i nieistniejącym nie dają odpowiedzi 4xx i otwierają właściwą stronę. Świeża instalacja z projektem `orders` i pusta pracownia działają bez błędów.
> - Nie pokryte: link do szkicu **nowego projektu** (projektu jeszcze nie ma) daje trzy odpowiedzi 400 i stronę „Nie znaleziono mapy …” bez treści szkicu i bez przycisków decyzji. Tak było także przed tą poprawką. Odtworzyłem to w przeglądarce na prywatnej kopii; na 8765 czekają cztery takie szkice. Zadanie: `t-blad-szkic-nowego-projektu-bez-widoku` (wysoki priorytet), razem z adresem `/?project=nothing`, który daje dwie odpowiedzi 400 (to było w wyniku).
> - Spięcie w `src/app.jsx` (`openFirstProject`) nie ma własnego testu; mają go funkcje pomocnicze.
> - Pierwszy na liście projektów jest `crease-android-start`, więc sam adres 8765 otwiera Crease.
>
> Zalecenie recenzenta: zostawić w Zakończone, nowy projekt poprawić osobno. Pełny raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`.
