---
id: z-migracje
title: "Zmiana schematu wchodzi z migracją"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Zmiana schematu wchodzi z migracją

Razem z migracją i testem na kopii starszej bazy. Każda zmiana schematu bazy SQLite dostaje numerowaną migrację oraz zrzut poprzedniego schematu, na którym test sprawdza, że dane przechodzą aktualizację bez zmian.

## Co obowiązuje

- Schemat ma numer zapisany w `PRAGMA user_version`. `store.SchemaVersion` to najnowszy schemat (obecnie 6), a `store.Migrations[n]` podnosi bazę ze schematu n − 1 do n.
- Migracje działają przy pierwszym połączeniu procesu z bazą, w jednej transakcji inicjalizacji: po kolei od wersji bazy + 1 do `SchemaVersion`, z zapisem `user_version` po każdej. Pusta baza (wersja 0) dostaje projekt demonstracyjny i schemat 1. Baza nowsza niż kod kończy start błędem („baza ma schemat X, a ta wersja obsługuje Y”).
- Dotychczasowe migracje: 2 – tabela `members` (ludzie i połączenia agentów, tokeny jako SHA-256); 3 – `hook_sessions`; 4 – usunięcie tabel lustra GitHub Issues z `secure_delete`, żeby token został nadpisany; 5 – tabele pull requestów (`github_access`, `github_repos`, `github_pulls`); 6 – `project_units` (model usług).
- **Test na kopii starszej bazy**: `internal/upgrade` ma zrzut bazy dla każdego schematu (`internal/upgrade/testdata/schema-N.sql`, dziś 1–6), zapisany przez kod tamtej wersji. Testy otwierają każdy zrzut bieżącym kodem i sprawdzają, że mapy, szkice, historia, wyniki zadań, połączenia agentów, sesje i kopia GitHuba zostają bez zmian, a obecny kod czyta i kontynuuje starą pracę. `TestEverySchemaHasADump` nie przejdzie, dopóki brakuje zrzutu dla któregoś schematu.

## Dlaczego

Aktualizacja Tenetmap ma zachować bazę użytkownika: nie ma osobnego kroku migracji, więc błąd w migracji dotknąłby żywych danych przy pierwszym starcie. Zrzut z prawdziwego, starszego kodu pokazuje, czy migracja radzi sobie z danymi, które naprawdę istnieją, a nie tylko z czystą bazą.

## Skutki dla kodu i agentów

1. **Przed** dodaniem migracji zapisz zrzut bieżącego schematu: `UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture` (ścieżka jest względna wobec katalogu pakietu).
2. Dopisz funkcję migracji w `internal/store/db.go`, dodaj ją do `Migrations` i podnieś `SchemaVersion`.
3. Uzupełnij testy w `internal/upgrade`, jeśli migracja przenosi albo usuwa dane (jak `TestUpgradeDropsTheGitHubMirrorAndItsToken`).
4. Uruchom `go test ./...`. Przed wdrożeniem nowego schematu na żywe dane warto zrobić kopię (`tenetmap-server backup`).

## Granice i wyjątki

- Pola wewnątrz dokumentów JSON (projekt z mapą, zadaniami i historią w `projects.body`, wersje szkiców) zmieniają się między wersjami bez migracji schematu; kod czyta je jako wartości o zmiennych polach.
- Dwie tabele powstają poza numerowanymi migracjami, przy pierwszym użyciu: `project_repos` (`internal/settings`) i `assistant_runs` (`internal/agents`, z dokładaniem brakujących kolumn przez `ALTER TABLE`).
- Przeniesienie projektu między instalacjami to `tenetmap export` / `tenetmap import` (plik JSON bez tokenów), a nie migracja.
- Przejście z SQLite na PostgreSQL to osobna migracja (zob. założenie o PostgreSQL).

## W kodzie

- `internal/store/db.go:31` – `Migrations`: mapa numer → funkcja migracji
- `internal/store/db.go:36` – `SchemaVersion = 6`
- `internal/store/db.go:64` – `dropGitHubMirror` (schemat 4, `secure_delete`)
- `internal/store/db.go:168` – `initialize`: demo, kontrola wersji, pętla migracji
- `internal/upgrade/upgrade_test.go:162` – `TestEverySchemaHasADump`
- `internal/upgrade/upgrade_test.go:172` – `TestUpgradeKeepsEveryRow`
- `internal/upgrade/fixture_test.go:31` – `TestWriteFixture`: zapis `schema-N.sql`
- `internal/settings/settings.go:29` – `project_repos` poza migracjami
- `internal/agents/usage.go:39` – `usageTable`: `assistant_runs` z `ALTER TABLE`
