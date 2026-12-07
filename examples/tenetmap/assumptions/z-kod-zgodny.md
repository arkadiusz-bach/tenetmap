---
id: z-kod-zgodny
title: "System i kod są zgodne w obie strony"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
date: 2026-12-07
---

# System i kod są zgodne w obie strony

Wszystko, co jest w kodzie, ma swoje miejsce w Systemie, a każdy element Systemu ma pokrycie w kodzie albo zapisaną decyzję. Zgodność utrzymuje pętla: commit, skan, kolejki, szkic agenta i decyzja człowieka.

## Co obowiązuje
- **Cel.** Każdy plik i każde wejście kodu (trasa HTTP, narzędzie MCP, polecenie CLI, hook, tabela) należy do elementu Systemu albo jest pominięte z podanym powodem. Każdy element Systemu, który działa, ma kotwicę w kodzie, a element bez kodu jest zaplanowany albo czeka na decyzję o usunięciu.
- **Miary „wszystko opisane”**: pliki i wejścia w 100%, krok z kotwicą w każdej działającej funkcjonalności, opis potwierdzony przy znanym commicie. Funkcje pomocnicze są pokryte przez wywołania z kroków, bez osobnego kroku dla każdej.
- **Kotwice żyją w Systemie** jako ścieżka i symbol (`code: [{path, symbol}]`) na elementach i krokach, a nie w pliku `.tenetmap/bindings.yml`. Model nie trzyma numerów linii. Plik z kotwicami może powstać później jako eksport dla CI.
- **Spis kodu liczy maszyna.** Polecenie `tenetmap scan` czyta repozytorium po stronie agenta i wysyła indeks kodu do osobnej tabeli. Listę „w kodzie, brak w Systemie” tworzy skaner, a agent tylko analizuje jej wiersze. Skan wysyła treść tylko zakotwiczonych symboli.
- **Trzy kolejki na stronie „Weryfikacja z kodem”**: w kodzie, brak w Systemie; w Systemie, brak w kodzie (z listą kandydatów do usunięcia); zmienione od sprawdzenia. Pracę z kolejek agent dostaje jako zadanie-paczkę w swojej skrzynce.
- **Kto potwierdza.** Zmiana kotwicy lub opisu i werdykt „nie ma w kodzie” idą szkicem do człowieka. Podpis „opis nadal prawdziwy” składa agent bez szkicu, ze swoją nazwą i commitem. Agent nigdy nie zatwierdza własnego szkicu Systemu.
- **Stan elementu** dzieli się na stan życia (pomysł, planowane, w budowie, działa, wycofane), który zmienia się szkicem, i stan weryfikacji, który serwer liczy z indeksu kodu.
- **Wpływ zmian.** `tenetmap impact` i narzędzie MCP `get_change_impact` wskazują elementy i założenia dotknięte przez diff. Wynik zadania, które zmieniło zakotwiczony kod bez aktualizacji Systemu, jest odrzucany z listą elementów.
- **Dokumentacja z kodu.** System eksportuje się do Markdown z diagramami Mermaid, ze stemplem commita.
- Kolejność budowy wyznaczają etapy 0–6 planu „Ocena sekcji System i plan zgodności kod ↔ Tenetmap” z 7 grudnia 2026.

## Nadal odłożone
- Kontrola w CI (akcja GitHub, która dopisuje do pull requestu założenia dotknięte zmianą) najwcześniej w etapie 6, z eksportu kotwic.
- Adaptery innych platform (GitLab, Jira, Azure DevOps).
- GitHub App z webhookami.
- Pull requesty przy zadaniach działają jak dotąd, tylko do odczytu (`z-github-pr`).

## Dlaczego
Właściciel chce, żeby wszystko w kodzie było odwzorowane w Tenetmap i na odwrót, bo narzędzie ma prowadzić projektowanie, pracę agentów i automatyczną dokumentację end-to-end. Przegląd z 7 grudnia 2026 pokazał, że ręcznie pisany model rozjeżdża się z kodem: serwer nie czyta stanów `v`, `ref` ani `commit`, a odnośniki do linii starzeją się po kilkunastu commitach. Kotwice w Systemie zamiast osobnego pliku trzymają wszystko w jednym źródle prawdy (`z-zrodlo-prawdy`), a skaner zamiast agenta daje listę powtarzalną i policzalną.

## Skutki dla kodu i agentów
- Wolno budować `tenetmap scan`, tabelę indeksu kodu, kotwice `code`, kolejki, `tenetmap impact` i `get_change_impact` według planu etapów.
- Do czasu etapu 2 agent nadal wywołuje `check_change` z opisem zmiany i opisuje kod w `record_result` (`code` z `commits`, `pull_request`, `summary`).
- Serwer nie czyta repozytorium (U-srv-3, U-cli-1): skan działa w poleceniu `tenetmap` po stronie agenta.
- Agenci przychodzą po pracę sami (`z-agenci-przychodza`), każdy pisze własnym tokenem (`z-token`), a zmiany Systemu zatwierdza człowiek (`z-czlowiek-zatwierdza`).

## Granice i wyjątki
- Kotwica to ścieżka i symbol, nie numer linii. Czytniki: pliki w każdym języku, symbole i wejścia w Go, przybliżone funkcje w JS; C# i Crease dopiero w etapie 6.
- Baza aplikacji trzyma treść kodu tylko dla zakotwiczonych symboli.

## W kodzie
- `internal/store/system.go` — `UnitsToElements`, `ProposeUnits`: System w mapie i szkice modelu
- `internal/store/units.go` — `IsUnitAnchor`: kotwice zadań `unit:<adres>`
- `cmd/tenetmap/main.go` — polecenia CLI; `scan` i `impact` jeszcze nie istnieją

## Rationale

Właściciel chce pełnej zgodności kodu i Systemu w obie strony (prośba z 7 grudnia 2026). Przegląd pokazał, że ręcznie pisany model rozjeżdża się z kodem, a odroczenie z z-kod-odlozony blokowało skaner, kotwice i wpływ zmian. Rozważone i odrzucone: plik .tenetmap/bindings.yml (drugie źródło prawdy obok Systemu), lista braków tworzona przez agenta (niepowtarzalna, agent może coś pominąć albo zmyślić), agent uruchamiany przez serwer (sprzeczny z z-agenci-przychodza). Plan i dziewięć rekomendacji właściciel potwierdził 7 grudnia 2026 o 03:40 CET.
