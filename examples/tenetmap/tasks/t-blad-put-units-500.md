# put_units przez MCP zawsze kończy się błędem 500

`t-blad-put-units-500` · **In progress**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: bug, system
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Agent może zapisać model Systemu przez MCP `put_units`: dziś każde wywołanie kończy się odpowiedzią HTTP 500 „Server error. The details are in the terminal.”, więc etapy planu zgodności kod ↔ System (zapis modelu po analizie kodu) nie działają dla agentów.

**Przyczyna.** `CheckArguments` (internal/mcp/mcp.go) sprawdza argument `units`, którego schemat to sam `{"type": "object"}`, i robi `schema.Value("required").([]any)` bez sprawdzenia, czy pole istnieje: panika przy rzutowaniu nil, którą serwer zamienia na 500. Dotyczy tylko `put_units.units` (jedyny obiekt bez `properties` w spec.json).

**Jak sprawdzone.** Test Go wywołujący `tools/call put_units` z modelem panikuje w `CheckArguments`; na żywym serwerze 8765 (7 grudnia 2026) wywołanie z `units` i dodatkowym nieznanym argumentem dało 500 zamiast „unknown property”, więc żaden zapis nie mógł nastąpić.

**Zakres.** `CheckArguments`: obiekt bez `properties` przyjmuje dowolne pola, brak `required` znaczy brak wymaganych, tablica bez `items` przyjmuje dowolne elementy. Test jednostkowy `CheckArguments` i test MCP `put_units` od żądania do szkicu.

## Acceptance criterion

Test MCP: `put_units` z modelem przez `tools/call` tworzy szkic (bez paniki); test `CheckArguments` dla obiektu bez properties i tablicy bez items; wszystkie testy Go przechodzą.

## Log

**2026-12-07 12:53 · Claude · zgodność z kodem** · created the task

**2026-12-07 12:53 · Claude · zgodność z kodem** · claimed the task
