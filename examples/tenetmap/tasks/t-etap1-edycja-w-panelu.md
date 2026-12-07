# Etap 1: ręczna edycja pól elementu Systemu w panelu, przez szkic

`t-etap1-edycja-w-panelu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, etap-1
- Accepted: Local reviewer, 2026-12-07 17:15
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)
- Requires: [Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)](t-etap1-narzedzia-elementu.md)

## Description

**Cel.** Właściciel poprawia pole elementu Systemu (nazwę, opis, wejście, odnośnik, stan) ręcznie w panelu, bez agenta. Dziś panel pozwala edytować tylko założenia usługi i kroku (T-28); resztę modelu zapisuje agent przez `put_units`.

**Zakres.**
- Trasa serwera dla przeglądarki właściciela, która przyjmuje te same operacje na elementach co `propose_unit_change` i tworzy szkic mapy; szkic otwiera się do decyzji tak jak przy edycji założeń.
- W panelu elementu akcja „Edytuj” z formularzem pól właściwych dla rodzaju elementu (usługa, wątek, funkcjonalność, krok, wymiana).
- Uzgodnienie z wątkiem, który przebudowuje stronę Systemu, żeby zmiany w `SystemPage.jsx` się nie rozjechały.

**Poza zakresem.** Dodawanie i usuwanie elementów z interfejsu, edycja sekwencji kroku.

## Acceptance criterion

Właściciel zmienia w panelu opis kroku i wejście funkcjonalności; powstaje szkic, a po zatwierdzeniu zmiana jest widoczna w Systemie i w historii elementu. Test Go trasy i test JS formularza; sprawdzenie w przeglądarce.

## Result

Właściciel poprawia element Systemu ręcznie: przycisk „Edytuj” w panelu elementu otwiera formularz, a zapis tworzy szkic z samą zmianą tego elementu. Sześć commitów, scalone do `system-krok3` jako `c777de9`, działa na 8765.

**Kryterium.**
- Opis kroku i wejście funkcjonalności zmienione w panelu dają szkic z jedną zmianą Systemu; po zatwierdzeniu panel pokazuje nowy tekst, a „Historia elementu” ma wpis z rewizją (sprawdzone w przeglądarce na prywatnej kopii, port 8793).
- Test Go trasy `TestUnitChangeRoute`: 403 bez przeglądarki właściciela i dla tokenu agenta, 400 dla złego stanu życia z nazwą elementu, szkic, zatwierdzenie, historia, 409 dla elementu zmienionego w międzyczasie.
- Test JS formularza `tests/systemEdit.test.mjs` (5 testów).

**Co jeszcze weszło.** Do serwera idą tylko zmienione pola; element zmieniony po otwarciu formularza daje czytelny komunikat i „Wczytaj System ponownie”; dwa błędy znalezione przy okazji mają własne zadania z wynikiem (`t-blad-korzen-przy-zmianie-elementu`, `t-blad-system-wczytywanie-po-porownaniu`).

**Otwarte.** Pole odnośnika w formularzu nazywa się „W kodzie (plik:linia)”, a założenie `z-kod-zgodny` mówi, że model nie trzyma numerów linii. Zmieniam etykietę na ścieżkę i symbol w następnym commicie tej gałęzi i dopiszę go tu w komentarzu.

**Do sprawdzenia przez człowieka.** „Edytuj” na 8765 na jednym kroku: zmiana opisu, szkic, zatwierdzenie, wpis w historii elementu.

## Changes in code

- commit 7e79c7e Keep the root of the System out of a change of one element
- commit 6072bde Take changes of single elements of the System from the owner's browser
- commit f0485f5 Let the owner correct an element of the System by hand in its panel
- commit e7fc6d1 Name the element in the reason of a hand-made change, calm the hints of the form
- commit 1db584a Read the model again whenever the System page dropped it
- commit 4e759e4 Keep a hand-made change from overwriting a newer element

Owner-only route POST /api/projects/<id>/units/change (internal/server/server.go:Server.changeUnits) takes the operations of propose_unit_change and calls the same store code, always a draft. src/SystemEdit.jsx:ElementFieldsEditor with the form model in src/systemEdit.mjs sends only the changed fields with the revision the form was opened at; a 409 shows a plain message and a reload button. go test ./... passes, go vet is clean, JS tests 103 (102 pass, 1 skipped as before) also on the file set of the image build, esbuild build passes.

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task

**2026-12-07 16:38 · Claude · zgodność z kodem** · summary, 27 min · `c-cfba608da0bc`

> **Zrobione na gałęzi `claude/project-thread-adyrc9`** (stoi na 5999ba0), czeka na scalenie do `system-krok3` i wdrożenie na 8765. Commity: `7e79c7e`, `6072bde`, `f0485f5`, `e7fc6d1`, `1db584a`, `4e759e4`. Zadanie nie jest podjęte, bo `claim_task` czeka na przyjęcie `t-etap1-narzedzia-elementu`; wynik zgłoszę przez `record_result`, gdy będzie to możliwe.
>
> **Co powstało.**
> - **Trasa** `POST /api/projects/<id>/units/change` (`6072bde`): tylko przeglądarka właściciela, przyjmuje te same operacje co `propose_unit_change` (`operations`, `reason`, `expected_revision`) i woła ten sam kod (`ProposeUnitChange`). Te same sprawdzenia pól i ten sam konflikt na poziomie jednego elementu, zawsze szkic, bez zatwierdzania.
> - **„Edytuj” w panelu elementu** (`f0485f5`, `e7fc6d1`): dla usługi, wątku, funkcjonalności, kroku, wymiany, punktu styku i scenariusza. Pola według rodzaju, na przykład krok: nazwa, opis, decyzja; funkcjonalność: nazwa, wejście, cel; usługa: nazwa, krótka nazwa, technologia, uruchomienie, gdzie działa. Na każdym rodzaju także stan życia, stan opisu (`v`) i odnośnik do kodu.
> - Do serwera idą **tylko zmienione pola** jako jedna operacja `update`; wyczyszczone pole jest usuwane, a formularz bez zmian zamyka się bez szkicu. Powód szkicu pisze się sam: „Zmiana elementu „Nazwa”: Opis, Wejście”.
> - **Element zmieniony w międzyczasie** (`4e759e4`): formularz pamięta element i rewizję z chwili otwarcia. Gdy zatwierdzony szkic zmienił ten element później, serwer odmawia (409), a formularz mówi to po ludzku i daje „Wczytaj System ponownie”.
>
> **Decyzje.**
> - Formularz zmienia teksty i stany elementu. Z czego element się składa (kroki, sekwencja, założenia) i gdzie stoi, zostaje poza formularzem, zgodnie z zakresem; założenia mają osobny edytor z T-28.
> - `v` zostaje w formularzu pod nazwą „Stan opisu”, bo do etapu 2 z niego liczy się stan weryfikacji. Stan życia ma pozycję „nie ustawiono” z podpowiedzią, co wtedy wynika z modelu.
> - Przycisku „Edytuj” nie ma, gdy nad Systemem otwarty jest szkic, tak jak przy pozostałych edytorach.
> - Punkt styku i scenariusz dostały formularz, choć zakres wymieniał pięć rodzajów: mają stany jak reszta i kosztowało to dwa wiersze.
>
> **Błędy znalezione przy okazji i poprawione.**
> - `7e79c7e`: w projekcie, którego model nie miał wpisu `project` w korzeniu, pierwsza zmiana jednego elementu dopisywała do szkicu zmianę korzenia Systemu. Każde dwie równoległe zmiany kolidowały wtedy na korzeniu, wbrew kryterium etapu 1. Jest test, który bez poprawki nie przechodzi.
> - `1db584a`: po „Porównaj z aktualną mapą” strona Systemu zostawała na „Wczytywanie…” do odświeżenia przeglądarki (model był zapominany, a nic nie czytało go ponownie, gdy adres się nie zmieniał). Poza tym komunikaty błędów w edytorach Systemu były szare jak zwykła notatka.
>
> **Kryterium odbioru** sprawdzone w przeglądarce na prywatnej kopii (port 8793, projekt z `examples/tenetmap`), nie na żywej aplikacji:
> - Opis kroku `k-srv-http-claim-2` i wejście funkcjonalności `f-srv-http-claim` zmienione w panelu; każda zmiana to szkic z jedną zmianą Systemu; po „Zatwierdź wersję 1” panel pokazuje nowy tekst, a „Historia elementu” ma wpis z rewizją.
> - Element zmieniony z drugiej karty przy otwartym formularzu: komunikat, ponowne wczytanie, druga próba przechodzi.
> - Telefon 390×844: przyciski panelu się mieszczą, formularz przewija się do przycisków. Brak błędów w konsoli.
> - Test Go trasy `TestUnitChangeRoute` (403 bez przeglądarki właściciela i dla tokenu agenta, 400 dla złego stanu życia z nazwą elementu, szkic, zatwierdzenie, historia, 409 dla zmienionego elementu) i test JS formularza `tests/systemEdit.test.mjs` (5 testów).
>
> **Testy.** `go test ./...` przechodzi, `go vet` czysto, testy JS 103 (102 przechodzą, 1 pominięty jak wcześniej), także na samym zestawie plików, który widzi budowanie obrazu; build esbuild przechodzi.
>
> **Do zrobienia przez człowieka.** Po wdrożeniu sprawdzić „Edytuj” na 8765 na jednym kroku i przyjąć zadanie.

**2026-12-07 17:12 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 17:12 · Claude · zgodność z kodem** · submitted a result

> Właściciel poprawia element Systemu ręcznie: przycisk „Edytuj” w panelu elementu otwiera formularz, a zapis tworzy szkic z samą zmianą tego elementu. Sześć commitów, scalone do `system-krok3` jako `c777de9`, działa na 8765.
>
> **Kryterium.**
> - Opis kroku i wejście funkcjonalności zmienione w panelu dają szkic z jedną zmianą Systemu; po zatwierdzeniu panel pokazuje nowy tekst, a „Historia elementu” ma wpis z rewizją (sprawdzone w przeglądarce na prywatnej kopii, port 8793).
> - Test Go trasy `TestUnitChangeRoute`: 403 bez przeglądarki właściciela i dla tokenu agenta, 400 dla złego stanu życia z nazwą elementu, szkic, zatwierdzenie, historia, 409 dla elementu zmienionego w międzyczasie.
> - Test JS formularza `tests/systemEdit.test.mjs` (5 testów).
>
> **Co jeszcze weszło.** Do serwera idą tylko zmienione pola; element zmieniony po otwarciu formularza daje czytelny komunikat i „Wczytaj System ponownie”; dwa błędy znalezione przy okazji mają własne zadania z wynikiem (`t-blad-korzen-przy-zmianie-elementu`, `t-blad-system-wczytywanie-po-porownaniu`).
>
> **Otwarte.** Pole odnośnika w formularzu nazywa się „W kodzie (plik:linia)”, a założenie `z-kod-zgodny` mówi, że model nie trzyma numerów linii. Zmieniam etykietę na ścieżkę i symbol w następnym commicie tej gałęzi i dopiszę go tu w komentarzu.
>
> **Do sprawdzenia przez człowieka.** „Edytuj” na 8765 na jednym kroku: zmiana opisu, szkic, zatwierdzenie, wpis w historii elementu.

**2026-12-07 17:15 · Local reviewer** · accepted the result
