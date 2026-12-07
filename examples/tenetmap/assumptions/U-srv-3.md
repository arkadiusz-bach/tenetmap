---
id: U-srv-3
title: "Serwer niczego nie uruchamia sam na repozytorium; nie widzi repozytorium."
status: accepted
level: service
element: u-srv
place: "Serwer tenetmap"
state: from the plan
source: "Plan wiki"
---

# Serwer niczego nie uruchamia sam na repozytorium; nie widzi repozytorium.

Service [Serwer tenetmap](../system/srv.md)

Serwer nie czyta repozytorium projektu i sam nie uruchamia na nim żadnej pracy. To, co ma wiedzieć o kodzie, dostaje od ludzi i agentów, którzy sami do niego przychodzą.

## Co obowiązuje
- **Agenci przychodzą do mapy; mapa nigdy nie idzie do nich** (decisions.pl.md). Serwer nie łączy się z agentem, nie budzi go, nie uruchamia agentów repozytorium. To, co czeka na agenta, dociera przez jego hooki (start sesji, przed promptem, koniec tury) i `get_inbox`.
- Jedyny agent, którego uruchamia aplikacja, to Asystent w panelu, i tylko na wiadomość właściciela. Działa w pustym katalogu tymczasowym (`tenetmap-assistant-…`), z samymi narzędziami MCP Tenetmap, bez powłoki; jego zmiany mapy czekają na zatwierdzenie.
- Plan wiki: indeks repozytorium powstaje w `tenetmap scan` na komputerze użytkownika (zob. U-cli-1); agenci utrzymują wiki przez MCP w ramach zwykłych zadań, a zaległości widzą w hooku sesji i `get_inbox`.
- GitHub serwer tylko czyta przez API (pull requesty, zapytania GET), a nie przez klon repozytorium.

## Dlaczego
- Zamknięty komputer niczego nie gubi: stan pracy jest przy zadaniu, a nie w procesie uruchomionym przez serwer.
- Rozważono i odrzucono 5 grudnia 2026: serwer uruchamiający agentów, obserwatora uruchamiającego ich u użytkownika, przycisk wysyłający zadanie do agenta i tryb solo.
- Roadmapa: Tenetmap nie zmienia repozytoriów projektów bez zgody właściciela; przygotowuje pliki i pokazuje różnicę.
- Plan wiki: kontener ma tylko wolumen z danymi; świeżość indeksu zależy od skanu, więc wiki pokazuje commit i czas skanu.

## Skutki dla kodu i agentów
- Nie dodawaj do serwera zadań w tle, które klonują, budują albo skanują repozytorium, ani wywołań agentów poza Asystentem.
- Informacje z kodu (np. `v: kod` z `ref` w modelu usług) wnosi agent przez MCP (`put_units`, `propose_map_change`).

## Granice i wyjątki
- Stan dziś: serwer w kontenerze nie ma repozytorium. Wyjątek w kodzie: przycisk eksportu (`/api/project/export/repository`) szuka checkoutu repozytorium projektu w `TENETMAP_REPOS` albo obok własnego checkoutu serwera uruchomionego ze źródeł i zapisuje tam `docs/export`. W kontenerze tych katalogów nie ma, więc przeglądarka pobiera eksport.
- `tenetmap scan` i indeks jeszcze nie istnieją (etap W2 planu wiki).
- Asystent i logowanie Codex to procesy uruchamiane przez serwer, ale nie na repozytorium.

## W kodzie
- `internal/agents/assistant.go:525` katalog tymczasowy Asystenta; `:375` `drive` uruchamia program w tym katalogu
- `internal/agents/panel.go:345` katalog tymczasowy przy szkicu z panelu
- `internal/repoexport/write.go:116` `SearchRoots`: `TENETMAP_REPOS` albo katalog obok checkoutu serwera
- `internal/repoexport/write.go:187` `SaveToRepository`: zapis eksportu do checkoutu, gdy jest
- `internal/server/server.go:984` ścieżka przycisku eksportu
- `internal/hooks/hooks.go:205` `SessionStart`: agent sam pyta serwer
