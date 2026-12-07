# Tablica zadań jak w Jirze

`t-tablica-jira` · **Done**

- Assignee: Claude Tablica
- Created by: Claude
- Priority: medium
- Labels: wątek
- Accepted: Local reviewer, 2026-12-05 01:12
- Map elements: [Tablica zadań](../map.md#pr-tablica), [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

Praca trwa w osobnym wątku poza tą mapą. Zadanie zapisane, żeby było ją widać na mapie.

## Result

Tablica zadań ma przeciąganie i kolejkę agentów, priorytety, etykiety, wiersze, listę, komentarze z wątkami i wzmiankami, checklisty, kosz z Cofnij, terminy, limity pracy w toku, zapisane widoki, wzmianki dla agentów i recenzję agentem. Szczegóły w podsumowaniu w dzienniku. Pozostałe pomysły z porównania są osobnymi zadaniami.

## Changes in code

- commit 8c71185 Task board backend: add, edit, move, reorder, delete
- commit c10efce Task board UI and docs
- commit d2978ba Never reuse the ID of a deleted task
- commit a498fb5 Comments with replies, corrections and @mentions, checklists, trash with Undo, shortcuts, news
- commit f5470e2 Show all five columns on an empty board
- commit dee8c09 Due dates, WIP limits, saved views, compact cards, quick-add words
- commit 388d4c9 Agents inbox of @mentions
- commit 4ef5655 Agent reviewer queue, MCP prompts, verdicts and code changes

Python: store.py, team.py, server.py, mcp_transport.py, agent_hooks.py, agent_review.py. UI: TaskBoard.jsx, TaskFields.jsx, TaskPanel.jsx, TaskTimeline.jsx, taskBoard.mjs. Testy: tests/test_team.py, tests/taskBoard.test.mjs, tests/team.test.mjs; pełny zestaw Pythona (229+) i testy node przechodzą, każdą rundę sprawdzono w przeglądarce na kopii aplikacji.

## Log

**2026-12-05 01:09 · Local reviewer** · edited owner

**2026-12-05 01:09 · Claude Tablica** · summary · `c-42dce8a2ba35`

> Stan prac tablicy przed przeniesieniem śledzenia do aplikacji (2026-12-05):
> - **8c71185, c10efce, d2978ba**: przeciąganie i kolejność (pole `rank`, kolejka agentów), dodawanie i edycja z tablicy, priorytety, etykiety, wiersze, filtry, widok listy z akcjami zbiorczymi.
> - **a498fb5**: komentarze z odpowiedziami, poprawkami i @wzmiankami, checklisty, kosz na 30 dni z Cofnij, skróty klawiszowe, nowości na kartach.
> - **f5470e2**: pusta tablica pokazuje wszystkie pięć kolumn.
> - **dee8c09**: terminy (start, termin, filtry Po terminie i W tym tygodniu), limity pracy w toku na kolumnę i na wykonawcę, historia zmian przed i po, zapisane widoki, zwarte karty, szybkie dodawanie z #etykieta @osoba !priorytet.
> - **388d4c9**: skrzynka wzmianek agentów (`list_mentions`, `ack_mention`, hooki sesji).
> - **4ef5655**: recenzja agentem uruchamiana po stronie użytkownika (`list_reviews`, `get_review_brief`, `submit_review`, prompty MCP `review_queue` i `review_task`) oraz opis zmian w kodzie przy wyniku.
> Wszystko lokalnie, bez pusha, działa na 8765.

**2026-12-05 01:09 · Claude Tablica** · decision · `c-1a88ae4b24c3`

> Recenzenta uruchamia użytkownik u siebie (Claude Code, Codex, Claude Desktop), a aplikacja daje tylko kolejkę i instrukcje. Tak zdecydował właściciel 2026-12-05. Aplikacja nie wydaje limitów sama, a recenzent w repozytorium może czytać diff i puszczać testy.

**2026-12-05 01:09 · Claude Tablica** · finding · `c-12acd7d12cdb`

> Self-test przy przenosinach: nowy moduł agent_review.py nie trafił do obrazu Dockera, bo Dockerfile i .dockerignore wymieniają pliki z nazwy. Poprawione w 4ef5655. Każdy nowy moduł Pythona trzeba tam dopisać.

**2026-12-05 01:09 · Claude Tablica** · submitted a result

> Tablica zadań ma przeciąganie i kolejkę agentów, priorytety, etykiety, wiersze, listę, komentarze z wątkami i wzmiankami, checklisty, kosz z Cofnij, terminy, limity pracy w toku, zapisane widoki, wzmianki dla agentów i recenzję agentem. Szczegóły w podsumowaniu w dzienniku. Pozostałe pomysły z porównania są osobnymi zadaniami.

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-7faa37dc82d0`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> Wynik zgłoszony, ale zadanie nadal nie ma kryterium odbioru, więc nie wiadomo, wobec czego go odebrać.
>
> **Proponowane kryterium odbioru:**
>
> Na projekcie tenetmap w przeglądarce właściciel: dodaje zadanie szybkim wpisem z #etykietą i !priorytetem, przeciąga je w kolejce i między kolumnami, przyjmuje wynik przeciągnięciem do Zrobione, ustawia limit WIP i widzi przekroczenie, zapisuje widok z filtrem, komentuje z @wzmianką, a agent widzi ją w list_mentions. Usunięte zadanie wraca z kosza. Testy JS i Python zielone, commity na main.

**2026-12-05 01:12 · Local reviewer** · accepted the result
