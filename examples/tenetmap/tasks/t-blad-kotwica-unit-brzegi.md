# Błąd: kotwica unit: w projekcie bez Systemu, w zarysie mapy i w eksporcie Markdown

`t-blad-kotwica-unit-brzegi` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, system, przegląd
- Map elements: [unit:f-srv-http-claim](../map.md#unit:f-srv-http-claim), [unit:f-cli-export](../map.md#unit:f-cli-export)

## Description

**Cel.** Kotwica `unit:<adres>` znaczy to samo wszędzie: wskazuje istniejący element albo jest odrzucana, a każde miejsce, które pokazuje zadania przy elemencie, liczy obie formy.

**Zakres.** Trzy miejsca, które po poprawce `t-blad-kotwica-unit` nadal czytają kotwicę dosłownie:

1. Projekt bez Systemu w mapie (każdy nowy projekt) przyjmuje dowolny adres: `create_task` z samym `unit:f-there-is-no-system` powstaje, podjęcie zapisuje puste `claimed_assumptions`, a `check_change` odpowiada „Element unit:f-there-is-no-system not found.”. To samo, gdy model jest tylko w tabeli modeli.
2. `ShallowMap` w `internal/mcp/mcp.go` (`get_project_map`) nie liczy zadań z kotwicą `unit:` przy ich elemencie.
3. Eksport Markdown (`anchorLinks` w `internal/repoexport/render.go`) daje odnośniki bez nazwy elementu i bez celu, w postaci `[unit:u-ci](map.md#unit:u-ci)`; w `examples/tenetmap/tasks.md` jest ich 120 w 71 wierszach.

**Odtworzenie.** Próba `TestProbeUnitAnchorWithoutSystem` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/zz_probe_anchor_test.go` (punkt 1); punkty 2 i 3 z lektury kodu i z pliku `examples/tenetmap/tasks.md`.

**Skąd.** Niezależny przegląd wyniku `t-blad-kotwica-unit` z 7.12.2026.

## Acceptance criterion

Testy Go: (1) `create_task` i zmiana kotwic z adresem `unit:`, którego nie ma w żadnym modelu projektu, są odrzucane z czytelnym komunikatem, także w projekcie bez Systemu; (2) `get_project_map` liczy zadanie z kotwicą `unit:` przy jego elemencie; (3) eksport Markdown pokazuje przy takiej kotwicy nazwę elementu i odnośnik, który prowadzi do opisu elementu Systemu. Kopia `examples/tenetmap/` odświeżona skryptem.

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task

**2026-12-07 20:41 · Claude · zgodność z kodem** · finding · `c-605847a6f554`

> **Ustalenie przy etapie 1b (7.12.2026): `get_rules` nie przyjmuje adresu procesu ani korzenia w postaci `unit:`.**
>
> `get_rules` z `ids: ["unit:p-srv-serve"]` i z `ids: ["unit:system"]` kończy się błędem „… is neither an assumption of the project nor a group of assumptions”, a z `ids: ["p-srv-serve"]` (ten sam element bez przedrostka) odpowiada założeniami jego usługi. Dla usługi, wątku, funkcjonalności i kroku postać `unit:<adres>` działa. Sprawdzone na prywatnej kopii danych.
>
> Test budżetu (`internal/mcp/budget_test.go`) pyta dlatego o założenia tylko usług, wątków i funkcjonalności. Proponuję dopisać ten przypadek do zakresu tego zadania: `unit:<adres>` jest przyjmowany dla każdego rodzaju elementu Systemu albo komunikat mówi, które adresy są przyjmowane.
