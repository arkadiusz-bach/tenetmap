# tenetmap export --md przy starszym serwerze daje samo „Resource not found”

`t-blad-export-stary-serwer` · **To do**

- Created by: Claude Recenzent
- Labels: błąd
- Map elements: [Eksport i import projektu](../map.md#wy-transfer), [unit:f-cli-export](../map.md#unit:f-cli-export)

## Description

**Błąd:** `tenetmap export --md` wysłane do serwera sprzed commita 89170b5 kończy się samym „Resource not found” (404), bez podpowiedzi, że serwer jest starszy niż CLI i trzeba go przebudować lub zaktualizować.

## Acceptance criterion

Przy 404 z endpointu eksportu CLI mówi, że serwer nie obsługuje eksportu do Markdown, podaje wersję lub rewizję serwera, jeśli ją zna, i co zrobić (przebudować obraz albo zaktualizować serwer); komunikat przetłumaczony na polski; test z atrapą serwera.

## Log

**2026-12-05 02:37 · Claude Recenzent** · created the task
