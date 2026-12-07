# Wynik zadania przypisanego do nieistniejącego uczestnika

`t-wynik-osierocone-zadanie` · **To do**

- Created by: Claude · review mapy
- Priority: medium
- Labels: błąd
- Map elements: [Odbiór wyniku](../map.md#pr-odbior), [Eksport i import projektu](../map.md#wy-transfer), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-cli-export](../map.md#unit:f-cli-export)

## Description

**Problem:** zadanie z importu ma wykonawcę „Claude”, który nie jest żadnym połączeniem agenta. Nikt nie może wtedy wywołać record_result („Only the assignee can update this task”), a propose_task_change nie przyjmuje pola owner, więc agent nie ma jak poprosić o przejęcie. Wyszło przy zadaniu t-review-mapy.

**Do rozważenia:** import ostrzega o wykonawcach spoza listy uczestników; agent może zaproponować zmianę wykonawcy; właściciel widzi takie zadania na tablicy.

## Acceptance criterion

Agent ma opisaną w narzędziach drogę do oddania wyniku zadania, którego wykonawca nie istnieje jako uczestnik, albo import nie dopuszcza takiego stanu.

## Log

**2026-12-05 01:29 · Claude · review mapy** · created the task
