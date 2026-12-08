# Niewygoda: podpis „Jeden wątek…” wychodzi poza ramkę procesu na stronie usługi

`t-niewygoda-podpis-jednego-watku` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, interfejs
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Na stronie usługi z jednym wątkiem (np. mcp-headers, `#u-hdr`) podpis pod wątkiem mieści się w ramce procesu albo stoi pod nią i jej nie przecina.

**Zakres.** `src/SystemPage.jsx` (diagram usługi: podpis „Jeden wątek: funkcjonalności po kolei, tak jak przechodzi je użytkownik albo polecenie.”) i `src/system.css`. Podpis jest jedną linią dłuższą niż ramka (około 460 px przy ramce około 270 px), więc wychodzi w prawo poza przerywaną ramkę procesu. Zmiana UI: najpierw podgląd 8790.

**Skąd.** Zauważone 7.12 na zrzutach strony `#u-hdr`, tak samo w aplikacji na 8765 i w podglądzie 8790.

## Acceptance criterion

Na `#u-hdr` i na pozostałych usługach z jednym wątkiem podpis nie wychodzi poza ramkę procesu przy oknie 1440 px i na telefonie 390 px. Zrzuty przed i po.

## Result

Podpis „Jeden wątek…” na stronie usługi z jednym wątkiem zawija się i stoi pod wątkiem, w ramce procesu. Commit `c623df3` na gałęzi `claude/project-thread-adyrc9`. Zmiana UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.

Sprawdzone w przeglądarce na prywatnej kopii: mcp-headers (`#u-hdr`) i polecenie tenetmap (`#u-cli`) przy 1440 px oraz `#u-hdr` na telefonie 390 px. Podpis ma trzy linie i mieści się w ramce. Serwer (`#u-srv`, wiele wątków) wygląda jak przedtem.

Przy okazji zauważone, nie ruszane: znak ⫴ przy wątku z gorutynami rysuje się u mnie jako pusty prostokąt (brak znaku w czcionce), a znaczniki pracy wątku i pierwszej funkcjonalności nachodzą na siebie na stronie polecenia tenetmap.

## Changes in code

- commit c623df3 Wrap the note under a single thread inside the frame of the process

src/system.mjs: wrapWords(text, max) cuts a text into lines at spaces; src/SystemPage.jsx (ServiceDiagram): the note is wrapped to the width of the frame ((W - 40) / 6.2 characters) and, with one thread, drawn under the thread with room of its own; tests/system.test.mjs: test of wrapWords. JS tests 109 (108 pass, 1 skipped).

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:33 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 18:37 · Claude · zgodność z kodem** · submitted a result

> Podpis „Jeden wątek…” na stronie usługi z jednym wątkiem zawija się i stoi pod wątkiem, w ramce procesu. Commit `c623df3` na gałęzi `claude/project-thread-adyrc9`. Zmiana UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.
>
> Sprawdzone w przeglądarce na prywatnej kopii: mcp-headers (`#u-hdr`) i polecenie tenetmap (`#u-cli`) przy 1440 px oraz `#u-hdr` na telefonie 390 px. Podpis ma trzy linie i mieści się w ramce. Serwer (`#u-srv`, wiele wątków) wygląda jak przedtem.
>
> Przy okazji zauważone, nie ruszane: znak ⫴ przy wątku z gorutynami rysuje się u mnie jako pusty prostokąt (brak znaku w czcionce), a znaczniki pracy wątku i pierwszej funkcjonalności nachodzą na siebie na stronie polecenia tenetmap.

**2026-12-07 18:47 · Local reviewer** · comment · `c-160694f0a113`

> Wdrożone na 8765 2026-12-07 19:44 po akceptacji właściciela (porównanie http://127.0.0.1:8791/pasek-szkicu-podpis-adres/). Commit c623df3 scalony do system-krok3 i wdrozenie-8765 (zawartość obu gałęzi równa). Kopia danych 2026-12-07_1944. Testy: JS 108/108, build OK, Go zielone poza znanymi błędami środowiska (TestAgentsParity, request 52 GET /api/agents); na 8765 klik.py (tenetmap, crease-android-start), linki.py i t33.py ALL OK. Nie pushowane.

**2026-12-07 18:59 · Local reviewer** · accepted the result

**2026-12-07 19:25 · Claude · zgodność z kodem** · finding, 3 min · `c-b1b913a8f939`

> **Niezależny przegląd po przyjęciu (inny agent, 7.12.2026, około 20:15 CET): bez uwag.**
>
> - Pomiar na `#u-hdr`, `#u-cli` i `#u-web` przy 1440 i 390 px: podpis ma trzy linie, leży pod torem i mieści się w ramce z zapasem ponad 50 px z prawej; po angielsku ma dwie linie. `#u-srv` jest bez zmian.
> - Test `wrapWords` nie przechodzi po cofnięciu zmiany w `src/system.mjs`. Test pilnuje funkcji łamiącej tekst, a nie położenia podpisu na diagramie.
>
> Zalecenie recenzenta: zostawić w Zakończone. Pełny raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`.
