---
id: U-db-1
title: "Dokument mapy i jego historia osobno od indeksu z repozytorium."
status: accepted
level: service
element: u-db
place: "SQLite"
state: from the plan
source: "Plan wiki, „Model danych”"
---

# Dokument mapy i jego historia osobno od indeksu z repozytorium.

Service [SQLite](../system.md)

To, co ludzie i agenci piszą w mapie (dokument mapy z historią i szkicami), jest trzymane osobno od indeksu odczytanego z repozytorium. Indeks ma trafić do własnej tabeli, a nie do dokumentu mapy i jego historii.

## Co obowiązuje
- Plan wiki („Model danych”): dokument mapy trzyma to, co ktoś napisał i co przechodzi przez szkic. Indeks to odczyt kodu przy konkretnym commicie (dla Crease około 1 MB), więc leży w osobnej tabeli (projekt, commit, czas skanu, treść).
- Dziś w SQLite: `projects` (jeden dokument JSON na projekt: mapa, zadania i historia), `proposals`, `versions` i `decisions` (szkice, ich wersje i decyzje), `results` (wyniki zadań z `request_id`), a także `members`, `hook_sessions`, tabele GitHuba i `project_units` (schemat 6).
- Model usług (System) jest już częścią mapy: `Units` czyta go z węzłów mapy (`source: "map"`), a `project_units` służy tylko projektom, które jeszcze nie przeszły do Systemu (`source: "table"`).
- Podpis streszczenia kroku liczy serwer z tekstów, na których streszczenie stoi; po każdej zmianie mapy i każdym skanie liczy go od nowa, a różnica oznacza krok „do odświeżenia” (plan).

## Dlaczego
- Historia mapy ma zapisywać decyzje ludzi, a nie każdy skan kodu; 1 MB indeksu w dokumencie mapy powiększałby każdą rewizję i szkic.
- Indeks nie przechodzi przez recenzję: wiki pokazuje commit i czas skanu, a mapa pozostaje źródłem prawdy.
- Ryzyko z roadmapy: projekt to jeden dokument JSON, co przy tysiącach elementów spowalnia zapis; nie należy go dodatkowo obciążać.

## Skutki dla kodu i agentów
- Dane z repozytorium (indeks, przebiegi, zdania z dokumentów) nie trafiają do `projects.body` ani do szkiców.
- Zdania z dokumentów przypina się do kroków regułami w mapie (szkicem), a nie kopiuje do mapy.

## Granice i wyjątki
- Stan dziś: tabeli indeksu nie ma (etap W2). Rozdział mapy od innych danych istnieje dla szkiców, wyników i tabel GitHuba.
- Przyszły PostgreSQL ma mieć osobne tabele także dla elementów mapy (roadmapa, ryzyka).

## W kodzie
- `internal/store/db.go:180` tabela `projects` z dokumentem JSON
- `internal/store/db.go:181` `proposals`, `versions`, `decisions`, `results`
- `internal/store/db.go:92` `project_units` (schemat 6)
- `internal/store/units.go:39` `Units`: model z mapy albo z tabeli
