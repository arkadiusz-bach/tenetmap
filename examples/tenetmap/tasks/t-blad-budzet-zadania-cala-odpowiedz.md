# Błąd: limit `get_task` i `get_review_brief` nie liczy dryfu założeń, kotwic, pull requestów, szkiców ani instrukcji recenzji

`t-blad-budzet-zadania-cala-odpowiedz` · **In progress**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, kontekst, mcp, przegląd
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Domyślna odpowiedź `get_task` i `get_review_brief` mieści się w 30 000 znaków także wtedy, gdy zadanie ma długi dziennik, wiele wierszy `rules_drift`, pull requesty i szkice. Dziś limit obejmuje tylko zadanie i dziennik.

**Zakres.** `internal/team/tasks.go` (budżet dziennika: 24 000 minus zadanie, wiersze 1279–1324), `internal/mcp/mcp.go` (pull requesty i szkice dopisywane po przycięciu, wiersze 423–439), `internal/review/review.go` (etap z instrukcją, 1 631 znaków, wiersze 189–197), opisy w `internal/mcp/spec.json`, test budżetu.

**Co widać dziś.** Na projekcie przykładowym zadanie `t-backend-go` (w toku, 21 wpisów, dryf 39 wierszy = 4 521 znaków) ma `get_task` 20 729 i `get_review_brief` 22 413 znaków. Po czterech wpisach dziennika po około 2 000 znaków jest 28 769 i **30 453**. Żadna pojedyncza rzecz nie jest tu duża. Taki sam dryf mają dziś trzy zadania w toku i rośnie on z każdym zmienionym założeniem; po poprawce blokady wyniku (`t-blad-blokada-wyniku-przeniesienia-i-kotwice`) lista dryfu ma też wpisy elementów, które wyszły ze zbioru albo do niego weszły.

**Kierunek.** Dziennik dostaje to, co zostaje po całej reszcie odpowiedzi, a nie po samym zadaniu. Listy boczne (`rules_drift`, `anchors`, `pull_requests`, `drafts`) mają własny limit z licznikiem `<lista>_total` i wskazaniem, skąd wziąć resztę (`get_rules` z `ids` albo `since_revision`, `list_change_proposals`). Opis `get_review_brief` mówi, że odpowiedź niesie koniec dziennika, a wcześniejsze wpisy daje `get_task` z `earlier_cursor` (dziś mówi „the task with its history”, a argumentu nie przyjmuje).

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Ustalenia 1 i 7.

## Acceptance criterion

Test Go: zadanie z dziennikiem dłuższym niż strona, 60 wierszami `rules_drift` i 20 pull requestami daje `get_task` i `get_review_brief` do 30 000 znaków; każda przycięta lista podaje liczbę wszystkich wierszy i wywołanie, które daje resztę; wpisy dziennika nadal da się przeczytać wszystkie przez `earlier_cursor`. Próba `TestPrzeglad4_BriefZDlugimDziennikiemIDryfem` przechodzi. Opis `get_review_brief` zgadza się z odpowiedzią. `go test ./...` przechodzi.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task

**2026-12-08 00:07 · Claude · zgodność z kodem** · claimed the task
