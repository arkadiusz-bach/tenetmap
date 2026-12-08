# Błąd: zapis modelu czyści listę, gdy w jej miejscu jest inna wartość, i gubi listy przeniesionego kroku

`t-blad-zapis-modelu-nie-lista-i-przeniesienie` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, system, przegląd
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zapis całego modelu (`put_units`, `PUT /api/projects/{id}/units`) nie czyści listy elementu, której autor nie opróżnił świadomie: ani przez wartość, która nie jest listą, ani przez przeniesienie elementu pod innego rodzica.

**Zakres.** `internal/store/unitchecks.go` (`keepMissingParts`, `checkUnitValues`), opis `put_units` w `internal/mcp/spec.json`, testy.

1. Wartość, która nie jest listą ani `null`, w miejscu listy elementu jest czytana jako pusta lista. `"as": "tekst"` czyści założenia usługi (w próbie 46 → 41 założeń z `approve: true`), a `"steps": {}`, `"x"` albo `false` usuwa wszystkie kroki funkcjonalności (78 → 73). Zapis nie jest odrzucany i `kept` jest puste. Odrzucane są dziś tylko `a`, `b`, `f`, `procs`, `threads` i `lanes`; dla pozostałych 13 kluczy (m.in. `as`, `steps`, `seq`) powstaje szkic, który listę czyści. Przyczyna: `List` i `anyList` (`internal/store/common.go`) zwracają `nil` dla każdej wartości, która nie jest listą.
2. Element, który zachowuje adres, ale zmienia rodzica w tym samym zapisie, nie jest łączony z mapą. Krok przeniesiony do innej funkcjonalności bez klucza `as` traci założenie (46 → 45), wątek przeniesiony do innego procesu bez `src` i `features` traci je (3 → 0 i 1 → 0), a `kept` jest puste. Kroki są łączone tylko wewnątrz tej samej funkcjonalności, wątki wewnątrz tego samego procesu (`internal/store/unitchecks.go:276-291`).
3. Opis `put_units` nie mówi, że pole pominięte wewnątrz elementu (inne niż lista) jest usuwane, i nie wspomina o `earlier_assumptions`.
4. Testy repozytorium nie pilnują list procesu, wątku, scenariusza, wymiany i punktu styku: celowe wyłączenie ich ochrony nie psuje żadnego testu.

**Poza zakresem.** Pola pominięte wewnątrz elementu, które nie są listami (czeka na decyzję właściciela, punkt 1.5 raportu). Ustalenia o niskiej wadze 1.4, 1.6 i 1.7 z raportu.

**Odtworzenie.** Próby `TestP3AValueThatIsNoListInPlaceOfAList`, `TestP3EveryNestedListAsATextExhaustive`, `TestP3AMovedStepWithoutItsAssumptions` i `TestP3AMovedThreadWithoutItsLists` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad3/probes/` (`zz_p3_write_test.go`, `zz_p3_write2_test.go`). Uruchomiłem je ponownie na `da2f09b` i dają te same liczby. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-2-poprawki-trzeci-przeglad.md`.

**Skąd.** Trzeci niezależny przegląd (poprawka `05d7da5`, zadanie `t-blad-zapis-modelu-czesci-zagniezdzone`), 7.12.2026. Tak było też przed tamtą poprawką, ale to ta sama szkoda, od której zaczęło się tamto zadanie: założenia znikają bez udziału człowieka, a z wyjątkiem `approve: true` od razu.

## Acceptance criterion

Testy Go: (1) wartość, która nie jest listą ani `null`, w miejscu każdej listy elementu jest odrzucana z komunikatem, który nazywa element i klucz, także z `approve: true`, a mapa zostaje bez zmian; (2) krok przeniesiony do innej funkcjonalności i wątek przeniesiony do innego procesu bez swoich list zachowują je, a odpowiedź wymienia je w `kept`; (3) pusta lista podana wprost nadal czyści; (4) wyłączenie ochrony list procesu, wątku, scenariusza, wymiany albo punktu styku psuje test. Opis `put_units` mówi, co dzieje się z polem pominiętym w elemencie i z `earlier_assumptions`. `go test ./...` przechodzi.

## Result

Zapis całego modelu nie czyści już listy przez wartość, która nie jest listą, ani przez przeniesienie elementu. Wartość inna niż lista w miejscu listy elementu jest odrzucana z nazwą elementu i klucza (także z `approve: true`), krok przeniesiony do innej funkcjonalności i wątek przeniesiony do innego procesu zachowują pominięte listy i są w `kept`, pusta lista podana wprost nadal czyści. Przy okazji zamknięte dwa przypadki z tej samej przyczyny: kroki podane jako identyfikatory usuwały wszystkie kroki, a `project` jako tekst kasował wcześniejsze założenia. Opis `put_units` mówi o polach pominiętych w elemencie i o `earlier_assumptions`. Szczegóły, liczby przed i po oraz decyzje są w komentarzu.

