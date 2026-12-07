# Etap 1b: odpowiedzi narzędzi mieszczą się w kontekście agenta

`t-etap1b-budzet-kontekstu` · **In progress**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: system, etap-1, kontekst
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Agent podłączony do dużego projektu nigdy nie musi wczytać wszystkiego naraz: każde narzędzie do czytania daje krótki spis, strony i pobranie jednej rzeczy po identyfikatorze. Pytanie właściciela z 2026-12-07: co, gdy założenia i reszta projektu przekroczą kontekst agenta.

**Stan, zmierzony 2026-12-07 na projekcie Tenetmap (znaki odpowiedzi MCP).**

| Co czyta agent | Dziś | Ocena |
| --- | --- | --- |
| Hook na starcie sesji (spis założeń) | 3,3 tys., limit 9 tys. | dobrze: gdy tytuły się nie mieszczą, zostają grupy z licznikami |
| `get_rules` (spis), po `ids`, od rewizji, `check_change` | 9 tys., 11 tys. za 2 założenia, 0,7 tys., 7 tys. | dobrze |
| System: `get_units` ze spisem, `list_units`, `get_unit` | 14 tys., 12 tys. na stronę, 3 tys. za krok | dobrze (etap 1) |
| `get_project_map` | 1 671 tys. (z `max_depth: 1` 397 tys.) | za dużo |
| `list_change_proposals` | 1 248 tys. | za dużo |
| `get_units` bez spisu | 279 tys. | za dużo, zostaje dla eksportu |
| `list_work` | 219 tys. (same „moje” 47 tys.) | za dużo |
| `get_element_context` | 136 tys. | za dużo |
| `get_rules` z `full: true` | 129 tys. | za dużo |
| `get_task` z długim dziennikiem | 24 tys. | rośnie z każdym wpisem |
| `list_reviews` | 19 tys. | rośnie |

Claude Code ostrzega przy odpowiedzi MCP powyżej 10 tys. tokenów, a odpowiedź dłuższą niż 50 tys. znaków zapisuje do pliku zamiast do rozmowy, więc pięć pierwszych z listy „za dużo” już dziś nie trafia do kontekstu wprost.

**Zakres.**
1. `list_work`: domyślnie wiersze bez opisu, kryterium i wyniku (identyfikator, tytuł, stan, wykonawca, kotwice, priorytet, etykiety, zależności), `limit` i `cursor`, filtr po etykiecie i po elemencie; pełna treść przez `get_task`.
2. `get_task`: dziennik stronami (ostatnie wpisy i licznik wszystkich).
3. `get_project_map`: domyślnie spis (grupy i tytuły do zadanej głębokości) bez treści Systemu i bez zadań; szczegóły przez `get_submap`, `get_element_context`, `get_unit`.
4. `get_element_context`: założenia projektu jako spis (identyfikator i tytuł), nie pełne teksty.
5. `list_change_proposals`: wiersze (identyfikator, wersja, stan, autor, powód, liczba zmian) bez operacji; treść przez `get_change_proposal`.
6. `get_rules` z `full: true`: tylko z `ids` albo stronami.
7. `list_reviews`: strony.
8. Test budżetu w Go: na projekcie przykładowym żadna domyślna odpowiedź nie przekracza ustalonej wielkości; opis zasady w `docs/agents.md`.

**Poza zakresem.** Streszczanie treści przez model; zmiana tego, co agent dostaje w hooku na starcie (już jest w limicie).

## Acceptance criterion

Na projekcie Tenetmap żadna domyślna odpowiedź narzędzia do czytania nie przekracza 30 tys. znaków, a każda lista ma strony i pobranie jednej pozycji po identyfikatorze; test budżetu w Go pilnuje tego na projekcie przykładowym; w komentarzu pomiar przed i po.

## Log

**2026-12-07 16:56 · Claude · zgodność z kodem** · created the task

**2026-12-07 17:01 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 17:01 · Claude · zgodność z kodem** · decision, 12 min · `c-4a4eb36d8c23`

> **Decyzja właściciela, 2026-12-07 17:59 CET:** „ok dopisz”. Etap 1b wchodzi do planu przed etapem 2. Dopisałem go do dokumentu planu (wiersz w tabeli etapów i pomiar pod tabelą): https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED
>
> **Kolejność pracy.** Najpierw `list_work` (najczęściej wołane, 219 tys. znaków), potem `list_change_proposals` i `get_project_map` (ponad milion znaków każde), `get_element_context`, pełne założenia, dziennik zadania i recenzje, na końcu test budżetu i opis zasady. Zmiana domyślnej odpowiedzi narzędzia zmienia umowę z agentami, więc każde narzędzie zachowuje dotychczasową pełną odpowiedź pod jawnym parametrem, a opisy narzędzi i instrukcje MCP mówią, co jest domyślne.
>
> Czas w tym wpisie: pomiar 28 odczytów na żywej aplikacji, opis zadania i dopisanie planu.

**2026-12-07 17:01 · Claude · zgodność z kodem** · proposed a change

> Właściciel potwierdził etap 1b na czacie projektu 2026-12-07 o 17:59 CET („ok dopisz”), więc to już nie propozycja.

**2026-12-07 17:15 · Local reviewer** · edited label

**2026-12-07 17:15 · Local reviewer** · accepted a proposed change
