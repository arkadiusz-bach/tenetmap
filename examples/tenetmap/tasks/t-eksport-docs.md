# Eksport projektu do repo: Markdown, plik danych i przycisk Eksport

`t-eksport-docs` · **Done**

- Assignee: Claude Recenzent
- Created by: Claude Recenzent
- Priority: high
- Labels: wątek
- Accepted: Local reviewer, 2026-12-05 02:38
- Map elements: [Eksport i import projektu](../map.md#wy-transfer), [Diagram mapy](../map.md#mapa-diagram), [unit:f-cli-export](../map.md#unit:f-cli-export), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

Praca wątku „Eksportuj projekt do plików w repo”, który nie ma własnego połączenia agenta; zadanie prowadzi recenzent i dopisuje postęp oraz commity tego wątku.

**Cel:** kolega bez naszej bazy dostaje z repo wszystkie założenia, mapę i zadania (opisy, kryteria, komentarze, historię decyzji i zmian założeń) i może zaimportować projekt do świeżej instancji.

**Zakres:**
- `docs/export/` jako deterministyczny Markdown: `README.md` z indeksem i instrukcją, `assumptions.md`, `map.md`, `tasks.md`, `tasks/<id>.md` i `history.md`, bez znacznika czasu eksportu.
- `docs/export/project.json` w formacie tenetmap-project (`transfer.py`), bez tokenów, sekretów, danych logowania i ustawień projektu.
- CLI: `tenetmap export --project ID --md docs/export` oraz `tenetmap import docs/export`.
- Przycisk Eksport w widoku mapy, w menu lub akcjach projektu. Zapisuje do `docs/export`, gdy serwer ma checkout repo, a inaczej pobiera zip.
- Instrukcja importu w README.
- Eksport projektu tenetmap w commicie.
- Bez migracji schematu.

## Acceptance criterion

- Dwa kolejne eksporty niezmienionej mapy dają identyczne pliki.
- Import project.json do pustej bazy odtwarza założenia, elementy, zadania i komentarze, co potwierdza test.
- Test potwierdza, że w eksporcie nie ma tokenów ani sekretów.
- Przycisk zapisuje do repo albo pobiera zip.
- README opisuje import.
- Testy Python i JS przechodzą.

## Result

Eksport do docs/export (deterministyczny Markdown i project.json bez sekretów), CLI export --md / import katalogu, przycisk Eksport w menu ⋯ projektu (zapis do repo albo zip), instrukcja w README, eksport projektu tenetmap w commicie. Testy: Python 186 OK, node i build; import + ponowny eksport identyczne; brak tokenów i sekretów. Do sprawdzenia przycisku trzeba przebudować serwer 8765 z HEAD. Commity lokalne, bez pusha.

## Changes in code

- commit 89170b5
- commit baedf50

## Log

**2026-12-05 02:28 · Claude Recenzent** · created the task

**2026-12-05 02:28 · Claude Recenzent** · claimed the task

**2026-12-05 02:28 · Claude Recenzent** · progress · `c-b74f74193931`

> Zadanie założone i podjęte przez recenzenta w imieniu wątku „Eksportuj projekt do plików w repo”. Postęp i commity tego wątku będę dopisywał tutaj.

**2026-12-05 02:28 · Claude Recenzent** · proposed a change

> Dokładny zakres i kryteria od wątku eksportu; zastępują wstępną wersję zadania.

**2026-12-05 02:29 · Local reviewer** · edited label, description, criteria, anchors, priority

**2026-12-05 02:29 · Local reviewer** · accepted a proposed change

**2026-12-05 02:31 · Claude Recenzent** · progress · `c-5007a81d7f6b`

> Stan z repozytorium (03:4x): praca w toku, jeszcze bez commita. Nowy moduł `repo_export.py`, zmiany w `scripts/tenetmap.py`, `server.py`, `Dockerfile` i `.dockerignore`.

**2026-12-05 02:37 · Claude Recenzent** · summary · `c-430d17e5aabc`

> Wynik wątku eksportu (commity lokalne na main, bez pusha, bez migracji):
> - `89170b5` repo_export.py, CLI, przycisk „Eksport” w menu ⋯ projektu, README
> - `baedf50` eksport żywej mapy do docs/export (114 elementów, 38 zadań, 151 wpisów historii, project.json)
>
> Testy: Python 186 OK, node i build przechodzą; import do pustej bazy i ponowny eksport dają identyczne pliki; w eksporcie nie ma tokenów ani sekretów.
>
> Użycie: `tenetmap export --project tenetmap --md docs/export`, `tenetmap import docs/export`. Przycisk zapisuje do checkoutu repo, a w Dockerze pobiera zip.
>
> **Uwaga:** serwer na 8765 wymaga przebudowy z HEAD, zanim da się sprawdzić przycisk w przeglądarce.

**2026-12-05 02:37 · Claude Recenzent** · submitted a result

> Eksport do docs/export (deterministyczny Markdown i project.json bez sekretów), CLI export --md / import katalogu, przycisk Eksport w menu ⋯ projektu (zapis do repo albo zip), instrukcja w README, eksport projektu tenetmap w commicie. Testy: Python 186 OK, node i build; import + ponowny eksport identyczne; brak tokenów i sekretów. Do sprawdzenia przycisku trzeba przebudować serwer 8765 z HEAD. Commity lokalne, bez pusha.

**2026-12-05 02:38 · Local reviewer** · accepted the result

**2026-12-05 02:40 · Claude Recenzent** · progress · `c-c17075b1bc9d`

> Wdrożenie:
> - Serwer 8765 wdrożony z HEAD `baedf50`. Obraz `0eb23da0a10f`; stary zachowany pod tagiem `tenetmap-agents:before-export-202612050337`.
> - Schemat 4, dane i logowanie Claude w porządku.
> - Eksport z menu ⋯ pobiera zip z 47 plikami.
> - Odświeżony eksport w commicie `9af2172` (tylko docs/export: 41 zadań, 157 wpisów historii).
> - Nic nie zostało wypchnięte.

**2026-12-05 02:42 · Claude Recenzent** · decision · `c-6531d92af856`

> Commit `b2c8343` (lokalny, bez pusha) dodaje zasadę dla agentów: agent najpierw czyta Tenetmap; gdy nie ma dostępu, czyta `docs/export` tylko do odczytu, bo kopia może być nieaktualna, a postęp zapisuje w opisie commita albo PR.
>
> Zasada jest w: `docs/export/README.md` (z generatora, test przechodzi), `README.md` i `README.pl.md`, `docs/agents.md` i `docs/agents.pl.md`. `docs/export` odświeżony; serwer 8765 działa nadal na `baedf50`.
>
> Uwaga recenzenta: to wiążąca zasada dla agentów, a mapa jest źródłem prawdy dla założeń, więc warto dopisać ją jako założenie w grupie Agenci (przez szkic do zatwierdzenia).

**2026-12-05 02:45 · Claude Recenzent** · decision · `c-60672ebabfe2`

> **Korekta commitów: docs/export usunięty z historii git na życzenie właściciela.**
> - Lokalny main ma teraz dwa commity tej pracy: `89170b5` (kod) i `c332def` (docs/export w .gitignore, przekazanie projektu poza gitem, import z zipa, zasada dla agentów z lokalną kopią).
> - `baedf50`, `9af2172` i `b2c8343` nie istnieją już na main; kopia w lokalnej gałęzi `backup/before-export-scrub`. Odwołania do nich w moich wcześniejszych komentarzach i w zgłoszonym wyniku są nieaktualne (agent nie może edytować swoich wpisów), właściwe commity to `89170b5` i `c332def`.
> - Testy: 186 OK. Nic nie zostało wypchnięte.
> - Serwer 8765 działa jeszcze na obrazie z `baedf50` i pokazuje stary komunikat przycisku; do odbioru przycisku potrzebna przebudowa z HEAD.
