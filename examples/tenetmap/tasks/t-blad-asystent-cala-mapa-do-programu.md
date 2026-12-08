# Błąd: Asystent w panelu przekazuje programowi planującemu całą mapę z zadaniami i historią

`t-blad-asystent-cala-mapa-do-programu` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, asystent, kontekst
- Map elements: [unit:f-srv-asst-run](../map.md#unit:f-srv-asst-run)

## Description

**Cel.** Asystent w panelu działa na dużym projekcie: program planujący (Claude albo Codex) dostaje tyle mapy, ile potrzebuje do polecenia, a nie cały projekt.

**Zakres.** `internal/agents/panel.go`: przygotowanie wejścia (`get_project_map` z `full: true`, okolice linii 469) i `PlanWithCLI` (linia 333), które dokleja je w całości do instrukcji.

Wejście programu to `{"map": cały projekt, "selected", "parent_id", "previous", "prompt"}`. Cały projekt zawiera zadania z dziennikami i historię. Na projekcie Tenetmap to 1,78 mln znaków (pomiar `get_project_map` na kopii danych z 7.12.2026), czyli kilkaset tysięcy tokenów, więcej niż mieści kontekst modelu. Do tego `previous` to cały poprzedni szkic (do 350 tys. znaków).

Nie uruchamiałem Asystenta na tym projekcie, żeby tego dowieść: wniosek wynika z kodu i z rozmiaru. Do sprawdzenia przy podjęciu zadania, czy polecenie kończy się błędem, czy program dostaje obcięte wejście.

**Kierunek.** Zarys mapy (`get_project_map` bez `full`), poziom, na którym użytkownik pracuje (`get_submap` z `parent_id`), zaznaczone elementy w całości i indeks założeń; bez zadań i historii. Z poprzedniego szkicu tylko operacje.

**Skąd.** Etap 1b (`t-etap1b-budzet-kontekstu`): narzędzia do czytania mieszczą się w 30 tys. znaków, a panel prosi o całość przez `full: true`, żeby zachować dotychczasowe działanie.

## Acceptance criterion

Test Go: wejście programu planującego dla projektu przykładowego `examples/tenetmap` ma najwyżej ustalony limit znaków (do ustalenia przy podjęciu, rząd 60 tys.) i zawiera zaznaczone elementy w całości. Polecenie Asystenta na kopii projektu Tenetmap kończy się szkicem (sprawdzone w podglądzie na kopii danych). `go test ./...` przechodzi.

## Log

**2026-12-07 20:40 · Claude · zgodność z kodem** · created the task
