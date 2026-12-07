---
id: z-na-starcie
title: "Agent dostaje założenia na starcie sesji"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
---

# Agent dostaje założenia na starcie sesji

Spis wiążących założeń na starcie, a zmiany i pasujące założenia przed każdym poleceniem.

## Co obowiązuje

- **Start sesji** (także po `/clear` i streszczeniu kontekstu): hook `SessionStart`, czyli `POST /api/hook/session-start`. Agent dostaje spis wiążących założeń: grupy z ID i nazwy założeń, do 9000 znaków, a na końcu krótką listę założeń, które nie obowiązują (propozycje, nieaktualne z następcą). Gdy spis jest dłuższy, hook pokazuje streszczenie i odsyła do `get_rules` z `ids` albo `query`. Z tokenem agenta dochodzi jego skrzynka.
- **Przed każdym poleceniem**: hook `UserPromptSubmit`, czyli `POST /api/hook/prompt`. Po zmianie założeń od rewizji, którą widziała sesja: ostrzeżenie i pełna treść zmienionych lub usuniętych założeń. Do tego do 4 założeń, które wyraźnie pasują do polecenia, z fragmentami treści (`check_change` na pierwszych 1500 znakach polecenia, próg `min_score=1.35` i co najmniej 2 pasujące słowa, razem do 2500 znaków). Polecenie niezwiązane, np. „Zrefaktoruj HttpClient”, nie dostaje nic. Parametr `relevant=N` (0–30) w adresie hooka zmienia liczbę podpowiedzi, `relevant=0` je wyłącza. Sesja, która nie dostała spisu na starcie, dostaje go przy pierwszym poleceniu z uwagą, żeby sprawdziła dotychczasowy plan. Gdy nic się nie zmieniło i nic nie pasuje, hook nic nie dodaje.
- **Przed zmianą**: `check_change` albo `GET /api/check` zwraca założenia, których może dotyczyć opisana zmiana, od najlepiej pasujących (`reason`: `element`, `id` albo `text`; domyślnie 8, najwyżej 30).
- **Na żądanie**: `get_rules` albo `GET /api/rules`: bez filtrów zwięzły indeks, `ids` pełna treść założeń lub grup, `query` wyszukiwanie, `full` pełna treść, `since_revision` tylko zmienione po rewizji N i lista usuniętych; HTTP także `format=md` i `limit`. Odpowiedzi HTTP mają nagłówki `X-Tenetmap-Revision` i `X-Tenetmap-Count`.
- Rewizję, którą widziała każda sesja, serwer zapisuje w tabeli `hook_sessions` i usuwa po 30 dniach bez kontaktu. Ten zapis nie zmienia mapy i nie odświeża widoków. Polecenie hooka zawsze kończy się kodem 0, bo kod 2 zablokowałby polecenie użytkownika. Gdy Tenetmap nie odpowiada, agent na starcie dostaje ostrzeżenie, żeby poprosił człowieka o uruchomienie mapy albo zgodę na pracę bez niej.

## Dlaczego

Mapa jest źródłem prawdy dla założeń projektu, a zmiana założenia nie może przejść niezauważona. Pliki dla agentów, np. `AGENTS.md`, odsyłają do mapy zamiast powielać założenia. Limit 9000 znaków wynika z hooków: Claude Code ucina tekst hooka powyżej 10 000 znaków i zostawia początek, a Codex domyślnie przyjmuje ok. 2500 tokenów, dlatego `.codex/hooks.json` ustawia `additionalContextLimit`. Wyższy próg przy poleceniu sprawia, że niezwiązane polecenia przechodzą bez dopisków.

## Skutki dla kodu i agentów

- Hooki instaluje `tenetmap connect`, a `tenetmap doctor` sprawdza, czy agent łączył się z MCP i czy jego ostatnia sesja dostała spis.
- `record_result` odrzuca wynik, gdy po podjęciu zadania zmieniły się założenia projektu albo elementów, do których przypięto zadanie. Agent czyta zmiany przez `get_rules`, sprawdza wynik i ponawia zgłoszenie z `rules_revision` równym bieżącej rewizji. Gdy założenie zmieni się po podjęciu pracy, zadanie dostaje znacznik **Do ponownego sprawdzenia**, a `get_task` zwraca zmiany w `rules_drift`.
- Zmianą założenia jest zmiana nazwy, typu, opisu, treści założeń, statusu, następcy, uzasadnienia albo daty decyzji, a także wejście do zbioru założeń lub wyjście z niego. Przesunięcie karty, etykiety i przeniesienie w obrębie zbioru nie są zmianą.

## Granice i wyjątki

- Spis obejmuje założenia projektu, czyli zbiory „Założenia…”. Listy `assumptions` przy krokach agent dostaje przez `get_element_context`; chroni je recenzja i blokada wyniku zadania.
- Wiążą tylko założenia `accepted`; `proposed` i `superseded` są w spisie osobno jako nieobowiązujące.
- `check_change` porównuje rdzenie słów metodą BM25 (nazwa waży trzy razy więcej), nie znaczenie: synonim bez wspólnego rdzenia nie zostanie dopasowany, a wynik może wskazać założenie podobne tylko słownie.
- Codex wczytuje hooki tylko w zaufanym projekcie i po zatwierdzeniu w `/hooks`; każda zmiana pliku hooków wymaga ponownego zatwierdzenia.

## W kodzie

- `internal/hooks/hooks.go:40` — limity: 9000 znaków, 4 podpowiedzi, próg 1.35, 30 dni
- `internal/hooks/hooks.go:205` — `SessionStart`
- `internal/hooks/hooks.go:283` — `Prompt`: zmiany od rewizji sesji i pasujące założenia
- `internal/hooks/hooks.go:156` — `remember`, tabela `hook_sessions`
- `internal/store/rules.go:242` — `ProjectRules`
- `internal/store/rules.go:314` — `RulesMarkdown`, skracanie spisu
- `internal/store/check.go:255` — `CheckChange`
- `internal/store/tasks.go:776` — `RecordResult`, blokada przy zmianie założeń
- `internal/store/rules.go:641` — `TaskDrift`
- `cmd/tenetmap/connect.go:53` — `hookCommand`, polecenie `curl` kończone `exit 0`
