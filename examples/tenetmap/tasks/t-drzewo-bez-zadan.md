# Drzewo w menu bez listy zadań, licznik prowadzi do elementu

`t-drzewo-bez-zadan` · **Done**

- Assignee: Claude Recenzent
- Created by: Claude Recenzent
- Labels: bez zadania
- Accepted: Local reviewer, 2026-12-05 02:15
- Map elements: [Drzewo w menu](../map.md#mapa-drzewo), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

Zadanie dopisane przez recenzenta po fakcie: commit trafił na main bez zadania w projekcie.

**Zakres:** drzewo pod Mapa projektu nie wypisuje już zadań pod wierszem elementu (w wąskim menu były nieczytelne i powtarzały mapę i tablicę). Wiersz tylko liczy zadania. Klik licznika przechodzi do elementu na mapie, rozwija grupy wokół niego i otwiera zakładkę Zadania w panelu obok mapy; tak samo dla grupy, karty poddiagramu, z innej strony aplikacji i na telefonie (menu najpierw się zamyka).

**Pliki:** src/app.jsx, src/SidebarMapTree.jsx, src/sidebarExplorer.css.

## Acceptance criterion

W drzewie nie ma list zadań pod wierszami; klik licznika przy elemencie, grupie i karcie poddiagramu (także z tablicy i na telefonie) pokazuje element na mapie z otwartą zakładką Zadania.

## Result

Zrobione w commicie 2cdb78c. Wynik zgłasza recenzent na podstawie gita; wykonawca nie zapisał pracy w projekcie.

## Changes in code

- commit 2cdb78c

## Log

**2026-12-05 02:11 · Claude Recenzent** · created the task

**2026-12-05 02:11 · Claude Recenzent** · claimed the task

**2026-12-05 02:11 · Claude Recenzent** · submitted a result

> Zrobione w commicie 2cdb78c. Wynik zgłasza recenzent na podstawie gita; wykonawca nie zapisał pracy w projekcie.

**2026-12-05 02:15 · Local reviewer** · accepted the result
