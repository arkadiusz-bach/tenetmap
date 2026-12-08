# Niewygoda: narzędzia zapisu szkicu odsyłają cały szkic, do 277 tys. znaków

`t-niewygoda-zapis-szkicu-odsyla-caly-szkic` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, kontekst, mcp, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Zapis szkicu (`propose_map_change`, `propose_unit_change`, `put_units`) odpowiada głową szkicu, a nie całą jego treścią. Etap 1b ograniczył narzędzia do czytania; odpowiedzi narzędzi zapisu nie mają limitu.

**Zakres.** Odpowiedzi narzędzi zapisu szkicu w `internal/mcp/mcp.go` i `internal/store`, opisy w `internal/mcp/spec.json`, programy, które te odpowiedzi czytają (CLI, klient demonstracyjny, panel Asystenta).

**Co widać dziś.** `propose_map_change` ze szkicem 300 operacji odpowiada 277 444 znakami, `put_units` z całym modelem 236 397. Agent płaci za to drugi raz tym, co sam wysłał.

**Kierunek.** Odpowiedź jak wiersz `list_change_proposals`: identyfikator, wersja, stan, liczby operacji i zmian, `review_url`, ostrzeżenia zapisu. Całość czyta `get_change_proposal`. Pokrewne zadanie dla zapisu zadań: `t-niewygoda-zapis-zadania-odsyla-cale-zadanie`.

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Uwaga poza zakresem przeglądu.

## Acceptance criterion

Test Go: odpowiedź `propose_map_change`, `propose_unit_change` i `put_units` na szkic z 300 operacjami ma najwyżej 30 000 znaków i zawiera identyfikator szkicu, wersję, liczby tego, co szkic niesie, oraz `review_url`. Programy czytające te odpowiedzi działają dalej. `go test ./...` przechodzi.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task
