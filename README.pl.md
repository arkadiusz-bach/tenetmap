# Tenetmap

[English](README.md) · Polski

Tenetmap prowadzi projekty i zadania ludzi oraz agentów programistycznych na wspólnej mapie każdego projektu. Ludzie planują pracę w projektach, iteracjach i kamieniach milowych i śledzą ją na liście albo na tablicy. Agenci tworzą, podejmują i kończą zadania przez MCP i hooki sesji, a ich wyniki przyjmuje człowiek. Pod zadaniami leży mapa, która zbiera plan, wiążące założenia i decyzje: agenci czytają z niej zasady i proponują zmiany jako szkice, a człowiek ogląda różnice i zatwierdza wybraną wersję. Agenci prowadzą też notatki, strony wiki i artefakty dla tego, kto będzie pracował nad projektem po nich. Pierwsze uruchomienie tworzy przykładowy proces zamówienia z zadaniami przypiętymi do węzłów i przejść.

![Główna mapa przykładowego procesu zamówienia](docs/images/map-overview.webp)

*Przykładowy proces zamówienia, nad którym pracują ludzie i agenci. Każdy krok pokazuje, kto nad nim pracuje (Anna, Marek, Codex albo Claude), ile jego zadań jest zakończonych i pasek postępu; małe znaczniki pokazują wyniki do przyjęcia i pracę agentów, a kroki, nad którymi agent właśnie pracuje, świecą. Przyciski **Czeka na mnie**, **Moja praca** i **Agenci** nad mapą wyróżniają kroki z wynikami, które czekają na Ciebie, z Twoimi zadaniami albo z zadaniami agentów. Zrzuty ekranu pokazują angielską wersję interfejsu.*

Tenetmap 0.x działa lokalnie dla jednej osoby, w Dockerze albo ze źródeł.

Aktualny zakres i decyzje dotyczące produktu i interfejsu opisuje [docs/decisions.pl.md](docs/decisions.pl.md). Jak agenci dostają założenia z mapy, pracują nad zadaniami i prowadzą wiedzę dla siebie nawzajem oraz jak Tenetmap chroni założenia przed cichą zmianą, opisuje [docs/agents.pl.md](docs/agents.pl.md). Czego jeszcze brakuje, opisuje [plan rozwoju](docs/roadmap.pl.md).

## Uruchomienie w Dockerze

Z katalogu projektu uruchom aplikację za pomocą Docker Compose v2. Pierwsze budowanie pobierze obrazy Node.js, Go i Debiana, moduły Go oraz biblioteki frontendu. Gotowy kontener uruchamia serwer w Go, SQLite, interfejs React Flow i testowy endpoint MCP. Lokalny tryb demonstracyjny działa offline.

```sh
docker compose up --build -d --wait
docker compose ps
```

