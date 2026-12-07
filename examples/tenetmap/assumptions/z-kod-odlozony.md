---
id: z-kod-odlozony
title: "Powiązania kodu i PR są odłożone"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
---

# Powiązania kodu i PR są odłożone

Analiza wpływu zmian w kodzie i powiązania z pull requestami czekają na decyzję właściciela (etap D). Dotyczy to powiązań kodu i pull requestów z mapą i założeniami; pull requesty przy zadaniach są już zbudowane (tylko odczyt).

## Co obowiązuje
- Etap D planu („Kod i GitHub”) jest odłożony, a jego termin wybiera właściciel projektu. Odłożone są:
  - **powiązania kodu z mapą**: plik `.tenetmap/bindings.yml` w repozytorium kodu przypisujący wzorce ścieżek do ID elementów i założeń, z wersją pliku i regułą, która zadziałała;
  - **analiza lokalna**: `tenetmap impact --base main` wskazujący elementy i założenia dotknięte przez diff (ze zmianą nazwy pliku i plikami bez reguły), narzędzie MCP `get_change_impact` i filtr **Wpływ tej zmiany** na wspólnym module;
  - **kontrola w CI**: akcja GitHub dopisująca do PR komentarz z założeniami, których dotyczy zmiana — najpierw tylko informacyjnie, później może wymagać odwołania do ID założenia w opisie PR;
  - **adaptery** dla innych platform (GitLab, Jira, Azure DevOps);
  - dla trybu zespołowego: GitHub App z webhookami, weryfikacją podpisu i deduplikacją po `X-GitHub-Delivery`; wpisy w historii zadania i w skrzynce agenta, gdy pull request zostaje podpięty, scalony albo dostaje prośbę o poprawki.
- Zbudowana jest pierwsza część punktu „GitHub”: Tenetmap czyta pull requesty repozytoriów z listy w **Ustawieniach projektu** i pokazuje przy zadaniu ich stan, CI, recenzje i commity, ze znaczkiem na karcie tablicy. Pull request znajduje się po ID zadania w tytule, nazwie gałęzi albo linii `Zadanie: <ID>`/`Task: <ID>`, a w innym razie przez `link_pull_request`. Aplikacja tylko czyta (zapytania GET, co jakiś czas zamiast webhooków), a to, co mówi GitHub, nigdy nie zmienia zadania: scalony pull request niczego nie zamyka.

## Dlaczego
Główna wartość Tenetmap — agenci trzymający się założeń i człowiek kierujący ich pracą — działa bez GitHuba, więc pierwsze wydanie obejmuje etapy A, C i E. Etap D jest „bardzo duży” w planie; najpierw powstały pull requesty przy zadaniach, a reszta czeka na decyzję właściciela. Wcześniejsze lustro zadań jako issues zostało usunięte, żeby praca miała jedno źródło prawdy.

## Skutki dla kodu i agentów
- Tenetmap nie sprawdza kodu: agent może zmienić zachowanie aplikacji wbrew założeniu bez zmiany mapy. Do czasu etapu D agent sam wywołuje `check_change` z opisem zmiany i opisuje kod w `record_result` (`code` z `commits`, `pull_request`, `summary`).
- Nie należy dodawać `bindings.yml`, `tenetmap impact` ani `get_change_impact` bez decyzji właściciela.
- Widok **System** opisuje usługi, funkcje i kroki kodu (model zapisywany przez agenta `put_units`), ale nie jest automatycznie powiązany z diffem ani pull requestem (do weryfikacji).

## Granice i wyjątki
- Pull requesty przy zadaniach (`link_pull_request`, `pull_requests` w `get_task`) nie są odłożone — działają od schematu 5.
- Lista odbioru etapu D (pull request na prawdziwym repozytorium z recenzjami, wpływ kodu zgodny w CLI, MCP i interfejsie) jest otwarta.

## W kodzie
- `internal/pulls/sync.go:544` — `SyncProject`, odczyt pull requestów z GitHuba
- `internal/pulls/client.go:183` — zapytania do GitHuba wyłącznie metodą GET
- `internal/pulls/views.go:274` — `TaskPulls`, pull requesty zadania
- `cmd/tenetmap/main.go:79` — polecenia CLI: `connect`, `doctor`, `export`, `import`; brak `impact`