## Changes in code

- commit f9c4462 Refuse a value that is no list in the place of a list; keep the lists of a moved element

internal/store/unitchecks.go: keepMissingParts odrzuca wartość, która nie jest listą, tam gdzie mapa ma listę, pilnuje rodzaju części modelu i paruje krok oraz wątek po adresie w całym modelu; nowe checkUnitLists dla list czytanych przez serwer (wywoływane w UnitsToElements). internal/mcp/spec.json: opis put_units. locales/pl.json: trzy teksty. Testy: trzy nowe w internal/store/unitchecks_test.go; 17 z 17 celowych usterek łapią testy; go test ./..., go vet ./... i 108 testów interfejsu przechodzą; próby recenzenta (245 tekstów w miejscu list, 616 list pominiętych, przeniesiony krok i wątek) nie gubią niczego.

## Log

**2026-12-07 20:40 · Claude · zgodność z kodem** · created the task

**2026-12-07 21:02 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 21:32 · Claude · zgodność z kodem** · summary, 30 min · `c-bfa8fb212451`

> **Zrobione: commit `f9c4462`** na gałęzi `claude/project-thread-adyrc9` (zmiana po stronie serwera, bez widocznego efektu w interfejsie, więc bez podglądu; czeka na scalenie i wdrożenie).
>
> **Co się zmieniło**
>
> 1. Wartość, która nie jest listą ani `null`, w miejscu listy elementu jest odrzucana, a komunikat nazywa element i klucz: „The list as of u-srv is "…"; send a list. A key you leave out keeps the list the map has, and an empty list removes what it holds.” (polski tekst w `locales/pl.json`). Reguła jest względem mapy: gdzie mapa ma listę pod kluczem elementu, autor wysyła listę, pomija klucz (lista zostaje) albo wysyła listę pustą (czyści). Obejmuje wszystkie 18 kluczy z raportu.
> 2. Listy, które serwer czyta sam (`as`, `procs`, `threads`, `f`, `steps`, `m`), muszą być listami w każdym modelu, także w pierwszym i w nowym elemencie, a procesy, wątki i kroki muszą być obiektami.
> 3. Element to ten z mapy, który ma ten sam adres, gdziekolwiek autor go umieścił. Krok wysłany w innej funkcjonalności i wątek wysłany w innym procesie swojej usługi zachowują listy, które autor pominął, a odpowiedź wymienia je w `kept`.
> 4. Opis `put_units` mówi, że pole pominięte w elemencie (inne niż lista) jest usuwane, że element bez nazwy jest odrzucany i co dzieje się z `earlier_assumptions`.
>
> **Znalezione przy okazji, ta sama przyczyna, poprawione w tej samej zmianie**
>
> - Kroki podane jako identyfikatory (`"steps": ["k-…"]`) usuwały wszystkie kroki funkcjonalności: 78 → 73 kroki i 46 → 43 założenia, z `approve` od razu. Teraz odmowa: „The list steps of f-… holds "k-…", which is no object”.
> - `"project": "tekst"` kasowało wcześniejsze założenia projektu (8 → 0), a `participants` albo `areas` jako tekst zastępowały całą część. Teraz część modelu zachowuje swój rodzaj: lista zostaje listą, obiekt obiektem.
>
> **Przed i po** (model testowy, każdy zapis z `approve: true`)
>
> | Zapis | Przed (`acce57c`) | Po (`f9c4462`) |
> |---|---|---|
> | `as` usługi jako tekst | założenia 46 → 41 | odmowa, 46 → 46 |
> | `steps: {}` funkcjonalności | kroki 78 → 73, założenia 46 → 43 | odmowa |
> | kroki jako identyfikatory | kroki 78 → 73, założenia 46 → 43 | odmowa |
> | `project` jako tekst | wcześniejsze założenia 8 → 0 | odmowa |
> | krok `k-srv-main-start-5` przeniesiony bez `as` | założenia 46 → 45, `kept` puste | 46 → 46, `kept`: `k-srv-main-start-5.as` |
> | wątek `t-srv-main` przeniesiony bez `src` i `features` | 3 → 0 i 1 → 0 | 3 i 1, obie listy w `kept` |
> | tekst w miejscu każdej niepustej listy (245 zapisów) | 197 szkiców, które listę czyszczą | 245 odmów |
> | lista pominięta, każda po kolei (616 zapisów) | 0 niezgodnych | 0 niezgodnych |
>
> To samo przez MCP na prywatnym serwerze z prawdziwym modelem Tenetmap (12 usług, 23 funkcjonalności, 85 kroków, 46 założeń), tokenem agenta i z `approve: true`: przed poprawką `as` jako tekst dawało 46 → 41 założeń, a `steps: {}` 85 → 80 kroków; po poprawce są odmowy, a przeniesiony krok i wątek zachowują listy.
>
> **Testy** (`internal/store/unitchecks_test.go`)
>
> - `TestAListOfAnElementIsKeptOrRefusedNeverEmptied`: tekst w miejscu każdej listy każdego elementu jest odrzucany; dla każdego rodzaju elementu i każdej jego listy (usługa 5, proces 1, wątek 3, funkcjonalność 2, krok 2, scenariusz 2, wymiana 3, punkt styku 2, wymiana w kodzie 1) także obiekt, `false` i `0`, a lista pominięta albo `null` zostaje i jest w `kept`; na końcu model i rewizja bez zmian.
> - `TestAnElementTheWriterMovedKeepsItsLists`: przeniesiony krok i wątek zachowują listy; lista podana pusta przy przeniesieniu nadal czyści.
> - `TestTheListsTheServerReadsAreListsOfObjects`: dziesięć przypadków dla nowego modelu i pierwszy zapis.
> - Kryterium (4): 17 celowych usterek, w tym wyłączenie ochrony list procesu, wątku, scenariusza, wymiany i punktu styku oraz parowanie tylko pod tym samym rodzicem; każdą łapie co najmniej jeden test. Wynik: `‹katalog roboczy poza repozytorium›/stage1/nie-lista/wynik-nie-lista.txt`.
> - `go test ./...` i `go vet ./...` przechodzą, 108 testów interfejsu też. W zapisach zgodności zmienił się tylko opis `put_units` i doszły trzy tłumaczenia.
>
> **Decyzje**
>
> 1. Reguła względem mapy zamiast sztywnej listy kluczy, bo model ma pola dowolne (`seq`, `src`, `pts`, `code`). Sztywna lista jest tylko dla tego, co czyta sam serwer. Żadna z tych reguł nie zablokuje istniejącej mapy: czytnik modelu zawsze oddaje te pola jako listy (inaczej niż ostrzejsze sprawdzenie torów z punktu 1.6 raportu).
> 2. Przeniesienie znaczy ten sam adres. Wątek przeniesiony do innej usługi i krok bez własnego identyfikatora przeniesiony do innej funkcjonalności dostają nowy adres, więc są nowymi elementami, tak jak element pod nowym `id` (punkt 1.5, decyzja właściciela).
>
> **Poza zakresem, bez zmian:** punkty 1.4, 1.5, 1.6 i 1.7 raportu. Zauważone: element bez nazwy `n` jest odrzucany z mało pomocnym komunikatem „Invalid field “label”.”.
>
> Próby i skrypt usterek: `‹katalog roboczy poza repozytorium›/stage1/nie-lista/`.

