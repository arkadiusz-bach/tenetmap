# Poprawka szkicu przez rozmowę z zakresem

`t-c1-panel` · **To do**

- Created by: Claude
- Priority: high
- Labels: Etap C
- Map elements: [Poprawka szkicu na dużej mapie](../map.md#ag-panel-duza), [Etap C · Agenci w codziennej pracy](../map.md#plan-c), [unit:f-srv-asst-run](../map.md#unit:f-srv-asst-run)

## Description

Poprawka szkicu Claude albo Codex przechodzi przez tę samą rozmowę, z wybranym zakresem, sąsiednimi elementami i założeniami z check_change. Użytkownik widzi, które założenia trafiły do agenta.

## Acceptance criterion

Na dużej mapie z scripts/large_map.py panel z Claude zmienia jeden krok. Widać postęp i można zatrzymać pracę. Agent dostał tylko zakres, sąsiednie elementy i pasujące założenia z check_change, a użytkownik widzi, które założenia trafiły do agenta.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-6af2db1e5f8b`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowane kryterium odbioru:**
>
> Na dużej mapie z scripts/large_map.py panel z Claude zmienia jeden krok. Widać postęp i można zatrzymać pracę. Agent dostał tylko zakres, sąsiednie elementy i pasujące założenia z check_change, a użytkownik widzi, które założenia trafiły do agenta.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change
