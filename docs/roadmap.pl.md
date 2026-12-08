# Plan rozwoju Tenetmap

[English](roadmap.md) · Polski

Ten plan opisuje, czego brakuje, żeby Tenetmap spełniał swój cel, oraz w jakiej kolejności prowadzimy prace. Bieżące decyzje są w [decisions.pl.md](decisions.pl.md). Po zakończeniu etapu albo zmianie decyzji aktualizujemy ten plik.

## 1. Cel

Tenetmap prowadzi projekty i zadania ludzi oraz agentów programistycznych na jednej mapie projektu, której trzymają się jedni i drudzy. Na dużym projekcie agenci gubią ustalenia albo zmieniają je po cichu. Mapa zbiera plan, założenia i decyzje w jednym miejscu, a zadania, iteracje i kamienie milowe nad nią mówią, kto co robi i kiedy. Agent dostaje wiążące zasady i swoją pracę przez MCP i hooki, razem z tym, czego dowiedzieli się wcześniejsi agenci, a człowiek widzi od ręki, co obowiązuje, kto nad czym pracuje i co czeka na jego decyzję. Tenetmap jest otwartym narzędziem ogólnego zastosowania, które można zintegrować z innymi platformami.

| Tenetmap spełnia cel, gdy | Stan |
|---|---|
| Agent zna wiążące założenia bez czytania całej mapy | Działa. Spis na starcie sesji, podpowiedzi przy poleceniu, `get_rules` i `check_change` |
| Żadne założenie nie zmienia się bez śladu | Działa. Osobne potwierdzenie w recenzji, blokada wyniku zadania, status i historia decyzji z imieniem recenzenta |
| Na mapie widać, kto nad czym pracuje i co czeka na człowieka | Działa. Agent zapisuje pracę przez MCP. Karty i nagłówki zwiniętych grup pokazują zadania w toku, wyniki do odbioru, blokady, pytania i szkice, a filtry nad mapą podświetlają pracę |
| Wynik pracy agenta odbiera człowiek | Działa. Agent zgłasza wynik do recenzji, a zadanie kończy człowiek przyciskiem **Przyjmij wynik** albo zwraca je z prośbą o poprawki |
| Ludzie i agenci planują i śledzą pracę projektu w jednym miejscu | Działa. ID zadań takie jak `ORD-12`, osiem statusów z zasadami przejść, których pilnuje serwer, triaż, iteracje, które kończy właściciel albo serwer, każda z raportem, kamienie milowe i aktualizacje statusu, lista i tablica z zapisanymi widokami oraz plan w `get_inbox` i w hookach sesji |
| Agent zaczyna od tego, czego dowiedzieli się wcześniejsi agenci | Działa. Notatki, strony wiki i artefakty przychodzą z zadaniem w `knowledge`, wynik zostawia przekazanie dla następnego agenta, a tytuły przypiętych notatek i stron trafiają do każdej nowej sesji |
| Zmiana w kodzie wskazuje założenia i elementy mapy, których dotyczy | Częściowo. Przy podpiętym lokalnym repozytorium kotwice kodu wiążą ścieżki i symbole z założeniami, elementami mapy i zadaniami, a `check_change` i `query_code` wskazują te, których dotyka zmiana kodu. Wersjonowane wzorce ścieżek z `.tenetmap/bindings.yml` i kontrola w CI czekają na etap D |
| Nowa osoba uruchamia Tenetmap i podłącza swoje repozytorium bez pomocy autora | Częściowo. `tenetmap connect` podłącza repozytorium jednym poleceniem, a dokumentacja jest po angielsku z polskim tłumaczeniem. Brakuje wydań i opublikowanego obrazu |

## 2. Co już działa

