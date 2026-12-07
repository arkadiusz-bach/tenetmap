# Warianty i skutki przy założeniu

`t-b2-adr` · **To do**

- Created by: Claude
- Priority: low
- Labels: Etap B
- Map elements: [Warianty i skutki decyzji](../map.md#zal-adr), [Etap B · Jeden model założeń i decyzji](../map.md#plan-b)

## Description

**Cel:** założenie zapisuje pełną decyzję jak rekord ADR, bez osobnego typu dokumentu.
**Zakres:** pola Rozważane warianty i Skutki obok uzasadnienia, daty i następcy; inspektor, MCP (get_rules) i eksport je pokazują; zmiana schematu z migracją i testem na zrzucie starszej bazy.
**Pliki:** store.py, src/NodeDetails.jsx, mcp_transport.py, tests/test_migrations.py.

## Acceptance criterion

Zastępuję założenie nowym, z wariantami i skutkami. Inspektor pokazuje oba założenia, a historia elementu pokazuje, kto i kiedy zatwierdził zmianę.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-bc237e2a37e3`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowany opis:**
>
> **Cel:** założenie zapisuje pełną decyzję jak rekord ADR, bez osobnego typu dokumentu.
> **Zakres:** pola Rozważane warianty i Skutki obok uzasadnienia, daty i następcy; inspektor, MCP (get_rules) i eksport je pokazują; zmiana schematu z migracją i testem na zrzucie starszej bazy.
> **Pliki:** store.py, src/NodeDetails.jsx, mcp_transport.py, tests/test_migrations.py.
>
> **Proponowane kryterium odbioru:**
>
> Zastępuję założenie nowym, z wariantami i skutkami. Inspektor pokazuje oba założenia, a historia elementu pokazuje, kto i kiedy zatwierdził zmianę.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: opis był ogólnikowy (brak celu, zakresu, plików i commitów) i brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited description, criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change
