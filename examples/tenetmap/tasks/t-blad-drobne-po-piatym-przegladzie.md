# Drobne po piątym przeglądzie: sygnały zapisu modelu, opis odmowy wyniku, `get_rules` z wieloma krokami

`t-blad-drobne-po-piatym-przegladzie` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, system, mcp, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules)

## Description

**Cel.** Odpowiedzi i opisy mówią prawdę w dziewięciu drobnych miejscach, które wskazał piąty przegląd.

**Zakres.** `internal/store/unitchecks.go` i `internal/store/system.go` (zapis całego modelu), `internal/store/rules.go` (`get_rules`), `internal/server/server.go` (nagłówek `X-Tenetmap-Count`), `docs/agents.md` i `docs/agents.pl.md`, `internal/mcp/spec.json`.

**Zapis całego modelu (`put_units`).**
1. Funkcjonalność dopisana do `f` nowego wątku przy pominiętym `f` starego zostaje w starym wątku, a zapis kończy się bez szkicu; `kept` wymienia `t-srv-main.f`, ale o nieudanym przeniesieniu nic nie mówi (`TestP5AFunctionInTwoThreads`).
2. Wątek przeniesiony do nowego procesu przy pominiętym `threads` starego: `kept` wymienia `p-srv-serve.threads`, choć wątek z tego procesu wyszedł (`TestP5AMovedThreadAndTheOldProcessWithoutThreads`).
3. Wątek przeniesiony do innej usługi dostaje nowy adres i po cichu traci pominięte `src` i `features`; opis mówi „of its service”, ale odpowiedź niczego nie sygnalizuje (`TestP5AThreadMovedToAnotherService`).
4. Ten sam wątek wysłany w dwóch procesach jest przyjmowany i trafia do ostatniego (`TestP5ATheSameThreadInTwoProcesses`).
5. Element bez nazwy `n` dostaje odmowę „Invalid field “label”.”, która nie nazywa elementu (`TestP5AAnElementWithoutItsName`).

**Blokada wyniku i `get_rules`.**
6. `docs/agents.md` i `docs/agents.pl.md` mówią, że komunikat odmowy oznacza element jako `removed`, `binds: false` albo `binds: true`; komunikat używa słów („removed in rN”, „no longer binds the task since rN”, „binds the task since rN”), a pola są w `rules_drift`.
7. `get_rules` z 14 identyfikatorami kroków jednej usługi oddaje 28 wierszy `system`, bo powtarza założenia usługi przy każdym identyfikatorze (`TestP5BMoreThanTenEntries`).
8. Nagłówek `X-Tenetmap-Count` w `/api/rules?format=md` liczy tylko założenia projektu i elementy usunięte: dla elementu Systemu odczytanego po identyfikatorze pokazuje 0, choć treść jest.
9. Bez zapisanych zmian w historii (projekt zaimportowany z pliku z niepełną historią) blokada po cichu wraca do reguł sprzed `f9758c2`: przeniesiony krok i krok usunięty spod korzenia nie dają wpisu (`TestP5BHistoryWithoutChangesOrCut`). Do rozstrzygnięcia: zdanie w dokumentacji albo sygnał w odpowiedzi.

Próby recenzenta leżą w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/`.

**Skąd.** Piąty niezależny przegląd, ustalenia N3, N4 i N5 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`); wszystkie były przed poprawkami `f9c4462` i `f9758c2` albo wynikają z granicy, którą opis podaje.

## Acceptance criterion

Dla każdego z dziewięciu punktów: poprawka z testem Go albo zapisana decyzja, że zostaje jak jest (z powodem). Zdanie w `docs/agents.md` i `docs/agents.pl.md` zgadza się z tekstem odmowy; zapis elementu bez `n` daje komunikat z jego adresem; `get_rules` z identyfikatorami kilku kroków jednej usługi podaje założenia usługi raz. `go test ./...` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