- **Mapa.** Jedna mapa główna z dowolnie zagnieżdżonymi poddiagramami, zakładkami, hierarchią, grupami, etykietami i aktorami. Trzy widoki, jasny i ciemny motyw, wyszukiwanie, filtry etykiet i linki do elementów.
- **Zmiany mapy.** Jeden szkic obejmuje wiele poddiagramów. Recenzja pokazuje różnice na mapie i na liście. Człowiek zatwierdza konkretną wersję, prosi o poprawki albo odrzuca szkic.
- **MCP.** Streamable HTTP pod `/mcp` w wersjach protokołu 2025-11-25 i 2026-07-28: odczyt mapy i kontekstu elementu, zadania (`create_task`, `claim_task`, `update_task`, `record_result` oraz `list_work` według iteracji i kamienia milowego), plan projektu w `get_inbox`, pytania do właściciela (`ask_owner`), propozycje zmian oraz siedem narzędzi Atlasa do kodu i wiedzy. Token agenta nie pozwala zatwierdzić zmiany.
- **Założenia.** Mapa jest źródłem prawdy. Agenci dostają założenia przez `get_rules`, `check_change` i hooki Claude Code oraz Codex. Zmiana założenia wymaga osobnego potwierdzenia, a wynik zadania jest odrzucany, gdy założenia zmieniły się w trakcie pracy. Założenie ma status **Obowiązuje**, **Propozycja** albo **Nieaktualne**, z następcą, uzasadnieniem i datą. Szczegóły: [agents.pl.md](agents.pl.md).
- **Zadania i projekty.** ID zadań `KLUCZ-n` z klucza projektu, osiem statusów z zasadami przejść, których serwer pilnuje dla ludzi i agentów, triaż nowych zadań agentów jako opcja projektu, zadania poprzedzające, powiązane, duplikaty i podzadania oraz zadania bez miejsca na mapie jako opcja projektu. Człowiek pracuje na stronie **Zadania** (lista albo tablica z zakładkami widoków, zapisanymi widokami, filtrami, opcjami wyświetlania i zmianą wielu zadań naraz), w oknie zadania (właściwości, powiązania i czytelna historia), w **Triażu**, **Skrzynce** i **Moich zadaniach**. Projekt ma przegląd z kartą projektu, aktualizacje statusu z kondycją, kamienie milowe i iteracje z wykresem burn-up, a **Projekty** wymieniają wszystkie projekty w tabeli z osią czasu. Iterację kończy właściciel albo, gdy zacznie się następna, serwer: jej niedokończone zadania przechodzą dalej, aktualizacja statusu podsumowuje zamknięcie, a raport pokazuje liczby, wykres spalania i prędkość.
- **Nawigacja.** Menu boczne ze stronami projektu, menu poleceń, które działa też na zadaniu, G i litera, żeby przejść do strony, pojedyncze klawisze na stronie **Zadania** i w **Triażu** oraz `?` z każdym skrótem.
- **Wiedza.** Notatki, strony wiki z każdą wersją i artefakty, które agenci i ludzie prowadzą dla każdego projektu. Agent dostaje te dotyczące jego zadania razem z zadaniem, zostawia przekazanie ze swoim wynikiem, a na starcie sesji dostaje tytuły przypiętych. Przy podpiętym lokalnym repozytorium agenci czytają kod dowolnej gałęzi, kotwiczą w nim założenia, elementy mapy i zadania oraz widzą, których z nich dotyczy zmiana kodu.
- **Praca zespołu.** Uczestnicy z osobnymi tokenami agentów, odbiór wyniku przez człowieka, pytania agentów do właściciela, znaczniki pracy na kartach i w zwiniętych grupach, filtry pracy nad mapą, widok **Praca zespołu** i graf zależności zadań.
- **Panel asystenta.** Demo lokalne przygotowuje szkice. Z obrazem `agents` Claude albo Codex prowadzą rozmowę wyłącznie z narzędziami MCP Tenetmap. Panel pokazuje ich postęp na bieżąco i pozwala ich zatrzymać, a zmiany mapy czekają na zatwierdzenie. Strona **Dostęp agentów** loguje programy.
- **Podłączenie repozytorium.** `tenetmap connect` przygotowuje hooki i serwer MCP dla Claude Code i Codex, a `tenetmap doctor` sprawdza połączenie.
- **Kopia projektu.** `tenetmap export` i `tenetmap import` przenoszą projekt w pliku JSON, bez tokenów i bez jego wiedzy.
- **Uruchomienie.** Docker Compose, SQLite z numerowanymi migracjami schematu, testy Go i JS, CI w GitHub Actions oraz generator dużej mapy z pomiarami w README.

## 3. Czego brakuje

