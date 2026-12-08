# Błąd: nowa wersja szkicu odesłana z pierwszej strony odczytu po cichu usuwa pozostałe operacje

`t-blad-nowa-wersja-szkicu-z-pierwszej-strony` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, kontekst, mcp, przegląd
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Agent, który poprawia szkic, nie skraca go przez przypadek. Od etapu 1b domyślne `get_change_proposal` daje stronę operacji, a nowa wersja szkicu (`propose_map_change` albo `propose_unit_change` z `proposal_id` i `expected_version`) zastępuje całą listę. Serwer niczego tu nie sprawdza.

**Zakres.** `internal/store/draftread.go` (strona operacji, wiersze 299–307), zapis nowej wersji szkicu w `internal/store`, opisy `get_change_proposal`, `propose_map_change`, `propose_unit_change` w `internal/mcp/spec.json`.

**Co widać dziś.**
- Szkic z 300 operacjami: domyślny odczyt daje 36 (24 109 znaków, `next_cursor` 36). Odesłanie ich jako nowej wersji zostaje przyjęte jako wersja 2; szkic ma 36 operacji, bez ostrzeżenia.
- `propose_unit_change`, 60 małych operacji: odczyt daje 50, bo strona ma domyślnie 50 wierszy, choć wszystkie zajęłyby 13 366 znaków. Wersja 2 ma 50.
- Na żywym projekcie trzy szkice oczekujące mieszczą się dziś na jednej stronie; trzy zatwierdzone już nie (strona daje 2 z 7, 3 z 43 i 1 ze 181 operacji).

**Kierunek (do wyboru przy podjęciu, z zapisaną decyzją).** Nowa wersja ma prawo być krótsza, więc sama liczba operacji nie wystarcza do odmowy. Możliwości: odpowiedź zapisu podaje liczbę operacji starej i nowej wersji z uwagą, gdy ubyło; odczyt z `next_cursor` niesie notę, że nowa wersja wymaga wszystkich stron; nowa wersja, w której ubywa operacji, wymaga jawnego potwierdzenia liczby. Strona operacji małego szkicu nie powinna kończyć się na 50 wierszach, gdy całość mieści się w budżecie.

