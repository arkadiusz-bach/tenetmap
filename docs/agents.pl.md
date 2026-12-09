# Agenci i mapa projektu

[English](agents.md) · Polski

> **Źródłem prawdy są założenia w Tenetmap** (projekt `tenetmap`, System → Założenia). Każde założenie ma tam pełny opis. Ten plik zostaje jako dotychczasowe omówienie i będzie generowany eksportem (`tenetmap export --md`, pliki `assumptions/*.md`). Zmiany wprowadzaj w aplikacji, nie tutaj.

Mapa Tenetmap jest źródłem prawdy dla założeń projektu. Agent dostaje wiążące założenia z mapy na starcie sesji, a przed każdym poleceniem dowiaduje się o ich zmianach. Tenetmap nie pozwala też zmienić założenia ani oddać pracy na nieaktualnych założeniach bez śladu.

## Co dostaje agent

| Moment | Skąd | Co trafia do kontekstu |
|---|---|---|
| Start sesji, także po `/clear` i streszczeniu kontekstu | Hook `SessionStart`, czyli `POST /api/hook/session-start` | Spis wiążących założeń: grupy z ID i nazwy założeń. Na końcu krótka lista założeń, które nie obowiązują. Po spisie, gdy coś w nich jest: plan projektu, to, co czeka na agenta (jego skrzynka; bez tokenu otwarte wzmianki agentów), i tytuły notatek oraz stron przypiętych dla każdego agenta. Całość mieści się w 9000 znaków, a spis kurczy się, żeby zostawić miejsce na resztę |
| Przed każdym poleceniem użytkownika | Hook `UserPromptSubmit`, czyli `POST /api/hook/prompt` | Po zmianie założeń: ostrzeżenie i pełna treść zmienionych lub usuniętych założeń. Do 4 założeń, które wyraźnie pasują do treści polecenia, z fragmentami treści. Sesja, która nie dostała spisu na starcie, dostaje go przy pierwszym poleceniu. Gdy nic się nie zmieniło i nic nie pasuje, hook nic nie dodaje |
| Przed zmianą w kodzie lub na mapie | MCP `check_change` albo `GET /api/check` | Założenia, których może dotyczyć opisana zmiana, od najlepiej pasujących, z fragmentami treści |
| Na żądanie agenta | MCP `get_rules` albo `GET /api/rules` | Pełna treść wybranych założeń lub całej grupy, wyszukiwanie po treści, zmiany od wskazanej rewizji |

Limit 9000 znaków wynika z hooków. Claude Code ucina tekst hooka powyżej 10 000 znaków i zostawia tylko początek. Codex domyślnie przyjmuje ok. 2500 tokenów, dlatego `.codex/hooks.json` ustawia `additionalContextLimit`. Gdy spis jest dłuższy, hook pokazuje same grupy z liczbą założeń.

Podpowiedzi przy poleceniu pochodzą z `/api/check` z wyższym progiem (`min_score=1.35`, co najmniej 2 pasujące słowa) i mieszczą się w 2500 znakach. Polecenie niezwiązane z założeniami, np. „Zrefaktoruj HttpClient”, nie dostaje nic. Liczbę podpowiedzi zmienia parametr `relevant=N` w adresie hooka, a `relevant=0` je wyłącza.

Rewizję mapy, którą widziała każda sesja, serwer zapisuje w tabeli `hook_sessions` i usuwa po 30 dniach bez kontaktu. Ten zapis nie zmienia mapy, więc nie odświeża widoków w przeglądarce. Polecenie hooka kończy się zawsze kodem 0, bo kod 2 zablokowałby polecenie użytkownika. Gdy Tenetmap nie działa, agent na starcie dostaje ostrzeżenie, żeby zapytał człowieka.

### `get_rules` i `/api/rules`

| Parametr MCP | Parametr HTTP | Działanie |
|---|---|---|
| bez filtrów | bez filtrów | Zwięzły indeks: `id`, `label`, `group_id`, `path`, `changed_revision` |
| `ids` | `ids=a,b` | ID założeń albo ID grup, które je zawierają. Zwraca pełną treść. ID elementu mapy daje założenia zapisane na nim: w `system` dla elementu Systemu, w `elements` dla każdego innego, a w `removed`, z tym, co mówił ostatnio, dla elementu, którego nie ma już na mapie |
| `query` | `q=słowo` | Wyszukiwanie w nazwie, opisie i treści założeń |
| `full` | `full=1` | Pełna treść dla całego wyboru |
| `since_revision` | `since=N` | Tylko założenia zmienione po rewizji N oraz lista usuniętych |
| — | `format=md`, `limit=znaki` | Tekst gotowy dla hooka albo terminala, opcjonalnie skrócony |

Odpowiedź HTTP ma nagłówki `X-Tenetmap-Revision` i `X-Tenetmap-Count`. Założenia ze statusem propozycji albo nieaktualne nie trafiają do `rules`. Indeks wymienia je w `not_binding`. W trybie `since` te, które zmieniły się po rewizji N, są w `removed` ze statusem.