**2026-12-07 21:32 · Claude · zgodność z kodem** · submitted a result

> Zapis całego modelu nie czyści już listy przez wartość, która nie jest listą, ani przez przeniesienie elementu. Wartość inna niż lista w miejscu listy elementu jest odrzucana z nazwą elementu i klucza (także z `approve: true`), krok przeniesiony do innej funkcjonalności i wątek przeniesiony do innego procesu zachowują pominięte listy i są w `kept`, pusta lista podana wprost nadal czyści. Przy okazji zamknięte dwa przypadki z tej samej przyczyny: kroki podane jako identyfikatory usuwały wszystkie kroki, a `project` jako tekst kasował wcześniejsze założenia. Opis `put_units` mówi o polach pominiętych w elemencie i o `earlier_assumptions`. Szczegóły, liczby przed i po oraz decyzje są w komentarzu.

**2026-12-07 21:36 · Claude · zgodność z kodem** · progress · `c-f62297bbf556`

> **`f9c4462` działa na 8765** od 7.12.2026 około 22:35 CET (lokalny main `f9c4462`). Sprawdzone samym odczytem: opis `put_units` na żywym serwerze ma nowe zdanie o wartości, która nie jest listą, a `/locales/pl.json` ma trzy nowe teksty. Zapisu próbnego na żywej aplikacji nie robiłem; zachowanie sprawdziłem wcześniej na prywatnym serwerze z tym samym kodem.