Otwórz [mapę projektu](http://127.0.0.1:8765/). Możesz edytować diagramy, przygotowywać szkice w panelu asystenta i zatwierdzać zmiany. Lokalna aplikacja działa bez logowania, więc nie wystawiaj jej w sieci. Model zagrożeń opisuje [docs/security.pl.md](docs/security.pl.md).

Port 8765 jest dostępny na pętli zwrotnej hosta. Pod adresem [/healthz](http://127.0.0.1:8765/healthz) możesz sprawdzić gotowość usługi. Aby zobaczyć logi, użyj `docker compose logs tenetmap`. Polecenie `docker compose down` zatrzymuje aplikację, a kolejne `docker compose up -d` otwiera tę samą bazę i korzysta z tych samych kluczy w wolumenie `tenetmap_data`.

## Pierwsza zmiana mapy

1. Na mapie „Order system” wybierz strzałkę **Declined**. W panelu **Asystent** wybierz agenta **Demo lokalne** i wpisz „Dodaj ponowienie płatności po pierwszym odrzuceniu”. Przykładowa mapa jest po angielsku w obu językach interfejsu.
2. Otwórz szkic. Wybierz na liście zmienioną strzałkę, rozwiń różnice jej pól i sprawdź nowy warunek. W drugiej karcie otwórz podstawowy adres mapy, aby równocześnie obejrzeć zatwierdzony przebieg.
3. Zatwierdź wyświetloną wersję, odrzuć ją albo podaj autorowi uwagi. Po zatwierdzeniu druga karta odświeży się w ciągu kilku sekund. W historii projektu pojawią się autor, recenzent, czas i zestaw zmian.
4. Wybierz **Nowy projekt** w menu projektu i wpisz nazwę. Projekt bez modelu usług otwiera się na stronie startowej z trzema kartami: założenia (dodaj pierwsze), tablica zadań i polecenie, które podłącza agenta przez MCP, z przyciskiem kopiowania. Gdy agent zapisze pierwszą usługę, startem projektu staje się System.

![Szkic w recenzji](docs/images/draft-review.webp)

*Szkic, który Claude przysłał przez MCP. Nowy krok i przejścia są zielone, a zmieniona karta jest pomarańczowa. Szkic zmienia założenia kroku, więc jego zatwierdzenie wymaga potwierdzenia.*

Aby usunąć projekt, otwórz go i kliknij **⋯** obok nazwy projektu nad mapą. Wybierz **Usuń projekt…**, wpisz dokładną nazwę projektu w oknie potwierdzenia i kliknij **Usuń projekt**. Po usunięciu ostatniego projektu możesz utworzyć kolejny przyciskiem **Nowy projekt**.

## Zadania i projekty w interfejsie

Pracę planuje się i śledzi na stronach menu bocznego oraz w oknie zadania. Tabela [Klawiatura](#klawiatura) na końcu tej sekcji wymienia wszystkie klawisze.

### Menu boczne

Na górze menu bocznego przełącznik projektów zmienia bieżący projekt, **Szukaj…** otwiera menu poleceń, a przycisk obok zaczyna nowe zadanie. Dalej są **Skrzynka** i **Moje zadania**, a potem trzy grupy, które zwija kliknięcie ich nazwy: **Pracownia**, a w niej **Projekty**; bieżący projekt pod własną nazwą, a w nim **Przegląd**, **Zadania**, **Triaż**, **Iteracje**, **Praca zespołu** i **Zależności**; oraz **Wiedza**, a w niej **Wiki**, **Dokumentacja**, **Pamięć**, **Artefakty**, **Kod**, **Grafy kodu** i **Log zmian**. Między projektem a **Wiedzą** stoi menu Systemu, czyli modelu projektu według usług: pod **Systemem** jest mapa Systemu projektu opisanego w modelu scenariuszy (C4 od kontekstu po kod, ze scenariuszami na niej), a w innym projekcie drzewo Systemu od przeglądu usług aż po kroki każdej funkcji i **Relacje**, a pod **Wiedzą i zmianami** są **Założenia**, **Weryfikacja z kodem**, **Propozycje** i **Historia**. **Triaż** jest widoczny, dopóki projekt ma włączoną jego opcję albo czekają w nim zadania. Na dole są **Uczestnicy**, **Dostęp agentów**, **Ustawienia projektu**, przycisk **Serwer MCP** i Twoje menu użytkownika.

### Skrzynka i Moje zadania

**Skrzynka** zbiera to, co czeka na Twoją decyzję, w tym projekcie albo we wszystkich: szkice mapy, wyniki do przyjęcia, proponowane zmiany zadań, pytania agentów i nowe zadania w triażu. Większość decyzji zapada na miejscu: przyjmujesz wynik, przyjmujesz albo odrzucasz proponowaną zmianę, odpowiadasz na pytanie, a nowe zadanie przyjmujesz jako **Do zrobienia** albo odrzucasz z opcjonalnym powodem. **Otwórz** pokazuje szkic w **Propozycjach** Systemu, a **Otwórz triaż** nowe zadanie w **Triażu**. Inna pozycja otwiera się na swojej stronie, pytanie w **Pracy zespołu**, a pozostałe w **Zadaniach**, razem z oknem swojego zadania, gdy je ma.

**Moje zadania** wymieniają Twoje zadania ze wszystkich projektów, pogrupowane według projektu, w dwóch zakładkach: **Przypisane do mnie**, czyli otwarte, chyba że włączysz **Pokaż zamknięte zadania**, oraz **Utworzone przeze mnie**. Wiersz otwiera okno zadania w jego projekcie.

### Projekty i przegląd projektu

**Projekty** to tabela wszystkich projektów z ich statusem, kondycją według ostatniej aktualizacji, liderem, terminem, postępem, otwartymi zadaniami i tym, co w nich czeka na Ciebie, sortowana według nazwy, terminu albo postępu. Pod nią oś czasu pokazuje projekty, które mają datę rozpoczęcia i termin, z kamieniami milowymi otwartego projektu, najbliższym kamieniem milowym każdego innego projektu i linią dzisiejszego dnia. Wiersz otwiera **Przegląd** projektu.

**Przegląd** zawiera kartę projektu edytowaną na miejscu: podsumowanie w jednym zdaniu, status projektu (**Backlog**, **Zaplanowane**, **W toku**, **Wstrzymane**, **Ukończone** albo **Anulowane**), lidera, datę rozpoczęcia i termin, ikonę i kolor oraz opis w Markdownie. Pod nią są postęp pracy z odnośnikami do pasujących zadań, bieżąca iteracja, kamienie milowe i aktualizacje statusu. Aktualizacja ma kondycję, **Zgodnie z planem**, **Zagrożony** albo **Poza planem**, i treść, a agenci czytają najnowszą. Zakończenie iteracji dodaje aktualizację, która ją podsumowuje ([Iteracje i kamienie milowe](#iteracje-i-kamienie-milowe)). Projekt, w którym nic jeszcze nie zaplanowano, w miejscu iteracji i kamieni milowych pokazuje trzy kroki: opisz projekt, dodaj kamień milowy i zaplanuj iterację.

### Strona Zadania

![Tablica strony Zadania z kolumnami Do zrobienia, W toku, Zablokowane i Do recenzji](docs/images/task-board.webp)

*Zakładka **Aktywne** jako tablica. Karta pokazuje priorytet, ID, tytuł, etykiety, termin, oszacowanie, iterację, kamień milowy, podzadania i wykonawcę, agenta jako robota; **Czeka na Ciebie** oznacza wynik do przyjęcia.*

**Zadania** pokazują zadania projektu jako listę pogrupowaną według statusu albo jako tablicę kolumn. Najpierw są zakładki **Aktywne** (Do zrobienia, W toku, Zablokowane i Do recenzji), **Backlog** i **Wszystkie**, a po nich zapisane widoki projektu. **+** za zakładkami zapisuje to, co pokazuje strona, jako nowy widok, a menu otwartego widoku zmienia jego nazwę, aktualizuje go bieżącymi ustawieniami, porzuca Twoje zmiany albo go usuwa. Zapisane widoki są przechowywane na serwerze razem z projektem, więc każda przeglądarka pokazuje te same. Otwartą zakładkę, filtry i wyświetlanie ta przeglądarka zapamiętuje osobno dla każdego projektu.

**Filtr** zawęża zadania według statusu, wykonawcy, priorytetu, etykiety, iteracji, kamienia milowego, autora, elementu mapy albo terminu oraz szybkimi filtrami **Czeka na mnie**, **Moje**, **Agenci** i **Nieprzypisane**. Zadanie przechodzi przez filtr, gdy ma którąkolwiek z wybranych w nim wartości, a widać je, gdy przechodzi przez wszystkie filtry. Działające filtry stoją pod paskiem jako małe przyciski. **Wyświetlanie** ustawia układ, grupowanie (status, wykonawca, priorytet, iteracja, kamień milowy, obszar mapy, etykieta albo bez grupowania), kolejność (ręczna, priorytet, termin, ostatnia zmiana, utworzenie albo oszacowanie), to, czy podzadania stoją pod zadaniem nadrzędnym i czy widać puste grupy, oraz właściwości, które pokazuje wiersz albo karta.

Na tablicy kartę przesuwa się przeciąganiem: do innej kolumny, w górę albo w dół w kolejności ręcznej albo do innego pasa, co nadaje jej wykonawcę, priorytet, iterację albo kamień milowy tego pasa; pas zakończonej iteracji tylko grupuje. Podczas przeciągania kolumny, które by ją odrzuciły, wyglądają na niedostępne, a karta upuszczona w takiej kolumnie mówi dlaczego. Przeciągnięcie wyniku z **Do recenzji** na **Zakończone** przyjmuje go, a kolejność ręczna w **Do zrobienia** to kolejka, z której agenci biorą pracę. **+** przy grupie albo kolumnie otwiera krótki formularz nowego zadania: tytuł, w którym `#etykieta`, `@osoba` i `!high` ustawiają etykiety, wykonawcę i priorytet, potem status początkowy (Triaż, Backlog albo Do zrobienia), element mapy, wykonawcę i priorytet. Enter dodaje zadanie i zostawia formularz otwarty dla następnego.

Zadania zaznacza się klawiszem `x`, polem wyboru wiersza albo kliknięciem karty z wciśniętym Shift, Ctrl albo Cmd. Pasek zmienia wtedy status, wykonawcę, priorytet, etykiety, oszacowanie albo iterację wszystkich naraz albo je usuwa. Gdy część z nich zmieniła się w międzyczasie, komunikat mówi, ile zadań zmiana objęła i które zostało bez zmian. Po zmianie pola, przeniesieniu jednego zadania albo usunięciu krótki komunikat pozwala ją cofnąć przyciskiem **Cofnij**; zmiana statusu kilku zadań naraz go nie ma. **Cofnij** wycofuje tylko to, co zrobiła zmiana, a zadanie, które od tej pory znów się zmieniło, zostawia i mówi o tym. Gdy **Cofnij** zmiany albo przeniesienia przywróciłoby zadanie do zakończonej iteracji, serwer odmawia, a aplikacja pokazuje jego komunikat, na przykład „Iteracja 2 jest zakończona.”; **Cofnij** usunięcia przywraca zadanie tak jak **Kosz** ([Iteracje i kamienie milowe](#iteracje-i-kamienie-milowe)). Menu strony zawiera limity pracy w toku, a gdy jakieś zadanie zostało usunięte, także **Kosz**, który trzyma usunięte zadania przez 30 dni.

Gdy aktywny jest wiersz albo karta, `j` i `k` albo strzałki przechodzą do następnego albo poprzedniego zadania, `Enter` je otwiera, `s`, `a`, `p`, `l`, `e` i `i` otwierają menu jego statusu, wykonawcy, priorytetu, etykiet, oszacowania albo iteracji, a `.` menu wszystkich jego akcji.

### Okno zadania

![Okno zadania nad stroną Zadania, z jego właściwościami i aktywnością](docs/images/task-window.webp)

*Okno zadania przydzielonego agentowi: status i ID, tytuł, właściwości z ich menu, opis, podzadania i lista kontrolna, a obok kolumna **Aktywność** z historią zmian i polem komentarza.*

Zadanie otwiera się w oknie nad bieżącą stroną, a adres wskazuje je parametrem `?task=`. Na górze są jego status, ID (kliknięcie je kopiuje) i **Edytuj**, które otwiera cały formularz; tytuł, opis i kryterium odbioru zmienia się też na miejscu. Menu statusu proponuje tylko przejścia, na które pozwala serwer. Wynik w **Do recenzji** przechodzi do **Zakończone**, gdy go przyjmiesz, albo wraca do **W toku** z prośbą o poprawki. **Anulowane** otwiera krótki formularz z opcjonalnym powodem i opcjonalnym zadaniem, którego to zadanie jest duplikatem. Zamknięte zadanie mówi, kto je przyjął albo anulował, a **Otwórz ponownie** przywraca je do pracy.

Pod tytułem stoją właściwości, każda z własnym menu: wykonawca, priorytet, termin, oszacowanie, iteracja, kamień milowy, osoba, która odbiera wynik, etykiety i elementy mapy. Dalej są podzadania, checklista, **Co dostanie następny agent** (notatki, strony wiki i artefakty, które agent dostaje z tym zadaniem, oraz formularz notatki dla następnego) i powiązania: **Zablokowane przez** wymienia zadania poprzedzające, **Blokuje** zadania, które czekają na to zadanie, **Powiązane** zadania połączone w obie strony (dodawane i usuwane tutaj), a **Duplikat zadania** i **Duplikaty** to duplikaty. Kolumna **Aktywność** ma trzy zakładki: **Wszystkie**, **Komentarze** i **Historia**. Historia opisuje każdą zmianę słowami, na przykład „Do zrobienia → W toku” albo pole z jego starą i nową wartością. Komentarz wzmiankuje uczestnika przez `@` i może odpowiadać na inny komentarz w jego wątku.

Menu poleceń działa też na zadaniu. Otwarte nad oknem zadania albo przy aktywnym wierszu lub karcie zadania zaczyna się od sekcji tego zadania: **Zmień status…**, **Przypisz do…**, **Przypisz mnie**, **Zmień priorytet…**, **Przenieś do iteracji…**, **Kopiuj ID zadania**, **Kopiuj link do zadania** oraz, z wiersza, **Otwórz zadanie**. Wybór zakończony `…` otwiera w menu własną listę, a Backspace w pustym polu wraca do poprzedniej.

### Triaż

**Triaż** wymienia nowe zadania, które czekają na Twoją decyzję, od najstarszego, a wybrane zadanie stoi obok listy. **Przyjmij** przenosi je do **Do zrobienia**, a jego menu proponuje też **Backlog**. **Oznacz jako duplikat** anuluje je jako duplikat wskazanego zadania, a **Odrzuć** anuluje je z opcjonalnym powodem. Przed decyzją możesz tam ustawić wykonawcę i priorytet. `j` i `k` przechodzą po liście, `1` przyjmuje, `2` otwiera wybór zadania, którego to jest duplikat, `3` otwiera formularz odrzucenia, a `Enter` otwiera okno zadania. Zadanie trafia do triażu, gdy ktoś je tam utworzy. Z opcją **Nowe zadania od agentów czekają w triażu** w **Ustawieniach projektu** czeka tu każde zadanie utworzone przez agenta, poza podzadaniem własnego zadania agenta w Do zrobienia, W toku, Zablokowane albo Do recenzji i zadaniem panelu **Asystent**.

### Iteracje i kamienie milowe

Iteracja to przedział czasu pracy z numerem, opcjonalną nazwą i datami. **Iteracje** wymieniają bieżącą iterację, nadchodzące i minione, każdą z datami, liczbą pozostałych dni albo dni do jej początku, postępem jej zadań w zadaniach i punktach oraz, gdy już się zaczęła, małym wykresem burn-up. Pod bieżącą iteracją są jej zadania według statusu. Iteracja, której ostatni dzień minął, mówi „Minęła” z tym dniem, dopóki nie zostanie zakończona. Zakończona mówi zamiast tego, jak i kiedy ją zakończono, na przykład „Zakończona automatycznie 14 gru” po zamknięciu przez serwer albo „Zakończona 13 gru przez” i imię osoby, która ją zakończyła, a jej postęp i wykres burn-up kończą się na zamknięciu. Iteracje nigdy na siebie nie zachodzą, a numer nie wraca, także po usunięciu iteracji.

Kamień milowy to cel z nazwą, opcjonalnym terminem i krótkim opisem. **Przegląd** wymienia kamienie milowe według terminu z postępem ich zadań i oznacza następny. Zadanie dołącza do iteracji albo kamienia milowego w swoim oknie albo po przeciągnięciu do odpowiedniego pasa na tablicy pogrupowanej według iteracji albo kamienia milowego, a do iteracji także klawiszem `i` albo paskiem na stronie **Zadania** i poleceniem **Przenieś do iteracji…** w menu poleceń. Zadania tracą usuniętą iterację albo usunięty kamień milowy. Iteracje i kamienie milowe planują ludzie, a agenci je czytają ([docs/agents.pl.md](docs/agents.pl.md#plan-projektu)).

Iterację kończy się od jej ostatniego dnia przyciskiem **Zakończ iterację** obok niej na stronie **Iteracje**. Okno liczy zadania zrobione, zrobione punkty spośród wszystkich, gdy zadania mają oszacowania, i zadania niedokończone, czyli te, które nie mają statusu **Zakończone** ani **Anulowane**. Przy „Dokąd trafią niedokończone zadania” proponuje następną iterację, czyli najwcześniejszą niezakończoną, która zaczyna się po końcu tej, potem **Brak iteracji** i pozostałe niezakończone iteracje, a wybrana jest następna iteracja albo, gdy takiej nie ma, **Brak iteracji**. Wymienia niedokończone zadania, każde z własnym celem, który idzie za celem wszystkich, dopóki się go nie zmieni. Przed ostatnim dniem według własnego kalendarza serwer odmawia, na przykład „Iterację 2 można zakończyć od jej ostatniego dnia, 2026-12-13.”, a okno pokazuje jego komunikat. Zamknięcie przenosi niedokończone zadania bez zmiany ich statusu, a każde przeniesienie to zmiana iteracji zadania dokonana przez właściciela, opisana w jego historii jako „przeniesione z iteracji 2 do iteracji 3” albo „pozostawione bez iteracji po zakończeniu iteracji 2”.

Iteracja zachowuje fakty zamknięcia: kiedy i kto ją zakończył, czy zrobił to serwer, ile jej zadań zrobiono, z ich punktami, ile anulowano i dokąd trafiło każde niedokończone zadanie. Aktualizacja statusu od właściciela podsumowuje zamknięcie w jednym zdaniu, na przykład „Iteracja 2 zakończona: zrobione 7 (29 pkt), przeniesione 4 — 3 do iteracji 3, 1 bez iteracji.”, z kondycją **Zgodnie z planem**, gdy nic nie przeniesiono, **Poza planem**, gdy przeniesiono ponad połowę zadań iteracji, i **Zagrożony** w pozostałych przypadkach. **Przegląd** pisze to zdanie w języku czytelnika, a pod nim jest **Otwórz raport**, dopóki projekt ma tę iterację. Dopóki jest najnowszą aktualizacją, agenci dostają ją z planem ([docs/agents.pl.md](docs/agents.pl.md#plan-projektu)).

Skrypt kończy iterację wywołaniem `POST /api/project/meta` lokalnego API interfejsu, wysłanym z nagłówkiem `Origin` aplikacji ([Połączenie MCP](#połączenie-mcp)), z treścią w rodzaju `{"project_id": "orders", "action": "cycle_complete", "cycle_id": "<jej ID>"}`: bez `to` niedokończone zadania trafiają tam, gdzie wysłałoby je okno, `to` wysyła je do iteracji o podanym ID albo, z `null`, zostawia bez iteracji, a `moves` wysyła pojedyncze zadania gdzie indziej, na przykład `{"ORD-12": null}`.

Serwer sam kończy iterację, której ostatni dzień minął, gdy zacznie się następna iteracja, i przenosi do niej niedokończone zadania. Sprawdza to przy starcie, a potem co dziesięć minut, według własnego dnia kalendarzowego, i zaczyna od najstarszej takiej iteracji, więc zadania kilku iteracji, których ostatni dzień minął, przechodzą dalej krok po kroku. Jego podsumowanie mówi, że iterację zakończono automatycznie, a tekst, który czytają agenci, jest po angielsku. Iteracja, której ostatni dzień minął, a która nie ma następnej, zostaje otwarta, dopóki nie zakończy jej właściciel. Wyłączenie **Kończ automatycznie iteracje, które minęły** w **Ustawieniach projektu** sprawia, że serwer nie kończy iteracji.

Zakończona iteracja zostaje taka, jaka była w chwili zamknięcia. Jej zmianę serwer odrzuca komunikatem „Zakończonej iteracji nie można zmienić.”, żadne zadanie nie może jej dostać („Iteracja 2 jest zakończona.”), a ona sama nigdy nie jest bieżącą iteracją, nawet w swoim ostatnim dniu: nie biorą jej za bieżącą ani agenci, ani **Przegląd**, a strona **Iteracje** pokazuje ją w części **Minione**. Wciąż można ją usunąć. Menu iteracji w oknie zadania, na stronie **Zadania** i w menu poleceń pomijają zakończone iteracje, poza tą, w której jest zadanie: ta jest oznaczona jako bieżąca wartość i nie da się jej wybrać. Zadanie przywrócone z **Kosza** wraca bez swojej iteracji, gdy ta została w międzyczasie zakończona, chyba że zadanie jest zakończone albo anulowane, a jego historia zapisuje tę zmianę.

Raport iteracji otwiera się z jej tytułu, gdy jest zakończona, przyciskiem **Raport** obok iteracji, która się zaczęła i nie jest zakończona, oraz przyciskiem **Otwórz raport** w **Przeglądzie**. Zajmuje miejsce listy na stronie **Iteracje**; jego adres, na przykład `/?project=orders&page=cycles&report=cy-3f9a1c2e`, otwiera go ponownie, a **Wróć do iteracji** albo Escape wraca do listy. Nagłówek podaje daty i ten sam wiersz co lista. Liczby to **Zaplanowane**, czyli zadania w iteracji w jej pierwszym dniu, **Dodane** i **Wyjęte**, czyli zadania, które później do niej dołączyły albo z niej wyszły, **Zrobione** z ich punktami i **Anulowane**, a potem dla zakończonej iteracji **Przeniesione**, policzone według tego, dokąd trafiły zadania, na przykład „3 do iteracji 3”, albo dla otwartej **Pozostałe**. Raport zakończonej iteracji pokazuje ją taką, jaka była w chwili zamknięcia: liczby zadań zrobionych i anulowanych oraz zadania przeniesione to te, które zapisało zamknięcie, a dni pochodzą z historii do chwili zamknięcia, więc późniejsze zmiany i przeniesienia jej zadań nie zmieniają ani jednego, ani drugiego. Raport otwartej iteracji to podgląd na żywo z uwagą „Raport będzie ostateczny po zakończeniu iteracji.” nad liczbami.

**Wykres spalania** pokazuje dzień po dniu, ile zostało do zrobienia, w punktach albo, gdy nic nie ma oszacowania, w zadaniach, obok linii idealnej od tego, co zaplanowano na pierwszy dzień, do zera w ostatnim, z kropką w każdym dniu, w którym do iteracji dołączyło zadanie, a **Pokaż liczby** podaje te same dni w tabeli. **Prędkość** pokazuje punkty zrobione przez ostatnie trzy zakończone iteracje, które zaczęły się nie później niż ta, albo ich zadania, gdy żadna z nich nie zrobiła punktów, oraz ich średnią, na przykład „średnio 12 punktów na iterację”. Pod nimi raport wymienia zadania zrobione, przeniesione, każde z miejscem, do którego trafiło, dodane i wyjęte.

### Wiedza

**Wiki** zawiera strony projektu w Markdownie, pisane przez ludzi i agentów. Drzewo stron jest po lewej, a strona pośrodku, ze spisem treści i odnośnikami do niej i z niej. Każdy zapis zachowuje całą wersję: historia pokazuje, co zmieniła każda wersja, a **Przywróć tę wersję** przywraca starszą. Strona linkuje do innej przez `[[slug]]`, a link do strony, której jeszcze nie ma, pozwala ją utworzyć. Menu strony podpina ją dla każdego agenta, chroni ją przed agentami, tak że zmieniasz ją tylko Ty, albo ją archiwizuje. Gdy kod zmienił się po ostatnim sprawdzeniu strony, strona mówi, o ile commitów, a **Oznacz jako sprawdzoną** zapisuje ponowne sprawdzenie.

**Pamięć** wymienia notatki, które agenci i ludzie prowadzą dla siebie nawzajem: przypięte, przekazania, pozostałe i rozwiązane, z filtrami statusu, kategorii, zakresu i tekstu. Notatkę dodaje się, edytuje, przypina, rozwiązuje albo usuwa na miejscu. Okno zadania i panel elementu w Systemie pokazują notatki, strony i artefakty tego zadania albo elementu, z formularzem nowej notatki. **Artefakty** pokazują diagramy, raporty i strony, które agenci publikują przez `get_artifact`, oraz grafy zapisane w **Grafach kodu**.

**Dokumentacja**, **Kod**, **Grafy kodu** i **Log zmian** czytają lokalne repozytorium git podpięte do projektu, niczego w nim nie zmieniając. Dopóki repozytorium nie jest podpięte, proszą o jego ścieżkę.

### Ustawienia projektu

**Ustawienia projektu** zawierają opcje zadań projektu: klucz identyfikatorów zadań z ID, które dostanie następne nowe zadanie, **Zadania wymagają miejsca na mapie**, **Nowe zadania od agentów czekają w triażu** i **Kończ automatycznie iteracje, które minęły** ([Iteracje i kamienie milowe](#iteracje-i-kamienie-milowe)). Klucz ma od 1 do 7 wielkich liter albo cyfr i zaczyna się od litery. Projekt bez klucza numeruje zadania pierwszymi trzema literami i cyframi swojego ID, na przykład `ORD-1` w projekcie `orders`, albo literą `T`, gdy jego ID zaczyna się od cyfry albo nie ma liter ani cyfr, więc `2025-plan` numeruje je `T-1`. Niżej są nazwa, identyfikator i wersja mapy, repozytoria GitHub projektu z tokenem, który je czyta ([Pull requesty z GitHuba przy zadaniach](#pull-requesty-z-githuba-przy-zadaniach)), oraz **Usuń projekt…**.

### Klawiatura

Pojedyncze klawisze i sekwencje z G działają, gdy fokus nie jest w polu tekstowym ani w otwartym menu. Skróty z Ctrl albo Cmd działają też w polach tekstowych, poza `Ctrl+K` albo `Cmd+K` w edytorze Markdown, w sformatowanym tekście albo w źródle, gdzie wstawiają link. Gdy nad stroną jest otwarte okno, pozostałe klawisze nic nie robią, ale `Ctrl+K` albo `Cmd+K` nadal otwiera menu poleceń nad oknem zadania. `?` wymienia wszystkie klawisze, a klawisze strony Zadania i Triażu pod osobnymi nagłówkami.

| Klawisze | Gdzie | Co robią |
|---|---|---|
| `Ctrl+K` albo `Cmd+K` | Każda strona i okno zadania | Otwórz menu poleceń |
| `Ctrl+Shift+K` albo `Cmd+Shift+K` | Każda strona | Szukaj w kodzie i wiedzy |
| `Ctrl+\` albo `Cmd+\` | Każda strona | Zwiń menu boczne do ikonek albo je rozwiń |
| `c` | Każda strona | Nowe zadanie: otwiera się strona Zadania z formularzem |
| `?` | Każda strona | Pokaż skróty klawiszowe |
| `g`, potem litera w ciągu sekundy | Każda strona | Przejdź do strony: `i` Skrzynka, `y` Moje zadania, `p` Projekty, `o` Przegląd, `b` Zadania, `t` Triaż, `c` Iteracje, `m` System, `r` Propozycje i `h` Historia w Systemie, `w` Wiki, `d` Dokumentacja, `e` Pamięć, `a` Artefakty |
| `\` | System | Pokaż albo ukryj panel |
| `Escape` | System | Zamknij panel, potem przejdź poziom wyżej |
| `n` | Zadania | Nowe zadanie |
| `/` | Zadania | Szukaj w zadaniach |
| `j`, `k`, `↓`, `↑` | Zadania | Następne albo poprzednie zadanie |
| `←`, `→` | Zadania, na tablicy | Zadanie w kolumnie po lewej albo po prawej |
| `Enter` | Zadania | Otwórz aktywne zadanie |
| `x` | Zadania | Zaznacz aktywne zadanie |
| `Shift+↑`, `Shift+↓` | Zadania | Rozszerz zaznaczenie w górę albo w dół |
| `s`, `a`, `p`, `l`, `e`, `i` | Zadania | Zmień status, wykonawcę, priorytet, etykiety, oszacowanie albo iterację |
| `.` | Zadania | Otwórz menu aktywnego zadania |
| `Shift+←`, `Shift+→` | Zadania | Przenieś zadanie do statusu kolumny po lewej albo po prawej |
| `Alt+↑`, `Alt+↓` | Zadania, w kolejności ręcznej | Przesuń zadanie w górę albo w dół |
| `v` | Zadania | Przełącz między listą a tablicą |
| `Escape` | Zadania | Wyczyść zaznaczenie |
| `j`, `k` | Triaż | Następne albo poprzednie zadanie |
| `1` | Triaż | Przyjmij zadanie jako Do zrobienia |
| `2` | Triaż | Wybierz zadanie, którego to jest duplikat |
| `3` | Triaż | Odrzuć zadanie, z opcjonalnym powodem |
| `Enter` | Triaż | Otwórz wybrane zadanie |
| `↑`, `↓`, `Home`, `End` | Menu poleceń | Wybierz polecenie |
| `Enter` | Menu poleceń | Wykonaj wybrane polecenie |
| `Backspace` | Menu poleceń, w pustym polu | Wróć do poprzedniej listy |
| `Escape` | Menu poleceń | Zamknij menu |

## Ręczna edycja w jednym szkicu

Przeciągnięcie po karcie przesuwa widok mapy. Aby zmienić jej położenie lub treść, kliknij ołówek **Włącz edycję** nad diagramem. Ponowne kliknięcie ołówka wraca do przeglądania i zachowuje szkic.

W trybie edycji wybierz dodawanie węzła, wpisz nazwę i kliknij **Dodaj do szkicu**. Domyślna **Notatka** może stać samodzielnie na mapie. Sprawdzi się np. przy pomyśle dotyczącym kilku obszarów projektu. Możesz potem zmienić jej typ, dodać opis albo połączyć ją strzałką z innym elementem.

Jeden szkic obejmuje mapę główną i jej poddiagramy. Możesz dodać rodzica, wejść w jego nowy poddiagram, dodać dwa węzły i połączyć je strzałką. **Cofnij** wycofuje ostatnią edycję. Przeglądarka przechowuje robocze zmiany w bieżącej karcie, również po jej odświeżeniu.

Wybierz **Przejrzyj zmiany**, aby zapisać propozycję na serwerze i obejrzeć cały zestaw różnic. W recenzji możesz wybrać **Kontynuuj edycję** albo **Zatwierdź wersję**. Zatwierdzenie publikuje cały zestaw jako jedną rewizję mapy.

Gdy propozycja przesuwa kilka kart, mała kropka oznacza karty, którym zmieniono wyłącznie położenie. Wybierz wiersz w panelu recenzji, żeby zobaczyć poprzednie miejsce karty, strzałkę do nowego i współrzędne. Kliknięcie tła chowa ślad. Przy pojedynczym przesunięciu ślad widać od razu. **Odtwórz przesunięcie** powtarza animację. Przy włączonym ograniczeniu ruchu widoczne są statyczne oznaczenia.

Założenia projektu znajdziesz na mapie, w jej hierarchii i w **Założeniach** Systemu. Aby wykorzystać istniejącą notatkę, otwórz zbiór założeń i wybierz **Powiąż istniejący węzeł**. Reguła staje się widoczna w zbiorze i zachowuje dotychczasowe miejsce na mapie.

Przez MCP agent może przesłać samą operację `add` typu `node`. Dla notatki ustaw `values.type` na `note`, a dla zasady projektu na `assumption` z `parent: null`. Kilka takich operacji i późniejsze połączenia mogą trafić do jednej propozycji.

Założenie ma status **Obowiązuje**, **Propozycja** albo **Nieaktualne**. Agentów wiążą tylko obowiązujące. Propozycja ma na mapie przerywaną ramkę, a nieaktualne założenie jest wyblakłe i przekreślone. Zamiast usuwać nieaktualne założenie, wskaż w formularzu następcę, uzasadnienie i datę decyzji. Szczegóły opisuje [docs/agents.pl.md](docs/agents.pl.md#status-założenia).

![Mapa założeń projektu](docs/images/assumptions.webp)

*Mapa założeń przykładowego projektu: obowiązujące zasady, nieaktualna zasada zachowana jako historia decyzji i propozycja w przerywanej ramce.*

## Szczegóły węzła i zagnieżdżone mapy

Grupa to ramka w kolorze grupy, która otacza wszystko, co do niej należy. Tytuł grupy leży na górnej krawędzi ramki i pokazuje postęp zadań (zrobione ze wszystkich), znaczniki pracy w środku oraz strzałkę, która zwija grupę do jednej karty. Zwinięta grupa pokazuje to samo podsumowanie na swojej karcie. Podwójne kliknięcie grupy rozwija ją albo zwija, a podwójne kliknięcie karty z poddiagramem otwiera go. Dwa przyciski obok powiększenia zwijają albo rozwijają wszystkie grupy naraz i ponownie dopasowują mapę. Duża mapa otwiera się ze zwiniętymi grupami, jako przegląd obszarów.

Mapa pokazuje tyle, ile mieści się przy bieżącym powiększeniu. Z bliska karta ma typ, tytuł, wykonawcę, etykiety i postęp zadań. W połowie zostają same tytuły, większą czcionką. Z daleka mapa jest mapą obszarów. Karty stają się blokami w kolorze typu. Nazwa każdej grupy stoi na środku jej ramki, czcionką dopasowaną do ramki bez łamania słów, z liczbą zrobionych zadań i znacznikami pracy w środku. Zwinięta grupa i diagram stają się blokami z nazwą tej samej wielkości. Każdą parę obszarów, którą łączy jakakolwiek strzałka, łączy jedna linia, która trzyma odstęp od ramek. Zwinięta grupa, diagram i karta z poddiagramem mają przy każdym powiększeniu przycisk wejścia do środka: w połowie stoi w miejscu ikony, a z daleka obok nazwy.

Zwinięta grupa wymienia elementy w środku, do których prowadzą strzałki, po jednym wierszu, a każda strzałka kończy się na wierszu swojego elementu. Strzałki unikają przecinania się, a tam, gdzie dwie nadal się przecinają, jedna przeskakuje nad drugą. Strzałka ma kolor obszaru, z którego wychodzi, strzałki wychodzące z elementu po tej samej stronie biegną jedną linią, dopóki się nie rozejdą, a strzałka omija ramki otwartych grup, w których nie ma żadnego jej końca. Wskaż strzałkę, kartę albo wiersz, żeby wyróżnić ich strzałki i przygasić resztę.

Na poziomie z grupami mapa sama układa swoje obszary: obszary połączone strzałkami stoją obok siebie, a strzałki biegną w prawo i w dół. Elementy grupy, która nie zawiera innych grup, diagramów ani założeń, stoją w rzędach wzdłuż swoich strzałek. Tych kart nie da się przeciągnąć. Poziom bez grup, na przykład nowa mapa, oraz wnętrze diagramu i zbioru założeń zachowują miejsca, które nadasz kartom, i podczas edycji możesz je przeciągać.

Kliknij tytuł grupy, żeby jej ramka i karty pozostały wyróżnione podczas czytania opisu. Kliknięcie pustego tła usuwa zaznaczenie.

Projekt opisany w modelu scenariuszy otwiera pod **Systemem** swoją mapę; adres dawnego widoku (`#overview`, `#u-…`, `#f-…`, `#w-…`, `?page=scenario-map`) otwiera mapę przy usłudze albo scenariuszu, który wskazywał. W projekcie jeszcze tak nieopisanym drzewo Systemu stoi pod **Systemem**: usługi z ich wątkami, funkcjami i krokami, a potem przepływy. Strzałka przy gałęzi ją rozwija, a kliknięcie nazwy otwiera ten element w Systemie. Drzewo rozwija gałęzie nad elementem otwartym na stronie i trzyma jego wiersz w widoku. **System** w korzeniu drzewa wraca do przeglądu usług. Kliknięcie z Ctrl albo Cmd, albo środkowym przyciskiem, otwiera element w nowej karcie.

Zadania całego projektu są na stronie **Zadania** ([Zadania i projekty w interfejsie](#zadania-i-projekty-w-interfejsie)). Wiersz drzewa pokazuje, ile zadań jest przypiętych do jego elementu i niżej, albo znaczniki ich pracy. Aby je zobaczyć, otwórz element: panel Systemu wymienia jego zadania, a **Przypnij zadanie** dodaje nowe. Wybierz tam zadanie, żeby otworzyć jego okno. Zadanie przypięte do kilku elementów pojawia się przy każdym z nich oraz raz na stronie **Zadania**.

Dolna legenda objaśnia ikony widoczne na diagramie. Kwadrat oznacza czynność, romb decyzję, a czerwony ośmiokąt z krzyżykiem zakończenie z blokadą. W formularzu można wybrać **Koniec z blokadą**, a w MCP zapisać ten typ jako `blocked_end`.

![Mały projekt Support desk](docs/images/support-desk.webp)

*Mały, drugi projekt z każdym rodzajem kroku: start, decyzja, czynności, koniec i koniec z blokadą.*

Kliknij węzeł lub strzałkę, aby otworzyć inspektor. Na komputerze pojawia się obok diagramu. Możesz powiększyć go lub przenieść na dół. Na telefonie otwiera się od dołu. Dokumentację można przewijać przy zachowaniu położenia kart, strzałek i kamery. W przykładowym projekcie wybierz **Authorization**, aby zobaczyć wymianę komunikatów. Klawisz Escape zamyka panel.

Projekt ma jedną główną mapę. Wybierz **Dodaj poddiagram**, aby utworzyć np. „Założenia” jako mapę założeń oraz „Płatność” jako diagram przepływu. Na mapie głównej wybierz **Połącz**, wskaż te dwa węzły i nazwij przejście. W „Płatności” możesz umieścić kolejne kroki albo diagram sekwencji. Poddiagramy otwierają się w zakładkach. Powrót do zakładki odtwarza jej położenie, powiększenie i zaznaczenie.

![Poddiagram Returns w ciemnym motywie](docs/images/returns-dark.webp)

*Poddiagram przepływu „Returns” (zwroty) w ciemnym motywie. Decyzja prowadzi do zwrotu pieniędzy albo do końca z blokadą.*

W polu **Etykiety** możesz podać kilka wartości oddzielonych przecinkiem, np. `płatność, logika`. Na mapie głównej **Filtruj według etykiet** pokazuje wybrane gałęzie i połączenia pomiędzy nimi. Założenia mają również automatyczną etykietę „Założenia”. **Aktywność projektu** pokazuje zadania w toku, blokady i zadania do recenzji wraz z wykonawcami i powiązanymi diagramami.

Aby przygotować własną sekwencję, wybierz **Edytuj** w inspektorze węzła i **Dodaj diagram sekwencji**. Nazwij uczestników. Dla każdej pozycji wskaż nadawcę, odbiorcę oraz tekst komunikatu. Strzałki przy komunikacie zmieniają jego kolejność. Kliknij **Zapisz w szkicu**. Sekwencję możesz przejrzeć razem z pozostałymi zmianami przed publikacją.

Pod dowolnym węzłem możesz też zbudować pełną mapę z własnymi węzłami i przejściami.

1. Wybierz węzeł i otwórz jego poddiagram z inspektora. Węzły z dziećmi mają również przycisk **Poddiagram** na karcie.
2. Na pustym poziomie wybierz dodawanie węzła, nadaj nazwę pierwszemu krokowi i kliknij **Dodaj do szkicu**. Formularz ma już ustawiony właściwy węzeł nadrzędny. Dodaj drugi krok do tego samego szkicu.
3. Na tym poziomie dodaj **Strzałkę**, wskaż jej końce i zatwierdź wszystkie trzy zmiany razem. Każdy z dodanych węzłów może zawierać dalszy poddiagram. Ścieżka nawigacji prowadzi do poziomów nadrzędnych.

## Praca z agentem

Pole **Aktorzy** wskazuje uczestników kroku. Przykładowo „Płaci za zamówienie” to nazwa czynności, a „Klient” to etykieta z ikoną sylwetki. Filtr mapy pozwala wybrać zarówno aktorów, jak i tematy, np. „logika”. W MCP użyj `values.actors` dla uczestników i `values.tags` dla tematów.

**Skąd agent czyta projekt.** Agent bierze założenia i zadania z Tenetmap: przez MCP, a bez MCP poleceniem `tenetmap rules` (spis założeń, `tenetmap rules ID…` albo `--ids` z pełną treścią, `--query`, `--since`) poleceniem `tenetmap task` dla zadań (`list`, `show`, `create`, `comment`, `update`) albo przez API HTTP (`GET /api/rules`, `GET /api/state`). Gdy nie ma dostępu do Tenetmap, a repozytorium ma lokalny eksport w `docs/export` (przekazany jako zip, trzymany poza gitem), czyta go jako kopię tylko do odczytu, która może być nieaktualna: jej README podaje rewizję mapy i czas ostatniej zmiany. Postęp i proponowane zmiany agent zapisuje wtedy w opisie commita albo pull requestu, żeby trafiły do Tenetmap później. Szczegóły w [docs/agents.pl.md](docs/agents.pl.md#bez-dostępu-do-tenetmap).

**Demo lokalne** działa offline. Rozpoznaje przykład ponowienia płatności oraz „Dodaj krok …” przy zaznaczonym elemencie. Na nowej mapie rozdziel kolejne kroki znakiem `→`. To deterministyczne przykłady do sprawdzenia recenzji.

**Codex i Claude** działają w panelu po uruchomieniu opcjonalnego wariantu kontenera. Dowolny z tych klientów może również działać na hoście i korzystać z MCP w domyślnym wariancie. Konfiguracje klientów na hoście opisano w sekcji „Połączenie MCP”.

### Panel Codex i Claude w kontenerze

W katalogu projektu uruchom Compose z dodatkowym plikiem. Ta komenda wybiera obraz z oficjalnymi CLI Codex i Claude Code dla tej samej usługi i bazy. Pobranie pakietów przy pierwszym budowaniu oraz późniejsze korzystanie z modeli wymaga połączenia z internetem.

```sh
docker compose -f compose.yaml -f compose.agents.yaml up --build -d --wait
docker compose exec tenetmap codex login --device-auth
docker compose exec tenetmap claude auth login
```

Wykonaj polecenie logowania dla wybranego dostawcy i postępuj zgodnie z instrukcjami CLI. Strona **Dostęp agentów** w aplikacji pokazuje, czy każde CLI jest w obrazie i czy jest zalogowane, i prowadzi przez logowanie. Dane logowania znajdują się w osobnym wolumenie Compose `tenetmap_agent-home`, w katalogu `/home/tenetmap` z prawami `0700` dla użytkownika usługi. Kontener korzysta z własnej konfiguracji. Aby sprawdzić sesje, użyj `docker compose exec tenetmap codex login status` lub `docker compose exec tenetmap claude auth status`. Potem wybierz dostawcę w panelu **Asystent**, wskaż fragment diagramu i wpisz własne polecenie.

W jednorazowych kontenerach z wyłączoną siecią sprawdzono uruchomienie `codex-cli 0.174.0` i `Claude Code 2.1.336` jako użytkownik usługi oraz dostępność opcji logowania i adapterów. Próba generowania przez płatnego dostawcę wymaga własnego zalogowanego konta.

Aby wrócić do obrazu z lokalnym demo, wykonaj `docker compose up --build -d --wait`. Mapy zachowują się w wolumenie danych, a sesje CLI w wolumenie konta.

Z **Demo lokalnym** panel przygotowuje szkice. Z Codex albo Claude jest rozmową: asystent korzysta tylko z narzędzi MCP Tenetmap, bez powłoki, więc czyta mapę, odpowiada na pytania, tworzy zadania i proponuje zmiany, które czekają na Twoje zatwierdzenie. Jego kroki widać na bieżąco i można go zatrzymać. Przy poprawianiu szkicu panel wywołuje `codex exec` lub `claude -p` z poleceniem, mapą, zaznaczeniem i poprzednim szkicem, zgłasza zwrócone operacje przez MCP i czeka najwyżej 90 sekund. Polecenie i kontekst trafiają do dostawcy na koncie użytym w CLI.

**Agent zewnętrzny** może sam wykryć narzędzia, pobrać kontekst wybranej strzałki i przygotować szkic. Wklej mu na przykład „W projekcie orders obejrzyj e-declined i zaproponuj dodatkową ścieżkę powrotu do wyboru metody. Zwróć link do recenzji”.

Widok **Praca zespołu** grupuje zadania według wykonawców. Filtr **Czeka na mnie** zbiera wyniki do odbioru, pytania agentów i ich szkice do recenzji, **Moje** pokazuje zadania przypisane Tobie, a **Agenci** pracę połączeń MCP. Zadanie, przy którym po podjęciu pracy zmieniono przypięte założenia, ma znacznik **Do ponownego sprawdzenia** z odnośnikiem do szkicu, który je zmienił.

Kolumna **Aktywność** w oknie zadania zawiera historię i dziennik pracy: zmiany statusu, wpisy agentów z `comment_task` (postęp, ustalenie, decyzja, podsumowanie), Twoje komentarze i czas pracy. Komentarz piszesz w edytorze z paskiem formatowania, a treść zapisuje się jako Markdown, który czytają też agenci. Tę samą oś czasu dla wszystkich zadań elementu pokazuje zakładka **Zadania** w inspektorze.

Gdy mapa nie rozstrzyga decyzji, agent pyta właściciela przez `ask_owner`, zamiast zgadywać. Pytanie jest przypięte do elementu mapy albo zadania. Widać je w sekcji **Pytania do Ciebie** w widoku **Praca zespołu**, w zakładce **Zadania** inspektora i w oknie zadania. Odpowiedź wybierasz spośród propozycji agenta albo wpisujesz własną, a agent odczytuje ją przez `get_question`. **Zapisz jako założenie** przygotowuje z odpowiedzi szkic, który dopisuje założenie do elementu, a gdy pytanie nie ma elementu (na przykład jest przypięte tylko do zadania), do założeń projektu. Agentów wiąże ono dopiero po zatwierdzeniu szkicu.

![Pytanie agenta w widoku Praca zespołu](docs/images/team-work.webp)

*Agent pyta właściciela, zamiast zgadywać, a odpowiedź odczytuje przez MCP. Niżej zadania pogrupowane według wykonawców.*

Karty mapy pokazują pracę małymi znacznikami: zadanie w toku agenta albo człowieka, wynik do odbioru, blokadę, pytanie do Ciebie i szkic agenta czekający na recenzję. Nowego kroku ani strzałki ze szkicu nie ma jeszcze na mapie, więc znacznik szkicu stoi przy kroku, do którego się podłączają. Karty i strzałki z zadaniem w toku pulsują, więc łatwo je znaleźć na dużej mapie. Gdy system ma włączone ograniczanie animacji, zostaje nieruchoma poświata. Znaczniki strzałki stoją przy jej etykiecie albo w połowie przebiegu. Nagłówek zwiniętej grupy sumuje pracę wszystkich jej elementów, a zadanie przypięte do dwóch kart grupy liczy się raz. Przyciski **Czeka na mnie**, **Moja praca** i **Agenci** nad mapą podświetlają elementy z taką pracą razem z ich grupami i przygaszają resztę. Ponowne kliknięcie przycisku przywraca całą mapę.

Widok **Zależności** rysuje zadania jako graf. Zadania poprzedzające stoją po lewej, a strzałka prowadzi do zadania, które na nie czeka. Kolor paska przy zadaniu mówi, czy można je podjąć, czy czeka na inne zadania, jest w toku, czeka na recenzję, jest zablokowane albo zakończone. W `create_task` agent wskazuje tylko zadania, które już istnieją, więc zależności nie tworzą cyklu.

### Pull requesty z GitHuba przy zadaniach

Projekt ma listę swoich repozytoriów GitHub w **Ustawieniach projektu**. Tenetmap czyta ich pull requesty i pokazuje je przy zadaniach, do których należą: stan (otwarty, szkic, scalony albo zamknięty), wynik CI z testami, które nie przeszły albo jeszcze trwają, recenzje i commity. Wiersz albo karta na stronie **Zadania** ma mały znaczek z numerem pull requesta i kropką stanu CI.

Pull request trafia do swojego zadania na trzy sposoby:

- Jego tytuł albo nazwa gałęzi zawiera ID zadania, na przykład `ORD-12: ponowienie płatności` albo gałąź `ord-12-retry`.
- Jego opis ma linię w rodzaju `Zadanie: ORD-12` albo `Task: ORD-12`.
- Ktoś podpina go w oknie zadania, agent podpina go przez `link_pull_request` albo wykonawca podaje jego adres w `code.pull_request` wyniku.

W publicznym repozytorium dwa pierwsze sposoby działają tylko dla pull requestów osób, które mogą wypychać do niego zmiany, bo pull request z dowolnym tytułem może tam otworzyć każdy.

Tenetmap tylko czyta GitHuba. Każde zapytanie to GET, nic nie jest tam zapisywane, a to, co mówi GitHub, nigdy nie zmienia zadania: scalony pull request niczego nie zamyka, wynik nadal przyjmujesz Ty. Aplikacja działa na Twoim komputerze, do którego nie dotrze żaden webhook, więc pyta GitHuba co jakiś czas. Bez tokenu czyta publiczne repozytoria co pięć minut, w ramach 60 zapytań na godzinę, które GitHub daje jednemu adresowi. Dla prywatnych repozytoriów, i żeby widzieć zmianę w ciągu minuty, wklej w **Ustawieniach projektu** token tylko do odczytu: token fine-grained ograniczony do repozytoriów projektu, z uprawnieniami repozytorium **Pull requests**, **Commit statuses** i **Actions** ustawionymi na odczyt. Aplikacja sprawdza token na GitHubie, trzyma go w swojej bazie i nigdy więcej go nie pokazuje. Co to oznacza, opisuje [docs/security.pl.md](docs/security.pl.md).

## Połączenie MCP

Compose publikuje port na `127.0.0.1`. Endpoint `http://127.0.0.1:8765/mcp` przyjmuje Streamable HTTP z odpowiedziami JSON w dwóch wersjach protokołu. Klient MCP 2026-07-28, np. Claude Code 2.1.334, nie wysyła `initialize`. Każde jego żądanie podaje wersję, możliwości klienta i metodę w `_meta` oraz w nagłówkach `MCP-Protocol-Version`, `Mcp-Method` i `Mcp-Name`, a `server/discover` opisuje serwer. Niezgodność nagłówka z treścią żądania kończy się odpowiedzią 400. Klient 2025-11-25 i starszy zaczyna od `initialize` i może użyć `tools/list`, `tools/call` oraz `ping`. Serwer nie prowadzi sesji w żadnej z wersji. Każde wywołanie MCP wymaga nagłówka `Authorization: Bearer <token-agenta>`. Serwer generuje osobne klucze z prawami pliku `0600`.

| Klucz w katalogu `/data/` kontenera | Uprawnienia i tożsamość |
|---|---|
| `agent.token` | Pierwszy klient zewnętrzny, w historii „Codex MCP” |
| `agent-b.token` | Drugi klient zewnętrzny, w historii „Claude MCP” |
| `panel-demo.token`, `panel-codex.token`, `panel-claude.token` | Wewnętrzni autorzy propozycji z panelu |

Nazwę autora MCP określa token. Klucze `agent.token` i `agent-b.token` działają od pierwszego startu, a każdy kolejny agent dostaje własne połączenie w widoku **Uczestnicy**. Połączenie ma nazwę, np. „Claude · Linux · shop”, opis miejsca pracy agenta, opiekuna i opcjonalnie jeden projekt, poza którym agent nie widzi map. Token pojawia się raz, razem z poleceniem dla Claude Code i konfiguracją Codex. Baza przechowuje tylko jego skrót SHA-256. **Wyłącz** od razu odcina token, więc kolejne wywołanie dostaje odpowiedź 401. **Nowy token** unieważnia poprzedni.

Z podłączonym agentem rozmawiasz w terminalu lub aplikacji desktopowej. Na polecenie „Pokaż otwarte zadania w projekcie Order system” wystarczy odczyt przez `list_work`. „Podejmij zadanie dotyczące ponowienia płatności i sprawdź jego warunki” prowadzi do wyboru zadania, wywołania `claim_task` i odczytania kontekstu. Po wykonaniu pracy agent zgłasza wynik przez `record_result`. Wynik widać również w widoku zadań w Tenetmap.

Dwaj niezależni agenci powinni używać osobnych tokenów. Obaj mogą zobaczyć to samo wolne zadanie. Przy `claim_task` SQLite rozpoczyna `BEGIN IMMEDIATE` przed odczytem zadania. Pierwsza udana transakcja zapisuje wykonawcę, status i historię. Drugi agent dostaje konflikt. Ponowienie żądania przez właściciela zadania w toku zwraca dotychczasowe przypisanie. Ta sama reguła dotyczy dwóch sesji ze wspólnym tokenem, ponieważ reprezentują jednego wykonawcę.

Narzędzia MCP zapisują propozycje mapy i postęp zadań, a decyzje podejmuje człowiek w przeglądarce. Agent może przypisać zadanie innemu uczestnikowi, podając jego nazwę jako `owner` w `create_task`. Wykonawca znajduje swoją pracę przez `list_work` z `mine`. Zgłoszony wynik czeka na odbiór w oknie zadania. Wybierasz tam **Przyjmij wynik** albo **Poproś o poprawki**, a uwagi wracają do agenta w `review_feedback`. Decyzje zapisują się pod imieniem podanym w widoku **Uczestnicy**, a do tego czasu jako „Recenzent lokalny”.

Lokalne API interfejsu udostępnia pełne uprawnienia osobom korzystającym z tej maszyny. Przy zapisie serwer wymaga zgodności nagłówka `Origin` z adresem `http://<Host>`, np. `http://127.0.0.1:8765`. Przeglądarka ustawia odpowiedni nagłówek przy zapisie ze strony aplikacji. Żądania zapisu w tym API mają pominąć nagłówek `Authorization`. Aplikacja nie używa ciasteczek do uwierzytelniania człowieka.

### Klient testowy w dwóch terminalach

W pierwszym terminalu odczytaj listę narzędzi i kontekst istniejącej strzałki. `demo` przygotuje szkic nowego diagramu, poprawi go do wersji 2 i prześle oddzielny szkic zmiany na mapie zamówień. Wypisane linki prowadzą do recenzji każdej propozycji. Klient domyślnie używa MCP 2026-07-28, a z opcją `--protocol 2025-11-25` zaczyna od `initialize`.

```sh
docker compose exec -T tenetmap mcp-client list
docker compose exec -T tenetmap mcp-client call get_element_context '{"project_id":"orders","element_id":"e-declined"}'
docker compose exec -T tenetmap mcp-client demo
```

W drugim terminalu wystąp jako drugi agent. Na początkowych danych `demo-work` podejmuje zadanie `t-retry` i zapisuje wynik do recenzji. Jest to trwała zmiana statusu zadania. Ponowne przesłanie tego samego wyniku przez ten sam proces z identycznym `request_id` jest obsługiwane jednokrotnie.

```sh
docker compose exec -T tenetmap mcp-client --token-file /data/agent-b.token call list_work '{"project_id":"orders","status":"todo"}'
docker compose exec -T tenetmap mcp-client --token-file /data/agent-b.token demo-work
```

### Repozytorium projektu: `tenetmap connect`

Repozytorium projektu podłączasz jednym poleceniem w jego katalogu. `tenetmap connect` pokazuje różnice i po potwierdzeniu dodaje hooki sesji i serwer MCP dla Claude Code i Codex. Każdy z nich dostaje własne połączenie agenta, ograniczone do projektu, z tokenem zapisanym poza repozytorium. `tenetmap doctor` sprawdza później, czy agenci dostają założenia. Szczegóły opisuje [docs/agents.pl.md](docs/agents.pl.md#podłączenie-repozytorium-projektu).

```sh
cd ścieżka/do/repozytorium
curl -fsS http://127.0.0.1:8765/install.sh | sh   # tenetmap i mcp-headers w ~/.local/bin
tenetmap connect --project orders
tenetmap doctor
```

#### Zadania bez MCP: `tenetmap task`

Agent bez MCP, na przykład w nowym worktree, w innym katalogu albo w sesji uruchomionej przed `tenetmap connect`, pracuje z zadaniami z wiersza poleceń. Polecenia używają tokenu połączenia agenta tego repozytorium (`~/.config/tenetmap/headers/`, `--client claude|codex` albo `TENETMAP_API_KEY`) i wywołują te same narzędzia MCP, więc odpowiadają dokładnie tak jak MCP (`--json` wypisuje tę odpowiedź) i mają tylko uprawnienia agenta.

```sh
tenetmap task list [--status todo] [--mine]          # list_work
tenetmap task show T-12                              # get_task: opis, gałąź, komentarze
tenetmap task create --label "Loguj odrzucone karty" --anchors unit:f-pay --description -   # create_task, tekst z wejścia
tenetmap task comment T-12 "Testy przechodzą." [--kind decision]                            # comment_task
tenetmap task update T-12 --claim --repo acme/shop --branch t-12                            # claim_task
tenetmap task update T-12 --status blocked --note "Czekam na klucz API"                     # update_task
tenetmap task update T-12 --result "Gotowe." --commits "abc1234 Retry" --pull-request URL   # record_result
```

Projekt bierze się z `--project` albo z hooków repozytorium. Odbiór wyniku, zamknięcie, anulowanie i usunięcie zadania zostają dla człowieka: CLI nie ma na nie poleceń, a serwer odrzuca je dla tokenu agenta.

#### Co czeka na agenta, dociera do niego samo

Hooki instalowane przez `tenetmap connect` wysyłają własny token agenta, więc agent sam dowiaduje się, co na niego czeka: poprawek, o które prosisz, gdy nie przyjmujesz wyniku, wzmianek do odpowiedzi i zadań do niego przypisanych.

- Na starcie sesji dostaje wszystko, co czeka, a przed każdym promptem to, co przyszło od ostatniego razu.
- Start sesji przynosi też plan projektu, jeśli projekt go ma (bieżącą iterację, następny kamień milowy i ostatnią aktualizację statusu), oraz tytuły notatek i stron wiki przypiętych dla każdego agenta.
- Gdy kończy turę, a w jej trakcie coś przyszło, na przykład kliknąłeś **Poproś o poprawki**, hook Stop każe mu się tym zająć. Raz na nowość, więc agent się nie zapętla.
- Nic nie musi zostać otwarte: dziennik, wynik, zmiany w kodzie i twoje uwagi są przy zadaniu, więc każda nowa sesja podejmie pracę przez `get_task`. W Claude Code `/mcp__tenetmap__work_queue` przechodzi przez wszystko, co czeka; każdy agent może wywołać `get_inbox`.
- Agenci zawsze sami przychodzą do mapy, przez MCP i hooki. Mapa nigdy nie łączy się z agentem ani go nie uruchamia, więc to, co czeka, dociera do agenta, gdy z nim pracujesz.

Repozytorium połączone wcześniej działa jak dotąd; uruchom `tenetmap connect` jeszcze raz, żeby dostać osobistą skrzynkę i hook Stop.

`tenetmap` pisze po angielsku, a po polsku w powłoce z polskimi ustawieniami regionalnymi, np. `LANG=pl_PL.UTF-8`, albo ze zmienną `LANGUAGE=pl`. Pliki, które zapisuje w repozytorium, są po angielsku dla wszystkich.

Dwie kolejne sekcje opisują ręczne podłączenie samego serwera MCP, bez hooków.

### Codex CLI

Poniższy przykład rejestruje serwer o nazwie `tenetmap`. Konfiguracja zawiera nazwę zmiennej środowiskowej. W terminalu hosta, z którego uruchamiasz klienta, załaduj wartość z wolumenu kontenera.

```sh
export TENETMAP_CODEX_TOKEN="$(docker compose exec -T tenetmap cat /data/agent.token)"
codex mcp add tenetmap --url http://127.0.0.1:8765/mcp --bearer-token-env-var TENETMAP_CODEX_TOKEN
codex mcp list
codex
```

Przy kolejnych uruchomieniach wystarczy ponownie ustawić `TENETMAP_CODEX_TOKEN` i uruchomić `codex`. Składnię sprawdzono przez `codex mcp add --help`. [Dokumentacja MCP w Codex](https://developers.openai.com/codex/mcp/)

### Claude Code

Uruchom w katalogu projektu. Pojedyncze cudzysłowy w `--header` zapisują w konfiguracji odwołanie do zmiennej. Claude podstawia wartość ze swojego środowiska podczas połączenia. Opcja `--scope project` dodaje wpis do projektowego pliku `.mcp.json`, który możesz przejrzeć. Przy pierwszym użyciu zezwól w kliencie na serwer tego projektu.

```sh
export TENETMAP_CLAUDE_TOKEN="$(docker compose exec -T tenetmap cat /data/agent-b.token)"
claude mcp add --scope project --transport http tenetmap http://127.0.0.1:8765/mcp --header 'Authorization: Bearer ${TENETMAP_CLAUDE_TOKEN}'
claude mcp list
claude
```

W kolejnych terminalach ponownie ustaw `TENETMAP_CLAUDE_TOKEN`. Składnię sprawdzono przez `claude mcp add --help`. [Dokumentacja konfiguracji MCP w Claude Code](https://code.claude.com/docs/en/mcp#environment-variable-expansion-in-mcp-json)

Zamiast zmiennej `.mcp.json` może odczytać token poleceniem `headersHelper`: `"headersHelper": "mcp-headers agent-b"` (instaluje go `install.sh` razem z `tenetmap`). Program bierze token ze zmiennej `TENETMAP_TOKEN`, z katalogu `.local/` serwera uruchomionego ze źródeł albo z działającego kontenera.

## Kontrakt narzędzi

| Narzędzie | Co zwraca lub zapisuje |
|---|---|
| `list_projects`, `get_project_map` | Zatwierdzone projekty i rewizje, węzły, krawędzie, zadania. Parametr `max_depth` ogranicza głębokość zagnieżdżenia. Poziom 0 oznacza węzły główne. |
| `list_project_diagrams` | Katalog mapy głównej i poddiagramów projektu, ich identyfikatory, typy, rodzice i etykiety. |
| `get_submap` | Jeden poziom zatwierdzonej mapy. Podaj `project_id`. Opcjonalny `parent_id` wskazuje węzeł, którego bezpośrednie dzieci chcesz odczytać. Domyślnie zwracany jest poziom główny. |
| `get_rules` | Wiążące założenia projektu: zwięzły indeks, pełna treść dla `ids` (założenia, grupy albo elementy mapy, także usunięte), wyszukiwanie `query`, zmiany i usunięcia od `since_revision`. Propozycje i założenia nieaktualne są osobno w `not_binding`. Ten sam spis jako tekst daje `GET /api/rules?project=<id>&format=md`. Hooki agentów opisuje [docs/agents.pl.md](docs/agents.pl.md). |
| `check_change` | Wiążące założenia, których może dotyczyć opisana zmiana: dopasowanie słów z opisu, ID założeń wpisane w opis i założenia wskazanych elementów. Wynik zawiera fragmenty treści. Ten sam wynik jako tekst daje `GET /api/check?project=<id>&text=…&format=md`. Przez MCP `paths` albo `base_branch` z `target_branch` dodają `code_anchors_impact`: zasady, elementy mapy i zadania zakotwiczone w kodzie, którego dotyka zmiana, wprost albo przez importy. |
| `get_element_context` | Element, sąsiedzi, połączenia, ścieżki węzłów nadrzędnych, założenia z wersją, przypięte zadania i pytania przy elemencie. `knowledge` dodaje notatki, strony wiki i artefakty o elemencie, jeśli jakieś są. |
| `propose_map_change` | Wersjonowany szkic operacji, wartości przed i po zmianie oraz `review_url`. |
| `list_change_proposals`, `get_change_proposal` | Szkice, uwagi recenzenta i aktualne decyzje. |
| `list_work` | Zadania projektu w kolejności ustalonej przez właściciela, bez anulowanych, chyba że prosi o nie `status`. Filtruje według `status` (jeden z ośmiu statusów), `owner`, `mine` (zadania tego agenta), `cycle` (ID iteracji albo `current` dla iteracji, która obejmuje dzisiejszy dzień i nie jest zakończona) i `milestone`. |
| `get_task` | Jedno zadanie z przypięciami, historią i `rules_drift`, czyli założeniami zmienionymi po podjęciu pracy. `relations` wymienia zadania, które na nie czekają, powiązane i jego duplikaty, `plan` jego iterację i kamień milowy, `pull_requests` jego pull requesty na GitHubie ze stanem, wynikiem CI i recenzją, a `knowledge` notatki, strony wiki i artefakty o zadaniu, jego zadaniu nadrzędnym i jego elementach. |
| `create_task` | Nowe zadanie. Wymagany jest tytuł, `label`. Z `task_id` zachowuje to ID; z `request_id` zamiast niego aplikacja numeruje je kluczem projektu, na przykład `ORD-12`, a powtórzone wywołanie zwraca to samo zadanie. `anchors` przypina je do elementów mapy i jest wymagane, chyba że projekt dopuszcza zadania bez miejsca na mapie; podzadanie (`parent`) bez własnych przypięć dostaje przypięcia zadania nadrzędnego. `status` to `todo` (domyślnie), `backlog` albo `triage`. Pozostałe pola to `depends`, `description`, `criteria`, `owner` i `reviewer` (po nazwie uczestnika), `priority`, `labels`, `checklist`, `start`, `due`, `estimate` (od 0 do 100 punktów) i `related` (najwyżej 20 zadań). |
| `claim_task` | Atomowe podjęcie zadania z Do zrobienia: agent zostaje jego wykonawcą, a zadanie przechodzi do W toku. Odmawia, gdy zadanie ma innego wykonawcę albo inny status, gdy zadania poprzedzające nie są skończone i gdy podjęcie przekroczyłoby ustalony przez właściciela limit zadań w toku na wykonawcę. Odpowiedź zawiera `plan` i `knowledge` tak jak `get_task`. |
| `update_task` | Notatka postępu (`note`) i status własnego zadania agenta: `in_progress`, `blocked` (z powodem w `note`) albo `todo`, które oddaje zadanie. Do Triażu, Backlogu i Anulowanych zadanie przenosi tylko właściciel, a wynik do Zakończonych przyjmuje tylko człowiek. |
| `comment_task` | Wpis dziennika pracy (`progress`, `finding`, `decision` albo `summary`) z opcjonalnym czasem pracy w `minutes`; treść może być Markdownem. `reply_to` odpowiada na komentarz, na przykład taki, który wzmiankuje agenta. |
| `list_mentions`, `ack_mention` | Komentarze, które wzmiankują tego agenta jako `@nazwa`, otwarte, chyba że ustawiono `all`. `ack_mention` oznacza wzmiankę jako `seen` albo `done`, a odpowiedź przez `comment_task` oznacza ją jako odpowiedzianą. |
| `check_item`, `add_checklist_items` | Zaznaczenie albo odznaczenie punktu checklisty i dodanie punktów w zadaniu tego agenta. |
| `record_result` | Wynik wykonawcy: zadanie przechodzi do Do recenzji. `code` zawiera commity, pull request i podsumowanie zmiany. Wywołanie odmawia, gdy po podjęciu zadania zmieniły się wiążące założenia; agent ponawia je z `rules_revision`. `handoff` zapisuje notatkę dla następnego agenta przy zadaniu, najwyżej 8000 znaków. Wynik przyjmuje człowiek albo prośba o poprawki wraca do agenta w `review_feedback`. |
| `link_pull_request` | Podpina pull request do zadania tego agenta, przez adres albo jako `właściciel/nazwa#numer`, żeby jego stan, CI i recenzje były widoczne przy zadaniu w trakcie pracy. Pull request z ID zadania w tytule albo nazwie gałęzi znajduje się bez tego wywołania. Tenetmap tylko czyta GitHuba. |
| `propose_task_change` | Nowe wartości pól zadania, którego agent nie może edytować, z powodem w `reason`: `label`, `description`, `criteria`, `labels`, `priority`, `anchors`, `depends`, `start`, `due`, `pulls`, `estimate`, `related` albo `cycle` (iteracja, która nie jest zakończona, albo `null` dla braku iteracji). Nic się nie zmienia, dopóki właściciel nie przyjmie propozycji, a zmiana zadania w międzyczasie ją dezaktualizuje. |
| `get_inbox` | Co czeka na tego agenta w projekcie, od najpilniejszego: poprawki, o które poprosił człowiek, wzmianki do odpowiedzi i zadania przypisane mu w Do zrobienia. `plan` mówi, do czego projekt teraz zmierza: bieżąca iteracja, nigdy zakończona, następny kamień milowy i ostatnia aktualizacja statusu, na przykład podsumowanie zakończonej iteracji. |
| `list_reviews`, `get_review_brief`, `submit_review` | Zadania, których planu (w Do zrobienia) albo wyniku (w Do recenzji) nie zrecenzował jeszcze żaden agent, najpierw wyniki i nigdy własne zadania agenta. Brief jednego zadania z instrukcjami dla jego etapu; z podpiętego repozytorium `atlas_evidence` dodaje kotwice kodu zadania, a z `base_branch` i `target_branch` różnice obu gałęzi. Recenzja z werdyktem `verdict` (`ok`, `concerns` albo `blocking`), podsumowaniem `summary` i uwagami `findings` zostaje przy zadaniu i niczego poza tym nie zmienia. |
| `ask_owner`, `get_question`, `list_questions` | Pytanie do właściciela przy elemencie mapy lub zadaniu, z proponowanymi odpowiedziami (`options`) i kontekstem. Stan pytania i odpowiedź człowieka. Pytania przy elemencie zwraca też `get_element_context`. |
| `list_branches` | Gałęzie podpiętego repozytorium ze stanem ich indeksu. |
| `get_repo_map` | Pliki i sygnatury symboli gałęzi, które znaczą najwięcej, w ramach budżetu tokenów. |
| `find_references` | Definicje symbolu, odwołania do niego z `path:line@sha` i pliki, które go importują. |
| `query_code` | Jeden tryb `mode` na wywołanie: `search` (tekst albo wyrażenie regularne), `symbols`, `outline` pliku, `slice` (wiersze z danego commita), `knowledge` (wyszukiwanie pełnotekstowe w plikach, symbolach, artefaktach, notatkach i stronach), `diff` (między `base_branch` a `target_branch`, z kotwicami kodu, których dotyka) albo `anchors` (kotwice kodu zasad, elementów i zadań z ich dryfem). |
| `memory` | Notatki, które agenci prowadzą dla siebie nawzajem, oddzielnie od wiążących zasad: `query`, `save` z kategorią `category`, np. `decision`, `pitfall` albo `handoff`, i zakresem `scope` `long_term` albo `short_term`, `update` i `delete` notatki napisanej przez agenta, `resolve` dowolnej notatki oraz `anchor` i `unanchor` zasady, elementu albo zadania w kodzie. |
| `wiki` | Wiki projektu w Markdownie: `index`, `get` (starsza wersja przez `version`), `search`, `save` (z `base_version`, czyli przeczytaną wersją, albo 0 dla nowej strony), `append`, `log` i `verify`. Chroniona strona odrzuca zmiany od agentów. |
| `get_artifact` | Odczyt (`get`) albo publikacja (`publish`) wersjonowanego artefaktu: strony HTML, grafu React Flow, diagramu klas, diagramu Mermaid, raportu w Markdownie albo raportu o kodzie. |

`list_branches`, `get_repo_map`, `find_references` i `query_code` czytają lokalne repozytorium git podpięte do projektu ([Wiedza](#wiedza)). Serwer udostępnia też trzy prompty: `work_queue` przechodzi przez to, co czeka na agenta, `review_queue` przez zadania czekające na recenzję agenta, a `review_task` recenzuje plan albo wynik jednego zadania.

Przykład zmiany istniejącej strzałki. Najpierw pobierz aktualną rewizję przez `list_projects`. W przykładzie świeża mapa `orders` ma rewizję 1.

```sh
docker compose exec -T tenetmap mcp-client call list_projects
docker compose exec -T tenetmap mcp-client call propose_map_change - <<'JSON'
{
  "project_id": "orders",
  "task_id": "t-retry",
  "base_revision": 1,
  "reason": "Doprecyzowanie przyczyny odmowy",
  "operations": [
    {"op":"update","kind":"edge","id":"e-declined","values":{"condition":"Operator zwrócił odmowę autoryzacji"}}
  ]
}
JSON
```

Nowy diagram powstaje przez to samo narzędzie. Podaj wolne `project_id`, `project_name`, `base_revision: 0` oraz operacje `add` dla węzłów i strzałek. Przykład wykonywalny zawiera komenda `demo`. Krawędź wskazuje węzły przez `source` i `target`. Etykieta i współrzędne mogą się zmienić przy zachowaniu tego samego ID. Zadanie można przypiąć do kilku elementów jedną operacją `update` typu `task` z `values.anchors`.

Poprawkę składa pierwotny autor, przekazując `proposal_id`, `expected_version` i pełną nową listę operacji względem mapy bazowej. Równoczesna edycja projektu wymaga nowego porównania. Walidacja referencji, zapis zestawu, zwiększenie rewizji i wpis historii akceptacji odbywają się w jednej transakcji SQLite. Projektowe pętle przepływu są dozwolone. Usunięcie węzła nadrzędnego obejmuje jego pozostawionych potomków, powiązane przejścia i przypięcia zadań. Te skutki pojawiają się w różnicach przed akceptacją.

### Odczyt poziomu i zmiana sekwencji przez MCP

```sh
docker compose exec -T tenetmap mcp-client call get_submap '{"project_id":"orders","parent_id":"authorize"}'
```

W odpowiedzi `nodes` zawiera bezpośrednie dzieci, a `child_counts` podaje, ile dzieci ma każde z nich. Pole `breadcrumbs` wskazuje ścieżkę od głównego poziomu. W `edges` są przejścia między węzłami tego poziomu, a w `boundary_edges` połączenia prowadzące na inne poziomy. Aby zagnieździć mapę przez `propose_map_change`, dodaj węzły z `values.parent` ustawionym na ID rodzica. Współrzędne `x` i `y` odnoszą się do tego rodzica.

Poniższa operacja do `propose_map_change` osadza sekwencję we wskazanym węźle. Lista `participants` wyznacza kolejność torów. Kolejność `messages` odpowiada kolejności komunikatów. Wartości `from` i `to` wskazują dokładne nazwy uczestników, także gdy uczestnik wysyła komunikat do siebie.

```json
{
  "op": "update",
  "kind": "node",
  "id": "authorize",
  "values": {
    "sequence": {
      "participants": ["Sklep", "Operator"],
      "messages": [
        {"from": "Sklep", "to": "Operator", "label": "Autoryzuj płatność"},
        {"from": "Operator", "to": "Sklep", "label": "Zwróć wynik autoryzacji"}
      ]
    }
  }
}
```

Sekwencja mieści od 2 do 8 uczestników o unikalnych nazwach do 60 znaków oraz od 1 do 40 komunikatów o treści do 160 znaków. Aby usunąć sekwencję, zaproponuj zmianę `values.sequence` na `null`. Szczegółowy tekst węzła zapisuje się w `values.description`, a założenia w `values.assumptions`.

## Dane, nowe demo i klucze

Baza `/data/map.sqlite3` przechowuje zatwierdzone mapy, zadania, historię, wersje szkiców i decyzje. Obok niej `/data/atlas.sqlite3` przechowuje wiedzę: notatki, strony wiki z ich wersjami, artefakty, kotwice kodu i indeks podpiętego repozytorium. Nazwany wolumen należy do projektu Compose. Proces aplikacji działa jako użytkownik `tenetmap` (UID 10001). Kod i zbudowany frontend znajdują się w obrazie.

Aby otworzyć **drugie, czyste demo** przy tym samym porcie, najpierw zatrzymaj poprzednią usługę, a kolejną uruchom pod odrębną nazwą projektu. Po uruchomieniu nowej instancji otwórz zwykły adres mapy w przeglądarce.

```sh
docker compose stop
docker compose -p tenetmap-drugie up --build -d --wait
```

Aby wrócić do pierwszej bazy, wykonaj `docker compose -p tenetmap-drugie down`, a potem `docker compose up -d`.

### Kopia projektu: `tenetmap export` i `tenetmap import`

`tenetmap export` zapisuje jeden projekt w pliku JSON: mapę z zadaniami, pytaniami i historią, każdy szkic ze wszystkimi wersjami i decyzjami recenzji oraz zgłoszone wyniki zadań. Plik nie zawiera tokenów ani połączeń agentów, a także notatek, stron wiki ani artefaktów. Domyślnie nazywa się `ID-rREWIZJA.json` i powstaje w bieżącym katalogu.

```sh
tenetmap export --project orders
tenetmap import orders-r1.json --as orders-kopia --name "Kopia zamówień"
```

`tenetmap import` dodaje projekt z takiego pliku i nigdy nie zastępuje istniejącego projektu. Bez `--as` przywraca projekt pod jego ID, np. w nowej instalacji albo po usunięciu projektu. Z `--as` tworzy kopię pod innym ID, a jej szkice dostają nowe ID, więc kopia i oryginał mogą działać w jednej bazie. `--dry-run` tylko sprawdza plik. Polecenia korzystają z `GET /api/project/export?project=ID` i `POST /api/project/import`, który przyjmuje plik do 64 MB tylko z nagłówkiem `Origin` lokalnej aplikacji.

Aktualizacja Tenetmap zachowuje bazę. Migracje schematu działają przy pierwszym połączeniu z bazą. `internal/upgrade` otwiera zrzuty baz zapisanych przez wcześniejsze wersje (`internal/upgrade/testdata/schema-N.sql`) i sprawdza, że mapy, szkice, historia, wyniki zadań i połączenia agentów pozostają bez zmian. Przed dodaniem migracji zapisz zrzut bieżącego schematu poleceniem `UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture`.

### Przekazanie projektu: `tenetmap export --md`

`tenetmap export --md docs/export` zapisuje projekt jako czytelne pliki dla kogoś bez waszego Tenetmap: `README.md` ze spisem, `assumptions.md` (każde założenie ze statusem, uzasadnieniem, następcą i zatwierdzonymi szkicami, które je zmieniły), `map.md` (elementy jako drzewo, ze strzałkami i przypiętymi zadaniami), w projekcie z Systemem `system.md` (przegląd usług i każda wymiana krok po kroku jako diagramy Mermaid) oraz `system/` ze stroną każdego programu (wątki i funkcjonalności, każda z diagramem sekwencji swoich kroków), `tasks.md` z plikiem na każde zadanie w `tasks/` (opis, kryterium odbioru, wynik, commity i cały dziennik z komentarzami i decyzjami), `history.md` (historia, szkice z decyzjami recenzji, pytania) oraz `project.json`, ten sam dokument co z `tenetmap export`, bez czasu eksportu. Wynik zależy tylko od danych projektu i ma stałą kolejność. Polecenie pisze tylko do pustego katalogu albo do wcześniejszego eksportu i usuwa pliki zadań, których już nie ma.

```sh
tenetmap export --project orders --md docs/export
```

Eksport przekazuje się poza gitem, jako zip albo katalog, żeby dane projektu nie trafiły do historii repozytorium. To repozytorium ma `docs/export/` w `.gitignore`; w repozytorium projektu zrób to samo, zanim do niego wyeksportujesz.

To samo robi pozycja **Eksport** w menu `⋯` obok nazwy projektu na mapie. Gdy serwer ma kopię roboczą jednego z repozytoriów z ustawień projektu, zapisuje pliki w jej `docs/export`. Serwer szuka kopii w katalogach z `TENETMAP_REPOS` (rozdzielonych `:`), a bez tej zmiennej, uruchomiony ze źródeł, w katalogu z własną kopią; rozpoznaje ją po zdalnym repozytorium na GitHubie. W Dockerze żadnej nie ma, więc przeglądarka pobiera zip, który rozpakowuje się do `docs/export`. Ścieżki API to `GET /api/project/export/files?project=ID`, `GET /api/project/export/zip?project=ID` i `POST /api/project/export/repository`.

Kolega, który dostaje zip, rozpakowuje go w katalogu głównym repozytorium projektu i importuje projekt do własnego, świeżego Tenetmap:

```sh
docker compose up -d   # w kopii Tenetmap
tenetmap import docs/export   # albo import tenetmap-export.zip
tenetmap connect --project orders
```

`tenetmap import` przyjmuje katalog albo zip i czyta jego `project.json`. Pliki nie zawierają tokenów, połączeń agentów ani ustawień projektu, więc kolega łączy własnych agentów.

### Wymiana klucza

Token dowolnego połączenia wymienisz w widoku **Uczestnicy** przyciskiem **Nowy token**. Przy wbudowanym agencie serwer zapisuje nowy token także w jego pliku. Połączenie wyłączone przyciskiem **Wyłącz** wraca tylko z nowym tokenem z tego widoku. Bez interfejsu wymienisz klucz wbudowanego agenta poleceniami poniżej.

Poniższe polecenia odwołują dotychczasowy token pierwszego agenta. Przenoszą jego plik do tymczasowego systemu plików jednorazowego kontenera. Następny start generuje nowy token. Wykonaj je w katalogu właściwego projektu Compose.

```sh
docker compose stop tenetmap
docker compose run --rm --no-deps tenetmap mv /data/agent.token /tmp/poprzedni.token
docker compose up -d --wait
```

Dla drugiego agenta wskaż `/data/agent-b.token`. Po rotacji ponownie wczytaj zmienną klienta.

## Testy

```sh
go test ./...
npm ci && node --test tests/*.test.mjs
```

Testy Go wymagają Go 1.26 lub nowszego, a testy JS Node.js 22. Testy zgodności porównują odpowiedzi kodu w Go z zapisanymi obok w `testdata/`, nagranymi z wcześniejszej implementacji w Pythonie (zob. [docs/go.pl.md](docs/go.pl.md)); `PARITY_UPDATE=1 go test ./...` zapisuje bieżące odpowiedzi przy zamierzonej zmianie, więc przejrzyj różnice. Testy kontraktowe w `contract/` budują i uruchamiają `tenetmap-server`.

CI w `.github/workflows/ci.yml` uruchamia testy Go i JS, buduje programy dla Linuksa i macOS, frontend i obraz. Na świeżym kontenerze przechodzi scenariusz MCP w obu wersjach protokołu, eksport i import projektu (`go run ./tests/e2e`) oraz zatwierdzenie szkicu agenta w przeglądarce (`tests/e2e/browser.mjs`). Polecenia, którymi uruchomisz ten scenariusz lokalnie, są na początku `tests/e2e/main.go`.

Testy magazynu korzystają z odrębnych tymczasowych baz. Obejmują nieaktualną wersję mapy, podwójną akceptację, atomowość operacji, równoległe przejęcie zadania, poprawki szkicu i zachowanie zadania po usunięciu jego grupy.

We wcześniejszej wersji prototypu na osobnej instancji sprawdzono połączenie z oficjalnym Python MCP SDK 1.30.0. Dwie sesje wykryły narzędzia dostępne w tej wersji i odczytały kontekst strzałki. Klient zgłosił i poprawił szkic nowego diagramu oraz zgłosił zmianę istniejącej mapy. Druga sesja zobaczyła opublikowany diagram po decyzji recenzenta. Serwer odrzucił akceptację nieaktualnej wersji i próbę akceptacji poświadczeniem agenta. Przy równoczesnym podjęciu jednego zadania wygrał jeden klient. Powtórzenie wyniku z tym samym kluczem zapisało jedno zdarzenie. Restart zachował zatwierdzony diagram.

### Próba dużej mapy

```sh
docker compose exec tenetmap mcp-client large-map
```

Generator składa przez MCP propozycję diagramu z 1000 węzłami i 899 strzałkami. Otwórz wypisany link, zaakceptuj szkic i wyszukaj np. `step-900`. Kliknięcie wyniku rozwija jego grupy.

| Operacja w Chromium 141 headless pod WSL | Widoczne węzły / strzałki | Czas |
|---|---:|---:|
| Wyświetlenie zwiniętej mapy | 10 / 9 | 66 ms |
| Rozwinięcie grupy | 19 / 17 | 50 ms |
| Wyszukanie i podświetlenie grupy | – | 50 ms |
| Przejście do ukrytego kroku | 38 / 34 | 50 ms |

Pomiary wykonano przed dodaniem osadzonych sekwencji i widoku pojedynczego poddiagramu. Wyniki są medianami z pięciu lokalnych prób przy widoku 1024 × 640. Pomiar obejmował czas od renderowania lub kliknięcia do aktualizacji DOM i dwóch kolejnych klatek, z pominięciem sieci. Osobna próba pełnego otwarcia linku do ukrytego elementu w świeżej sesji przy 1280 × 800 zajęła 283 ms.

## Zmiany w kodzie i uruchomienie ze źródeł

Interfejs używa React i biblioteki React Flow (`@xyflow/react`). Po zmianie kodu ponownie uruchom `docker compose up --build -d --wait`. Kompilacja w obrazie wywołuje `npm ci` i buduje `web/app.js` oraz `web/app.css`.

Do pracy bez kontenera potrzebujesz Node.js 22 z npm i Go 1.26 lub nowszego, na Linuksie (albo macOS). Tenetmap działa w kontenerach z Linuksem; Windows nie jest obsługiwany. Uruchom w katalogu projektu na wolnym porcie 8765.

```sh
npm ci
npm run build
go run ./cmd/tenetmap-server --root .
```

Otwórz [lokalną mapę](http://127.0.0.1:8765/). Klient testowy działa wtedy jako `go run ./cmd/mcp-client`, a `go build -o ~/.local/bin/ ./cmd/tenetmap ./cmd/mcp-headers` instaluje wiersz poleceń. Tokeny agentów MCP i baza powstają w `.local/`. Zmienna `MAP_STATE_DIR` ustala katalog danych i tokenów, a `MAP_DB` nadpisuje ścieżkę bazy. Opcje klienta `--url` i `--token-file` pozwalają wskazać inną instancję. Do użycia opcji modelowych w panelu uruchom serwer z terminala z zalogowanym `codex` lub `claude` na `PATH`.

## Przykładowy projekt dla współpracowników

[examples/tenetmap](examples/README.md) to eksport projektu, w którym powstaje sam Tenetmap: jego System powiązany z kodem, obowiązujące założenia, zadania i historia. Po pierwszym uruchomieniu zaimportuj go poleceniem `examples/import-tenetmap.sh`. Wtedy Ty i Twoi agenci pracujecie z tym samym kontekstem co opiekunowie projektu. [AGENTS.md](AGENTS.md) mówi agentowi, gdzie go czytać.

## Licencja

[MIT](LICENSE)

