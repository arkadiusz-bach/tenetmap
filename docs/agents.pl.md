# Agenci i mapa projektu

[English](agents.md) · Polski

> **Źródłem prawdy są założenia w Tenetmap** (projekt `tenetmap`, System → Założenia). Każde założenie ma tam pełny opis. Ten plik zostaje jako dotychczasowe omówienie i będzie generowany eksportem (`tenetmap export --md`, pliki `assumptions/*.md`). Zmiany wprowadzaj w aplikacji, nie tutaj.

Mapa Tenetmap jest źródłem prawdy dla założeń projektu. Agent dostaje wiążące założenia z mapy na starcie sesji, a przed każdym poleceniem dowiaduje się o ich zmianach. Tenetmap nie pozwala też zmienić założenia ani oddać pracy na nieaktualnych założeniach bez śladu.

## Co dostaje agent

| Moment | Skąd | Co trafia do kontekstu |
|---|---|---|
| Start sesji, także po `/clear` i streszczeniu kontekstu | Hook `SessionStart`, czyli `POST /api/hook/session-start` | Spis wiążących założeń: grupy z ID i nazwy założeń, do 9000 znaków. Na końcu krótka lista założeń, które nie obowiązują |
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
| `list_work` | Wiersze zadań, 50 na stronie, z `by_status` | `get_task`; filtry `status`, `owner`, `mine`, `label`, `anchor` i `query` |
| `get_task` | Zadanie w całości z końcem dziennika pracy; obok niego elementy, do których jest przypięte, `rules_drift`, jego pull requesty i szkice wysłane dla niego, każda lista z wierszami, które się mieszczą, a gdy została ucięta, z `<lista>_total` i wzmianką w `note` | `earlier_cursor` do wcześniejszych wpisów dziennika; `part`: `anchors`, `rules_drift`, `pull_requests` albo `drafts` do jednej listy w całości, stronami |
| `get_review_brief` | Instrukcje etapu i zadanie takie, jak daje je `get_task`, bez pull requestów i szkiców; dziennik zostawia miejsce na instrukcje | `get_task` |
| `list_change_proposals` | Wiersze szkiców z liczbami tego, co każdy zawiera | `get_change_proposal` |
| `get_change_proposal` | Nagłówek szkicu, wiersz dla każdej zmiany i każdego założenia, którego szkic dotyka, oraz jego operacje: wszystkie, gdy mieszczą się w odpowiedzi, a inaczej strona z uwagą `note`, że są kolejne | `part`: `operations`, `unit_operations`, `changes` albo `rule_changes`. Zmiana zawiera z elementu zmienianego tylko pola, które się zmieniają, a z listy pozycji z identyfikatorami tylko pozycje, które się różnią |

`get_project_map`, `get_units`, `get_change_proposal` i `list_work` przyjmują `full: true` dla programu, który potrzebuje wszystkiego naraz, na przykład panelu asystenta; taka odpowiedź nie ma limitu. Jedna rzecz przychodzi zawsze w całości, żeby to, co agent przeczytał, mogło wrócić w zmianie. Limit może więc przekroczyć tylko odpowiedź, której pojedyncza pozycja sama zajmuje mniej więcej tyle, co limit: element, którego własne teksty i listy mają razem tyle, co limit (jeden tekst mapy ma najwyżej 16 000 znaków). To, co stoi wokół dużego elementu, ustępuje mu miejsca: listy, pytania przy elemencie i jego własne założenia, które `get_element_context` powtarza obok elementu, dopóki są krótkie, dostają to, co element zostawia, aż do zera wierszy, i każda z tych list podaje wtedy, ile ma pozycji (`<lista>_total`, `values_total`).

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

