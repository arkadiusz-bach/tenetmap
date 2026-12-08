# Niewygoda: narzędzia zapisu zadań odsyłają całe zadanie z wewnętrznym claimed_assumptions

`t-niewygoda-zapis-zadania-odsyla-cale-zadanie` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, kontekst, mcp
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Zapis w zadaniu (`comment_task`, `claim_task`, `update_task`, `record_result`, `check_item`) odpowiada krótkim potwierdzeniem, a nie całym zadaniem.

**Zakres.** Odpowiedzi narzędzi zapisu zadań w `internal/mcp/mcp.go` i `internal/team/tasks.go`, opisy w `internal/mcp/spec.json`.

Dziś każde z tych narzędzi odsyła całe zadanie: opis, kryterium i wewnętrzne pole `claimed_assumptions` (rewizje założeń wokół elementu z chwili podjęcia). Dla `t-etap1b-budzet-kontekstu` odpowiedź `comment_task` ma 6,4 tys. znaków, z czego opis 2,6 tys. i `claimed_assumptions` 2,5 tys. Agent, który komentuje postęp na bieżąco, płaci za to przy każdym wpisie, a pole `claimed_assumptions` do niczego mu nie służy.

**Kierunek.** Wiersz zadania (jak w `list_work`) i to, co zapis zmienił (np. `comment_id`, nowy status, `rules_drift` przy odmowie). `claimed_assumptions` nie wychodzi przez MCP.

**Skąd.** Etap 1b (`t-etap1b-budzet-kontekstu`), pomiar odpowiedzi narzędzi na kopii danych z 7.12.2026. Etap 1b obejmował narzędzia do czytania; zapis jest poza jego zakresem.

## Acceptance criterion

Test Go: odpowiedź każdego narzędzia zapisu zadania na projekcie przykładowym ma najwyżej 2 tys. znaków i nie zawiera `claimed_assumptions`; zawiera identyfikator zadania, jego stan i to, co zapis dodał. Programy, które czytają te odpowiedzi (CLI, klient demonstracyjny, hooki), działają dalej. `go test ./...` przechodzi.

## Log

**2026-12-07 20:40 · Claude · zgodność z kodem** · created the task
