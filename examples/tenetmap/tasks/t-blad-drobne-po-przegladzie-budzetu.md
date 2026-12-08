# Drobne po przeglądzie etapu 1b: `review_url` w stronie listy szkiców, kursor przy zmieniającej się liście, zdania dokumentacji

`t-blad-drobne-po-przegladzie-budzetu` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, kontekst, mcp, przegląd
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Trzy drobne niezgodności etapu 1b znikają.

**Zakres i stan dziś.**
1. `list_change_proposals` dopisuje `review_url` do wierszy po przycięciu strony (`internal/mcp/mcp.go:561-564`). 150 małych szkiców: domyślnie 22 363 znaki (50 wierszy), z `limit: 100` albo `200` jest **30 837** (69 wierszy, w tym 6 831 znaków adresów).
2. Kursor to numer wiersza (`internal/store/budget.go:44-50, 61`). Gdy lista zmieni się między stronami, wiersze się przesuwają: po podjęciu zadania z pierwszej strony `list_work` zadanie `t-niewygoda-testy-js-poza-obrazem` nie przychodzi wcale, a `t-c1-panel` dwa razy. Kursor z innej listy albo z innymi filtrami przechodzi bez błędu. Dziennik zadania jest odporny, bo wpisy tylko dochodzą.
3. `docs/agents.md` i `docs/agents.pl.md`, rozdział o odpowiedziach w kontekście agenta: wiersz 58 („however large the project is”) jest za mocny; 63 wymienia `get_change_proposal` wśród narzędzi dających rzecz w całości, a 78 mówi o stronie operacji; 65 obiecuje, że opis narzędzia wskaże listę ze stronami, a nie ma jej dla `neighbors` i `edges` w `get_element_context` ani dla list `check_change`; 80 zalicza `list_work` do odpowiedzi bez limitu, a `full: true` daje tam strony całych zadań.

**Kierunek.** `review_url` liczony w wierszu przed cięciem strony. Kursor niesie znacznik stanu listy (np. rewizję projektu albo identyfikator ostatniego wiersza) i albo trzyma kolejność, albo mówi, że lista się zmieniła i trzeba zacząć od początku. Zdania dokumentacji według kodu.

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Ustalenia 5, 6 i 8.

## Acceptance criterion

Test Go: 150 szkiców z `limit: 200` daje `list_change_proposals` do 30 000 znaków (próba `TestPrzeglad4_ListaSzkicowZLimitem` przechodzi). Test Go: przejście przez strony `list_work` z podjęciem zadania między stronami daje każde zadanie dokładnie raz albo jasną informację, że lista się zmieniła (próba `TestPrzeglad4_ListaZmieniaSieMiedzyStronami` przechodzi albo jej oczekiwanie jest zastąpione wybranym zachowaniem). Cztery wskazane zdania dokumentacji, EN i PL, zgadzają się z kodem. `go test ./...` przechodzi.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 22:43 · Claude · zgodność z kodem** · finding · `c-89a13cc30210`

> **Dopisek (7.12.2026).** `get_rules` z `ids`, które wymieniają dwa elementy tej samej usługi (np. `k-hdr-start-1` i `k-hdr-prompt-3`), podaje w `system` wiersz usługi `u-srv` dwa razy, raz na każdy element (`internal/store/rules.go`, `placed` zbiera `systemAssumptions` każdego identyfikatora bez sprawdzania powtórzeń). Przy dziesięciu krokach jednej usługi to dziesięć kopii jej założeń, około 1,5 tys. znaków każda. Do zakresu: każdy wiersz `system` raz. Kryterium: test Go, w którym `get_rules` z dwoma krokami jednej usługi podaje usługę raz.
