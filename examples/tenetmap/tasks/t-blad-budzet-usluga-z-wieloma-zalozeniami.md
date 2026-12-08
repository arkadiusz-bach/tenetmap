# Błąd: usługa z dziewięcioma założeniami przekracza limit w `get_element_context`, z dziesięcioma na stronie `get_submap`

`t-blad-budzet-usluga-z-wieloma-zalozeniami` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, kontekst, mcp, przegląd
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Odczyt usługi Systemu z wieloma założeniami mieści się w 30 000 znaków. Dziś usługa Serwer (`u-srv`) ma 5 założeń i 15 879 znaków; `get_element_context` daje 22 126.

**Zakres.** `internal/store/mapread.go` (listy wokół elementu mają dolną granicę 2 000 znaków, wiersze 266 i 370; strona `get_submap`), `internal/mcp/mcp.go:409` (pytanie dopisywane do odpowiedzi), opisy narzędzi, `docs/agents.md` z wersją polską, test budżetu.

**Co widać dziś.** Założenia dopisywane po około 3 000 znaków:

| Założeń | Element | `get_element_context` | Strona `get_submap system` |
|---|---|---|---|
| 8 | 25 505 | 27 779 | 25 747 |
| 9 | 28 230 | **30 543** | 28 472 |
| 10 | 30 747 | 33 100 | **30 989** |

`get_unit u-srv` zostaje mały (7 518 znaków przy 9 założeniach), bo daje wiersz na założenie.

**Do rozstrzygnięcia przy podjęciu.** Zasada etapu 1b mówi, że jedna rzecz przychodzi w całości, żeby to, co agent przeczytał, mogło wrócić w zmianie. Element Systemu zmienia się jednak przez `propose_unit_change` pod adresem, a nie przez odesłanie całego węzła. Proponowany kierunek: dla elementu Systemu `get_element_context` i `get_submap` dają założenia jako wiersze (identyfikator, tytuł, stan), a tekst jednego założenia daje `get_unit` pod adresem `u-<usługa>/<id>`; zwykły element mapy zostaje w całości. Zmienia to zdanie dokumentacji o rzeczy w całości, nie założenie projektu.

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Ustalenie 2.

## Acceptance criterion

Test budżetu przechodzi na wariancie projektu przykładowego, w którym usługa Serwer ma 20 założeń z opisami po około 3 000 znaków: `get_element_context` i każda strona `get_submap` mają najwyżej 30 000 znaków, a każde założenie da się przeczytać w całości wywołaniem, które wskazuje odpowiedź. Próba `TestPrzeglad4_UslugaZKolejnymiZalozeniami` przechodzi. Dokumentacja (EN i PL) mówi to samo co kod. `go test ./...` przechodzi.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task
