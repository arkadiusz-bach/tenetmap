# Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)

`t-etap1-narzedzia-elementu` · **In progress**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: system, etap-1
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [unit:t-srv-http](../map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](../map.md#z-kod-zgodny)

## Description

**Cel.** Agent czyta i zmienia jeden element Systemu bez odsyłania całego modelu. Dziś `get_units` zwraca ponad 220 tys. znaków (klient zapisuje to do pliku zamiast do kontekstu), `put_units` przyjmuje tylko cały model, a każdy zatwierdzony szkic unieważnia zapisy całego modelu, które są w toku.

**Zakres.**
- `list_units`: wiersze elementów (adres, rodzaj, tytuł, rodzic, stan, odnośnik) z filtrem rodzaju, miejsca w drzewie i frazy, z limitem i kursorem.
- `get_unit`: jeden element z polami modelu, ścieżką, dziećmi do głębokości 0–2, założeniami usługi, otwartymi szkicami i zadaniami przy nim; założenie usługi ma własny adres `u-<usługa>/<id>`.
- `get_units` z `outline: true`: spis usług, wątków i funkcjonalności zamiast całego modelu.
- `propose_unit_change`: operacje na elementach (zmień, dodaj, usuń, przenieś) z powodem i opcjonalnym zadaniem; serwer nakłada je na bieżący model i tworzy szkic mapy. Nigdy nie zatwierdza. Starsza `expected_revision` jest przyjmowana, gdy dotykane elementy nie zmieniły się od tamtej rewizji; konflikt dotyczy tylko zmienionego elementu.
- Odświeżenie przeterminowanego szkicu elementów („Porównaj z bieżącą mapą”) nakłada operacje elementów na bieżący model zamiast ślepo nadpisywać całe pola, i odmawia, gdy dotykany element zmienił się po powstaniu szkicu.
- Odwołania scenariuszy do kroków i punktów styku do funkcjonalności zostają poprawne po dodaniu, usunięciu i przeniesieniu kroku.
- Opisy narzędzi, instrukcje serwera MCP, tłumaczenia komunikatów, testy Go.

**Poza zakresem.** Kotwice `code: [{path, symbol}]` i skaner (etap 2), kolejki (etap 3). Ręczna edycja w panelu i stan życia mają własne zadania.

**Plan.** Etap 1 dokumentu „Ocena sekcji System i plan zgodności kod ↔ Tenetmap” (https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED), potwierdzonego przez właściciela 7 grudnia 2026.

## Acceptance criterion

Test MCP: agent zmienia opis jednego kroku wywołaniem krótszym niż 2 tys. znaków i powstaje szkic czekający na człowieka. Test: dwóch agentów, którzy czytali tę samą rewizję, zmienia dwie różne funkcjonalności; po zatwierdzeniu pierwszego szkicu drugi agent nadal może wysłać swój, a drugi szkic po odświeżeniu daje się zatwierdzić bez udziału autora. Test: zmiana elementu zmienionego po `expected_revision` jest odrzucana z nazwą elementu i rewizją. `get_units` z `outline` mieści się w 50 tys. znaków dla modelu Tenetmap. `go test ./...` i testy JS przechodzą; commity w wyniku.

## Steps

- [ ] Odczyt: list_units, get_unit, get_units outline
- [ ] Zapis: propose_unit_change z konfliktem na poziomie elementu
- [ ] Odświeżenie szkicu elementów na bieżącym modelu
- [ ] Opisy narzędzi, instrukcje MCP, tłumaczenia
- [ ] Testy Go i JS, parity

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task

**2026-12-07 13:57 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:57 · Claude · zgodność z kodem** · decision · `c-ba4c56500089`

> **Projekt (przed kodem).** Praca na gałęzi `claude/project-thread-adyrc9` od `main` 9f92a08 (etap 0 jest w main).
>
> - Narzędzia pracują na modelu z `ElementsToUnits`: `propose_unit_change` nakłada operacje elementów na bieżący model po stronie serwera i idzie tą samą drogą co `put_units` (`checkSteps`, `UnitsToElements`, `systemOperations`, `Propose`), więc obowiązują te same kontrole.
> - Operacje mówią adresami i polami modelu (`n`, `d`, `entry`, `ref`, `v`…): to, co agent odczytał z `get_unit`, może odesłać bez tłumaczenia. `null` usuwa pole opcjonalne. Założenie usługi ma adres `u-<usługa>/<id>`, żeby zmiana jednego długiego tekstu nie wymagała odsyłania pozostałych.
> - Konflikt liczę z historii projektu: element zmieniony w rewizji nowszej niż `expected_revision` odrzuca tylko operację na nim. Szkic powstaje zawsze na bieżącej rewizji.
> - Szkic zapisuje swoje operacje elementów (`unit_operations`). „Porównaj z bieżącą mapą” przelicza z nich operacje mapy na bieżącym modelu, więc dwa równoległe szkice różnych funkcjonalności nie nadpisują sobie pól `unit`.
> - Odwołania scenariuszy do kroków trzymam w czasie zmiany jako identyfikatory kroków i na końcu zamieniam z powrotem na numery, bo dodanie albo usunięcie kroku przesuwa numerację.
> - `get_units` zostaje bez zmian domyślnie (pełny model pod `units`); spis jest pod osobnym kluczem `outline`, żeby nikt nie odesłał spisu jako modelu.
> - `approve` nie istnieje w `propose_unit_change` (z-kod-zgodny: agent nigdy nie zatwierdza własnego szkicu Systemu).
