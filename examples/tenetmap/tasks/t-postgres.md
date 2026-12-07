# Migracja z SQLite do PostgreSQL

`t-postgres` · **To do**

- Created by: Claude
- Priority: low
- Labels: technika
- Map elements: [Migracja do PostgreSQL](../map.md#wy-postgres), [unit:u-db](../map.md#unit:u-db)

## Description

Przenieść kopię bazy, sprawdzić kompletność i powtórzyć test dwóch agentów podejmujących to samo zadanie.

## Acceptance criterion

Kopia bazy przeniesiona bez strat (mapy, szkice, zadania, wykonawcy, historia). Test dwóch agentów podejmujących to samo zadanie: dokładnie jedna transakcja zapisuje wykonawcę, status i historię, drugi dostaje konflikt.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-b8c738bb83d8`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowane kryterium odbioru:**
>
> Kopia bazy przeniesiona bez strat (mapy, szkice, zadania, wykonawcy, historia). Test dwóch agentów podejmujących to samo zadanie: dokładnie jedna transakcja zapisuje wykonawcę, status i historię, drugi dostaje konflikt.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change
