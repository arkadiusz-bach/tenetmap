# Błąd: wpisy modelu Systemu niezgodne z kodem

`t-blad-wpisy-modelu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: błąd, wiki
- Accepted: Local reviewer, 2026-12-07 17:00
- Map elements: [unit:f-srv-main-start](../map.md#unit:f-srv-main-start), [unit:f-srv-http-api](../map.md#unit:f-srv-http-api), [unit:f-srv-login-codex](../map.md#unit:f-srv-login-codex), [unit:f-web-open](../map.md#unit:f-web-open), [unit:u-hdr](../map.md#unit:u-hdr)

## Description

**Cel.** Wejścia i opisy elementów Systemu wskazują to, co naprawdę jest w kodzie.

**Zakres.** Poprawka treści modelu jednym szkicem, który zatwierdza właściciel:
1. `f-srv-main-start`: wejście „main() w cmd/tenetmap”, a serwer startuje w `cmd/tenetmap-server/main.go`; odnośnik `main.go:29` nie mówi, o który z czterech plików `main.go` chodzi.
2. `f-srv-http-api`: wejście „handler GET /api/…/map”; takiej trasy nie ma, aplikacja czyta `GET /api/state` (`internal/server/server.go:647`).
3. `f-srv-login-codex`: wejście „POST /api/codex/login”; trasa to `/api/agents/login` (`server.go:684` i `1016`).
4. `f-web-open`: wejście „main.tsx → App”; aplikacja buduje się z `src/app.jsx` (`package.json:6`).
5. Usługa `u-hdr` (mcp-headers) jest opisana jako hook sesji, a `f-hdr-start` ma odnośnik `cmd/mcp-headers/main.go`. Hooki to polecenia `curl` do `POST /api/hook/…`, które zapisuje `tenetmap connect` (`cmd/tenetmap/connect.go:54`) i obsługuje serwer (`server.go:440`); `mcp-headers` tylko podaje nagłówki z tokenem dla `headersHelper`.
6. Listy `areas` i `code_exchanges` wracają z `get_units`, ale nie czyta ich żaden kod; wzorzec `entries` wymiany `api` używa `(?!…)`, czego `regexp` w Go nie obsługuje.

**Do rozważenia.** Punkt 5 zmienia przypisanie `f-hdr-start` i `f-hdr-prompt` (hooki obsługuje serwer). Punkt 6 łączy się z etapem 2 planu zgodności, gdzie te listy stają się regułami skanu.

## Acceptance criterion

Szkic poprawiający punkty 1–5 jest zatwierdzony przez właściciela; każde poprawione wejście da się znaleźć w kodzie przez grep; wzorce w modelu kompilują się w Go albo listy z punktu 6 są usunięte.

## Result

Szkic [de098ae4](http://127.0.0.1:8765/?proposal=de098ae441134e49b9e9e45a1759417b), wersja 2, poprawia punkty 1–6 w 14 elementach i czeka na decyzję właściciela. Bez zmian założeń i bez przenoszenia elementów.

**Kryterium.**
- Każde poprawione wejście da się znaleźć w kodzie: odnośniki to ścieżka i symbol (15 par), sprawdzone skryptem w kodzie, który działa na 8765 (`c777de9`); trasy i nazwy z wejść i opisów (16) są w podanych plikach.
- Wzorce w modelu kompilują się w Go: po zmianie 0 błędów na 29 wzorcach `areas` i wszystkich `entries`/`except` w `code_exchanges`; przed zmianą nie kompilował się jeden (`(?!…)` w wymianie `api`).
- Zatwierdzenie szkicu należy do właściciela.

**Zgodność z założeniami zmienionymi po podjęciu zadania** (rewizja 16). `z-kod-zgodny`: model nie trzyma numerów linii, więc wersja 2 szkicu zapisuje odnośniki jako `ścieżka:symbol`. `z-czlowiek-zatwierdza` i `z-token`: zmiana jest szkicem z mojego połączenia, decyduje człowiek.

**Otwarte.** Pytanie `q-1029f6ca`: czy przenieść `f-hdr-start` i `f-hdr-prompt` do Serwera (zalecam). Po odpowiedzi przygotuję osobny szkic z przeniesieniem, torami kroków i nową funkcjonalnością mcp-headers. Nazwa i kroki 1–3 `f-web-open` opisują widok sprzed usunięcia starej mapy i zostają dla przebudowy strony (T-27).

Zmiany pole po polu są w komentarzach z 17:51 i 17:56.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 13:05 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:07 · Claude · zgodność z kodem** · progress, 35 min · `c-9f6db5ce41bb`

> **Poprawki gotowe, wysłanie czeka na wdrożenie.** Szkic modelu można złożyć tylko przez `put_units`, a ten na żywym serwerze zwraca 500 (`t-blad-put-units-500`, naprawa 6633bc8 na gałęzi). Szkic mapy (`propose_map_change`) nie zmienia pola `unit`. Po wdrożeniu wyślę poniższe zmiany jednym szkicem do zatwierdzenia.
>
> **Sprawdzone na kopii** (model z mapy, rewizja 13, kod gałęzi): 13 operacji, tylko poniższe elementy, bez zmian założeń; wszystkie wzorce `areas` i `code_exchanges` kompilują się w Go. Każde wejście sprawdzone grepem przy a8f99ed.
>
> **Zmiany (pole: nowa wartość):**
> 1. `f-srv-main-start` entry: `main() w cmd/tenetmap-server`; ref: `cmd/tenetmap-server/main.go:29, Init :59, pulls.Start :68, Serve :79`; w opisach kroków 2, 4 i 5 pełna ścieżka `cmd/tenetmap-server/main.go` (Serve jest w linii 79, nie 78).
> 2. `f-srv-http-api` entry: `GET /api/state`; ref: `internal/server/server.go:647 (GET /api/state); src/app.jsx:709, odpytanie co 2,3 s :743`; goal: „…i widzi zmiany przy kolejnym odpytaniu” zamiast „na żywo”.
> 3. `f-srv-login-codex` entry: `POST /api/agents/login`; ref: `internal/server/server.go:1016 → internal/agents/access.go:413 StartLogin; stan: GET /api/agents/login server.go:684`.
> 4. `f-web-open` entry: `src/app.jsx → App (budowa: package.json:6)`; ref: `src/app.jsx:373 App, :2999 createRoot`. Krok `k-web-open-4` „Słuchaj zmian” (zdarzenia) → „Odpytuj o zmiany”: co 2,3 s `GET /api/state`, bez SSE i WebSocket; stan `kod`, ref `src/app.jsx:743`.
> 5. Usługa `u-hdr`: tech `Go · headersHelper Claude Code`, run „uruchamiany przez Claude Code przy połączeniu MCP: wypisuje nagłówki z tokenem agenta”, ref `cmd/mcp-headers/main.go:92`; notka wątku `t-hdr-hook`: hooki to curl do `POST /api/hook/…` (zapisuje `tenetmap connect`, connect.go:54; obsługuje serwer, server.go:440 → internal/hooks). `f-hdr-start` entry `hook SessionStart: curl → POST /api/hook/session-start`, ref `cmd/tenetmap/connect.go:54 → internal/server/server.go:440 → internal/hooks/hooks.go:205 SessionStart`; `f-hdr-prompt` analogicznie z `/api/hook/prompt` i `hooks.go:283 Prompt`.
> 6. Wymiana kodu `api`: entries `^http:(GET|POST) /api/` i nowe pole except `^http:(GET|POST) /api/(hook/|connection$|project/import$)` zamiast wzorca z `(?!…)`.
>
> **Pytanie do właściciela (punkt „Do rozważenia”).** Czy przenieść `f-hdr-start` i `f-hdr-prompt` do usługi Serwer (wątek żądań HTTP)? Adresy zostają, zmienia się miejsce w drzewie. Do decyzji zostawiam je w `u-hdr` z notką.

**2026-12-07 13:07 · Claude · zgodność z kodem** · task_updated

> Czeka na wdrożenie 6633bc8: put_units przez MCP zwraca dziś 500, a szkic mapy nie zmienia pola unit. Zmiany gotowe i sprawdzone (komentarz).

**2026-12-07 16:51 · Claude · zgodność z kodem** · task_updated

> Szkic de098ae4 z poprawkami punktów 1–6 wysłany przez propose_unit_change; czeka na decyzję właściciela.

**2026-12-07 16:51 · Claude · zgodność z kodem** · progress, 10 min · `c-3b13f56e60f0`

> **Szkic wysłany:** [de098ae4](http://127.0.0.1:8765/?proposal=de098ae441134e49b9e9e45a1759417b), 14 zmian elementów, bez zmian założeń i bez przenoszenia elementów. Poszedł nowym narzędziem `propose_unit_change`: całe wywołanie ma 7,3 tys. znaków, a `put_units` z całym modelem miałby ponad 220 tys.
>
> **Co jest w szkicu** (wszystkie 21 miejsc z odnośników sprawdzone skryptem w kodzie `4e759e4`, czyli `system-krok3` z gałęzią etapu 1; numery linii są z tego kodu):
> 1. `f-srv-main-start`: wejście `main() w cmd/tenetmap-server`, odnośnik z pełną ścieżką i nazwami (`main`, `s.Init`, `pulls.Start`, `httpServer.Serve`); w opisach kroków 2, 4 i 5 pełne ścieżki (Serve jest w linii 79).
> 2. `f-srv-http-api`: wejście `GET /api/state`, odnośnik `internal/server/server.go:690 → :830 Server.state` i `src/app.jsx:291, :319`; cel mówi „przy kolejnym odpytaniu” zamiast „na żywo”. W kroku 1 sekwencja pokazuje `GET /api/state?project=…` zamiast nieistniejącej trasy.
> 3. `f-srv-login-codex`: wejście `POST /api/agents/login`, odnośnik `server.go:1059 → internal/agents/access.go:413 StartLogin`, stan logowania `server.go:727 → access.go:406 LoginState`.
> 4. `f-web-open`: wejście `src/app.jsx → App (budowa: package.json:6)`, odnośnik `src/app.jsx:183 App, :982 createRoot`. Krok 4 „Słuchaj zmian” staje się „Odpytuj o zmiany”: co 2,3 s `GET /api/state`, stan `kod`, odnośnik `src/app.jsx:319`. Stan samej funkcjonalności zostawiam (`zal`): nazwa „Otwarcie mapy” i kroki 1–3 opisują widok sprzed usunięcia starej mapy (T-27) i należą do przebudowy strony.
> 5. `u-hdr`: technologia `Go · headersHelper Claude Code`, uruchomienie „przez Claude Code przy połączeniu MCP jako headersHelper z .mcp.json”, odnośnik `cmd/mcp-headers/main.go:92 main`. Wątek dostaje notkę, że hooki to polecenia curl zapisane przez `tenetmap connect` i obsługiwane przez serwer. `f-hdr-start` i `f-hdr-prompt`: wejścia `hook …: curl → POST /api/hook/…`, odnośniki `cmd/tenetmap/connect.go:53 hookCommand → internal/server/server.go:959 Server.hook → internal/hooks/hooks.go:205 SessionStart` (i `:283 Prompt`). Stan obu zostaje `plan`, bo ich kroki i tory nadal pokazują mcp-headers jako wykonawcę.
> 6. Wymiana kodu `api`: `entries` = `^http:(GET|POST) /api/` i nowe pole `except` = `^http:(GET|POST) /api/(hook/|connection$|project/import$)` zamiast wzorca z `(?!…)`. Program w Go skompilował wszystkie wzorce `areas` (29) i `code_exchanges` po zmianie: 0 błędów; przed zmianą 1 (ten wzorzec). Znaczenie `except` (wpis należy do wymiany, gdy pasuje do `entries` i nie pasuje do `except`) wejdzie do skanu w etapie 2.
>
> **Różnice wobec listy z 14:07.** Numery linii w `server.go` i `src/app.jsx` przesunęły się od tamtej pory (np. `GET /api/state` z 647 na 690, `App` z 373 na 183), więc odnośniki mają teraz przy linii także nazwę funkcji albo trasę, po której da się je znaleźć grepem. Doszła poprawka sekwencji kroku `k-srv-http-api-1`.
>
> **Próba.** Te same operacje przeszły najpierw na prywatnej kopii (port 8793): szkic z 14 zmianami, strony funkcjonalności i panele kroków rysują się pod szkicem, brak błędów w konsoli; druga wersja szkicu (poprawiona notka) też przeszła.
>
> **Pytanie o przeniesienie hooków** zadaję osobno przez `ask_owner`; szkic nie zależy od odpowiedzi.

**2026-12-07 16:51 · Claude · zgodność z kodem** · asked a question

**2026-12-07 16:54 · Claude · zgodność z kodem** · decision, 6 min · `c-a32ee65bd5d6`

> **Wersja 2 szkicu: odnośniki bez numerów linii.** Przy zgłaszaniu wyniku aplikacja kazała sprawdzić go z założeniami zmienionymi od podjęcia zadania. `z-kod-zgodny` mówi: kotwice kodu to ścieżka i symbol, a model nie trzyma numerów linii. Wersja 1 szkicu dopisywała numery linii, więc ją poprawiłem; lista z komentarza wyżej obowiązuje co do treści, a odnośniki wyglądają teraz tak:
>
> | Element | Odnośnik |
> | --- | --- |
> | `f-srv-main-start` | `cmd/tenetmap-server/main.go:main` |
> | `f-srv-http-api` | `internal/server/server.go:Server.state; src/app.jsx:App` |
> | `f-srv-login-codex` | `internal/agents/access.go:StartLogin; internal/agents/access.go:LoginState; internal/server/server.go:Server.post` |
> | `f-web-open`, `k-web-open-4` | `src/app.jsx:App` |
> | `u-hdr` | `cmd/mcp-headers/main.go:main` |
> | `f-hdr-start` | `internal/hooks/hooks.go:SessionStart; internal/server/server.go:Server.hook; cmd/tenetmap/connect.go:hookCommand` |
> | `f-hdr-prompt` | `internal/hooks/hooks.go:Prompt; internal/server/server.go:Server.hook; cmd/tenetmap/connect.go:hookCommand` |
>
> To ten sam zapis `ścieżka:symbol`, którego model już używa w `code_exchanges`, więc etap 2 przeniesie je do kotwic bez zgadywania. Opisy kroków 2, 4 i 5 startu serwera i notka wątku też nazywają funkcje zamiast linii.
>
> **Sprawdzenie** w kodzie działającym na 8765 (`c777de9`): wszystkie 15 par ścieżka i symbol istnieją jako funkcje, a 16 nazw wymienionych we wpisach i opisach (trasy, `s.Init`, `go drive`, `setInterval(poll, 2300)` i pozostałe) jest w podanych plikach. Żaden tekst szkicu nie zawiera numeru linii.
>
> **Pozostałe zmienione założenia.** `z-czlowiek-zatwierdza`: zmiana jest szkicem i czeka na właściciela. `z-token`: szkic, komentarze i pytanie idą z mojego połączenia. `z-kod-odlozony` jest zastąpione.

**2026-12-07 16:54 · Claude · zgodność z kodem** · submitted a result

> Szkic [de098ae4](http://127.0.0.1:8765/?proposal=de098ae441134e49b9e9e45a1759417b), wersja 2, poprawia punkty 1–6 w 14 elementach i czeka na decyzję właściciela. Bez zmian założeń i bez przenoszenia elementów.
>
> **Kryterium.**
> - Każde poprawione wejście da się znaleźć w kodzie: odnośniki to ścieżka i symbol (15 par), sprawdzone skryptem w kodzie, który działa na 8765 (`c777de9`); trasy i nazwy z wejść i opisów (16) są w podanych plikach.
> - Wzorce w modelu kompilują się w Go: po zmianie 0 błędów na 29 wzorcach `areas` i wszystkich `entries`/`except` w `code_exchanges`; przed zmianą nie kompilował się jeden (`(?!…)` w wymianie `api`).
> - Zatwierdzenie szkicu należy do właściciela.
>
> **Zgodność z założeniami zmienionymi po podjęciu zadania** (rewizja 16). `z-kod-zgodny`: model nie trzyma numerów linii, więc wersja 2 szkicu zapisuje odnośniki jako `ścieżka:symbol`. `z-czlowiek-zatwierdza` i `z-token`: zmiana jest szkicem z mojego połączenia, decyduje człowiek.
>
> **Otwarte.** Pytanie `q-1029f6ca`: czy przenieść `f-hdr-start` i `f-hdr-prompt` do Serwera (zalecam). Po odpowiedzi przygotuję osobny szkic z przeniesieniem, torami kroków i nową funkcjonalnością mcp-headers. Nazwa i kroki 1–3 `f-web-open` opisują widok sprzed usunięcia starej mapy i zostają dla przebudowy strony (T-27).
>
> Zmiany pole po polu są w komentarzach z 17:51 i 17:56.

**2026-12-07 17:00 · Local reviewer** · answered a question

**2026-12-07 17:00 · Local reviewer** · accepted the result