| Brak | Skutek | Etap |
|---|---|---|
| Listy `assumptions` przy krokach i zbiory założeń to dwa osobne modele | Założenia kroków nie trafiają do spisu na starcie sesji | B |
| Inspektor ma tylko zakładki **Szczegóły** i **Zadania** | Nie widać historii elementu ani powiązanego kodu | B, D |
| Projekt nie może zdefiniować własnych typów węzłów | Planowane rozszerzenie z [decisions.pl.md](decisions.pl.md) czeka | B |
| Poprawka szkicu Claude albo Codex wysyła programowi całą mapę w jednym żądaniu, z limitem 90 sekund i bez postępu | Poprawianie szkiców nie nadaje się do pracy na dużej mapie | C |
| Kotwice kodu, przechowywane w Tenetmap po jednej dla ścieżki albo symbolu, są jedynym powiązaniem kodu z mapą: repozytorium nie ma wersjonowanych wzorców ścieżek (`.tenetmap/bindings.yml`), a w CI nie działa żadna kontrola | Tenetmap sam nie widzi, czy kod trzyma się założeń | D |
| Brak wydań, opublikowanego obrazu, listy zmian i przewodnika dla współtwórców | Nowa osoba musi zbudować Tenetmap ze źródeł | E |
| Pięć zrzutów ekranu w README (draft-review, assumptions, returns-dark, team-work i support-desk) pokazuje interfejs sprzed menu bocznego i strony **Zadania** | Nowa osoba widzi w tych częściach starszy układ niż ten, który się otwiera | E |
| Kopia projektu z `tenetmap export` pomija jego notatki, strony wiki i artefakty | Projekt przeniesiony na inny komputer traci swoją wiedzę | F |
| Każdy zapis strony wiki przechowuje całą stronę, a stare wersje nigdy nie są usuwane | Baza wiedzy rośnie z każdym zapisem często zmienianej strony | F |
| Sesja, która dostaje spis założeń przy pierwszym poleceniu, bo zaczęła się przed podłączeniem repozytorium albo gdy Tenetmap nie działał, nie dostaje ani planu, ani przypiętej wiedzy | Taka sesja poznaje je dopiero wtedy, gdy wywoła narzędzia | F |

## 4. Zasady prowadzenia prac

- Mapa pozostaje źródłem prawdy dla założeń. Ustalenia dotyczące samej aplikacji Tenetmap zapisujemy w [decisions.pl.md](decisions.pl.md).
- Każdy etap kończy się testami i przejściem jego listy odbioru w przeglądarce.
- Zmiana schematu danych wchodzi razem z migracją i testem na kopii starszej bazy.
- Tenetmap nie zmienia repozytoriów projektów bez zgody ich właściciela. Przygotowuje pliki i pokazuje różnicę.
- Prototyp korzysta z React, Go i SQLite i działa w kontenerach z Linuksem (bez obsługi Windows). Docelową bazą jest PostgreSQL w osobnym kontenerze Docker Compose z własnym trwałym wolumenem.

## 5. Etap A: praca widoczna na mapie

Gotowe. Działają uczestnicy z osobnymi tokenami, zadania przez MCP przypięte do mapy, odbiór wyniku przez człowieka, rewizja założeń przy zadaniu, postęp na mapie, filtry pracy, zależności zadań i pytania do właściciela. Listę odbioru sprawdziliśmy w przeglądarce z dwoma klientami MCP o osobnych tokenach, w `internal/team` i `tests/workMarks.test.mjs` oraz w teście dwóch procesów korzystających ze wspólnej bazy SQLite.

## 6. Etap B: jeden model założeń i decyzji

1. **Jeden model założeń.** Każdy zbiór założeń ma własny rodzaj, a Tenetmap nie rozpoznaje go już po nazwie, np. „Założenia” albo „Założenia projektu”. Każde założenie ma ID, status i historię, także założenie zapisane dziś jako pozycja listy `assumptions` przy kroku. Migrację Tenetmap przygotowuje jako szkic do recenzji, więc właściciel widzi każdą zmianę. Po migracji spis na starcie sesji obejmuje wszystkie wiążące założenia.
2. **Pełny zapis decyzji.** Założenie może mieć pola **Rozważane warianty** i **Skutki** obok uzasadnienia, daty i następcy. Taki wpis odpowiada rekordowi decyzji architektonicznej (ADR) bez osobnego typu dokumentu.
3. **Historia elementu.** Zakładka **Historia** w inspektorze pokazuje, kto, kiedy i w którym szkicu zmienił element, z wartościami przed zmianą i po niej.
4. **Zmiana założeń widoczna dla ludzi.** Po zatwierdzeniu zmiany założeń pasek nad mapą informuje, co się zmieniło w rewizji N, i prowadzi do różnicy. Dziś takie ostrzeżenie dostają tylko agenci przez hook.
5. **Przegląd mapy.** Widok obszarów mapy z liczbą zadań według statusu, otwartych pytań i szkiców oraz z ostatnio zmienionymi założeniami. **Przegląd** projektu z etapu F pokazuje plan i postęp pracy, a nie obszary mapy.
6. **Własne typy węzłów.** Projekt definiuje typy z ikoną i kolorem. Legenda i formularz korzystają z tej listy, a MCP ją udostępnia. To planowane rozszerzenie z [decisions.pl.md](decisions.pl.md).