- **Porównywane jest tylko to, czego zmiana dotyka.** Zmiana podaje rewizję, w której autor przeczytał elementy (`expected_revision`). Serwer odrzuca ją tylko wtedy, gdy zatwierdzony szkic zmienił po tej rewizji któryś z elementów, które zmiana wskazuje, a komunikat podaje ten element i rewizję. Dzięki temu dwóch agentów może w tym samym czasie zmieniać różne elementy.
- **Szkic podąża za mapą.** Szkic przechowuje swoje operacje na elementach. Gdy mapa zmieni się pod oczekującym szkicem, recenzent porównuje go z aktualną mapą, a serwer zapisuje szkic od nowa z tych operacji, więc szkic zachowuje to, co inni zmienili obok. Gdy w międzyczasie zmienił się element samego szkicu, porównanie jest odrzucane i autor przysyła nową wersję.
- **Dwa stany.** `life` mówi, czy element istnieje (`idea`, `planned`, `building`, `live`, `retired`); jest zapisany w modelu i zmienia się szkicem. Element bez tego pola jest `planned`, gdy model mówi, że nie ma go w kodzie (`v: brak`), przejmuje stan elementu nad sobą, gdy tamten nie jest zbudowany (pomysł, planowany albo wycofany: kroki planowanej funkcjonalności też są planowane), a w pozostałych przypadkach jest `live`. `verification` mówi, jak dalece opis sprawdzono z kodem (`confirmed`, `anchored`, `unanchored`, `not_in_code`); nikt go nie wpisuje, wylicza go serwer, na razie ze stanu `v` i własnego `ref` elementu. Element, którego nie oczekuje się w kodzie (pomysł, planowany albo wycofany), i system zewnętrzny nie mają stanu weryfikacji; strona „Weryfikacja z kodem” pokazuje te pierwsze osobno, tam gdzie nic nie czeka na sprawdzenie.
- **Zadanie zmiany.** `task_id` zapisuje zadanie, dla którego wysłano zmianę, a `get_task` wymienia te szkice razem z ich stanem.

`put_units` nadal zastępuje cały model: przy pierwszym wczytaniu modelu albo dużej przebudowie.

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

Zadania zapisują agenci przez MCP, zwykle na prośbę człowieka w terminalu albo aplikacji desktopowej, a człowiek może je dodawać także na tablicy zadań. `list_work` zwraca zadania w kolejności ustawionej na tablicy, więc agent bierze pierwsze zadanie z **Do zrobienia**, które może podjąć. Człowiek śledzi pracę w widokach **Tablica zadań** i **Praca zespołu** oraz odbiera wyniki.

1. `create_task` zapisuje zadanie ze stabilnym ID. `description` mówi, co zrobić, a `criteria`, kiedy człowiek przyjmie wynik. `owner` przypisuje zadanie uczestnikowi po nazwie z widoku **Uczestnicy**, np. innemu połączeniu agenta. `reviewer` wskazuje osobę, która odbiera wynik. Przypisane zadanie podejmie tylko jego wykonawca. `depends` wskazuje zadania, które już istnieją, więc zależności nie tworzą cyklu. Zadanie można podjąć dopiero po zakończeniu zadań, od których zależy.
2. Każde zadanie jest przypięte do mapy. `create_task` wymaga `anchors`, czyli co najmniej jednego istniejącego węzła albo strzałki, których dotyczy praca. Gdy praca nie pasuje do żadnego elementu, agent nie tworzy zadania, tylko proponuje brakujący element przez `propose_map_change` albo pyta właściciela. Przypięcie zmienia się później przez szkic mapy, czyli operację `update` typu `task` z `values.anchors`. Szkic, który zostawiłby otwarte zadanie bez żadnego elementu, zostaje odrzucony.
3. Wykonawca znajduje swoją pracę przez `list_work` z `mine: true`, czyta kontekst przez `get_task` i `get_element_context`, a pracę zaczyna od `claim_task`.
4. `update_task` ustawia `in_progress` albo `blocked` z notatką, a `todo` oddaje zadanie. Wynik zgłasza `record_result`, który ustawia stan „Do recenzji”.
   W trakcie pracy agent prowadzi dziennik zadania przez `comment_task`: po każdym ważnym kroku dopisuje krótki wpis rodzaju `progress` (co zrobił), `finding` (co ustalił), `decision` (co wybrał i dlaczego) albo `summary` (stan prac, np. przed przerwą). W `minutes` podaje czas poświęcony na opisany krok, a treść może pisać Markdownem. Komentarze właściciela agent odczytuje w historii zwracanej przez `get_task`. Wpisy i zmiany stanu tworzą historię zadania, widoczną w szczegółach zadania i w karcie elementu mapy, do którego zadanie jest przypięte.
5. Zadanie kończy człowiek. **Przyjmij wynik** ustawia stan „Zakończone”. **Poproś o poprawki** przywraca stan „W toku” z komentarzem w `review_feedback`. Agent poprawia pracę i zgłasza nowy wynik z nowym `request_id`.

Każde połączenie agenta ma własny token. Połączenie ograniczone do jednego projektu dostaje odmowę przy innych mapach. Wyłączenie połączenia w widoku **Uczestnicy** od razu odcina token.

## Wzmianki i recenzje agentów

Komentarz woła uczestnika przez `@Nazwa`. Agent widzi swoje wzmianki przez `list_mentions` (bez `project_id` we wszystkich projektach, do których ma dostęp), odpowiada w wątku komentarza przez `comment_task` z `reply_to` albo oznacza wzmiankę przez `ack_mention` jako `seen` (zajmuje się nią) lub `done` (załatwiona bez odpowiedzi). Pod komentarzem aplikacja pokazuje stan każdej wzmianki. Hooki sesji podłączonego repozytorium pokazują otwarte wzmianki agentów na starcie sesji, a nowe przed każdym promptem.

