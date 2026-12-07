---
id: z-jeden-wykonawca
title: "Zadanie w toku ma jednego wykonawcę"
status: accepted
level: project
element: zg-zadania
place: "Założenia projektu"
---

# Zadanie w toku ma jednego wykonawcę

Agent rozpoczyna pracę po udanym claim_task. Przy równoczesnym podjęciu tylko jeden dostaje zadanie.

## Co obowiązuje
- Każdy niezależny agent korzysta z osobnego tokenu MCP i rozpoczyna pracę po udanym `claim_task`. Samo wypisanie zadania w `list_work` niczego nie rezerwuje.
- `claim_task` w jednej transakcji zapisu (SQLite `BEGIN IMMEDIATE`, blokada zapisu przed odczytem zadania) sprawdza dostępność zadania i zapisuje wykonawcę, stan „W toku”, rewizję mapy z chwili podjęcia, założenia przypiętych elementów i wpis historii. Pierwsza udana transakcja wygrywa, drugi agent dostaje konflikt.
- Ponowienie żądania przez wykonawcę zadania w toku zwraca dotychczasowe przypisanie. Ta sama reguła dotyczy dwóch sesji ze wspólnym tokenem, bo reprezentują jednego wykonawcę.
- Podjąć można tylko zadanie w „Do zrobienia”, bez wykonawcy albo przypisane właśnie temu agentowi, po zakończeniu zadań, od których zależy, i w limicie zadań w toku na osobę, jeśli właściciel go ustawił.
- Zmiany stanu, wynik i dziennik zadania zapisuje tylko jego wykonawca. `update_task` z `todo` oddaje zadanie i czyści wykonawcę.

## Dlaczego
Dwóch agentów pracujących nad tym samym zadaniem zdublowałoby pracę i nadpisywało swoje wyniki. Transakcja w bazie rozstrzyga wyścig niezależnie od tego, co agenci widzieli wcześniej.

## Skutki dla kodu i agentów
- Agent czeka na sukces `claim_task`, zanim zacznie pracę. Przy konflikcie odświeża `list_work` i bierze następne zadanie.
- Docelowa migracja na PostgreSQL ma zachować transakcyjne podjęcie zadania przez jednego agenta.

## Granice i wyjątki
- Właściciel może na tablicy przenieść przypisane zadanie do „W toku” bez `claim_task`; zadanie bez wykonawcy nie może tam trafić, a zadanie w toku nie może stracić wykonawcy.
- Jedno zadanie ma jednego wykonawcę, ale wykonawca może mieć kilka zadań w toku, chyba że właściciel ustawi limit.

## W kodzie
- `internal/store/tasks.go:421` – `ClaimTask`
- `internal/store/db.go:261` – `Transaction`, zapis z `BEGIN IMMEDIATE`
- `internal/store/tasks.go:485` – `OwnedTask`, zmiany tylko przez wykonawcę
- `internal/store/tasks.go:500` – `UpdateTask`, `todo` oddaje zadanie
- `internal/mcp/mcp.go:389` – narzędzie `claim_task`
