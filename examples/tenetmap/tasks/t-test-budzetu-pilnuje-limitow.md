# Test budżetu pilnuje limitów, a nie dzisiejszych rozmiarów projektu przykładowego

`t-test-budzetu-pilnuje-limitow` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: testy, kontekst, mcp, przegląd
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Zepsucie dowolnego limitu odpowiedzi narzędzia do czytania powoduje błąd testu. Dziś `TestReadToolsAnswerWithinAnAgentsContext` sprawdza tylko rozmiar odpowiedzi na projekcie przykładowym, więc lista krótsza niż strona przechodzi także bez limitu.

**Zakres.** `internal/mcp/budget_test.go` i testy stron w `internal/store`, `internal/team`, `internal/mcp`.

**Co widać dziś.** Recenzent zepsuł po kolei 27 limitów (skrypt `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/skrypty/mutacje.py`, wynik `logs/mutacje.log`): 8 wykrył sam test budżetu, 8 tylko inne testy, **11 nie wykrył żaden test**: strony zarysu `get_project_map`, obie listy `check_change`, strony `list_change_proposals`, pytania w `get_element_context`, strony `list_reviews`, `list_mentions`, `get_inbox`, `list_questions`, `list_project_diagrams` i `list_projects`. Do tego:
- pętla `earlier_cursor` (`budget_test.go:218-222`) na przykładzie nie wykonuje się ani razu, bo żaden z 129 dzienników nie przekracza strony;
- `list_mentions` i `get_inbox` odpowiadają pustą listą, bo aktor testu nie ma wzmianek;
- test nie sprawdza powtórzeń ani kolejności wierszy na stronach;
- narzędzie do czytania bez adnotacji `readOnlyHint` ominęłoby warunek z wiersza 254 (z czytania kodu);
- test wydłuża `go test ./...` około 3,5 raza (10,1 s przed, 35,9 s po) i rośnie mniej więcej z kwadratem wielkości przykładu.

**Kierunek.** Warianty budowane w teście obok projektu przykładowego: długi dziennik, wzmianki dla aktora testu, 150 szkiców, wiele recenzji, węzeł z 400 krawędziami, usługa z wieloma założeniami. Koszt: do decyzji przy podjęciu, np. pełny przebieg przez wszystkie identyfikatory jako osobny krok, a w zwykłym przebiegu próbka.

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Ustalenia 4, 9 i 10.

## Acceptance criterion

Każda z 11 celowych usterek z przeglądu powoduje błąd co najmniej jednego testu repozytorium (przebieg skryptem mutacji zapisany w komentarzu). Pętla `earlier_cursor` w teście budżetu wykonuje się; `list_mentions` i `get_inbox` mają w teście wiersze; test sprawdza, że strony każdej listy dają każdy wiersz dokładnie raz. Czas `go test ./...` jest zmierzony przed i po, a decyzja o koszcie zapisana. `go test ./...` przechodzi.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task
