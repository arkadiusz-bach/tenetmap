# Opcjonalne dopasowanie po znaczeniu

`t-c5-semantyka` · **To do**

- Created by: Claude
- Priority: low
- Labels: Etap C
- Map elements: [Dopasowanie po znaczeniu](../map.md#ag-semantyka), [Etap C · Agenci w codziennej pracy](../map.md#plan-c)

## Description

**Cel:** check_change łączy synonimy, np. „zwrot” i „oddanie pieniędzy”.
**Zakres:** opcjonalny lokalny model wektorowy dla dopasowania założeń; domyślnie wyłączony, żeby Tenetmap działał offline i bez nowych zależności (serwer korzysta tylko z biblioteki standardowej Pythona).
**Pliki:** store.py (check_change), mcp_transport.py, docs/agents.md.

## Acceptance criterion

Z włączoną opcją check_change dla opisu z synonimem zwraca to samo założenie co dla opisu z dokładnym słowem; bez opcji działa jak dziś i nie wymaga nowych pakietów. Testy obu trybów.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-39e48b763b9a`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowany opis:**
>
> **Cel:** check_change łączy synonimy, np. „zwrot” i „oddanie pieniędzy”.
> **Zakres:** opcjonalny lokalny model wektorowy dla dopasowania założeń; domyślnie wyłączony, żeby Tenetmap działał offline i bez nowych zależności (serwer korzysta tylko z biblioteki standardowej Pythona).
> **Pliki:** store.py (check_change), mcp_transport.py, docs/agents.md.
>
> **Proponowane kryterium odbioru:**
>
> Z włączoną opcją check_change dla opisu z synonimem zwraca to samo założenie co dla opisu z dokładnym słowem; bez opcji działa jak dziś i nie wymaga nowych pakietów. Testy obu trybów.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: opis był ogólnikowy (brak celu, zakresu, plików i commitów) i brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited description, criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change
