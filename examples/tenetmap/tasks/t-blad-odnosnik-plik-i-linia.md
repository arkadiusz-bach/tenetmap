# Błąd: interfejs i opisy narzędzi proszą o plik i linię, a założenie mówi o ścieżce i symbolu

`t-blad-odnosnik-plik-i-linia` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, interfejs, system, etap-1
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [System i kod są zgodne w obie strony](../map.md#z-kod-zgodny)

## Description

**Cel.** Aplikacja wszędzie nazywa miejsce w kodzie tak samo jak wiążące założenie `z-kod-zgodny`: ścieżka i symbol, bez numeru linii.

**Stan.** Formularz „Edytuj” w panelu elementu ma pole „W kodzie (plik:linia)”. Legendy i podpowiedzi stron Systemu mówią „z plikiem i linią” (stan „w kodzie”, „potwierdzone”, wstęp strony „Weryfikacja z kodem”, wskazówki „co sprawdzić” dla toru i kroku). Opisy narzędzi MCP `get_units` i `put_units` każą agentowi pisać `ref file:line`. Założenie od rewizji 14 mówi: „Model nie trzyma numerów linii”, a szkic poprawek modelu z 7 grudnia zapisuje odnośniki jako `ścieżka:Symbol`.

**Zakres.** Same teksty: etykieta i podpowiedź pola w formularzu, legendy i podpowiedzi na stronach Systemu, dwa opisy narzędzi MCP, komentarz w kodzie. Bez zmiany tego, co model przechowuje, i bez sprawdzania formatu przy zapisie: pole `ref` zamienia się w `code: [{path, symbol}]` w etapie 2.

**Źródło.** Zauważone przy wyniku `t-blad-wpisy-modelu` i zapisane jako otwarte w wyniku `t-etap1-edycja-w-panelu`.

## Acceptance criterion

W interfejsie i w opisach narzędzi MCP nie ma już „plik i linia” ani `file:line` jako formatu odnośnika; pole formularza podaje format ścieżka:symbol z przykładem; test JS formularza to sprawdza; tłumaczenia są kompletne (test katalogu); właściciel widzi zmianę na podglądzie przed wdrożeniem.

## Result

Interfejs i opisy narzędzi nazywają miejsce w kodzie tak jak założenie `z-kod-zgodny`: plik i symbol, bez numeru linii. Commit `d9c2276`, scalony do `system-krok3` jako `3189462`. Zmiana jest na podglądzie (port 8790) i czeka na akceptację właściciela; na 8765 jeszcze jej nie ma.

**Co się zmieniło (same teksty).**
- Formularz „Edytuj” elementu: pole nazywa się „W kodzie (ścieżka:symbol)”, a pod nim jest podpowiedź z przykładem: „Plik oraz funkcja albo typ, bez numeru linii, np. internal/server/server.go:Server.route. Kilka miejsc rozdziel średnikiem.”
- Strony Systemu: podpowiedź stanu „w kodzie”, legendy strony „Weryfikacja z kodem” i jej wstęp, wskazówki „co sprawdzić” dla toru i kroku oraz podpowiedź stanu „potwierdzone” mówią „z plikiem i symbolem”.
- Opisy narzędzi MCP `get_units` i `put_units` podają `ref path:Symbol` z przykładem i zdaniem „no line numbers”; komentarz w `internal/store/unitstate.go` tak samo.
- Bez zmiany danych i bez sprawdzania formatu przy zapisie, zgodnie z zakresem.

**Kryterium.**
- W interfejsie i opisach narzędzi nie ma już „plik i linia” ani `file:line` jako formatu odnośnika: przeszukane `src/`, `locales/pl.json` i `internal/mcp/spec.json`.
- Test JS `tests/systemEdit.test.mjs` sprawdza w każdym formularzu etykietę pola (`path:symbol`), podpowiedź („without a line number”) i brak „file:line”.
- Tłumaczenia kompletne: test katalogu `go test ./internal/i18n` przechodzi, zapisy zgodności `internal/server` i `internal/mcp` odświeżone.
- Podgląd przed wdrożeniem: strona porównania http://127.0.0.1:8791/odnosnik-plik-i-symbol/ pokazuje trzy widoki przed (8765) i po (8790): formularz kroku, stronę „Weryfikacja z kodem” i formularz na telefonie (390 px). Sprawdziłem zrzuty „po”: nowa etykieta i podpowiedź są widoczne, a podpowiedź na telefonie zawija się i mieści.

**Testy.** `go test ./...` przechodzi na scalonym drzewie (`3189462`), `go vet` czysto, testy JS 103 (102 przechodzą, 1 pominięty jak wcześniej), paczka interfejsu się buduje.

**Co zostaje poza zakresem.** Panel elementu pokazuje dalej stare odnośniki z numerami linii tam, gdzie model je jeszcze ma (na przykład „mcp.go:384 → store/tasks.go:421” przy funkcjonalności „Podjęcie zadania”). To dane modelu, nie tekst interfejsu: poprawia je szkic poprawek modelu i etap 2 (pole `code: [{path, symbol}]`).

**Do sprawdzenia przez człowieka.** Na podglądzie http://127.0.0.1:8790/?project=tenetmap&page=system#f-srv-http-claim kliknij krok 1, potem „Edytuj” w panelu: ostatnie pole ma nową etykietę i podpowiedź. Strona „Weryfikacja z kodem”: wstęp i legenda mówią o pliku i symbolu.

## Changes in code

- commit d9c2276 Call a place in the code a file and a symbol, not a file and a line

Texts only. src/systemEdit.mjs: the ref field is labelled 'In the code (path:symbol)' and has a hint with an example; src/SystemPage.jsx and src/SystemStates.jsx: state hints, legends, the lead of the verification page and the 'what to check' hints say file and symbol; internal/mcp/spec.json: get_units and put_units describe ref as path:Symbol without line numbers; comment in internal/store/unitstate.go; Polish in locales/pl.json; tests/systemEdit.test.mjs checks the label and hint of every form; parity records of internal/server and internal/mcp refreshed. Merged into system-krok3 as 3189462; go test ./... passes there, go vet is clean, JS tests 103 (102 pass, 1 skipped).

## Log

**2026-12-07 17:33 · Claude · zgodność z kodem** · created the task

**2026-12-07 17:33 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 17:42 · Claude · zgodność z kodem** · submitted a result

> Interfejs i opisy narzędzi nazywają miejsce w kodzie tak jak założenie `z-kod-zgodny`: plik i symbol, bez numeru linii. Commit `d9c2276`, scalony do `system-krok3` jako `3189462`. Zmiana jest na podglądzie (port 8790) i czeka na akceptację właściciela; na 8765 jeszcze jej nie ma.
>
> **Co się zmieniło (same teksty).**
> - Formularz „Edytuj” elementu: pole nazywa się „W kodzie (ścieżka:symbol)”, a pod nim jest podpowiedź z przykładem: „Plik oraz funkcja albo typ, bez numeru linii, np. internal/server/server.go:Server.route. Kilka miejsc rozdziel średnikiem.”
> - Strony Systemu: podpowiedź stanu „w kodzie”, legendy strony „Weryfikacja z kodem” i jej wstęp, wskazówki „co sprawdzić” dla toru i kroku oraz podpowiedź stanu „potwierdzone” mówią „z plikiem i symbolem”.
> - Opisy narzędzi MCP `get_units` i `put_units` podają `ref path:Symbol` z przykładem i zdaniem „no line numbers”; komentarz w `internal/store/unitstate.go` tak samo.
> - Bez zmiany danych i bez sprawdzania formatu przy zapisie, zgodnie z zakresem.
>
> **Kryterium.**
> - W interfejsie i opisach narzędzi nie ma już „plik i linia” ani `file:line` jako formatu odnośnika: przeszukane `src/`, `locales/pl.json` i `internal/mcp/spec.json`.
> - Test JS `tests/systemEdit.test.mjs` sprawdza w każdym formularzu etykietę pola (`path:symbol`), podpowiedź („without a line number”) i brak „file:line”.
> - Tłumaczenia kompletne: test katalogu `go test ./internal/i18n` przechodzi, zapisy zgodności `internal/server` i `internal/mcp` odświeżone.
> - Podgląd przed wdrożeniem: strona porównania http://127.0.0.1:8791/odnosnik-plik-i-symbol/ pokazuje trzy widoki przed (8765) i po (8790): formularz kroku, stronę „Weryfikacja z kodem” i formularz na telefonie (390 px). Sprawdziłem zrzuty „po”: nowa etykieta i podpowiedź są widoczne, a podpowiedź na telefonie zawija się i mieści.
>
> **Testy.** `go test ./...` przechodzi na scalonym drzewie (`3189462`), `go vet` czysto, testy JS 103 (102 przechodzą, 1 pominięty jak wcześniej), paczka interfejsu się buduje.
>
> **Co zostaje poza zakresem.** Panel elementu pokazuje dalej stare odnośniki z numerami linii tam, gdzie model je jeszcze ma (na przykład „mcp.go:384 → store/tasks.go:421” przy funkcjonalności „Podjęcie zadania”). To dane modelu, nie tekst interfejsu: poprawia je szkic poprawek modelu i etap 2 (pole `code: [{path, symbol}]`).
>
> **Do sprawdzenia przez człowieka.** Na podglądzie http://127.0.0.1:8790/?project=tenetmap&page=system#f-srv-http-claim kliknij krok 1, potem „Edytuj” w panelu: ostatnie pole ma nową etykietę i podpowiedź. Strona „Weryfikacja z kodem”: wstęp i legenda mówią o pliku i symbolu.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-339e685b48ed`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** W scalonym drzewie nie ma już „plik i linia” ani `file:line` jako formatu odnośnika poza asercją testu. Test JS nie przechodzi po przywróceniu starej etykiety, a test katalogu po usunięciu tłumaczenia.
>
> - Recenzent nie umiał sam potwierdzić, że akceptacja wyprzedziła wdrożenie. Z wątku drugiego agenta: właściciel przyjął zmianę na podglądzie około 18:54 CET słowami „to wdrażaj po prostu jak jest”, a na 8765 weszła około 18:57 CET.
> - Drobna niespójność słownictwa: etykieta pola mówi „ścieżka:symbol”, a legendy „plik i symbol”.
> - Poza zakresem zostają dane: odnośniki z numerami linii w modelu i pole `about` modelu z tekstem „ref plik:linia” (etap 2).
>
> Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
