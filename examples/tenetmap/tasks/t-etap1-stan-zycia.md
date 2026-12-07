# Etap 1: stan życia elementu oddzielony od stanu weryfikacji

`t-etap1-stan-zycia` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, etap-1
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:t-srv-http](../map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](../map.md#z-kod-zgodny)
- Requires: [Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)](t-etap1-narzedzia-elementu.md)

## Description

**Cel.** Element Systemu mówi osobno, czy istnieje (stan życia), i osobno, czy jego opis jest sprawdzony z kodem (stan weryfikacji). Dziś jedno pole `v` (kod, plan, zal, brak) znaczy naraz „zaplanowane” i „nie znaleziono w kodzie”, więc lista weryfikacji nie odróżnia planu od błędu.

**Zakres.**
- Nowe pole `life` elementu: `idea`, `planned`, `building`, `live`, `retired` (pomysł, planowane, w budowie, działa, wycofane), zmieniane szkicem; serwer sprawdza wartość.
- Gdy pola nie ma, stan życia wynika z `v`: `brak` daje `planned`, pozostałe `live`. Istniejące modele działają bez migracji danych.
- Stan weryfikacji liczy serwer z tego, co dziś jest w modelu (`v` i własny odnośnik `ref`): potwierdzone, z odnośnikiem bez potwierdzenia, bez odnośnika, nie ma w kodzie; elementy planowane nie mają stanu weryfikacji. Od etapu 2 ten sam stan będzie liczony z indeksu kodu.
- `list_units` i `get_unit` zwracają oba stany i filtrują po nich; strona Systemu pokazuje stan życia obok znacznika weryfikacji, a lista „Weryfikacja z kodem” nie liczy elementów planowanych jako niesprawdzonych.
- Ta sama reguła w Go i w `src/system.mjs`, z testami po obu stronach.

**Poza zakresem.** Usunięcie pola `v` (zostaje do etapu 2, gdy zastąpią je kotwice i indeks kodu).

## Acceptance criterion

`f-cli-scan` i `f-srv-http-wiki` (dziś `v: brak`) mają stan życia „planowane” i nie są liczone jako niesprawdzone. Szkic z `life` spoza listy jest odrzucany z nazwą elementu. Testy Go i JS sprawdzają tę samą tabelę: v i odnośnik → stan życia i stan weryfikacji. Sprawdzenie w przeglądarce na stronie „Weryfikacja z kodem”.

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task
