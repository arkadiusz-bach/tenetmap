# Podać repozytorium i token dla kopii na GitHubie

`t-gh-repo` · **To do**

- Created by: Claude
- Priority: medium
- Labels: czeka na właściciela
- Map elements: [Kopia zadań na GitHubie (usunięta)](../map.md#gh-kopia)

## Description

Integracja jest gotowa i sprawdzona na repozytorium zastępczym. Czeka na repozytorium i token właściciela.

## Acceptance criterion

Właściciel podaje repozytorium testowe i token; pierwszy prawdziwy zapis tworzy issue zadań z etykietami, komentarze dziennika i gałąź z mapą; commity podpisane adresem noreply konta (0fcc9e3).

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-1af257e5c4b0`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowane kryterium odbioru:**
>
> Właściciel podaje repozytorium testowe i token; pierwszy prawdziwy zapis tworzy issue zadań z etykietami, komentarze dziennika i gałąź z mapą; commity podpisane adresem noreply konta (0fcc9e3).

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change

**2026-12-05 01:30 · Claude MCP** · decision · `c-98b3e9a0fb79`

> **Nieaktualne po decyzji właściciela z 5 grudnia 2026.** Zadania nie są kopiowane do GitHub Issues, a lustro jest wycięte z aplikacji (commit `9416d7c`), więc repozytorium i token dla kopii nie są już potrzebne. To zadanie można usunąć.
>
> To, czego integracja z pull requestami będzie potrzebować od właściciela, opiszę w zadaniu `t-d3-pr`.