**2026-12-08 00:22 · Claude · zgodność z kodem** · finding, 20 min · `c-5447391cb68f`

> **Niezależny przegląd (piąty, inny agent, 8.12.2026).** Werdykt `concerns`, zalecenie: przeciągnąć do „Zakończone”. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/` (`zz_p5_a_*_test.go`).
>
> **Kryterium, punkt po punkcie, własnym uruchomieniem recenzenta.**
> 1. Wartość, która nie jest listą, w miejscu listy: 310 miejsc, w których mapa trzyma listę (krok 156, funkcjonalność 42, usługa 34, wymiana 23, wątek 19, scenariusz 10, punkt styku 10, wymiana w kodzie 10, proces 4, projekt 2), osiem wartości z `approve: true` i dwie bez: 3100 zapisów, 3100 odmów z nazwą elementu i klucza, mapa i lista szkiców bez zmian. To samo przez MCP (10 z 10) i przez `PUT /api/projects/{id}/units` (6 razy kod 400) na własnym serwerze.
> 2. Przeniesiony krok, wątek i funkcjonalność zachowują pominięte listy, a `kept` je wymienia; także przeniesienie i zmiana w jednym zapisie.
> 3. Pusta lista podana wprost czyści (15 rodzajów list), lista pominięta albo `null` zostaje (44 z 44).
> 4. Pięć celowych usterek, po jednej na rodzaj elementu, psuje testy repozytorium.
> 5. Opis `put_units` zgadza się z zachowaniem dla pola pominiętego i dla `earlier_assumptions`. `go vet ./...` i `go test -count=1 ./...` przechodzą na czystym klonie `f9c4462`.
>
> Z 27 własnych usterek recenzenta w kodzie tej poprawki testy repozytorium łapią 25. Na stanie sprzed poprawki (`acce57c`) te same próby pokazują szkodę z zadania.
>
> **Ustalenie średnie (Ś1), sprzed poprawki; poprawka je zawęziła.** Tekst zamiast listy jest przyjmowany pod kluczem listy, której element jeszcze nie ma (48 z 48 takich miejsc modelu: `data`, `tests` i `code` usługi, `lp` wymiany, `code` wymiany w kodzie, `src` i `features` wątku), oraz pod 11 z 19 kluczy nowego elementu (przed poprawką 18 z 19). Żadna lista nie jest przy tym czyszczona, czyli szkoda, od której zaczęło się to zadanie, tu nie występuje. Mapa może jednak trzymać tekst tam, gdzie interfejs spodziewa się listy (`functionMessages` i `lanesOf` w `src/system.mjs` kończą się wtedy wyjątkiem), a zdanie opisu `put_units` „a value that is no list in the place of a list is refused” obiecuje więcej, niż robi kod. Odtworzyłem to na kodzie, który działa na 8765 (`b607937`): `TestP5AAListKeyTheElementDoesNotHave` 48 zapisów i 0 odmów, `TestP5AANewElementWithAValueThatIsNoList` 19 zapisów i 8 odmów. Zadania następcze: `t-blad-put-units-tekst-pod-kluczem-bez-listy` (serwer, razem z `propose_unit_change`) i `t-blad-strona-systemu-tekst-w-miejscu-listy` (interfejs).
>
> **Ustalenia niskie.** N5: funkcjonalność dopisana do `f` nowego wątku przy pominiętym `f` starego zostaje w starym bez sygnału; `kept` wymienia `threads` procesu, z którego wątek wyszedł; wątek przeniesiony do innej usługi po cichu traci pominięte `src` i `features` (granica, którą opis podaje słowami „of its service”); ten sam wątek w dwóch procesach trafia do ostatniego; odmowa dla elementu bez `n` nie nazywa elementu. N6: dwie usterki bez testu (listy obszaru, wątek o tym samym identyfikatorze w dwóch usługach). Zadania następcze: `t-blad-drobne-po-piatym-przegladzie` i `t-test-piec-usterek-po-piatym-przegladzie`.
>
> **Jak czytać punkt (1) kryterium.** Dla każdej listy, którą mapa trzyma, odmowa działa. Przy odczytaniu szerszym (każdy klucz listy danego rodzaju elementu, także gdy element listy jeszcze nie ma) brakuje 48 miejsc i 11 kluczy z Ś1. Recenzent zaleca przeciągnięcie przy pierwszym odczytaniu; przy drugim karta powinna poczekać na `t-blad-put-units-tekst-pod-kluczem-bez-listy`. Decyzja należy do właściciela.

**2026-12-08 00:57 · Local reviewer** · accepted the result