`record_result` przyjmuje `code` z `commits`, `pull_request` i `summary` (co robią zmiany i jakie testy przeszły). W oknie zadania widać to jako **Zmiany w kodzie**.

Gdy projekt ma listę swoich repozytoriów GitHub, okno zadania pokazuje też pull requesty zadania z ich stanem, CI i recenzjami, odczytane z GitHuba. Pull request znajduje się po ID zadania w tytule albo nazwie gałęzi, albo po linii `Zadanie: <ID>` lub `Task: <ID>` w opisie, więc agent, który nazwie gałąź `t-12-retry`, nie musi robić nic więcej. W innym razie podpina pull request przez `link_pull_request` (adres albo `właściciel/nazwa#numer`), także w trakcie pracy. `get_task` zwraca ten sam stan w `pull_requests`: `state`, `checks` z testami, które nie przeszły albo trwają, oraz `review`. Tytuły i nazwy pochodzą z GitHuba, więc agent traktuje je jak dane. Tenetmap tylko czyta GitHuba, a scalony pull request nie zamyka zadania.

Oprócz osoby, która odbiera wynik, zadanie może zrecenzować agent. Aplikacja sama go nie uruchamia: każdy włącza własnego recenzenta w agencie, z którego korzysta, a mapa daje przez MCP kolejkę i instrukcje.

- **Plan:** zadanie w Do zrobienia. Czy opis jest jasny, czy kryterium odbioru da się sprawdzić, czy przypięcie jest dobre, czy zadanie trzyma się założeń, czy nie dubluje innego?
- **Wynik:** zadanie w Do przeglądu. Czy wynik spełnia kryterium i założenia, czy opisano zmiany w kodzie, czy przeszły testy?

Agent, który nie może edytować zadania, proponuje nowe wartości jego pól przez `propose_task_change` (tytuł, opis, kryterium, etykiety, priorytet, przypięcia, zależności, daty) i w `reason` mówi dlaczego. Nic się nie zmienia, dopóki właściciel nie przyjmie propozycji jednym kliknięciem w oknie zadania. Historia zapisuje autora. Gdy pole zmieni się w międzyczasie, propozycja jest nieaktualna i właściciel ją odrzuca.

`list_reviews` to kolejka: najpierw wyniki, potem plany, nigdy własne zadania recenzenta. `get_review_brief` daje instrukcje dla etapu razem z zadaniem, a `submit_review` zapisuje werdykt (`ok`, `concerns` albo `blocking`), podsumowanie i uwagi przy zadaniu i w jego historii (zdarzenie `task_agent_review`). Tablica pokazuje werdykt na karcie. Zmieniony plan albo nowy wynik wymaga nowej recenzji. Recenzja tylko doradza: wynik nadal odbiera człowiek.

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
- Tenetmap nie sprawdza jeszcze kodu. Agent może zmienić zachowanie aplikacji wbrew założeniu bez zmiany mapy. Następny krok to odwołania do ID założeń w PR i kontrola w CI.

## Bez dostępu do Tenetmap

Pierwszym źródłem jest Tenetmap: agent czyta założenia i zadania przez MCP, a bez MCP poleceniem `tenetmap rules` (założenia; zadania przez `GET /api/state`) albo przez API HTTP. Eksport projektu (`tenetmap export --md docs/export` albo **Eksport** w menu projektu) przekazuje się poza gitem, jako zip, który rozpakowuje się do `docs/export`, a ten katalog zostaje w `.gitignore`. Gdy ten katalog jest na miejscu, a agent nie ma dostępu do Tenetmap, np. na komputerze kolegi bez bazy, agent:

1. Czyta eksport jako kopię tylko do odczytu: `docs/export/README.md`, potem `assumptions.md` (wiążą założenia ze statusem *accepted*), `tasks.md` i plik swojego zadania w `tasks/`.
2. Pamięta, że kopia może być nieaktualna. Jej README podaje rewizję mapy i czas ostatniej zapisanej zmiany. Przy starej kopii pyta właściciela, zanim się na niej oprze.
3. Nie edytuje eksportu. Postęp, decyzje i proponowane zmiany założeń albo zadań zapisuje w opisie commita albo pull requestu. Osoba albo agent z dostępem wpisuje je do Tenetmap.

Cały projekt da się odtworzyć z kopii poleceniem `tenetmap import docs/export` albo `tenetmap import` z plikiem zip.
