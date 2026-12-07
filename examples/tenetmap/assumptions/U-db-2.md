---
id: U-db-2
title: "Numerowane migracje z testem na kopii starszej bazy."
status: accepted
level: service
element: u-db
place: "SQLite"
state: in the code
source: "internal/store/db.go:35, internal/upgrade/upgrade_test.go:172"
---

# Numerowane migracje z testem na kopii starszej bazy.

Service [SQLite](../system.md)

Każda zmiana schematu bazy wchodzi jako kolejna numerowana migracja i razem z testem, który otwiera kopię bazy zapisanej przez starszy kod.

## Co obowiązuje
- Zasada roadmapy (rozdz. 4): zmiana schematu danych wchodzi razem z migracją i testem na kopii starszej bazy.
- Numer schematu to `PRAGMA user_version`. `Migrations[n]` podnosi bazę ze schematu n−1 do n w transakcji inicjalizacji; `SchemaVersion` to najnowszy numer (dziś 6). Baza z nowszym schematem niż kod nie otwiera się, z komunikatem o wersjach.
- Migracje: 2 `members`, 3 `hook_sessions`, 4 usunięcie lustra zadań w GitHubie, 5 tabele pull requestów, 6 `project_units`.
- `internal/upgrade/testdata/schema-N.sql` to zrzuty baz zapisanych przez kod schematu N. Testy sprawdzają, że każdy schemat od 1 do bieżącego ma zrzut, że po aktualizacji każdy wiersz zostaje bez zmian, a mapy, szkice, historia, wyniki zadań i połączenia agentów przechodzą aktualizację.
- Przed dodaniem migracji N+1 zrzuca się bieżący schemat: `UPGRADE_FIXTURE=… go test ./internal/upgrade -run Fixture`.

## Dlaczego
- Aktualizacja Tenetmap nie może zgubić map, szkiców ani historii (odbiór etapu E: aktualizacja z 0.1.0 do kolejnej wersji zachowuje dane).
- Test na prawdziwym zrzucie łapie błędy, których nie widać na pustej bazie.

## Skutki dla kodu i agentów
- Nowa tabela albo kolumna: nowa funkcja w `Migrations`, podniesienie `SchemaVersion`, wcześniej zrzut `schema-<stary>.sql`. Bez zrzutu `TestEverySchemaHasADump` nie przejdzie.
- Nie zmieniaj istniejących migracji; dopisz kolejną.
- `tenetmap export`/`import` przenoszą projekt w JSON bez tokenów; import nie zastępuje istniejącego projektu.

## Granice i wyjątki
- Stan dziś: zrealizowane w kodzie (oznaczenie „plan” jest nieaktualne).
- Roadmapa mówi o zrzutach schematów 1–5, a w repozytorium jest już `schema-6.sql`. Zrzut bazy wydania 0.1.0 dojdzie przy wydaniu.
- Przejście na PostgreSQL to osobna migracja danych z testem kompletności i równoczesnego podjęcia zadania.

## W kodzie
- `internal/store/db.go:31` `Migrations`; `:35` `SchemaVersion = 6`
- `internal/store/db.go:168` `initialize`: kolejne migracje i `user_version`
- `internal/upgrade/upgrade_test.go:162` `TestEverySchemaHasADump`
- `internal/upgrade/upgrade_test.go:172` `TestUpgradeKeepsEveryRow`
- `internal/upgrade/fixture_test.go:31` `TestWriteFixture`: zrzut bieżącego schematu