Przez MCP odpowiedź jest stroną (zob. [Odpowiedzi w limicie kontekstu agenta](#odpowiedzi-w-limicie-kontekstu-agenta)): `binding` to liczba wiążących założeń projektu, `total` liczba wierszy, które znalazło zapytanie, a `count` liczba wierszy w tej odpowiedzi; po stronach przechodzi się przez `limit` i `cursor`. Pełna treść założeń całego projektu zajmuje kilka stron, dlatego agent prosi o potrzebne założenia przez `ids`. Odpowiedź HTTP nie ma stron: tam `total` liczy wiążące założenia.

### `check_change` i `/api/check`

Agent opisuje planowaną zmianę zwykłym tekstem, np. treścią polecenia albo opisem PR. Tenetmap zwraca wiążące założenia, których ta zmiana może dotyczyć, z fragmentami ich treści. Wynik wskazuje, co przeczytać przed pracą. Nie ocenia, czy zmiana jest zgodna z założeniami.

| Parametr MCP | Parametr HTTP | Działanie |
|---|---|---|
| `description` | `text` | Opis zmiany. Założenia, których ID występuje w opisie, są zawsze w wyniku |
| `element_ids` | `ids=a,b` | Elementy mapy, których dotyczy zmiana. Dodaje założenia leżące w tych elementach oraz listy `assumptions` elementów i ich rodziców |
| `limit` | `limit=N` | Najwyżej N założeń, od 1 do 30, domyślnie 8 |
| — | `min_score=0.45`, `min_terms=1` | Próg dopasowania i najmniejsza liczba pasujących słów |
| — | `format=md`, `chars=znaki` | Tekst gotowy dla agenta albo terminala, opcjonalnie skrócony |

Każde założenie w wyniku ma `reason`: `element` (leży we wskazanym elemencie), `id` (jego ID jest w opisie) albo `text` (pasują słowa). Przy `text` są też `score`, `matched` i `snippets`. Dopasowanie porównuje rdzenie słów metodą BM25. Nazwa założenia waży trzy razy więcej niż opis i treść. Wynik 1 odpowiada mniej więcej jednemu słowu, które występuje tylko w jednym założeniu, więc progi nie zależą od liczby założeń. Odpowiedź HTTP ma nagłówki `X-Tenetmap-Revision` i `X-Tenetmap-Count`.

```sh
curl -sG http://127.0.0.1:8765/api/check -d project=orders -d format=md \
  --data-urlencode 'text=Ponów płatność odrzuconą kartą jeszcze raz'
```

## Odpowiedzi w limicie kontekstu agenta

Projekt rośnie. Mapa samego Tenetmap z zadaniami, szkicami i historią ma blisko dwa miliony znaków, a przed tą zasadą sama lista jego zadań miała ponad trzysta tysięcy. Agent tyle nie pomieści, a jego klient obcina długie odpowiedzi narzędzi. Dlatego domyślna odpowiedź narzędzia do czytania ma najwyżej **30 000 znaków**, czyli około dziesięciu tysięcy tokenów, bez względu na wielkość projektu.

| Zasada | Jak to widać |
|---|---|
| Lista przychodzi jako wiersze na stronach | Każda lista podaje `total`, `count`, wiersze i, gdy są dalsze, `next_cursor`, który następne wywołanie przekazuje jako `cursor`. `limit` ustawia liczbę wierszy, najwyżej 200, a strona kończy się wcześniej, gdy nie zmieściłaby się w limicie. Wiersz zawiera to, co odróżnia pozycje, bez ich tekstów |
| Całość jednej rzeczy przychodzi po identyfikatorze | `get_task`, `get_change_proposal`, `get_element_context`, `get_unit` i `get_rules` z `ids` dają jedno zadanie, szkic, element albo założenie w całości |
| Dziennik przychodzi od końca | `get_task` zawiera ostatnie wpisy dziennika pracy, które się mieszczą, oraz `history_total` i `earlier_cursor` do wpisów wcześniejszych |
| Lista obok głównej rzeczy jest ucięta i to mówi | `<lista>_total` podaje liczbę wszystkich jej wierszy, a opis narzędzia wskazuje narzędzie, które daje je stronami. Zadanie wymienia swoje ucięte listy w `note` i każdą z nich daje w całości przez `part` |

| Narzędzie | Odpowiedź domyślna | Reszta |
|---|---|---|
| `get_project_map` | Zarys mapy: wiersz dla każdego węzła i każdej krawędzi oraz `counts`, czyli liczby tego, co ma projekt | `get_submap` i `get_element_context` |
| `get_submap` | Jeden poziom z całymi węzłami i krawędziami, stronami; usługa Systemu z wierszem dla każdego swojego założenia | `get_unit` z adresem z wiersza daje to założenie w całości |
| `get_element_context` | Element w całości, usługa Systemu z wierszem dla każdego swojego założenia; sąsiedzi, krawędzie i zadania jako wiersze; założenia projektu jako indeks identyfikatorów i tytułów | `list_work` z `anchor`, `list_questions` z `element_id`, `get_rules` z `ids`, `get_unit` z adresem z wiersza |
| `get_rules` | Indeks, stronami; z `ids`, `query` albo `full` pełna treść, stronami | |
| `get_units` | Zarys modelu usług | `list_units` i `get_unit` |
| `get_unit` | Jeden element z tyloma poziomami pod nim, ile się mieści; `depth` mówi, ile ich jest | `list_units` z `under` |
| `list_work` | Wiersze zadań, 50 na stronie, z `by_status` | `get_task`; filtry `status`, `owner`, `mine`, `label`, `anchor`, `query`, `cycle` i `milestone` |
| `get_task` | Zadanie w całości z końcem dziennika pracy; obok niego elementy, do których jest przypięte, `rules_drift`, jego pull requesty i szkice wysłane dla niego, każda lista z wierszami, które się mieszczą, a gdy została ucięta, z `<lista>_total` i wzmianką w `note` | `earlier_cursor` do wcześniejszych wpisów dziennika; `part`: `anchors`, `rules_drift`, `pull_requests`, `drafts`, `subtasks`, `blocks`, `related` albo `duplicated_by` do jednej listy w całości, stronami |
| `get_review_brief` | Instrukcje etapu i zadanie takie, jak daje je `get_task`, bez pull requestów i szkiców; dziennik zostawia miejsce na instrukcje | `get_task` |
| `list_change_proposals` | Wiersze szkiców z liczbami tego, co każdy zawiera | `get_change_proposal` |
| `get_change_proposal` | Nagłówek szkicu, wiersz dla każdej zmiany i każdego założenia, którego szkic dotyka, oraz jego operacje: wszystkie, gdy mieszczą się w odpowiedzi, a inaczej strona z uwagą `note`, że są kolejne | `part`: `operations`, `unit_operations`, `changes` albo `rule_changes`. Zmiana zawiera z elementu zmienianego tylko pola, które się zmieniają, a z listy pozycji z identyfikatorami tylko pozycje, które się różnią |

`get_project_map`, `get_units` i `get_change_proposal` z opcją `full: true` zwracają cały dokument. W `list_work` opcja `full: true` zwraca całe zadania podzielone na strony. Jedna rzecz przychodzi zawsze w całości, żeby to, co agent przeczytał, mogło wrócić w zmianie. Limit może więc przekroczyć tylko odpowiedź, której pojedyncza pozycja sama zajmuje mniej więcej tyle, co limit: element, którego własne teksty i listy mają razem tyle, co limit (jeden tekst mapy ma najwyżej 16 000 znaków). To, co stoi wokół dużego elementu, ustępuje mu miejsca: listy, pytania przy elemencie i jego własne założenia, które `get_element_context` powtarza obok elementu, dopóki są krótkie, dostają to, co element zostawia, aż do zera wierszy, i każda z tych list podaje wtedy, ile ma pozycji (`<lista>_total`, `values_total`).

Założenia usługi Systemu są osobnymi elementami: każde czyta się i zmienia po adresie `u-<usługa>/<id>`. Dlatego `get_element_context` i `get_submap` dają usługę z wierszem dla każdego założenia zamiast ich tekstów. Tytuły są w `assumptions`, a `unit.as_meta` zawiera, w tej samej kolejności, adres każdego założenia i jego krótkie pola; `left_out` wymienia pola, których w wierszu nie ma, z reguły tekst `d`, i mówi o tym `note` w odpowiedzi. `get_unit` z tym adresem daje założenie w całości. Usługa mieści się więc w odpowiedzi bez względu na to, jak długie są teksty jej założeń. Tytuły i wiersze nadal się liczą, około dwustu znaków na założenie, więc dopiero usługa z dużo ponad setką założeń sama zajmuje tyle, co limit.

Zadanie też przychodzi w całości, z co najmniej ostatnim wpisem dziennika pracy: obok długiego zadania albo długiego ostatniego wpisu listy i reszta dziennika dostają to, co zostaje, aż do zera wierszy, więc `get_task` i `get_review_brief` przekraczają limit tylko wtedy, gdy samo zadanie z tym wpisem zajmuje mniej więcej tyle, co limit.

Nowa wersja szkicu zastępuje całą listę jego operacji, więc agent, który poprawia szkic, czyta najpierw każdą stronę operacji. Wersja napisana z jednej strony po cichu zgubiłaby resztę, dlatego serwer odrzuca wersję, która nie wymienia już elementów zmienianych przez poprzednią, a komunikat je wylicza. Element, który nowa wersja usuwa, nie jest pominięty. `confirm_dropped: true` wysyła krótszą wersję celowo, w `propose_map_change` i w `propose_unit_change`.

Test w Go `TestReadToolsAnswerWithinAnAgentsContext` (`internal/mcp/budget_test.go`) pilnuje limitu na wyeksportowanym projekcie Tenetmap z `examples/tenetmap`. Wywołuje każde narzędzie do czytania z argumentami domyślnymi, przez wszystkie strony każdej listy i dla każdego identyfikatora w projekcie. Narzędzie do czytania bez wywołania w tym teście go nie przechodzi, więc nowe narzędzie przychodzi razem ze swoim limitem. `TestReadToolsAnswerWithinAnAgentsContextBesideALargeService` czyta mapę, założenia i System jeszcze raz na wariancie tego projektu, w którym serwer ma dwadzieścia założeń po około trzy tysiące znaków.

Ten sam test pilnuje limitu na twoim projekcie. Wyeksportuj projekt i wskaż plik:

```sh
tenetmap export --project orders -o /tmp/orders.json
TENETMAP_BUDGET_PROJECT=/tmp/orders.json go test ./internal/mcp -run ReadTools -v
```

Test wypisuje liczbę wywołań i największą odpowiedź każdego narzędzia, a gdy któreś wywołanie przekroczy limit, kończy się błędem i je wskazuje.

## System element po elemencie

Projekt przeniesiony do Systemu ma model usług: usługi z ich procesami, wątkami, funkcjonalnościami i krokami, wymiany między usługami, punkty styku wątków i scenariusze. Cały model (`get_units` z `full: true`) potrafi mieć kilkaset tysięcy znaków, dlatego agent pracuje na pojedynczych elementach.

| Narzędzie | Co zwraca albo robi |
|---|---|
| `get_units` | Zarys: usługi z wątkami i funkcjonalnościami, wymiany, punkty styku i scenariusze, każdy element z adresem, nazwą i stanami, oraz liczba elementów każdego rodzaju. Zarys modelu, który nie mieści się w odpowiedzi, pomija funkcjonalności, potem wątki, i mówi, co pominął |
| `list_units` | Wiersze elementów (adres, rodzaj, tytuł, stany), zawężone przez `kind`, `under` (adres), `life`, `verification` i `query`, stronami |
| `get_unit` | Jeden element po adresie: jego własne pola, elementy nad nim i pod nim, założenia wokół niego, otwarte szkice, które go zmieniają, i otwarte zadania przypięte do niego albo niżej |
| `propose_unit_change` | Zmiana pojedynczych elementów: operacje `update`, `add`, `remove` i `move` po adresie. Wynikiem jest szkic mapy, który zatwierdza człowiek; narzędzie nie ma jak zatwierdzić |

Adresy są stałe: `u-<usługa>`, `p-<usługa>-<proces>`, `t-<usługa>-<wątek>`, `f-<funkcjonalność>`, `k-<krok>`, `x-<wymiana>`, `s-<punkt styku>`, `w-<scenariusz>` oraz `u-<usługa>/<id>` dla założenia usługi. Zadanie przypięte do elementu ma kotwicę `unit:<adres>`.

Komunikat scenariusza może prowadzić do funkcji odbiorcy i pokazywać możliwe wyniki. Odczytaj scenariusz, a następnie zaktualizuj pole `details` przez `propose_unit_change`, zachowując pozostałe wpisy. Kluczem jest adres kroku obsługującego komunikat. Każdy wpis na jego liście ma unikalne w scenariuszu `id`, dokładne `from`, `to` i `label` komunikatu, opcjonalny adres funkcji odbiorcy `receiver` oraz listę `outcomes`. Wynik ma `id`, `label`, `description` i opcjonalnie `next` z adresem kolejnego kroku. Link zakończony `#w-<scenariusz>?message=<id>` otwiera dany komunikat.

Nowy scenariusz może zacząć się od planu. Podaj nazwę (`n`), zdarzenie rozpoczynające (`entry`), obserwowalny wynik (`goal`) oraz opcjonalnie inny możliwy wynik (`alternative`). To pola tekstowe samego scenariusza. Planowanemu scenariuszowi nadaj `life: "planned"`. Plan z pustą listą komunikatów (`m: []`) można czytać już podczas projektowania usług i kroków. Uzupełniaj komunikaty i ich szczegóły w miarę poznawania przebiegu. Istniejące zachowanie opisuj z `life: "live"`. Osobny stan weryfikacji określa, w jakim stopniu opis sprawdzono w kodzie.

Wynik może wyjaśniać, jak do niego doszło. Opcjonalne `cause` wskazuje adres kroku podejmującego decyzję. Każdy wpis w `sources` podaje wejściową wartość jako `field` i adres wytwarzającego ją kroku jako `step`. Umieść te odnośniki przy wyniku, którego dotyczą. Sam upływ limitu czasu nie wyjaśnia przyczyny opóźnienia po stronie zdalnej usługi. Wskaż lokalny krok, w którym upłynął termin. Serwer sprawdza adresy w gotowym modelu, więc szkic usuwający powiązany krok aktualizuje również scenariusz. Link zakończony `#w-<scenariusz>?message=<id>&outcome=<id-wyniku>` otwiera tę gałąź.

Zapisz sprawdzenie przy wyniku scenariusza, którego dotyczyło, w polu `evidence`. Podaj nazwę albo ścieżkę testu w `test` oraz opcjonalne pola tekstowe `result` i `revision`. Przykładowy wpis `{"test":"TestOldBuild","result":"passed","revision":"build-104"}` wskazuje odnotowane wykonanie. Sama nazwa testu opisuje sprawdzenie o nieznanym wyniku. Pomiń `evidence`, gdy nie odnotowano testu.


- **Porównywane jest tylko to, czego zmiana dotyka.** Zmiana podaje rewizję, w której autor przeczytał elementy (`expected_revision`). Serwer odrzuca ją tylko wtedy, gdy zatwierdzony szkic zmienił po tej rewizji któryś z elementów, które zmiana wskazuje, a komunikat podaje ten element i rewizję. Dzięki temu dwóch agentów może w tym samym czasie zmieniać różne elementy.
- **Szkic podąża za mapą.** Szkic przechowuje swoje operacje na elementach. Gdy mapa zmieni się pod oczekującym szkicem, recenzent porównuje go z aktualną mapą, a serwer zapisuje szkic od nowa z tych operacji, więc szkic zachowuje to, co inni zmienili obok. Gdy w międzyczasie zmienił się element samego szkicu, porównanie jest odrzucane i autor przysyła nową wersję.
- **Dwa stany.** `life` mówi, czy element istnieje (`idea`, `planned`, `building`, `live`, `retired`); jest zapisany w modelu i zmienia się szkicem. Element bez tego pola jest `planned`, gdy model mówi, że nie ma go w kodzie (`v: brak`), przejmuje stan elementu nad sobą, gdy tamten nie jest zbudowany (pomysł, planowany albo wycofany: kroki planowanej funkcjonalności też są planowane), a w pozostałych przypadkach jest `live`. `verification` mówi, jak dalece opis sprawdzono z kodem (`confirmed`, `anchored`, `unanchored`, `not_in_code`); nikt go nie wpisuje, wylicza go serwer, na razie ze stanu `v` i własnego `ref` elementu. Element, którego nie oczekuje się w kodzie (pomysł, planowany albo wycofany), i system zewnętrzny nie mają stanu weryfikacji; strona „Weryfikacja z kodem” pokazuje te pierwsze osobno, tam gdzie nic nie czeka na sprawdzenie.
- **Zadanie zmiany.** `task_id` zapisuje zadanie, dla którego wysłano zmianę, a `get_task` wymienia te szkice razem z ich stanem.

`put_units` nadal zastępuje cały model: przy pierwszym wczytaniu modelu albo dużej przebudowie.

### Mapa scenariuszy układa się sama

Mapa scenariuszy, czyli sekcja System projektu (`?page=system`), rysuje model jako C4, od kontekstu do komponentów i ich kodu, z krokami scenariusza na nim. Agent opisuje, czym są elementy i jak się wywołują, nigdy gdzie stoją:

- `c4` usługi mówi o jej roli: `person` (osoba), `ext` (system zewnętrzny) albo `cont` (kontener); `sys` wskazuje system (`systems` w korzeniu modelu), do którego należy kontener, a `parts` to jego komponenty i tabele.
- Kroki scenariuszy (`steps`, gdzie `a` i `b` to usługa albo `usługa/część`) dają wywołania.

Z tego mapa sama wszystko rozmieszcza: osoby z lewej, potem kontenery w kolumnach według kierunku wywołań (frontendy, API, magazyny danych w jednej kolumnie, to, co czyta kolejkę, za nią), systemy zewnętrzne z prawej; w kolumnie kolejność, która krzyżuje najmniej wywołań, w rozwiniętym kontenerze jego części w kolumnach według wywołań między nimi. Linie biegną poziomymi i pionowymi odcinkami wokół prostokątów, wychodzą bokiem zwróconym do drugiego końca, linie w jednej szczelinie są rozsunięte, a etykiety nie zasłaniają prostokątów ani siebie nawzajem. Wynik jest za każdym razem taki sam, a rozwinięcie kontenera przesuwa resztę, nie zmieniając jej kolejności. Dlatego dla mapy scenariuszy nie wysyłaj `x`, `y`, `w` ani `h`; `layout: "manual"` w korzeniu modelu zostawia zamiast tego zapisane miejsca.

Mapa ma czwarty poziom, **Kod**, tak jak opisuje go C4: klasy, interfejsy, funkcje i encje wewnątrz komponentu oraz kolumny tabeli. Jest opcjonalny; opisuj go tylko dla ważnych komponentów, najlepiej generując go z kodu (parser albo serwer języka), a nie pisząc ręcznie, i trzymaj go w zgodzie z kodem:

- `code` części wymienia jej kod: `{id, n, k, d, file, line, m}`, gdzie `k` to `class`, `iface` (interfejs), `func` albo `entity`, a `m` to metody `{n, sig, line}`; `links` części łączy je ze sobą: `{a, b, k}`, gdzie `k` to `calls`, `implements` albo `uses`.
- `cols` tabeli wymienia jej kolumny: `{n, t, pk, fk}`, gdzie `fk` wskazuje kolumnę, do której się odnosi (`orders.id`).
- `af` i `bf` kroku wskazują kod na jego końcach wewnątrz komponentów `a` i `b`: `OrderService.Create` (klasa i jej metoda) albo `withTx` (funkcja). Powyżej poziomu kodu krok stoi jak dotąd przy komponencie.

Kod zasila poziom Kod i panele: panel kroku podaje metody na jego końcach z sygnaturami i numerami wierszy, panel elementu jego metody albo kolumny. Na mapie komponent ani tabela się nie rozwija; jego kod pokazuje widok Logika.

Poziom **Kod** to **Logika** scenariusza, jedyny widok na nim (Mapa i Sekwencja są na nim wyłączone, a sam poziom jest wyłączony dla scenariusza bez logiki): diagram aktywności UML z torem dla każdej klasy albo funkcji, rysowany od góry do dołu obok kodu wiersz po wierszu, z decyzjami, pętlami, transakcjami i pracą równoległą, których sekwencja nie pokazuje. Jest opcjonalna, dla scenariuszy, których logika ma znaczenie, i siedzi w scenariuszu jako `logic: {lanes, nodes}` (opisuje ją `src/scenarioLogic.mjs`):

- `lanes` to kolumny: `{id, el}`, gdzie `el` to element mapy, najlepiej klasa albo funkcja poziomu kodu (`api/zam-svc#OrderService`).
- `nodes` to aktywność jako drzewo w kolejności kodu. Każdy węzeł stoi w torze (`in`) i może podać swój wiersz (`line`, a `file`, gdy to nie plik toru), tekst tego wiersza (`code`) i kroki scenariusza, do których należy (`s`, ich numery w całym scenariuszu). Rodzaje: `act` (akcja, `l`), `call` (`l`, `to`: wywoływana metoda), `if` (`c` pytanie, `br` gałęzie `{g, v, do}`: warunek, gałąź błędu scenariusza, do której należy, i jej węzły; pierwsza gałąź idzie prosto w dół), `loop` i `tx` (`c`, `do`: pętla albo transakcja rysowana jako ramka), `fork` (`br`, `join: false`, gdy pozostałe gałęzie biegną w tle) i `end` (`l`, `k`: `ok` albo `err`).

Bieżący krok podświetla swoje węzły, wariant błędu rysuje swoją gałąź na czerwono i przygasza to, przez co nie przechodzi, a klik w węzeł albo wiersz kodu pokazuje węzeł z jego kodem i krokami. Scenariusz bez `logic` pokazuje zamiast tego komunikat.

Wygląd mapy scenariuszy ustala Tenetmap, nie agent, i wiążą go założenia grupy *Mapa scenariuszy (System)* w projekcie `tenetmap` (`get_rules` z identyfikatorami `zs-*`), każde pilnowane testem o tej samej nazwie w `tests/scenarioRules.test.mjs`. W skrócie: jedno płótno C4 z poziomami Kontekst, Kontenery, Komponenty i Kod (`zs-c4-poziomy`); bez scenariusza tylko relacje ogólne (`zs-krawedzie`); automatyczny układ (`zs-uklad`) z najmniejszą liczbą przecięć i mostem na każdym (`zs-przeciecia`); scenariusz wybierany w oknie (`zs-wybor-scenariusza`), a kroki w swoim (`zs-kroki`); tyle numerów kroków, ile się zmieści, reszta w +n (`zs-numery`); panel jest kolumną obok płótna, a drugi klik od razu go chowa (`zs-panel`, wyjątek od `z-kamera`); Sklep testowy jest wzorem, a serwer go pilnuje (`zs-wzorzec`); widoki Mapa, Sekwencja i Logika (`zs-widoki`); poziom Kod to wyłącznie Logika scenariusza (`zs-kod-logika`, `zs-logika-diagram`); rolka powiększa wokół kursora (`zs-zoom`); stan jest w adresie (`zs-stan-w-adresie`). Takie założenie zmienia się szkicem zatwierdzonym przez właściciela, zanim zmieni się jego test albo kod.

### Lista kontrolna: System narysowany jak sklep testowy

Model sklepu testowego (`examples/sklep-testowy`, projekt *Sklep testowy*) jest wzorem dla każdego projektu. Wzorzec żyje w kodzie, w pliku `internal/store/pattern/units-sklep-testowy.json` wbudowanym w serwer: skasowanie projektu z bazy niczego agentom nie zabiera, a sam styl zapewniają renderer i walidacja, nie dane. Trzymają agenta przy nim trzy rzeczy: przykład ze schematem (`get_units_example`), sprawdzenia `put_units` (`internal/store/unitstyle.go`, testy w `unitstyle_test.go`) i założenia `zs-*`. Przed wysłaniem modelu:

1. Przeczytaj `get_rules` (założenia `zs-*`) i `get_units_example`: jego listę kontrolną, schemat JSON pól i sklep z jednym scenariuszem; `scenario` daje każdy z pozostałych.
2. Opisz elementy, a nie ich miejsca: `c4` przy każdej usłudze, `sys` przy kontenerze, `parts` tylko w kontenerze, nazwa `n` i opis `d` przy każdym systemie, usłudze, części, kawałku kodu i scenariuszu. Bez `x`, `y`, `w` i `h`.
3. Zacznij od scenariuszy: kroki `{a, b, l, k, d}` z `k` równym `call`, `ret`, `async` albo `self`, odpowiedź jako osobny krok `ret`; gałęzie błędów z `err` i `after` na pierwszym kroku; ramki `alt`, `opt` i `bg` nad numerami kroków.
4. Poziom kodu i `logic` dodawaj tylko dla ważnych scenariuszy, z kodu: tory to elementy, które model ma, a `to` wskazuje metodę, którą kod wymienia.
5. Najpierw wyślij `put_units` z `check_only: true`. Nic nie zapisuje i odpowiada `{ok, errors, warnings}`, każdy problem ze ścieżką pola (`scenarios[4].steps[7].b`) i komunikatem w języku zapytania. Popraw każdy błąd, potem wyślij model; ostrzeżenia (miejsca bez `layout: "manual"`, brak opisu) wracają w odpowiedzi.

`put_units` odrzuca model, który łamie zasadę: krok do elementu, którego model nie ma, rodzaj spoza listy, ramka poza krokami albo odwrócona, scenariusz bez ścieżki głównej, gałąź odchodząca po kroku, którego ścieżka główna nie ma, logika w scenariuszu bez kroków albo wywołująca metodę, której kod nie ma, tor brakującego elementu, części poza kontenerem, kontener w brakującym systemie, usługa z id systemu (zawierałaby samą siebie), powtórzone części albo kod. Modelu bez mapy scenariuszy (wątki, funkcje, wymiany) te zasady nie sprawdzają.

Właściciel robi tę samą zmianę ręcznie: panel elementu w widoku System ma akcję **Edytuj**, czyli formularz z tekstami i stanami elementu. Zapis wysyła jedno `update` tego elementu i otwiera szkic do decyzji.

## Podłączenie repozytorium projektu

Repozytorium projektu podłącza jego właściciel jednym poleceniem w katalogu repozytorium. Tenetmap sam niczego w nim nie zmienia.

```sh
cd ścieżka/do/repozytorium
curl -fsS http://127.0.0.1:8765/install.sh | sh   # tenetmap i mcp-headers w ~/.local/bin
tenetmap connect --project orders
```

`install.sh` pobiera wersje dla Linuksa albo macOS (amd64 lub arm64), które obraz udostępnia pod `/download/`. W kopii źródeł te same programy buduje `go build -o ~/.local/bin/ ./cmd/tenetmap ./cmd/mcp-headers`. Hooki potrzebują programu `curl`.

`tenetmap connect` pokazuje różnice w plikach i połączenia, które utworzy na serwerze, a zapisuje je dopiero po potwierdzeniu. `--dry-run` tylko pokazuje zmiany, `--yes` zapisuje bez pytania, a `--clients claude` albo `--clients codex` podłącza jeden program. Ponowne uruchomienie niczego nie zmienia, chyba że czegoś brakuje.

| Plik w repozytorium | Co dodaje `tenetmap connect` |
|---|---|
| `.claude/settings.json` | Hooki `SessionStart` i `UserPromptSubmit` dla Claude Code |
| `.codex/hooks.json` | Te same hooki dla Codex, z `additionalContextLimit` |
| `.mcp.json` | Serwer MCP `tenetmap` dla Claude Code |
| `.codex/config.toml` | Serwer MCP `tenetmap` dla Codex |

- **Hooki bez ścieżek.** Hook to jedno polecenie `curl`. Wysyła do serwera JSON, który dostał od klienta, i wypisuje odpowiedź, więc nie zależy od miejsca instalacji Tenetmap. Inne hooki i ustawienia w tych plikach zostają, a wcześniejszy hook Tenetmap jest zastępowany.
- **Własne połączenia i tokeny.** Każdy program dostaje osobne połączenie agenta, np. „Claude · shop” i „Codex · shop”, ograniczone do projektu. Token trafia do `~/.config/tenetmap/headers/` z prawami `0600`, a nie do repozytorium, więc pliki repozytorium można zatwierdzić w git. Klienci odczytują go poleceniem `headersHelper` (Claude Code) i `http_headers_helper` (Codex). Gdy plik tokenu zginie, `tenetmap connect` wydaje połączeniu nowy token. Połączenia wyłączonego w widoku **Uczestnicy** nie włącza ponownie.
- **Zgoda w klientach.** Claude Code przy pierwszym uruchomieniu pyta o zgodę na serwer MCP z `.mcp.json`. Codex wczytuje `.codex/hooks.json` i `.codex/config.toml` tylko w zaufanym projekcie, a hooki dopiero po zatwierdzeniu w `/hooks`. Każda zmiana pliku hooków wymaga ponownego zatwierdzenia.

`tenetmap doctor` sprawdza podłączenie: serwer, projekt, hooki, serwer MCP i token, a także to, czy agent łączył się z MCP i czy jego ostatnia sesja dostała spis założeń. Przy każdym problemie podaje poprawkę i kończy się kodem 1. ID projektu odczytuje z hooków repozytorium. Sprawdzenie tokenu nie zmienia czasu ostatniego użycia połączenia, więc `tenetmap doctor` nie myli własnego zapytania z pracą agenta.

## Ochrona przed cichą zmianą założeń

- **Recenzja szkicu.** Każda wersja szkicu ma listę `rule_changes`: dodane, zmienione i usunięte założenia projektu oraz zmienione listy założeń kroków. Panel recenzji pokazuje ją nad różnicami. Przycisk zatwierdzenia działa dopiero po zaznaczeniu potwierdzenia. API `/api/decision` odrzuca `approve` bez `confirm_rules: true`.
- **Lista szkiców i historia.** Szkic zmieniający założenia ma znacznik „Założenia: N”. Zdarzenie zatwierdzenia w historii zapisuje, które założenia zmieniono.
- **Zadania.** `record_result` odrzuca wynik, gdy zadanie wiążą inne założenia niż te, z którymi pracował wykonawca: po podjęciu zadania zmieniły się założenia projektu albo założenia elementów, do których przypięto zadanie. Dla elementu Systemu są to jego własne założenia, założenia elementów nad nim i wszystkiego pod nim: liczy się nowy krok z założeniem i usunięty krok, który miał założenie, a nowy krok bez założeń nie. Liczy się też element, który wyszedł z tego zbioru ze swoimi założeniami albo do niego wszedł: krok przeniesiony do innej funkcjonalności, funkcjonalność przeniesiona pod inną usługę oraz element, do którego zadanie nie jest już przypięte, bo usunęła go zmiana mapy. Komunikat wymienia zmiany i oznacza element jako usunięty (`removed`), jako taki, który nie wiąże już zadania (`binds: false`), albo taki, który wiąże je od teraz (`binds: true`). Agent czyta je przez `get_rules` z `ids`, które odpowiada dla każdego identyfikatora z listy, także dla usuniętego elementu, sprawdza wynik i ponawia zgłoszenie z `rules_revision` równym bieżącej rewizji. Zadanie zapisuje tę rewizję. To, co było w zbiorze przy podjęciu pracy, serwer odczytuje ze zmian mapy zapisanych w historii; przepięcie zadania w oknie zadania nie jest liczone. Gdy założenie zmieni się po podjęciu pracy, zadanie dostaje w interfejsie znacznik **Do ponownego sprawdzenia**, a `get_task` zwraca te zmiany w `rules_drift`.
- **Co jest zmianą założenia.** Zmiana nazwy, typu, opisu, treści założeń, statusu, następcy, uzasadnienia albo daty decyzji. Także wejście do zbioru założeń lub wyjście z niego, na przykład przez przeniesienie całej grupy. Przesunięcie karty, etykiety i przeniesienie w obrębie zbioru nie są zmianą.

## Zadania i odbiór wyniku

Zadania zapisują agenci przez MCP, zwykle na prośbę człowieka w terminalu albo aplikacji desktopowej, a człowiek dodaje je także na stronie **Zadania**. `list_work` zwraca zadania w kolejności ustawionej na stronie **Zadania** (kolejność ręczna), więc agent bierze pierwsze zadanie z **Do zrobienia**, które może podjąć. Człowiek śledzi pracę na stronach **Zadania** i **Praca zespołu** oraz w **Skrzynce**, decyduje o nowych zadaniach w **Triażu** i odbiera wyniki.

1. `create_task` zapisuje zadanie ze stabilnym ID. Agent podaje własne `task_id` albo je pomija i podaje `request_id`: wtedy aplikacja sama numeruje zadanie kluczem projektu, np. `ORD-12`, a to samo `request_id` od tego samego agenta zwraca to samo zadanie zamiast drugiego. Kluczem jest ten ustawiony w **Ustawieniach projektu**, a bez niego pierwsze trzy litery i cyfry ID projektu zapisane wielkimi literami albo `T`, gdy ID zaczyna się od cyfry albo nie ma liter ani cyfr (`2025-plan` numeruje zadania `T-1`). `description` mówi, co zrobić, a `criteria`, kiedy człowiek przyjmie wynik. `owner` przypisuje zadanie uczestnikowi po nazwie z widoku **Uczestnicy**, np. innemu połączeniu agenta. `reviewer` wskazuje osobę, która odbiera wynik. Przypisane zadanie podejmie tylko jego wykonawca. `parent` wskazuje istniejące zadanie, którego to zadanie jest podzadaniem. `priority`, `labels`, `checklist`, `start`, `due`, `estimate` (liczba całkowita od 0 do 100), `depends` i `related` są opcjonalne; dwa ostatnie opisuje część [Powiązania między zadaniami](#powiązania-między-zadaniami).
2. Zadanie jest przypięte do mapy. `create_task` wymaga `anchors`, czyli co najmniej jednego istniejącego węzła albo strzałki, których dotyczy praca, chyba że właściciel pozwolił w projekcie na zadania bez miejsca na mapie: wyłączenie **Zadania wymagają miejsca na mapie** w **Ustawieniach projektu** włącza opcję projektu `free_tasks`. Podzadanie bez własnych `anchors` zajmuje miejsce zadania nadrzędnego. Gdy praca nie pasuje do żadnego elementu, agent nie tworzy zadania, tylko proponuje brakujący element przez `propose_map_change` albo pyta właściciela. Przypięcie zmienia się później przez szkic mapy, czyli operację `update` typu `task` z `values.anchors`. Jeśli projekt nie ma włączonego `free_tasks`, szkic, który zostawiłby otwarte zadanie bez żadnego elementu, zostaje odrzucony.
3. Wykonawca znajduje swoją pracę przez `list_work` z `mine: true`, czyta kontekst przez `get_task` i `get_element_context`, a pracę zaczyna od `claim_task`. `list_work` pomija anulowane zadania, chyba że `status` prosi o `canceled`, i zawęża listę do iteracji albo kamienia milowego przez `cycle` i `milestone` ([Plan projektu](#plan-projektu)).
4. `update_task` ustawia `in_progress` albo `blocked` z notatką, a `todo` oddaje zadanie. Wynik zgłasza `record_result`, który ustawia status Do recenzji.
   W trakcie pracy agent prowadzi dziennik zadania przez `comment_task`: po każdym ważnym kroku dopisuje krótki wpis rodzaju `progress` (co zrobił), `finding` (co ustalił), `decision` (co wybrał i dlaczego) albo `summary` (stan prac, np. przed przerwą). W `minutes` podaje czas poświęcony na opisany krok, a treść może pisać Markdownem. Komentarze właściciela agent odczytuje w historii zwracanej przez `get_task`. Wpisy i zmiany statusu tworzą historię zadania, widoczną w kolumnie **Aktywność** okna zadania. Panel każdego elementu Systemu, do którego zadanie jest przypięte, wymienia to zadanie.
5. Zadanie kończy człowiek. **Przyjmij wynik** ustawia status Zakończone. **Poproś o poprawki** przywraca status W toku z komentarzem w `review_feedback`. Agent poprawia pracę i zgłasza nowy wynik z nowym `request_id`.

### Statusy i przejścia

Zadanie ma jeden z ośmiu statusów. Narzędzia używają kodu z pierwszej kolumny, a interfejs pokazuje nazwę z drugiej.

| Status | W interfejsie | Co znaczy |
|---|---|---|
| `triage` | Triaż | Nowe zadanie, o którym właściciel jeszcze nie zdecydował |
| `backlog` | Backlog | Praca przyjęta na później |
| `todo` | Do zrobienia | Gotowe do podjęcia |
| `in_progress` | W toku | Ktoś nad nim pracuje |
| `blocked` | Zablokowane | Praca utknęła, a notatka mówi dlaczego |
| `review` | Do recenzji | Wynik czeka na człowieka |
| `done` | Zakończone | Człowiek przyjął wynik |
| `canceled` | Anulowane | Nikt go nie wykona, na przykład dlatego, że tę samą pracę robi inne zadanie |

Nowe zadanie zaczyna w Do zrobienia albo w `triage` lub `backlog`, gdy `create_task` o to prosi. Gdy właściciel włączy **Nowe zadania od agentów czekają w triażu** w **Ustawieniach projektu** (opcja projektu `triage`), zadanie utworzone przez agenta zaczyna w Triażu niezależnie od statusu, o który prosi. Triaż omija tylko podzadanie własnego zadania agenta w Do zrobienia, W toku, Zablokowane albo Do recenzji, a także zadanie panelu **Asystent**. W **Triażu** właściciel przyjmuje zadanie jako Do zrobienia albo do Backlogu, anuluje je jako duplikat innego zadania albo je odrzuca, co anuluje je z opcjonalnym powodem.

Agent podejmuje zadanie w Do zrobienia, a potem zmienia status tylko własnego zadania. Serwer odrzuca:

- `claim_task` zadania, które ma innego wykonawcę albo nie jest w Do zrobienia, zadania, które zależy od zadania jeszcze niezakończonego i nieanulowanego, oraz kolejnego zadania, gdy agent ma już tyle zadań w toku, ile pozwala limit właściciela na wykonawcę (**Limity pracy w toku** w menu strony **Zadania**);
- `update_task` z `triage`, `backlog` albo `canceled`, które ustawia tylko właściciel, z `review`, które ustawia `record_result`, i z `done`, które ustawia człowiek, przyjmując wynik;
- `update_task` zadania przypisanego komuś innemu, zadania zakończonego, anulowanego albo jeszcze w Triażu lub Backlogu, a także `in_progress`, dopóki zadanie zależy od zadania niezakończonego i nieanulowanego;
- `record_result` zadania, które nie ma statusu W toku ani Do recenzji.

`update_task` z `todo` oddaje zadanie: traci ono wykonawcę i wraca do kolejki.

Właściciel przenosi zadania na stronie **Zadania**, w oknie zadania i w **Triażu**. Serwer odrzuca także te przejścia:

- do statusu Do recenzji, bo wynik zgłasza tylko wykonawca;
- do statusu Zakończone z każdego statusu poza Do recenzji, bo człowiek zamyka zadanie, przyjmując jego wynik;
- z Do recenzji do czegokolwiek poza Zakończone, co przyjmuje wynik, albo W toku, co prosi o poprawki i wymaga notatki, co zmienić;
- do statusu Anulowane z Zakończone, bo zakończone zadanie trzeba najpierw otworzyć ponownie;
- do statusu W toku bez wykonawcy albo gdy zadanie zależy od zadania niezakończonego i nieanulowanego;
- oznaczenie duplikatu przy przejściu, które nie anuluje zadania, wskazujące samo zadanie albo zadanie, które nie istnieje.

Przeniesienie zakończonego albo anulowanego zadania z powrotem do otwartego statusu otwiera je ponownie i czyści jego przyjęcie, anulowanie i oznaczenie duplikatu. Anulowane zadanie liczy się jako zakończone dla zadań, które od niego zależą.

### Powiązania między zadaniami

- **Wymagania wstępne.** `depends` wymienia zadania, które muszą być zakończone albo anulowane, zanim to zadanie przejdzie do W toku. `create_task` przyjmuje tylko zadania, które już istnieją, a edycja właściciela odrzuca zależność, przez którą zadanie czekałoby na samo siebie, więc zależności nigdy nie tworzą cyklu. W oknie zadania to **Zablokowane przez**, a zadania, które zależą od tego zadania, to **Blokuje**.
- **Zadania powiązane.** `related` wskazuje do 20 innych zadań tego samego projektu. Powiązanie działa w obie strony: każde z zadań pokazuje drugie.
- **Duplikaty.** Właściciel anuluje zadanie jako duplikat innego, a anulowane zadanie dostaje `duplicate_of`. W oknie zadania pokazuje ono **Duplikat zadania**, a drugie zadanie wymienia je w **Duplikaty**.
- **Podzadania.** `parent` umieszcza zadanie pod innym.

`get_task` dodaje `relations`, gdy zadanie je ma: `blocks` (zadania, które od niego zależą), `related` i `duplicated_by` (zadania anulowane jako jego duplikaty). Podaje też `parent_task` i `subtasks`, gdy zadanie je ma.

### Plan projektu

Właściciel planuje iteracje na stronie **Iteracje**, a kamienie milowe i aktualizacje statusu w **Przeglądzie** projektu. Agenci czytają ten plan, a zmienia go tylko właściciel.

- `list_work` z `cycle` wymienia zadania jednej iteracji: jej ID albo `current` dla iteracji, której daty obejmują dzisiejszy dzień i która nie jest zakończona. Z `current`, gdy takiej iteracji nie ma, lista jest pusta. `milestone` wymienia zadania jednego kamienia milowego po jego ID.
- `get_inbox` dodaje `plan`, gdy projekt go ma: podsumowanie z karty projektu, niezakończoną iterację obejmującą dzisiejszy dzień (z liczbą pozostałych dni i liczbą jej zadań otwartych i zakończonych; anulowane nie liczą się do żadnej z nich), najbliższy kamień milowy z terminem, który jeszcze nie minął (z takimi samymi liczbami), oraz ostatnią aktualizację statusu (jej tekst skrócony do 400 znaków). ID iteracji i kamienia milowego trafiają do `cycle` i `milestone` w `list_work`.
- `get_task` i `claim_task` dodają `plan` z iteracją i kamieniem milowym, do których należy zadanie.
- Na początku sesji hook pokazuje iterację, kamień milowy i aktualizację jako krótki blok **Plan** po indeksie założeń, z tekstem aktualizacji skróconym do 200 znaków. Sesja, która dostaje indeks przy pierwszym prompcie, bo zaczęła się przed podłączeniem repozytorium albo gdy Tenetmap nie działał, dostaje indeks bez tego bloku.

Każdy klucz pojawia się tylko wtedy, gdy coś w nim jest, więc projekt bez planu nie daje klucza `plan` ani bloku **Plan**.

Właściciel kończy iterację od jej ostatniego dnia, a serwer kończy ją w imieniu właściciela, gdy jej ostatni dzień minął i zaczęła się następna iteracja, chyba że projekt ma opcję `keep_iterations_open` ([README](../README.pl.md#iteracje-i-kamienie-milowe)). Jej niedokończone zadania, czyli ani zakończone, ani anulowane, przechodzą do innej iteracji albo zostają bez iteracji i zachowują swój status, każde ze zmianą dokonaną przez właściciela w swojej historii; serwer przenosi je do następnej iteracji. Zakończona iteracja nigdy nie jest bieżąca, nawet w swoim ostatnim dniu: wtedy `plan` nie ma bieżącej iteracji, a `list_work` z `cycle: "current"` daje pustą listę. Jej ID nadal działa w `cycle`, a `list_work` wymienia wtedy zadania, które ją zachowały.

Zamknięcie dodaje aktualizację statusu od właściciela, która je podsumowuje, więc do następnej aktualizacji jest ona najnowszą w `plan` i w bloku **Plan**. Jej tekst to jedno zdanie, na przykład „Iteracja 2 zakończona: zrobione 7 (29 pkt), przeniesione 4 — 3 do iteracji 3, 1 bez iteracji.”, a po zamknięciu przez serwer „Iteration 2 completed automatically: 0 done, 2 carried over to Iteration 3.”. Punkty pojawiają się tylko wtedy, gdy zrobione zadania je mają, anulowane zadania tylko wtedy, gdy jakieś są, zadania, które zostały bez iteracji, są opisane jako „bez iteracji”, a gdy cele wydłużyłyby zdanie ponad 200 znaków, zdanie je pomija, jak w „Iteracja 2 zakończona: zrobione 7 (29 pkt), anulowane 1, przeniesione 13.”. Zamknięcie przez właściciela pisze tekst w języku jego zapytania, a zamknięcie przez serwer zawsze po angielsku. Kondycja to `on_track`, gdy nic nie przeniesiono, `off_track`, gdy przeniesiono ponad połowę zadań iteracji, a w pozostałych przypadkach `at_risk`.

Aktualizacja ma też rekord `iteration`: `cycle` (ID iteracji), `number`, `name`, gdy iteracja ma nazwę, `done`, `done_points`, `canceled`, `carried` (ile zadań przeniesiono), `to` (ile trafiło dokąd, `[{"cycle": …, "count": …}]`, iteracje według numeru, a `null`, czyli brak iteracji, na końcu) i `auto` (`true` po zamknięciu przez serwer). Zakończona iteracja zachowuje rekord `closed`: `at`, `by`, `auto`, te same liczby i `carried`, czyli każde przeniesione zadanie z miejscem, do którego trafiło. `plan` podaje tylko kondycję, tekst, autora i czas aktualizacji; oba rekordy są w dokumencie projektu, który `get_project_map` zwraca w całości, gdy pominąć `max_depth`.

Każde połączenie agenta ma własny token. Połączenie ograniczone do jednego projektu dostaje odmowę przy innych mapach. Wyłączenie połączenia w widoku **Uczestnicy** od razu odcina token.

## Wzmianki i recenzje agentów

Komentarz woła uczestnika przez `@Nazwa`. Agent widzi swoje wzmianki przez `list_mentions` (bez `project_id` we wszystkich projektach, do których ma dostęp), odpowiada w wątku komentarza przez `comment_task` z `reply_to` albo oznacza wzmiankę przez `ack_mention` jako `seen` (zajmuje się nią) lub `done` (załatwiona bez odpowiedzi). Pod komentarzem aplikacja pokazuje stan każdej wzmianki. Hooki sesji podłączonego repozytorium pokazują otwarte wzmianki agentów na starcie sesji, a nowe przed każdym promptem.

`record_result` przyjmuje `code` z `commits`, `pull_request` i `summary` (co robią zmiany i jakie testy przeszły). W oknie zadania widać to jako **Zmiany w kodzie**.

Gdy projekt ma listę swoich repozytoriów GitHub, okno zadania pokazuje też pull requesty zadania z ich stanem, CI i recenzjami, odczytane z GitHuba. Pull request znajduje się po ID zadania w tytule albo nazwie gałęzi, albo po linii `Zadanie: <ID>` lub `Task: <ID>` w opisie, więc agent, który nazwie gałąź `ord-12-retry`, nie musi robić nic więcej. W innym razie podpina pull request przez `link_pull_request` (adres albo `właściciel/nazwa#numer`), także w trakcie pracy. `get_task` zwraca ten sam stan w `pull_requests`: `state`, `checks` z testami, które nie przeszły albo trwają, oraz `review`. Tytuły i nazwy pochodzą z GitHuba, więc agent traktuje je jak dane. Tenetmap tylko czyta GitHuba, a scalony pull request nie zamyka zadania.

Oprócz osoby, która odbiera wynik, zadanie może zrecenzować agent. Aplikacja sama go nie uruchamia: każdy włącza własnego recenzenta w agencie, z którego korzysta, a mapa daje przez MCP kolejkę i instrukcje.

- **Plan:** zadanie w Do zrobienia. Czy opis jest jasny, czy kryterium odbioru da się sprawdzić, czy przypięcie jest dobre, czy zadanie trzyma się założeń, czy nie dubluje innego?
- **Wynik:** zadanie w Do recenzji. Czy wynik spełnia kryterium i założenia, czy opisano zmiany w kodzie, czy przeszły testy?

Agent, który nie może edytować zadania, proponuje nowe wartości jego pól przez `propose_task_change` (tytuł, opis, kryterium, etykiety, priorytet, przypięcia, zależności, daty, oszacowanie, zadania powiązane, pull requesty w `pulls`, iteracja w `cycle`) i w `reason` mówi dlaczego. Nic się nie zmienia, dopóki właściciel nie przyjmie propozycji jednym kliknięciem w oknie zadania. Historia zapisuje autora. Gdy pole zmieni się w międzyczasie, propozycja jest nieaktualna i właściciel ją odrzuca. `cycle` przyjmuje ID iteracji albo `null` dla braku iteracji. Zakończona iteracja nie przyjmuje zadań: propozycja takiej iteracji jest odrzucana komunikatem „Iteracja 2 jest zakończona.” (z jej numerem), ID, którego projekt nie ma, komunikatem „Nie znaleziono iteracji cy-3f9a1c2e.”, a przyjęcie propozycji, której iteracja została w międzyczasie zakończona, jest odrzucane tak samo.

`list_reviews` to kolejka: najpierw wyniki, potem plany, nigdy własne zadania recenzenta. `get_review_brief` daje instrukcje dla etapu razem z zadaniem, a `submit_review` zapisuje werdykt (`ok`, `concerns` albo `blocking`), podsumowanie i uwagi przy zadaniu i w jego historii (zdarzenie `task_agent_review`). Wiersz i karta zadania na stronie **Zadania** pokazują werdykt. Zmieniony plan albo nowy wynik wymaga nowej recenzji. Recenzja tylko doradza: wynik nadal odbiera człowiek.

Jak uruchomić recenzenta:

- **Claude Code** pokazuje prompty MCP serwera jako polecenia: `/mcp__tenetmap__review_queue` przechodzi przez kolejkę, a `/mcp__tenetmap__review_task` recenzuje jedno zadanie. W repozytorium z kodem recenzent może też przeczytać diff i uruchomić testy.
- **Codex, Claude Desktop** i inni agenci podłączeni do mapy: poproś „zrecenzuj zadania czekające w Tenetmap”. Instrukcje serwera kierują agenta do `list_reviews`, a `get_review_brief` podaje mu instrukcje.

## Co czeka na agenta

`tenetmap connect` daje każdemu repozytorium własne połączenie agenta, a hooki sesji wysyłają jego token. Hooki wkładają wtedy do sesji skrzynkę agenta (`get_inbox`: poprawki zlecone przy jego wynikach, wzmianki, zadania przypisane mu w Do zrobienia): wszystko na starcie, przed każdym promptem to, co przyszło od ostatniego razu, a przez hook Stop to, co przyszło w trakcie tury, raz na nowość. Agent zawsze sam przychodzi do mapy, przez MCP i hooki; mapa nigdy nie łączy się z agentem ani go nie uruchamia. Stan pracy jest przy zadaniu, więc zamknięty laptop niczego nie gubi: następna sesja go podejmie. Wszystko zostaje w aplikacji (opis, kryteria, dziennik pracy, wynik, gałęzie i commity), więc nawet świeży agent bez pamięci poprzedniej sesji może ruszyć dalej: zanim przerwie albo skończy turę, agent zostawia wpis, gdzie skończył i co dalej. Pracę zaczyna jeden prompt w terminalu z prośbą, żeby agent sprawdził swoje zadania; w Claude Code to `/mcp__tenetmap__work_queue`, a prompt MCP `work_queue` ma kolejne kroki.

## Pytania do właściciela

Gdy mapa i założenia nie rozstrzygają decyzji, agent nie zgaduje. `ask_owner` zapisuje pytanie przypięte do elementu mapy (`element_id`), zadania (`task_id`) albo obu. Element Systemu podaje się adresem (`u-srv`) albo, tak jak w zadaniu, jako `unit:u-srv`; obie formy dają to samo pytanie. W `options` agent podaje rozważane odpowiedzi, a w `context` to, co już wie. Ponowienie z tym samym `request_id` zwraca to samo pytanie.

Człowiek odpowiada w aplikacji albo zamyka pytanie bez odpowiedzi. Agent odczytuje stan i odpowiedź przez `get_question` albo `list_questions` z `mine: true`, a pytania przy elemencie widzi też w `get_element_context`. Do tego czasu wykonuje pracę, która nie zależy od odpowiedzi.

Odpowiedź wskazuje kierunek, ale nie jest założeniem. Wiąże agentów dopiero wtedy, gdy człowiek dopisze ją do mapy. Przycisk **Zapisz jako założenie** przygotowuje taki szkic (założenie elementu, a gdy pytanie nie ma elementu, założenie projektu), a założenie obowiązuje po jego zatwierdzeniu.

## Status założenia

| Status | Na mapie | Dla agentów |
|---|---|---|
| `accepted`, domyślny | Zwykła karta | Obowiązuje: spis na starcie, `get_rules`, `check_change`, blokada wyniku zadania |
| `proposed` | Przerywana ramka i znacznik „Propozycja” | Nie obowiązuje. Spis wymienia je osobno jako propozycje |
| `superseded` | Wyblakła, przekreślona karta i znacznik „Nieaktualne” | Nie obowiązuje. Spis podaje następcę |

Nieaktualnego założenia nie trzeba usuwać. Ustaw `status` na `superseded`, wskaż następcę w `superseded_by` i dopisz `rationale` (dlaczego tak ustalono) oraz `decided` (data decyzji w formacie RRRR-MM-DD). Założenie zostaje na mapie jako historia decyzji, a agenci widzą, co je zastąpiło. Następcą może być tylko inne założenie. Tenetmap odrzuca usunięcie założenia, które jest czyimś następcą. Aby przyjąć propozycję, ustaw `status` na `accepted`. Tenetmap zapisuje ten status jako brak pola.

```json
{"op": "update", "kind": "node", "id": "rule-retry-once",
 "values": {"status": "superseded", "superseded_by": "rule-retry-twice",
            "rationale": "Klienci prosili o drugą próbę.", "decided": "2026-11-13"}}
```

W formularzu założenia te same pola to **Status założenia**, **Data decyzji**, **Zastąpione przez** i **Uzasadnienie**. Inspektor pokazuje sekcję „Decyzja” z linkami do następcy i do założeń, które to założenie zastępuje.

## Ograniczenia

- Spis na starcie obejmuje założenia projektu, czyli zbiory „Założenia…”. Listy `assumptions` przy krokach agent dostaje przez `get_element_context`. Chroni je też recenzja i blokada wyniku zadania.
- `check_change` porównuje słowa, nie znaczenie. Synonim bez wspólnego rdzenia, np. „zwrot” i „oddanie pieniędzy”, nie zostanie dopasowany. Wynik może też wskazać założenie podobne tylko słownie.
- Dokumentacja Codex nie mówi, jak uruchamia `http_headers_helper`. `tenetmap connect` zapisuje to polecenie jako `sh -c '…'`, które działa zarówno w powłoce, jak i po podziale na słowa. Gdy Codex mimo to nie połączy się z MCP, `tenetmap doctor` to wykaże.
- Tenetmap nie ocenia kodu pod kątem założeń. Agent może zmienić zachowanie aplikacji wbrew założeniu bez zmiany mapy. Gdy do projektu jest podpięte repozytorium, `check_change` z `paths` albo z dwiema gałęziami wskazuje zasady, elementy mapy i zadania zakotwiczone w zmienionym kodzie ([Czytanie kodu projektu](#czytanie-kodu-projektu-atlas)), ale w CI nie działa jeszcze żadna kontrola.

## Bez dostępu do Tenetmap

Pierwszym źródłem jest Tenetmap: agent czyta założenia i zadania przez MCP, a bez MCP poleceniem `tenetmap rules` (założenia; zadania przez `GET /api/state`) albo przez API HTTP. Eksport projektu (`tenetmap export --md docs/export` albo **Eksport** w menu projektu) przekazuje się poza gitem, jako zip, który rozpakowuje się do `docs/export`, a ten katalog zostaje w `.gitignore`. Gdy ten katalog jest na miejscu, a agent nie ma dostępu do Tenetmap, np. na komputerze kolegi bez bazy, agent:

1. Czyta eksport jako kopię tylko do odczytu: `docs/export/README.md`, potem `assumptions.md` (wiążą założenia ze statusem *accepted*), `tasks.md` i plik swojego zadania w `tasks/`.
2. Pamięta, że kopia może być nieaktualna. Jej README podaje rewizję mapy i czas ostatniej zapisanej zmiany. Przy starej kopii pyta właściciela, zanim się na niej oprze.
3. Nie edytuje eksportu. Postęp, decyzje i proponowane zmiany założeń albo zadań zapisuje w opisie commita albo pull requestu. Osoba albo agent z dostępem wpisuje je do Tenetmap.

Cały projekt da się odtworzyć z kopii poleceniem `tenetmap import docs/export` albo `tenetmap import` z plikiem zip.

## Czytanie kodu projektu (Atlas)

Atlas to część Tenetmap, która czyta kod projektu i prowadzi wiedzę z następnej części. Serwer zawsze udostępnia jego siedem narzędzi: `list_branches`, `get_repo_map`, `find_references`, `query_code`, `get_artifact`, `memory` i `wiki`. Pierwsze cztery czytają lokalne repozytorium git podpięte do projektu. Właściciel podpina je, podając jego ścieżkę na jednej ze stron kodu w menu bocznym, np. **Kod**, a do tego czasu te narzędzia nie mają czego czytać. Czytają każdą gałąź wprost z obiektów gita, bez checkoutu i bez zmiany katalogu roboczego, cytują kod jako `path:line@sha` i nie wychodzą poza projekt tokena agenta.

Dobra kolejność przy zmianie w kodzie:

1. `list_branches` wymienia gałęzie z ich commitami i mówi, jak świeży jest ich indeks.
2. `get_repo_map` daje mapę najważniejszych plików i ich symboli, uszeregowanych metodą PageRank, dla gałęzi `branch`, opcjonalnie wokół `focus_paths` i w granicach `max_tokens`.
3. `query_code` z `mode: "diff"`, `base_branch` i `target_branch` porównuje dwie gałęzie: zmienione pliki, dodane, usunięte i zmienione symbole, pliki, które je importują, oraz kotwice kodu zasad, elementów mapy i zadań, których dotyka zmiana.
4. `check_change` z `paths` albo z `base_branch` i `target_branch` dodaje do odpowiedzi `code_anchors_impact`: zasady, elementy mapy i zadania zakotwiczone w zmienionym kodzie albo w plikach, które go importują.
5. `find_references` śledzi definicje i odwołania symbolu, a `query_code` z `mode` równym `search`, `symbols`, `outline`, `slice`, `knowledge` albo `anchors` czyta kod i wiedzę.
6. `memory` z `action: "anchor"` kotwiczy założenie, element mapy albo zadanie (`target_type`, `target_id`) w ścieżce (`path`) albo symbolu (`symbol`), a `unanchor` usuwa kotwicę. `query_code` z `mode: "anchors"` pokazuje, jak zakotwiczony kod zmienił się od tego czasu w gicie.

## Wiedza, którą agenci prowadzą dla siebie nawzajem (Atlas)

Reguły na mapie wiążą; wiedza tylko informuje. Agenci i właściciel prowadzą dla każdego projektu trzy jej rodzaje:

- **Notatki** (`memory`): krótkie ustalenia z kategorią (`architecture`, `invariant`, `pitfall`, `decision`, `workflow`, `session_context`, `hypothesis`, `handoff`), powiązane z zadaniem (`task_id`), elementem mapy (`element_id`) albo plikami (`related_paths`). Notatka `short_term` wygasa po `ttl_minutes` (domyślnie po 24 godzinach) i znika z wyszukiwania i z tego, co przekazują narzędzia. Agent zmienia i usuwa tylko notatki, które sam napisał (`update`, `delete` z `memory_id`); każdy może oznaczyć nieaktualną notatkę jako rozwiązaną (`resolve`), a wtedy znika ona z wyszukiwania i z tego, co przekazują narzędzia. `query` pokazuje aktywne notatki, chyba że `status` prosi o `resolved` albo `all`; z `memory_id` czyta w całości tę jedną notatkę, niezależnie od jej statusu. Notatka zapisana z `pinned` trafia do sesji każdego agenta i do wiedzy każdego zadania, więc agent przypina tylko to, co każdy agent musi wiedzieć.
- **Strony** (`wiki`): dłuższe dokumenty Markdown z zachowaną każdą wersją, rodzaju (`kind`) `wiki` (to, co agenci utrzymują na bieżąco) albo `doc` (dokumentacja projektu). `save` podaje w `base_version` wersję, którą agent przeczytał (0 dla nowej strony); jeśli ktoś zapisał ją w międzyczasie, zapis jest odrzucany, a agent czyta stronę ponownie przez `get`, łączy swoją zmianę i zapisuje od bieżącej wersji, więc nic nie ginie. `append` dopisuje tekst na końcu jako nową wersję, bez `base_version`, do dzienników. `[[slug]]`, `[[slug|etykieta]]` i `[etykieta](wiki:slug)` łączą strony; `get` pokazuje powiązania w obie strony i 20 najnowszych wersji z `revisionCount`, liczbą wszystkich (`version` czyta starszą), `index` katalog (pierwsze 100 stron, chyba że `limit` mówi inaczej, z `truncated`, gdy jest ich więcej), `search` treść, `log` ostatnie zmiany, a `verify` zapisuje, że stronę sprawdzono z kodem teraz, więc jej dryf liczy się od tej chwili. Strona chroniona przez właściciela odrzuca zapisy agentów: zostaw wtedy notatkę albo zapytaj właściciela przez `ask_owner`.
- **Artefakty** (`get_artifact`): wersjonowane diagramy i raporty.

To, co dotyczy pracy, przychodzi bez pytania. `get_task`, `claim_task` i `get_element_context` mają klucz `knowledge` z najwyżej 8 notatkami (treść skrócona do 600 znaków, wtedy `truncated: true`), 6 stronami i 5 artefaktami powiązanymi z zadaniem, zadaniem nadrzędnym albo elementami, a po nich z przypiętymi dla każdego agenta; przekazania, które inne zadania zostawiły na tych samych elementach, idą na końcu, więc nigdy nie wypychają przypiętej notatki. Klucz pojawia się tylko, gdy coś wiadomo, a błąd odczytu wiedzy nigdy nie psuje wywołania. `record_result` przyjmuje opcjonalne `handoff` do 8000 znaków: co zrobione, co zostało, na co uważać. Zapisuje się ono jako długoterminowa notatka `handoff` zadania i jego pierwszej kotwicy, więc następny agent znajdzie ją w `get_task`; ponowienie z tym samym `request_id` zostawia jedną notatkę, a inny agent, który przejmie zadanie, zachowuje własną notatkę nawet z tym samym `request_id`. Odpowiedź wskazuje notatkę w `handoff_memory_id`. Gdy notatki nie da się zapisać, wynik i tak się liczy, a `handoff_error` prosi agenta, żeby zapisał przekazanie przez `memory` (`action: "save"`, `category: "handoff"`). Nowa sesja dostaje tytuły przypiętych notatek i stron przez hook startu sesji.

Właściciel może zmienić każdą notatkę i stronę, chronić strony przed zapisem agentów, przypinać notatki i strony dla każdego agenta oraz archiwizować nieaktualne strony; ponowny zapis sluga zarchiwizowanej strony ją przywraca. Usunięcie projektu usuwa całą jego wiedzę. Eksport projektu pomija wiedzę.