**Skąd.** Czwarty niezależny przegląd etapu 1b (`t-etap1b-budzet-kontekstu`, stan `acce57c`), 7.12.2026. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/proby/przeglad4_test.go` (plik kopiuje się do `internal/mcp/` i uruchamia `go test ./internal/mcp -run Przeglad4 -count=1 -v`). Odtworzone przez wykonawcę etapu tego samego dnia, liczby zgodne co do znaku. Ustalenie 3; pułapkę wprowadził etap 1b, wcześniej odczyt dawał całość.

## Acceptance criterion

Test Go: szkic z 300 operacjami; odesłanie pierwszej strony domyślnego `get_change_proposal` jako nowej wersji jest odrzucone albo odpowiedź podaje liczbę operacji starej i nowej wersji z wyraźną uwagą, a odczyt z `next_cursor` ma notę, że nowa wersja wymaga wszystkich stron. To samo dla `propose_unit_change` z 60 małymi operacjami. Celowo krótsza nowa wersja nadal jest możliwa. Próba `TestPrzeglad4_NowaWersjaSzkicuZPierwszejStrony` przechodzi albo jej oczekiwanie jest zastąpione wybranym zachowaniem, opisanym w komentarzu. `go test ./...` przechodzi.

## Result

**Wynik.** Nowa wersja szkicu, która nie wymienia już elementów zmienianych przez poprzednią wersję, jest odrzucana z listą tych elementów. Krótszą wersję celowo wysyła się z `confirm_dropped: true`. Operacje szkicu przychodzą w `get_change_proposal` w całości, gdy mieszczą się w odpowiedzi, a strona z `next_cursor` niesie `note`, że nowa wersja wymaga każdej strony. Decyzja i jej granice są w komentarzu wyżej.

**Kryterium, punkt po punkcie.**
- Szkic z 300 operacjami: domyślny odczyt daje część operacji, `total` 300, `next_cursor` i `note`. Pierwsza strona odesłana jako nowa wersja jest odrzucona: komunikat podaje liczbę pominiętych elementów, pierwsze pięć identyfikatorów i `confirm_dropped`, a szkic zostaje w wersji 1 z 300 operacjami. Pierwsza strona z operacjami dopisanymi do dawnej liczby też jest odrzucona. Testy: `TestANewVersionWrittenFromOnePageOfADraftIsRefused` (`internal/store/draftversion_test.go`) i `TestAnAgentSendsANewVersionOfALongDraft` (`internal/mcp/drafts_test.go`, przez narzędzia MCP).
- `propose_unit_change` z 60 małymi operacjami: wszystkie 60 w jednej odpowiedzi, bez `next_cursor` i bez noty. Strona 50 (z `limit`) ma notę, a wersja z tych 50 operacji jest odrzucona z adresami dziesięciu pominiętych. Test `TestANewVersionOfAChangeOfElementsNamesWhatItLeavesOut` i ten sam test MCP.
- Celowo krótsza wersja przechodzi z `confirm_dropped: true` w obu narzędziach (oba testy).
- Próba recenzenta `TestPrzeglad4_NowaWersjaSzkicuZPierwszejStrony` w dawnej postaci zatrzymuje się na odmowie serwera, bo jej pomocnik kończy test na każdym błędzie narzędzia. Jej miejsce zajął `TestAnAgentSendsANewVersionOfALongDraft` z wybranym zachowaniem, opisanym w komentarzu testu.
- `go build ./...`, `go vet ./...` i `go test -count=1 ./...` przechodzą (19 pakietów); testy interfejsu: 108 przechodzi, 1 pominięty.

**Sprawdzone ponadto.**
- 34 celowe usterki w nowym kodzie (odmowa, strona operacji, nota, przekazanie `confirm_dropped` przez MCP, panel asystenta, opisy narzędzi): wszystkie łapane przez testy repozytorium. Pierwszy przebieg złapał 31 z 34. Do dwóch dopisałem przypadki testowe. Trzecia (panel potwierdza także przy nowym szkicu) nie zmienia niczego, co da się zaobserwować, więc wypadła z listy, a doszła jedna dla założenia usługi usuwanej razem z usługą.
- Przebieg przez MCP na prywatnym serwerze z projektem przykładowym: 300 operacji daje stronę 37 z notą, odmowę z 263 elementami, 6 stron zgodnych z wysłanymi operacjami, wersję 2 po zmianie jednej operacji i wersję 3 po `confirm_dropped`. 60 operacji na elementach przychodzi w całości, 50 z nich jest odrzucone z dziesięcioma adresami, a z `confirm_dropped` przechodzi.
- Zapisy zgodności (`testdata/expected.txt` pakietów mcp i server) zmieniły się tylko w zamierzonych miejscach: opisy trzech narzędzi, nowy argument i dwa nowe teksty po polsku.
- Dokumentacja: `docs/agents.md`, `docs/agents.pl.md`, `README.md`, `README.pl.md`.

**Na żywym serwerze.** Drugi wątek scalił commit z lokalnym main i wdrożył go na 8765 (8.12.2026 około 00:47 CET). Sprawdziłem to odczytem: oba narzędzia deklarują `confirm_dropped`, a z 30 szkiców projektu 27 przychodzi z operacjami w całości i 3 zatwierdzone (7, 43 i 181 operacji) w stronach z notą. Na żywym serwerze niczego nie zapisywałem na próbę.

**Granice.**
1. Trasy przeglądarki właściciela nie są pytane o potwierdzenie.
2. Panel asystenta zawsze potwierdza, więc jego nowa wersja może pominąć elementy bez odmowy; właściciel widzi to w recenzji szkicu.
3. Odmowa wymienia pierwsze pięć pominiętych elementów i ich liczbę; pełną listę daje porównanie własnych operacji z odczytem szkicu.
4. Agent, który wysyła nową wersję bez czytania starej (pisze operacje od zera), dostanie odmowę, gdy pominie element poprzedniej wersji, i musi świadomie dodać `confirm_dropped: true`.

Pliki robocze: `‹katalog roboczy poza repozytorium›/stage1/wersja-szkicu/` (`final.patch`, `mutate_wersja.py`, `mutacje.log`, `mutacje-ponownie.log`, `mutacje-koncowe.log`, `przeplyw_wersja.py` z wynikiem w `przeplyw-wersja.txt`, `docs_edit.py`).

## Changes in code

- commit b607937 Refuse a new version of a draft that leaves out elements of the version before it

Propose porównuje nową wersję szkicu z poprzednią po elementach wymienianych przez operacje (leftOut w internal/store/proposals.go) i odmawia wersji, która część z nich pomija, chyba że autor poda confirm_dropped: true (propose_map_change, propose_unit_change). ReadDraft daje operacje w całości, gdy mieszczą się w budżecie (Page.Fitting w internal/store/budget.go), a strona z next_cursor ma note. Panel asystenta potwierdza zawsze. Testy: go build, go vet, go test -count=1 ./... (19 pakietów) przechodzą; testy interfejsu 108 przechodzi, 1 pominięty; 34 z 34 celowych usterek złapane; przebieg przez MCP na prywatnym serwerze zgodny z oczekiwaniem.

## Log

**2026-12-07 22:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 22:37 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 23:41 · Claude · zgodność z kodem** · decision, 60 min · `c-211102b1fbdd`

> **Decyzja: odmowa z jawnym potwierdzeniem, a nota przy stronie obok niej.**
>
> Z trzech kierunków z opisu zadania wybrałem odmowę. Sama liczba operacji nie rozstrzyga w żadną stronę: nowa wersja ma prawo być krótsza, a pierwsza strona z dopisanymi operacjami może mieć tyle samo pozycji co stara wersja i przeszłaby przez licznik. Serwer porównuje więc wersje po elementach, które wymieniają ich operacje: po adresach dla `propose_unit_change`, po rodzaju i identyfikatorze dla `propose_map_change`. Wersja, która nie wymienia już części elementów poprzedniej, dostaje odmowę z ich liczbą i pierwszymi pięcioma identyfikatorami. `confirm_dropped: true` wysyła krótszą wersję celowo.
>
> Granice tej decyzji:
> - Element, który nowa wersja usuwa (sam albo razem z elementem nad nim, także założenie usługi usuwanej razem z usługą), nie liczy się jako pominięty: wersja mówi, co się z nim dzieje.
> - Zmiany elementów Systemu porównuję po adresach z operacji, nie po elementach mapy. Nowy krok na początku funkcjonalności przesuwa na mapie wszystkie kroki za nim, a ten sam krok na końcu żadnego, więc porównanie po mapie dawałoby fałszywe odmowy. Z tego samego powodu krok, który nowa wersja tylko przesuwa na mapie, a jego zmiana treści z poprzedniej wersji znikła, liczy się jako pominięty.
> - Trasy przeglądarki właściciela nie są pytane: przeglądarka dziś nie wysyła nowych wersji szkicu, a człowiek wysyła to, co widzi. Panel asystenta zawsze potwierdza, bo czyta cały szkic (`full: true`) i pisze operacje od nowa; jego wynik i tak ogląda właściciel w recenzji.
> - Błąd samych operacji (na przykład niedozwolone pole) serwer zgłasza przed odmową o pominięciu.
> - Operacje szkicu przychodzą w całości, gdy mieszczą się w budżecie odpowiedzi (60 małych operacji w jednej odpowiedzi zamiast 50). Strona, po której są kolejne, niesie `note`, że nowa wersja wymaga każdej strony. Pozostałe listy szkicu (`changes`, `rule_changes`) zostają przy stronie 50 wierszy, bo tych się nie odsyła.
>
> Założenia przeczytane przed pracą: `z-mcp` i założenia elementów nad `unit:f-srv-http-draft` (m.in. „Token agenta nie pozwala zatwierdzić zmiany”); zmiana żadnego nie dotyka, dochodzi jeden argument dwóch narzędzi, bez nowego narzędzia.

**2026-12-08 00:06 · Claude · zgodność z kodem** · summary, 25 min · `c-0a7ba704d5ec`

> Commit `b607937` na `claude/project-thread-adyrc9`, scalony przez drugi wątek z lokalnym main i wdrożony na 8765 (sprawdzone odczytem). Po zapisaniu decyzji doszły: reguła, że założenie usługi usuwanej razem z usługą nie jest pominięte, dwa przypadki testowe po pierwszym przebiegu celowych usterek (strzałka i węzeł o tym samym identyfikatorze; krok, którego zmiana znikła, choć mapa nadal pokazuje go jako przesunięty) oraz końcowy przebieg 34 usterek na ostatecznym kodzie (wszystkie złapane). Wynik zgłaszam w następnym kroku.

**2026-12-08 00:06 · Claude · zgodność z kodem** · submitted a result

> **Wynik.** Nowa wersja szkicu, która nie wymienia już elementów zmienianych przez poprzednią wersję, jest odrzucana z listą tych elementów. Krótszą wersję celowo wysyła się z `confirm_dropped: true`. Operacje szkicu przychodzą w `get_change_proposal` w całości, gdy mieszczą się w odpowiedzi, a strona z `next_cursor` niesie `note`, że nowa wersja wymaga każdej strony. Decyzja i jej granice są w komentarzu wyżej.
>
> **Kryterium, punkt po punkcie.**
> - Szkic z 300 operacjami: domyślny odczyt daje część operacji, `total` 300, `next_cursor` i `note`. Pierwsza strona odesłana jako nowa wersja jest odrzucona: komunikat podaje liczbę pominiętych elementów, pierwsze pięć identyfikatorów i `confirm_dropped`, a szkic zostaje w wersji 1 z 300 operacjami. Pierwsza strona z operacjami dopisanymi do dawnej liczby też jest odrzucona. Testy: `TestANewVersionWrittenFromOnePageOfADraftIsRefused` (`internal/store/draftversion_test.go`) i `TestAnAgentSendsANewVersionOfALongDraft` (`internal/mcp/drafts_test.go`, przez narzędzia MCP).
> - `propose_unit_change` z 60 małymi operacjami: wszystkie 60 w jednej odpowiedzi, bez `next_cursor` i bez noty. Strona 50 (z `limit`) ma notę, a wersja z tych 50 operacji jest odrzucona z adresami dziesięciu pominiętych. Test `TestANewVersionOfAChangeOfElementsNamesWhatItLeavesOut` i ten sam test MCP.
> - Celowo krótsza wersja przechodzi z `confirm_dropped: true` w obu narzędziach (oba testy).
> - Próba recenzenta `TestPrzeglad4_NowaWersjaSzkicuZPierwszejStrony` w dawnej postaci zatrzymuje się na odmowie serwera, bo jej pomocnik kończy test na każdym błędzie narzędzia. Jej miejsce zajął `TestAnAgentSendsANewVersionOfALongDraft` z wybranym zachowaniem, opisanym w komentarzu testu.
> - `go build ./...`, `go vet ./...` i `go test -count=1 ./...` przechodzą (19 pakietów); testy interfejsu: 108 przechodzi, 1 pominięty.
>
> **Sprawdzone ponadto.**
> - 34 celowe usterki w nowym kodzie (odmowa, strona operacji, nota, przekazanie `confirm_dropped` przez MCP, panel asystenta, opisy narzędzi): wszystkie łapane przez testy repozytorium. Pierwszy przebieg złapał 31 z 34. Do dwóch dopisałem przypadki testowe. Trzecia (panel potwierdza także przy nowym szkicu) nie zmienia niczego, co da się zaobserwować, więc wypadła z listy, a doszła jedna dla założenia usługi usuwanej razem z usługą.
> - Przebieg przez MCP na prywatnym serwerze z projektem przykładowym: 300 operacji daje stronę 37 z notą, odmowę z 263 elementami, 6 stron zgodnych z wysłanymi operacjami, wersję 2 po zmianie jednej operacji i wersję 3 po `confirm_dropped`. 60 operacji na elementach przychodzi w całości, 50 z nich jest odrzucone z dziesięcioma adresami, a z `confirm_dropped` przechodzi.
> - Zapisy zgodności (`testdata/expected.txt` pakietów mcp i server) zmieniły się tylko w zamierzonych miejscach: opisy trzech narzędzi, nowy argument i dwa nowe teksty po polsku.
> - Dokumentacja: `docs/agents.md`, `docs/agents.pl.md`, `README.md`, `README.pl.md`.
>
> **Na żywym serwerze.** Drugi wątek scalił commit z lokalnym main i wdrożył go na 8765 (8.12.2026 około 00:47 CET). Sprawdziłem to odczytem: oba narzędzia deklarują `confirm_dropped`, a z 30 szkiców projektu 27 przychodzi z operacjami w całości i 3 zatwierdzone (7, 43 i 181 operacji) w stronach z notą. Na żywym serwerze niczego nie zapisywałem na próbę.
>
> **Granice.**
> 1. Trasy przeglądarki właściciela nie są pytane o potwierdzenie.
> 2. Panel asystenta zawsze potwierdza, więc jego nowa wersja może pominąć elementy bez odmowy; właściciel widzi to w recenzji szkicu.
> 3. Odmowa wymienia pierwsze pięć pominiętych elementów i ich liczbę; pełną listę daje porównanie własnych operacji z odczytem szkicu.
> 4. Agent, który wysyła nową wersję bez czytania starej (pisze operacje od zera), dostanie odmowę, gdy pominie element poprzedniej wersji, i musi świadomie dodać `confirm_dropped: true`.
>
> Pliki robocze: `‹katalog roboczy poza repozytorium›/stage1/wersja-szkicu/` (`final.patch`, `mutate_wersja.py`, `mutacje.log`, `mutacje-ponownie.log`, `mutacje-koncowe.log`, `przeplyw_wersja.py` z wynikiem w `przeplyw-wersja.txt`, `docs_edit.py`).

**2026-12-08 00:57 · Local reviewer** · accepted the result
