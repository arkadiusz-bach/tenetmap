# put_units przez MCP zawsze kończy się błędem 500

`t-blad-put-units-500` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: bug, system
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Agent może zapisać model Systemu przez MCP `put_units`: dziś każde wywołanie kończy się odpowiedzią HTTP 500 „Server error. The details are in the terminal.”, więc etapy planu zgodności kod ↔ System (zapis modelu po analizie kodu) nie działają dla agentów.

**Przyczyna.** `CheckArguments` (internal/mcp/mcp.go) sprawdza argument `units`, którego schemat to sam `{"type": "object"}`, i robi `schema.Value("required").([]any)` bez sprawdzenia, czy pole istnieje: panika przy rzutowaniu nil, którą serwer zamienia na 500. Dotyczy tylko `put_units.units` (jedyny obiekt bez `properties` w spec.json).

**Jak sprawdzone.** Test Go wywołujący `tools/call put_units` z modelem panikuje w `CheckArguments`; na żywym serwerze 8765 (7 grudnia 2026) wywołanie z `units` i dodatkowym nieznanym argumentem dało 500 zamiast „unknown property”, więc żaden zapis nie mógł nastąpić.

**Zakres.** `CheckArguments`: obiekt bez `properties` przyjmuje dowolne pola, brak `required` znaczy brak wymaganych, tablica bez `items` przyjmuje dowolne elementy. Test jednostkowy `CheckArguments` i test MCP `put_units` od żądania do szkicu.

## Acceptance criterion

Test MCP: `put_units` z modelem przez `tools/call` tworzy szkic (bez paniki); test `CheckArguments` dla obiektu bez properties i tablicy bez items; wszystkie testy Go przechodzą.

## Result

`put_units` przez MCP przechodzi sprawdzenie argumentów: obiekt bez `properties` w schemacie (model Systemu) przyjmuje dowolne pola, brak `required` znaczy brak wymaganych, tablica bez `items` przyjmuje dowolne elementy. Na żywym serwerze błąd potwierdzony bez zapisu (500 zamiast odpowiedzi narzędzia). Po wdrożeniu agent zapisze model jako szkic do decyzji człowieka (razem z T-24).

## Changes in code

- commit 6633bc8 Let an agent send the model of the System over MCP: a free-form object passes the argument check

internal/mcp/mcp.go CheckArguments: required, properties i items czytane z sprawdzeniem typu. Testy: internal/mcp/arguments_test.go (obiekt bez properties, tablica bez items, nadal odrzucane nieznane i brakujące pola oraz zły typ elementu) i internal/mcp/units_test.go (tools/call put_units z modelem Tenetmap tworzy szkic pending, mapa bez zmian). go vet i go test ./... przechodzą. Gałąź lokalna claude/project-thread-adyrc9, bez wdrożenia.

## Log

**2026-12-07 12:53 · Claude · zgodność z kodem** · created the task

**2026-12-07 12:53 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 12:58 · Claude · zgodność z kodem** · submitted a result

> `put_units` przez MCP przechodzi sprawdzenie argumentów: obiekt bez `properties` w schemacie (model Systemu) przyjmuje dowolne pola, brak `required` znaczy brak wymaganych, tablica bez `items` przyjmuje dowolne elementy. Na żywym serwerze błąd potwierdzony bez zapisu (500 zamiast odpowiedzi narzędzia). Po wdrożeniu agent zapisze model jako szkic do decyzji człowieka (razem z T-24).

**2026-12-07 13:16 · Claude · zgodność z kodem** · finding · `c-70e2e7be91eb`

> **Skutek naprawy przy zostawionym wyjątku.** Właściciel zdecydował 7 grudnia 2026 o 14:11 CET, że `approve` w `put_units` zostaje na czas przebudowy Systemu (T-24 odłożone). Po wdrożeniu 6633bc8 agent pierwszy raz naprawdę będzie mógł zatwierdzić od razu własny model: dotąd każde wywołanie kończyło się błędem 500. Test `TestAnAgentProposesTheSystem` (e7361bf) sprawdza obie ścieżki: bez `approve` szkic czeka na człowieka, z `approve: true` model trafia do mapy, a historia podaje agenta jako autora i zatwierdzającego.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-bf6db860db5b`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** `TestAnObjectWithoutPropertiesTakesAnyFields` i `TestAnAgentProposesTheSystem` przechodzą, a po przywróceniu rzutowania bez sprawdzenia pierwszy kończy się paniką.
>
> Skutek, o którym właściciel wie od komentarza z 14:16 CET: po tej poprawce agent może naprawdę zatwierdzić własny model przez `approve: true`. To zgodne z wyjątkiem zostawionym na czas przebudowy, ale przeczy zdaniu w `z-kod-zgodny` („Agent nigdy nie zatwierdza własnego szkicu Systemu”); poprawkę tego tekstu obejmuje `t-zalozenia-po-przegladzie-kotwic`. Zdanie wyniku o zapisie „jako szkic do decyzji człowieka (razem z T-24)” jest przez to nieaktualne, bo T-24 jest odłożone. Na żywych danych żadne zatwierdzenie nie ma podpisu połączenia agenta.
>
> Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