**Odbiór etapu B**

- [ ] Po migracji `get_rules` zwraca każde wiążące założenie, także te zapisane wcześniej przy krokach. Liczba założeń przed migracją i po niej się zgadza.
- [ ] Zastępuję założenie nowym, z wariantami i skutkami. Inspektor pokazuje oba założenia, a historia elementu pokazuje, kto i kiedy zatwierdził zmianę.
- [ ] Dodaję typ „Ekran” z własną ikoną. Legenda go pokazuje, a agent tworzy taki węzeł przez MCP.

## 7. Etap C: agenci w codziennej pracy

1. **Panel na dużej mapie.** Rozmowa z Claude albo Codex już odczytuje mapę przez MCP, pokazuje postęp na bieżąco i można ją zatrzymać. Poprawka szkicu Claude albo Codex nadal wysyła całą mapę w jednym żądaniu. Powinna przechodzić przez tę samą rozmowę, z wybranym zakresem, sąsiednimi elementami i założeniami z `check_change`. Użytkownik widzi, które założenia trafiły do agenta.
2. **Codex i Claude bez szukania w dokumentacji.** Gotowe. Gdy dostawca jest niedostępny, panel prowadzi do strony **Dostęp agentów**, która wyjaśnia obraz `agents`, logowanie i polecenie.
3. **Podłączenie repozytorium jednym poleceniem.** Gotowe. `tenetmap connect --project ID` uruchomione w repozytorium tworzy lub uzupełnia `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json` i `.codex/config.toml`. Najpierw pokazuje różnicę i zapisuje pliki dopiero po zgodzie. Claude Code i Codex dostają osobne połączenia agentów z tokenami poza repozytorium. Hooki wysyłają zapytanie do serwera, więc nie zależą od miejsca instalacji Tenetmap. `tenetmap doctor` sprawdza serwer, hooki, serwer MCP i token oraz to, czy agent łączył się z MCP i czy jego sesja dostała spis założeń. Opis: [agents.pl.md](agents.pl.md#podłączenie-repozytorium-projektu).
4. **Aktualny protokół MCP.** Gotowe. Serwer obsługuje wersję 2026-07-28 (żądania bez stanu i bez `initialize`, `server/discover`, nagłówki `MCP-Protocol-Version`, `Mcp-Method` i `Mcp-Name` sprawdzane z treścią żądania, wskazówki `ttlMs` i `cacheScope`) obok wersji 2025-11-25 z `initialize`. `mcp-client` mówi w obu wersjach (`--protocol`). Claude Code 2.1.334 łączy się w wersji 2026-07-28. Próba z Codex jest jeszcze do zrobienia.
5. **Dopasowanie po znaczeniu, opcjonalnie.** `check_change` porównuje słowa, więc nie łączy synonimów, np. „zwrot” i „oddanie pieniędzy”. Opcjonalny lokalny model wektorowy poprawi dopasowanie. Domyślnie pozostaje wyłączony, żeby Tenetmap działał offline i bez dodatkowych zależności.

### Agenci w terminalu i na desktopie

Zewnętrzny agent łączy się z serwerem MCP Tenetmap jako klient. Punktem wejścia jest rozmowa użytkownika z agentem. Na prośbę „pokaż otwarte zadania” wystarcza odczyt. Na prośbę „podejmij zadanie dotyczące ponowienia płatności” agent wybiera pasujący wpis, podejmuje go i po wykonaniu zgłasza wynik. Inny klient może później odczytać to samo zadanie po ID. Mapa służy do śledzenia pracy i przeglądania zmian.

**Odbiór etapu C**

- [ ] W terminalu proszę agenta o zapisanie zadania. W aplikacji desktopowej proszę drugiego agenta o znalezienie i podjęcie tego zadania. Po zgłoszeniu wyniku mogę go odczytać w obu klientach i w widokach zadań Tenetmap.
- [ ] Na dużej mapie, np. z `mcp-client large-map`, panel z Claude zmienia jeden krok. Widzę postęp i mogę zatrzymać pracę. Agent dostał tylko zakres i pasujące założenia.
- [ ] W nowym repozytorium uruchamiam `tenetmap connect`, zatwierdzam różnicę i startuję Claude Code oraz Codex. Oba dostają spis założeń na starcie sesji. Claude Code 2.1.334 sprawdziliśmy w testowym repozytorium: dostał spis założeń na starcie, hook przed poleceniem zadziałał, a MCP przyjął token z `headersHelper`. Bez zaakceptowanego zaufania do katalogu Claude Code nie uruchamia `headersHelper`, co `tenetmap doctor` wykrywa. Próba z Codex jest jeszcze do zrobienia.
- [x] Klient MCP w wersji 2025-11-25 i klient w wersji 2026-07-28 przechodzą ten sam scenariusz z `mcp-client`. Sprawdzone testami kontraktowymi w `contract/` i w CI przez `tests/e2e` w obu wersjach i z Claude Code 2.1.334, który połączył się w wersji 2026-07-28 bez `initialize`.

## 8. Etap D: kod i GitHub

Odłożone. Termin wybiera właściciel projektu.

**Zadania nie są kopiowane na GitHuba.** Lustro zadań jako issues, z mapą w plikach w gałęzi, powstało poza kolejnością i zostało usunięte: zadania żyją tylko w aplikacji, żeby praca miała jedno źródło prawdy ([decisions.pl.md](decisions.pl.md)). GitHub łączy się przez pull requesty, czyli punkt 3 poniżej. Jego pierwsza część jest zbudowana.

1. **Powiązania kodu z mapą.** Plik `.tenetmap/bindings.yml` w repozytorium kodu przypisuje wzorce ścieżek do ID elementów i założeń. Plik ma wersję, a wynik analizy podaje regułę, która zadziałała.
2. **Analiza lokalna.** `tenetmap impact --base main` wskazuje elementy i założenia dotknięte przez diff. Uwzględnia zmianę nazwy pliku i podaje pliki bez reguły. Narzędzie MCP `get_change_impact` i filtr **Wpływ tej zmiany** korzystają z tego samego modułu.
3. **GitHub.** Zbudowane dla aplikacji lokalnej: Tenetmap czyta pull requesty repozytoriów projektu i pokazuje przy zadaniach ich stan, CI, recenzje i commity, z narzędziem `link_pull_request` i znaczkiem na wierszu albo karcie zadania na stronie **Zadania** ([README](../README.pl.md#pull-requesty-z-githuba-przy-zadaniach)). Aplikacja lokalna nie ma publicznego adresu, więc zamiast odbierać webhooki pyta GitHuba co jakiś czas, tokenem tylko do odczytu. Jeszcze do zrobienia: wpisy w historii zadania, gdy pull request zostaje podpięty, scalony albo dostaje prośbę o poprawki, te same nowości w skrzynce agenta, a dla hostowanego trybu zespołowego GitHub App z webhookami, weryfikacją podpisu i deduplikacją według `X-GitHub-Delivery`.
4. **Kontrola w CI.** Akcja GitHub dopisuje do PR komentarz z założeniami, których dotyczy zmiana. Na początku tylko informuje. Później może wymagać odwołania do ID założenia w opisie PR.
5. **Adaptery.** Wspólny interfejs dla kolejnych platform, np. GitLab, Jira i Azure DevOps.

**Odbiór etapu D**

- [ ] **Pull request.** Podpinam istniejący PR. Widzę jego stan, autorów recenzji, moment żądania poprawek, późniejszą rewizję i informację o scaleniu albo zamknięciu. Sprawdzone na atrapie GitHuba w `internal/pulls`; próba na prawdziwym repozytorium z recenzjami jest jeszcze do zrobienia. W trybie zespołowym z webhookami: dwie identyczne dostawy dają jedno zdarzenie, a spóźniona dostawa nie cofa aktualnego stanu.
- [ ] **Wpływ kodu.** Zmieniam jeden plik przykładowej polityki. Widzę bezpośrednie trafienia, pośrednio powiązany raport i agenta pracującego nad inną dotkniętą gałęzią. Sprawdzam także zmianę nazwy, plik bez reguły i nową rewizję PR. Dla równoważnego diffu oraz tej samej wersji reguł CLI, MCP i interfejs zgadzają się co do trafień.

## 9. Etap E: wydanie open source

Gotowe:

- **Licencja.** MIT w pliku `LICENSE` i w polu `license` w `package.json`. Zależności są zgodne: pakiety JS mają licencje MIT, ISC, BSD-3-Clause i Apache-2.0 (Mermaid, ładowany tylko dla diagramu, wnosi też `robust-predicates` na licencji Unlicense, DOMPurify na MPL-2.0 albo Apache-2.0, używane bez zmian; `elkjs`, układ ELK na licencji EPL-2.0 albo GPL-3.0-or-later, decyzją właściciela z 2026-12-07 nie wchodzi do budowania z powodu tej licencji, więc Mermaid układa diagramy własnym dagre), a serwer i polecenia w Go korzystają z biblioteki standardowej oraz sterownika SQLite `modernc.org/sqlite` i jego zależności, na licencjach BSD-3-Clause i MIT (lista w `go.mod`). Informacje o licencjach bibliotek frontendu są w plikach `.LEGAL.txt` obok skryptów w `web/assets/`.
- **Język.** Kod pisze po angielsku, a polskie tłumaczenie jest w `locales/pl.json`, wspólnym dla serwera, `tenetmap` i interfejsu (`internal/i18n`, `src/i18n.mjs`). Serwer odpowiada w języku żądania: z przełącznika języka, a bez niego w języku przeglądarki. `tenetmap` mówi językiem powłoki. `internal/i18n/catalog_test.go` sprawdza, że katalog tłumaczy dokładnie oznaczone teksty i zachowuje ich pola. Dokumentacja jest po angielsku, z polską wersją obok każdego pliku.
- **Dane i migracje.** SQLite ma numerowane migracje schematu. `internal/upgrade` otwiera zrzuty baz zapisanych przez kod schematów 1–6 (`internal/upgrade/testdata/schema-N.sql`) i sprawdza, że mapy, szkice, historia, wyniki zadań i połączenia agentów przechodzą aktualizację bez zmian. Przed każdą nową migracją powstaje zrzut bieżącego schematu (`UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture`). `tenetmap export` i `tenetmap import` przenoszą projekt w pliku JSON, bez tokenów i bez notatek, stron wiki i artefaktów Atlasa. Import nigdy nie zastępuje istniejącego projektu, a z `--as` tworzy kopię z nowymi ID szkiców.
- **CI.** `.github/workflows/ci.yml` uruchamia w GitHub Actions testy Go i JS oraz buduje programy, frontend i obraz. Na świeżym kontenerze przechodzi scenariusz MCP w obu wersjach protokołu oraz eksport i import projektu (`go run ./tests/e2e`), a także zatwierdzenie szkicu agenta w przeglądarce (`tests/e2e/browser.mjs`). Dependabot pilnuje zależności JS, obrazów bazowych i akcji.
- **Bezpieczeństwo.** [security.pl.md](security.pl.md) opisuje model zagrożeń: kto ma jaki dostęp, zabezpieczenia (pętla zwrotna, nagłówki `Host` i `Origin`, tokeny MCP zapisane jako skróty, decyzje tylko dla człowieka) i ich granice. Interfejs nie ma logowania, więc nie wolno go wystawiać w sieci. Agent z powłoką na tym samym komputerze może ustawić te nagłówki i podać się za właściciela, dlatego polecenia agentów powinny działać w piaskownicy bez sieci. Tryb zespołowy wymaga logowania i TLS.

Do zrobienia:

1. **Wydania.** Obraz Docker w GitHub Container Registry dla amd64 i arm64, wersje według semver, `CHANGELOG.md` i notatki do wydań. Start jednym poleceniem `docker compose up -d` z trwałym wolumenem danych. Polecenia `tenetmap` i `mcp-headers` jako pliki wykonywalne Go dla Linuksa i macOS (amd64, arm64) w wydaniu, obok tych, które obraz udostępnia pod `/download/` i instaluje skryptem `curl -fsS http://127.0.0.1:8765/install.sh | sh`; `tenetmap impact` dojdzie razem z etapem D.
2. **Dokumentacja dla nowych osób.** README wyjaśnia, do czego służy Tenetmap, pokazuje zrzuty ekranu obecnego interfejsu, start w trzech poleceniach oraz podłączenie Claude Code i Codex. Osobne dokumenty opisują architekturę, model danych i kontrakt MCP. Do tego `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, szablony zgłoszeń i ten plan jako roadmapa.
3. **Demo.** Fikcyjny proces zamówienia z odrzuconą płatnością z `internal/store/demo.json` ma już zadania w statusach Do zrobienia, W toku, Zablokowane, Do recenzji i Zakończone. Dostanie zadania w statusach Triaż, Backlog i Anulowane, iterację i kamień milowy, wiążące założenia, uczestników i oczekujący szkic. Drugim przykładem może być własna mapa Tenetmap z jego założeniami i tym planem. Generator `mcp-client large-map` służy do prób wydajności.

**Odbiór etapu E**

- [ ] Osoba, która nie zna polskiego, uruchamia Tenetmap na czystym komputerze jednym poleceniem z README. Otwiera demo i łączy Claude Code albo Codex z własnym repozytorium.
- [ ] Repozytorium i obraz nie zawierają tokenów, prywatnych map ani danych z `.local/`.
- [ ] CI przechodzi na świeżym forku. Kroki CI już przechodzą lokalnie na obrazie zbudowanym z repozytorium.
- [ ] Aktualizacja z wersji 0.1.0 do kolejnej zachowuje mapy, szkice i historię. Tak samo są już sprawdzane bazy schematów 1–6 (`internal/upgrade`). Zrzut bazy wydania 0.1.0 dojdzie przy wydaniu.

## 10. Etap F: projekty, zadania i wiedza

Gotowe. Tenetmap stał się narzędziem do prowadzenia projektów i zadań z mapą pod spodem, a agenci dostali wiedzę, którą prowadzą dla siebie nawzajem.

1. **Zadania.** ID `KLUCZ-n` z klucza projektu, osiem statusów z zasadami przejść, których serwer pilnuje w interfejsie i w MCP, triaż nowych zadań agentów i zadania bez miejsca na mapie (`free_tasks`) jako opcje projektu, zadania poprzedzające, powiązane, duplikaty, podzadania, oszacowanie i historia opisana słowami.
2. **Planowanie.** Iteracje z wykresem burn-up, kamienie milowe, karta projektu i aktualizacje statusu z kondycją w **Przeglądzie** projektu oraz **Projekty** jako tabela z osią czasu. Iterację kończy właściciel od jej ostatniego dnia, w oknie, w którym wybiera, dokąd trafi każde niedokończone zadanie, albo serwer, gdy zacznie się następna iteracja, chyba że właściciel wyłączy **Kończ automatycznie iteracje, które minęły** (`keep_iterations_open`): jej niedokończone zadania przechodzą dalej ze zmianą w historii, aktualizacja statusu podsumowuje zamknięcie, a zakończona iteracja zostaje taka, jaka była, i nie przyjmuje już zadań. Jej raport podaje liczby, wykres spalania i prędkość, na żywo do zamknięcia, a od niego ostatecznie. Agenci dostają plan w `get_inbox`, `get_task`, `claim_task` i w hookach sesji, `list_work` wymienia zadania iteracji albo kamienia milowego, a `propose_task_change` proponuje iterację zadania.
3. **Nawigacja.** Menu boczne ze stronami projektu, **Skrzynka** i **Moje zadania** obejmujące wszystkie projekty, menu poleceń, które działa też na zadaniu, G i litera, żeby przejść do strony, oraz `?` z każdym skrótem.
4. **Strona Zadania i okno zadania.** Lista i tablica z zakładkami widoków, zapisane widoki przechowywane na serwerze, filtry, opcje wyświetlania, zmiana wielu zadań naraz, z przyciskiem **Cofnij** dla zmian pól i usunięć, i kosz, który trzyma usunięte zadania przez 30 dni. Okno zadania zmienia właściwości na miejscu, pokazuje powiązania i opisuje historię słowami, a w **Triażu** właściciel decyduje o nowych zadaniach, także z klawiatury.
5. **Wiedza.** Notatki z kategoriami i zakresami, strony wiki i dokumentacja projektu z każdą wersją, artefakty, klucz `knowledge` w `get_task`, `claim_task` i `get_element_context`, przekazania z `record_result` oraz tytuły przypiętych notatek i stron na starcie sesji. **Wiki**, **Pamięć** i **Artefakty** pokazują ją ludziom, a **Dokumentacja**, **Kod**, **Grafy kodu** i **Log zmian** czytają podpięte repozytorium.
6. **Ładowanie.** Diagramy Mermaid i ikony plików drzewa kodu wczytują się na żądanie z `web/chunks/`, a serwer wysyła te pliki z długim czasem przechowywania w pamięci podręcznej.

Pracę sprawdziliśmy testami Go i JS oraz w przeglądarce, w miarę jak powstawała każda strona. To, co jeszcze zostało, jest w wierszach etapu F w punkcie [Czego brakuje](#3-czego-brakuje).

## 11. Kolejność i rozmiar

| Krok | Zakres | Rozmiar | Uwagi |
|---|---|---|---|
| 1 | Etap A: praca widoczna na mapie | Duży | Gotowe |
| 2 | Etap F: projekty, zadania i wiedza | Bardzo duży | Gotowe. Zostały kopia wiedzy w eksporcie, usuwanie starych wersji stron wiki i plan dla sesji, która zaczyna się późno |
| 3 | Etap C: panel, `tenetmap connect`, MCP | Średni | Podłączenie repozytorium i protokół MCP są gotowe. Zostały panel na dużej mapie i próba z Codex |
| 4 | Etap E: przygotowanie wydania 0.1.0 | Duży | Licencja, język, migracje, CI i bezpieczeństwo są gotowe. Zostały wydania, dokumentacja dla nowych osób i demo |
| 5 | Etap B: jeden model założeń i decyzji | Średni | Może wejść do wydania 0.2 |
| 6 | Etap D: kod i GitHub | Bardzo duży | Najpierw pull requesty przy zadaniach. Reszta po decyzji właściciela |

Rozmiary są względne. Proponowane pierwsze wydanie 0.1.0 obejmuje to, co działa dziś, z etapami A i F, oraz kończy etapy C i E. Główna wartość Tenetmap, czyli agenci trzymający się założeń i człowiek kierujący ich pracą, działa bez GitHuba. Wersje 0.x działają lokalnie dla jednej osoby. Serwer zespołowy z logowaniem przyjdzie po pierwszych użytkownikach.

### Migracja z SQLite do PostgreSQL

Termin migracji pozostaje otwarty. Przed przełączeniem aplikacji przeniesiemy kopię istniejącej bazy i sprawdzimy kompletność map, szkiców, zadań, wykonawców i historii. Na PostgreSQL powtórzymy test dwóch niezależnych agentów podejmujących równocześnie to samo zadanie. Dokładnie jedna transakcja ma zapisać wykonawcę, status i wpis w historii, a drugi agent ma otrzymać konflikt.

## 12. Ryzyka

- **Zmiany w Claude Code i Codex.** Format hooków i konfiguracji MCP się zmienia. Hooki pozostają cienkie, a `tenetmap doctor` i CI sprawdzają je na bieżących wersjach.
- **Dopasowanie słowne.** `check_change` nie łączy synonimów. Agent nadal czyta całe grupy założeń przez `get_rules`, a dopasowanie po znaczeniu jest opcją z etapu C.
- **Duże mapy i wiele osób.** Projekt jest zapisany jako jeden dokument JSON. Przy tysiącach elementów spowalnia to zapis i utrudnia równoczesną pracę wielu osób. Tryb zespołowy wymaga osobnych tabel i migracji.
- **Model zaufania.** Interfejs ufa każdemu, kto ma dostęp do lokalnego portu. README i [security.pl.md](security.pl.md) jasno zabraniają wystawiania go w sieci bez logowania.
- **Utrzymanie po wydaniu.** Zgłoszenia i pytania zajmą czas. Pomogą szablony zgłoszeń, jasno opisany zakres i oznaczone zadania dla nowych osób.
- **Zmiany protokołu MCP.** Wersja 2026-07-28 zmienia transport. Obsługa dwóch wersji i testy zgodności ograniczają to ryzyko.
