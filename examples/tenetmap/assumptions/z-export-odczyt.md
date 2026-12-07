---
id: z-export-odczyt
title: "Bez dostępu do mapy agent czyta lokalną kopię eksportu tylko do odczytu"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
date: 2026-12-05
---

# Bez dostępu do mapy agent czyta lokalną kopię eksportu tylko do odczytu

Agent najpierw czyta projekt z Tenetmap. Gdy nie ma dostępu do mapy, czyta lokalną kopię eksportu (docs/export poza gitem albo rozpakowany zip od właściciela) wyłącznie do odczytu, bo może być nieaktualna, a postęp zapisuje w opisie commita albo pull requesta. Kopia nie jest źródłem prawdy i nie edytuje się jej ręcznie.

## Co obowiązuje

- Pierwszym źródłem jest Tenetmap: agent czyta założenia i zadania przez MCP (`get_rules`, `list_work`, `get_task`), a bez MCP przez API HTTP (np. `GET /api/rules`). W podłączonym repozytorium dostaje wiążące założenia na starcie każdej sesji.
- Eksport powstaje przez `tenetmap export --project ID --md docs/export` albo pozycję **Eksport** w menu `⋯` obok nazwy projektu. Zawiera `README.md` ze spisem, `assumptions.md` (każde założenie ze statusem, uzasadnieniem, następcą i zatwierdzonymi szkicami, które je zmieniły), `map.md`, `tasks.md` z plikiem na zadanie w `tasks/` (opis, kryterium, wynik, commity, cały dziennik), `history.md` i `project.json` (pełne dane do importu). Wynik zależy tylko od danych projektu i ma stałą kolejność. Pliki nie zawierają tokenów, połączeń agentów ani ustawień projektu.
- Eksport przekazuje się poza gitem, jako zip albo katalog, który rozpakowuje się w katalogu głównym repozytorium do `docs/export`. Ten katalog jest w `.gitignore` tego repozytorium; w repozytorium projektu trzeba go dodać przed eksportem.
- Gdy `docs/export` jest na miejscu, a agent nie ma dostępu do Tenetmap (np. na komputerze kolegi bez bazy), agent:
  1. czyta eksport jako kopię tylko do odczytu: `docs/export/README.md`, potem `assumptions.md` (wiążą założenia ze statusem *accepted*), `tasks.md` i plik swojego zadania w `tasks/`;
  2. pamięta, że kopia może być nieaktualna: README na początku podaje rewizję mapy i czas ostatniej zapisanej zmiany; przy starej kopii pyta właściciela, zanim się na niej oprze;
  3. nie edytuje eksportu; postęp, decyzje i proponowane zmiany założeń albo zadań zapisuje w opisie commita albo pull requestu, a osoba albo agent z dostępem wpisuje je do Tenetmap.
- Cały projekt da się odtworzyć z kopii: `tenetmap import docs/export` albo `tenetmap import` z plikiem zip. Import nigdy nie zastępuje istniejącego projektu; `--as` tworzy kopię pod innym ID, `--dry-run` tylko sprawdza plik.

## Dlaczego

Eksport (89170b5) pozwala pracować bez bazy, ale jest migawką; źródłem prawdy pozostaje mapa. Decyzja właściciela z 2026-12-05: eksport nie trafia do repozytorium (`docs/export` w `.gitignore`), projekt przekazuje się zipem, żeby dane projektu nie trafiły do historii repozytorium.

## Skutki dla kodu i agentów

- Instrukcja dla agenta jest wpisana w generowany `README.md` eksportu (sekcja „Where an agent reads the project”), więc zmiana tej zasady wymaga zmiany generatora i zapisanych wyników testu zgodności.
- `tenetmap export --md` i eksport z menu piszą tylko do pustego katalogu albo do wcześniejszego eksportu i usuwają pliki zadań, których już nie ma.
- Hooki i MCP nie czytają eksportu; kopia nie wpływa na to, co serwer uważa za wiążące.

## Granice i wyjątki

- Kopia nie synchronizuje się z mapą; aktualizuje ją tylko ponowny eksport.
- Polecenie `tenetmap` ma tylko podkomendy `connect`, `doctor`, `export` i `import`; nie ma osobnej podkomendy do czytania założeń ani zadań, więc „bez MCP” w praktyce oznacza API HTTP albo eksport.

## W kodzie

- `internal/repoexport/render.go:305` — `readme`: rewizja, „Do not edit”, instrukcja dla agenta
- `internal/repoexport/render.go:201` — `Render`, zestaw plików eksportu
- `internal/repoexport/write.go:32` — `Write`, tylko pusty katalog albo wcześniejszy eksport
- `internal/repoexport/write.go:187` — `SaveToRepository`, eksport z menu
- `cmd/tenetmap/transfer.go:101` — `exportMarkdown`, `tenetmap export --md`
- `cmd/tenetmap/transfer.go:174` — `importFile`, `tenetmap import`
- `cmd/tenetmap/main.go:79` — lista podkomend `tenetmap`
- `.gitignore:8` — `docs/export/`

## Rationale

Eksport (89170b5) pozwala pracować bez bazy, ale jest migawką; źródłem prawdy pozostaje mapa. Decyzja właściciela z 2026-12-05: eksport nie trafia do repozytorium (docs/export w .gitignore), projekt przekazuje się zipem.
