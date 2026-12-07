---
id: z-zrodlo-prawdy
title: "Mapa jest źródłem prawdy dla założeń"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
---

# Mapa jest źródłem prawdy dla założeń

Agenci w repozytoriach projektów dostają spis wiążących założeń z mapy. Pliki dla agentów, np. AGENTS.md, odsyłają do mapy zamiast powielać założenia.

## Co obowiązuje
- Jedynym miejscem, w którym zapisuje się i zmienia założenia projektu, jest mapa w Tenetmap. Nie kod, nie README ani inne pliki `.md`. Pliki dla agentów w repozytorium projektu (`AGENTS.md`, `CLAUDE.md` itp.) mają tylko odsyłać do mapy.
- Agent dostaje założenia w czterech momentach:
  - **start sesji** (także po `/clear` i streszczeniu kontekstu): hook `SessionStart` (`POST /api/hook/session-start`) wkłada spis wiążących założeń — grupy z ID i nazwy założeń, do 9000 znaków, a na końcu krótką listę założeń, które nie obowiązują. Gdy spis jest dłuższy, hook pokazuje same grupy z liczbą założeń;
  - **przed każdym poleceniem**: hook `UserPromptSubmit` (`POST /api/hook/prompt`) po zmianie założeń daje ostrzeżenie i pełną treść zmienionych lub usuniętych założeń oraz do 4 założeń wyraźnie pasujących do polecenia (próg `min_score=1.35`, co najmniej 2 pasujące słowa, razem do 2500 znaków; `relevant=N` zmienia liczbę, `relevant=0` wyłącza). Sesja, która nie dostała spisu na starcie, dostaje go przy pierwszym poleceniu. Gdy nic się nie zmieniło i nic nie pasuje, hook nic nie dodaje;
  - **przed zmianą**: MCP `check_change` albo `GET /api/check` zwraca założenia, których może dotyczyć opisana zmiana;
  - **na żądanie**: MCP `get_rules` albo `GET /api/rules` — pełna treść wybranych założeń lub grup, wyszukiwanie, zmiany od rewizji.
- Każdy spis zaczyna się zdaniem: „Źródłem prawdy jest mapa projektu w Tenetmap, nie kod ani pliki .md. Nie zmieniaj ani nie omijaj tych założeń samodzielnie. Gdy zadanie wymaga odejścia od założenia, zatrzymaj się: zapytaj człowieka albo zaproponuj zmianę mapy przez MCP `propose_map_change`”. Tę samą zasadę powtarzają instrukcje serwera MCP.
- Agentów wiążą tylko założenia ze statusem **Obowiązuje**; propozycje i nieaktualne są wymienione osobno.
- Rewizję mapy, którą widziała każda sesja, serwer zapisuje w tabeli `hook_sessions` (usuwa ją po 30 dniach bez kontaktu). Polecenie hooka kończy się zawsze kodem 0, bo kod 2 zablokowałby polecenie użytkownika. Gdy Tenetmap nie działa, agent na starcie dostaje ostrzeżenie, żeby zapytał człowieka.

## Dlaczego
Na dużym projekcie agenci gubią ustalenia albo zmieniają je po cichu. Mapa zbiera plan, założenia i decyzje w jednym miejscu, a agent dostaje z niej wiążące zasady bez czytania całej mapy. Kopia założeń w plikach repozytorium szybko by się rozjechała z mapą i byłaby drugim źródłem, które można zmienić bez recenzji. Limit 9000 znaków wynika z hooków: Claude Code ucina tekst hooka powyżej 10 000 znaków, a Codex domyślnie przyjmuje ok. 2500 tokenów (dlatego `.codex/hooks.json` ustawia `additionalContextLimit`).

## Skutki dla kodu i agentów
- Agent przed planowaniem czyta `get_rules`, przed konkretną zmianą `check_change`, a gdy chce odejść od założenia — `propose_map_change` albo `ask_owner`. Nie dopisuje założeń do `AGENTS.md`.
- Zmiana założenia nie przechodzi bez śladu: recenzja szkicu pokazuje `rule_changes` i wymaga osobnego potwierdzenia (`/api/decision` odrzuca `approve` bez `confirm_rules: true`); `record_result` odrzuca wynik, gdy założenia zmieniły się po podjęciu zadania — agent czyta zmiany przez `get_rules` i ponawia z `rules_revision`.
- Repozytorium podłącza właściciel poleceniem `tenetmap connect`, które dopisuje hooki i serwer MCP do `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json` i `.codex/config.toml`. Pliku `AGENTS.md` nie tworzy ani nie zmienia. `tenetmap doctor` sprawdza, czy ostatnia sesja agenta dostała spis.
- Bez dostępu do Tenetmap agent może czytać eksport w `docs/export` jako kopię tylko do odczytu, która może być nieaktualna; zmian w niej nie robi.
- W interfejsie założenia widać obecnie przede wszystkim w widoku **System** → **Założenia** (System otwiera się jako pierwszy). System czyta je z tego samego dokumentu mapy (`from: "map"`), więc źródło się nie zmienia.

## Granice i wyjątki
- Spis na starcie obejmuje tylko założenia projektu, czyli zbiory „Założenia…” i ich grupy. Listy `assumptions` przy krokach agent dostaje przez `get_element_context`; chroni je recenzja i blokada wyniku, ale nie ma ich w spisie (etap B planu ma to ujednolicić).
- `check_change` porównuje rdzenie słów (BM25), nie znaczenie: synonim bez wspólnego rdzenia nie zostanie dopasowany.
- Tenetmap nie sprawdza kodu — agent może zmienić zachowanie aplikacji wbrew założeniu bez zmiany mapy (zob. założenie o odłożonych powiązaniach kodu).

## W kodzie
- `internal/hooks/hooks.go:40` — `IndexChars = 9000`, limit spisu
- `internal/hooks/hooks.go:205` — `SessionStart`, spis na starcie sesji
- `internal/hooks/hooks.go:283` — `Prompt`, hook przed poleceniem
- `internal/store/rules.go:242` — `ProjectRules`, wiążące założenia
- `internal/store/rules.go:314` — `RulesMarkdown`, tekst spisu ze zdaniem o źródle prawdy
- `internal/store/check.go:255` — `CheckChange`
- `internal/mcp/mcp.go:74` — instrukcje serwera MCP
- `internal/store/system.go:279` — `mapAssumptions`, założenia z mapy w widoku System
- `cmd/tenetmap/connect.go:463` — `tenetmap connect`
