---
id: z-postgres
title: "Docelową bazą jest PostgreSQL"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Docelową bazą jest PostgreSQL

Osobna usługa w Docker Compose z własnym trwałym wolumenem. Migracja zachowa dane i transakcyjne podjęcie zadania. Dziś bazą jest SQLite; PostgreSQL to cel, a nie stan obecny.

## Co obowiązuje

- Docelowo PostgreSQL zastąpi SQLite i będzie działać jako osobna usługa w Docker Compose z własnym trwałym wolumenem.
- **Termin migracji pozostaje otwarty.** Przed przełączeniem aplikacji kopia istniejącej bazy zostanie przeniesiona i sprawdzona pod kątem kompletności map, szkiców, zadań, wykonawców i historii.
- Na PostgreSQL zostanie powtórzony test dwóch niezależnych agentów podejmujących równocześnie to samo zadanie: dokładnie jedna transakcja zapisuje wykonawcę, status i wpis w historii, a drugi agent dostaje konflikt.
- Kolejność: najpierw przejście serwera na Go (gotowe 2026-12-05, z niezmienionym plikiem i schematem SQLite), PostgreSQL to osobny, późniejszy krok.

## Dlaczego

Projekt jest dziś zapisany jako jeden dokument JSON. Przy tysiącach elementów spowalnia to zapis i utrudnia równoczesną pracę wielu osób; tryb zespołowy wymaga osobnych tabel i migracji. Osobna usługa bazy z własnym wolumenem pasuje do uruchamiania w Docker Compose. Warunkiem jest zachowanie gwarancji, na której opiera się praca agentów: zadanie w toku ma jednego wykonawcę, a przy równoczesnym `claim_task` tylko jeden agent dostaje zadanie.

## Stan obecny (SQLite)

- Baza `/data/map.sqlite3` w wolumenie `tenetmap_data`, w trybie WAL. Transakcje zapisu biorą blokadę od razu (`BEGIN IMMEDIATE`, `_txlock=immediate`), z `busy_timeout` 15 s i ponawianiem przy zajętej bazie.
- `claim_task` (`store.ClaimTask`) w jednej transakcji zapisu sprawdza dostępność zadania i zapisuje wykonawcę, status oraz wpis historii.
- Testy magazynu obejmują równoległe przejęcie zadania; etap A sprawdzono także dwoma procesami na wspólnej bazie SQLite.

## Skutki dla kodu i agentów

- Kod korzysta z konstrukcji specyficznych dla SQLite (`PRAGMA user_version`, `PRAGMA secure_delete`, `PRAGMA wal_checkpoint`, `INSERT OR IGNORE`, `CREATE TABLE IF NOT EXISTS` poza migracjami); przy migracji trzeba będzie znaleźć ich odpowiedniki.
- Nowe zmiany schematu nadal wchodzą jako numerowane migracje SQLite ze zrzutem starszej bazy (zob. założenie o migracjach).
- Agenci nie muszą nic zmieniać: kontrakt `claim_task` (jeden wygrywa, drugi dostaje konflikt) ma zostać ten sam.

## Granice i wyjątki

Nie ma jeszcze kodu ani konfiguracji dla PostgreSQL (brak usługi w `compose.yaml`, brak sterownika w `go.mod`). Tenetmap 0.x działa lokalnie dla jednej osoby i do tego SQLite wystarcza.

## W kodzie

- `internal/store/db.go:120` – `open`: sterownik SQLite, `busy_timeout`, `_txlock=immediate`
- `internal/store/db.go:168` – `initialize`: tryb WAL i schemat
- `internal/store/db.go:261` – `Transaction`: transakcja zapisu z `BEGIN IMMEDIATE`
- `internal/store/tasks.go:421` – `ClaimTask`: podjęcie zadania w jednej transakcji
- `compose.yaml:11` – dzisiejszy wolumen danych
