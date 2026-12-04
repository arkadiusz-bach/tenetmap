# Założenia projektu Tenetmap

[English](decisions.md) · Polski

## Decyzje dotyczące produktu

- Tenetmap jest działającym prototypem wspólnej mapy projektu. Powiązania kodu i pull requestów z mapą są odłożone na później. Kopię zadań i mapy na GitHubie opisuje osobny punkt niżej.
- Nazwa produktu to **Tenetmap**. Aplikacja służy do mapowania projektów z dowolnej dziedziny. Widoki lewego menu są wspólne, a nazwy i hierarchia poddiagramów pochodzą z aktywnego projektu.
- Agent ma móc samodzielnie utworzyć diagram i zaproponować zmiany w istniejącym diagramie przez rzeczywisty, lokalny serwer MCP.
- Integracja z zewnętrznymi agentami odbywa się przez MCP. Użytkownik daje polecenie w terminalu albo aplikacji desktopowej, a agent dobiera do niego operacje na mapie i zadaniach. W Tenetmap człowiek śledzi pracę i przegląda zgłoszone zmiany.
- Zadanie w toku ma jednego wykonawcę. Każdy niezależny agent korzysta z osobnego tokenu MCP i rozpoczyna pracę po udanym `claim_task`. Baza w jednej transakcji sprawdza dostępność zadania i zapisuje wykonawcę, status oraz wpis historii. Przy równoczesnym podjęciu przez dwóch agentów tylko jeden dostaje zadanie.
- Do rysowania diagramu używamy biblioteki **React Flow**. Wydajność sprawdzamy na dużej mapie, m.in. przy rozwijaniu grup i przechodzeniu do ukrytego elementu. [Wyniki pomiarów](../README.pl.md#próba-dużej-mapy)
- Całą aplikację, łącznie z serwerem MCP, uruchamiamy w Dockerze.
- Docelowo PostgreSQL zastąpi SQLite i będzie działać jako osobna usługa w Docker Compose z własnym trwałym wolumenem. Migracja zachowa istniejące dane i transakcyjne podjęcie zadania przez jednego agenta.
- **Diagram zajmuje prawie całe okno.** Nad mapą zostają kontrolki potrzebne do pracy. Usuwamy z tego miejsca kafle statystyk.
- **Lewy pasek nawigacji można zwinąć**, żeby powiększyć obszar diagramu.
- W rozwiniętym lewym pasku pod małym znakiem i nazwą Tenetmap od razu widać **Mapę projektu**. Drzewo rośnie wraz z liczbą wierszy, a całe menu przewija się wspólnie. Strzałka rozwija gałąź w drzewie. Kliknięcie nazwy poddiagramu otwiera jego zakładkę i pokazuje jego zawartość. Do tworzenia poddiagramów służy przycisk **Dodaj poddiagram** na mapie w trybie edycji.
- Zadania całego projektu pokazuje **Tablica zadań** w lewym menu. Ma kolumny według stanu, wyszukiwarkę i filtr wykonawcy, a kliknięcie karty otwiera szczegóły zadania. Zastąpiła rozwijaną listę **Wszystkie zadania** pod drzewem, która przy wielu zadaniach była nieczytelna. Stan zadania zmieniają agenci przez MCP, więc kart nie przeciąga się między kolumnami. W drzewie obok nazwy węzła z zadaniami widać licznik. Kliknięcie go rozwija zadania przypięte bezpośrednio do tego węzła, a wybór zadania otwiera jego szczegóły.
- **Panel asystenta otwiera się jako prawy pasek boczny na pełną wysokość okna.**
- Każdy węzeł może zawierać pełny poddiagram z węzłami i przejściami. Taką mapę można dowolnie zagnieżdżać. Użytkownik może wejść także na pusty poziom i dodać pierwszy krok.
- Projekt ma jedną główną mapę, na której można umieszczać i łączyć poddiagramy. Ich nazwy wybiera autor projektu. Karty reprezentują m.in. diagramy przepływu, zbiory założeń albo sekwencje. Poddiagram otwiera się w zakładce z własną kamerą, zaznaczeniem i stanem grup.
- Diagram lub węzeł może mieć wiele etykiet. Filtr na głównej mapie pokazuje pasujące gałęzie i połączenia. Panel aktywności zbiera bieżące zadania i ich wykonawców.
- Uczestnika procesu, którym może być osoba, zespół lub system, zapisujemy jako etykietę aktora z ikoną sylwetki. Tytuł węzła opisuje czynność lub decyzję. Pole wykonawcy służy do przypisywania pracy nad projektem.
- Karta ma kompaktowy układ z ikoną typu, tytułem kroku i krótkimi metadanymi. Aktora widać przy tytule, a pełny opis otwiera kliknięcie karty. Czynność i decyzję rozpoznaje się po ikonie. Legenda u dołu pokazuje symbole widoczne na danym poziomie, a najechanie na ikonę ujawnia jej nazwę. Założenie ma własną ikonę żarówki i podpis na karcie. Tę samą żarówkę pokazuje zbiór założeń na mapie głównej.
- Zwykłe zakończenie ma ikonę ze znacznikiem wyboru. Typ **Koniec z blokadą** ma czerwony znak stop z krzyżykiem. Typ wybiera autor diagramu.
- Grupy i karty w zbiorze założeń układamy blisko siebie, z zachowaniem kolejności czytania.
- Odstępy między grupami mają uwzględniać widoczne karty również wtedy, gdy część przebiegu jest zwinięta.
- Domyślnie karty należące bezpośrednio do jednego katalogu mają wspólny cienki szary obrys. Puste miejsce między podgrupami pokazuje po najechaniu obrys wspólnego katalogu, a wewnątrz podgrupy wyróżnia się najgłębsza grupa pod kursorem. Kliknięcie etykiety utrzymuje podświetlenie grupy i jej kart w kolorze katalogu aż do zmiany zaznaczenia. Kliknięcie pustego tła czyści wybór.
- Pod kartą widać klikalne drzewko katalogów od głównego do bezpośredniego rodzica. Każdy kolejny poziom ma większe wcięcie. Kolor etykiety danego katalogu jest spójny na całej mapie. Kliknięcie nazwy otwiera opis w inspektorze.
- Hierarchia pod pozycją **Mapa projektu** pokazuje grupy, poddiagramy i pojedyncze karty. Wybór karty w drzewie centruje ją w widocznej części diagramu. Wybór katalogu kadruje jego widoczne karty. Ponowne kliknięcie tej samej nazwy przywraca kadr po ręcznym przesunięciu mapy. Kliknięcie nazwy **Mapa projektu** prowadzi do korzenia. Rozwinięcie gałęzi zachowuje położenie kamery.
- Założenia projektu są dostępne z mapy i jej hierarchii. Osobny skrót w lewej nawigacji został usunięty.
- Oko obok powiększenia przełącza między drzewkiem z obrysami a samym drzewkiem. Pozycje kart i kamera pozostają takie same. Widok ze zwijanymi katalogami jest dostępny w menu widoków.
- Strzałki przy wspólnym węźle dostają oddzielne miejsca wejścia i wyjścia. Przy wyznaczaniu trasy i położenia podpisu uwzględniamy sąsiednie karty i połączenia. Wybranie kroku wyróżnia jego przejścia.
- Kliknięcie węzła lub strzałki pokazuje szczegóły w osobnym oknie. Na komputerze inspektor można umieścić z prawej lub u dołu, na telefonie otwiera się u dołu. Czytanie opisu, założeń i komunikatów zachowuje geometrię mapy oraz kamerę. Grupa ma własny przełącznik rozwijania i zwijania. Animowane przejścia pokazują kierunek przepływu.
- Nagłówek szczegółów pokazuje po lewej etykietę typu elementu, a po prawej przyciski umiejscowienia, rozmiaru i zamknięcia panelu. Nazwa wybranego elementu znajduje się bezpośrednio pod tym wierszem.
- Człowiek otwiera lokalny adres aplikacji i ma od razu dostęp do wszystkich operacji interfejsu, łącznie z edycją, pracą w panelu asystenta i akceptacją szkiców. Uwierzytelnianie tokenami dotyczy połączeń MCP.
- Samodzielny węzeł można dodać na dowolnym poziomie, podając tylko nazwę. Połączenia są opcjonalne. Typ **Notatka** służy do zapisania pomysłu lub informacji.
- Założenie może być samodzielnym węzłem, dzieckiem zbioru albo węzłem powiązanym ze zbiorem relacją **Założenie**. Zbiór można utworzyć jako mapę założeń lub zwykły węzeł o nazwie „Założenia”, „Założenia projektu” albo „Założenia ogólne” (także po angielsku). Widok **Założenia projektu** i MCP zbierają samodzielne reguły z głównego poziomu oraz węzły typu **Założenie** w głównych zbiorach i ich grupach tematycznych.
- Mapa otwiera się w trybie przeglądania. Przeciąganie od środka karty przesuwa widok. Ołówek na pasku narzędzi włącza i kończy edycję. Wyłączenie edycji zachowuje szkic, a odświeżenie ponownie otwiera mapę w trybie przeglądania.
- Przy ręcznej edycji jeden szkic obejmuje mapę główną i dowolną liczbę poddiagramów. Użytkownik może utworzyć rodzica, wejść do jego poddiagramu i połączyć nowe węzły jeszcze w trakcie edycji. Może cofnąć ostatni krok i wrócić z recenzji do pracy. Cały zestaw publikuje jednym zatwierdzeniem.
- Gdy propozycja przesuwa kilka kart, mapa otwiera się w nowym układzie. Mała kropka oznacza zmianę samego położenia. Wybór karty lub wiersza recenzji pokazuje jeden ślad ruchu, a kliknięcie tła go chowa. Przy pojedynczym przesunięciu ślad jest widoczny od razu. Przerywany obrys oznacza poprzednie miejsce, a strzałka prowadzi do nowego. Ruch można powtórzyć z panelu. Przy włączonym ograniczeniu ruchu obrys i strzałka pozostają statyczne.
- **Mapa jest źródłem prawdy dla założeń projektu.** Agenci w repozytoriach projektów dostają spis wiążących założeń z mapy na starcie sesji, a ich zmiany przed każdym poleceniem. Pliki dla agentów, np. `AGENTS.md`, odsyłają do mapy zamiast powielać założenia. Szczegóły: [agents.pl.md](agents.pl.md).
- Zmiana założenia nie może przejść niezauważona. Recenzja szkicu wyróżnia zmienione założenia, a ich zatwierdzenie wymaga osobnego potwierdzenia. Agent nie zgłosi wyniku zadania, dopóki nie przeczyta założeń zmienionych w trakcie jego pracy.
- Wynik zadania odbiera człowiek. Agent zgłasza go do recenzji, a człowiek wybiera **Przyjmij wynik** albo **Poproś o poprawki** z komentarzem dla agenta. Decyzje w przeglądarce podpisuje imię właściciela z widoku **Uczestnicy**. Każde połączenie agenta ma własny token, który można wyłączyć, i opcjonalnie dostęp do jednego projektu.
- Gdy mapa nie rozstrzyga decyzji, agent pyta właściciela przez MCP przy elemencie mapy albo zadaniu. Odpowiedź wiąże agentów dopiero po dopisaniu jej do mapy jako założenia i zatwierdzeniu szkicu.
- Założenie ma status **Obowiązuje**, **Propozycja** albo **Nieaktualne**. Agentów wiążą tylko obowiązujące. Nieaktualne założenie zostaje na mapie jako historia decyzji, z następcą, uzasadnieniem i datą. Przed zmianą agent może sprawdzić, których założeń ona dotyczy (`check_change`), a hook podsuwa mu pasujące założenia przy poleceniu.
- **Tenetmap jest samodzielnym projektem open source.** Brakujące funkcje i kolejność prac opisuje [plan rozwoju](roadmap.pl.md).
- Projekt usuwa się z menu **⋯** obok nazwy projektu nad mapą, pozycją **Usuń projekt…** (zamiast kosza na liście **Projekty**). Potwierdzenie wymaga wpisania dokładnej nazwy projektu, żeby nie dało się go skasować przypadkiem. Zatwierdzenie trwale usuwa mapę, zadania, szkice, historię i połączenia agentów przypisane wyłącznie do tego projektu. Usunięcie ostatniego projektu pozostawia pustą listę z możliwością utworzenia kolejnego.
- **Każde zadanie jest przypięte do mapy.** `create_task` wymaga co najmniej jednego istniejącego węzła albo strzałki, żeby nikt nie tworzył zadań oderwanych od projektu. Szkic mapy, który zostawiłby otwarte zadanie bez przypięcia, zostaje odrzucony.
- **Praca nad zadaniem zostawia historię.** Zmiany stanu zapisują się same. W trakcie pracy agent dopisuje wpisy dziennika przez `comment_task`: postęp, ustalenie, decyzję albo podsumowanie, opcjonalnie z czasem pracy w minutach. Właściciel dodaje własne komentarze w oknie zadania. Oś czasu ze stanami, wpisami i czasem pracy widać w szczegółach zadania oraz w zakładce **Zadania** elementu mapy, do którego zadanie jest przypięte.
- Opisy, wyniki i komentarze zadań są Markdownem. Okno zadania ma edytor z paskiem formatowania, który zapisuje Markdown czytelny dla agentów. Gotowych bibliotek używamy do pojedynczych elementów interfejsu, takich jak edytor tekstu (Tiptap), a widoki w rodzaju tablicy zadań budujemy sami.
- **Przy włączonej integracji aplikacja sama synchronizuje cały projekt z GitHubem.** Właściciel raz podaje repozytorium i token w menu **⋯** projektu, w pozycji **Integracja z GitHubem…**. Potem nie ma żadnego przycisku synchronizacji. Każde zadanie ma swoje issue. Stan, wykonawca i miejsce na mapie są etykietami, dziennik pracy komentarzami, a wymagane zadania powiązaniami „blocked by”. Przyjęcie wyniku zamyka issue. Mapa, założenia i pełna kopia projektu trafiają do osobnej gałęzi po każdej zatwierdzonej zmianie. Źródłem prawdy pozostaje aplikacja i każde pole ma jednego właściciela: aplikacja nadpisuje treść, stan i własne etykiety issue, a etykiety, przypisania i komentarze dodane przez ludzi na GitHubie zostawia. Komentarze osób z dostępem do repozytorium wracają do historii zadania. Aplikacja nie usuwa z GitHuba issue, komentarzy, etykiet ani plików. Szczegóły: [README.pl.md](../README.pl.md#synchronizacja-z-githubem).
- Ten plik zmienia się z każdą nową decyzją. Gdy decyzja się zmieni, poprawiamy odpowiedni punkt tak, aby opisywał aktualne zachowanie.

## Planowane rozszerzenie

- Użytkownicy mają móc definiować własne typy węzłów i dobierać im ikony oraz kolory dla danego projektu. Dzięki temu diagram sekwencji, diagram aktywności i inne konwencje będą mogły mieć własną legendę.

## Główny scenariusz

- Najważniejszy scenariusz to edycja wskazanej strzałki. Człowiek opisuje zmianę, ogląda szkic i różnice, a następnie zatwierdza konkretną wersję, prosi o poprawkę lub odrzuca propozycję. Ta sama recenzja dotyczy szkiców z panelu i zewnętrznego klienta MCP.
- Elementy można grupować, założenia i zadania są przypięte do węzłów i strzałek, a ta sama praca ma trzy widoki: przebieg projektu na mapie, „Praca zespołu” i „Zależności zadań”.
- Fikcyjny proces zamówienia z odrzuconą płatnością jest przykładem do demonstracji. Powiązania z pull requestami i analiza wpływu zmian w kodzie należą do szerszego zakresu produktu.

## Decyzje techniczne

- Interfejs jest aplikacją React. Jeden serwer Python udostępnia aplikację oraz endpoint MCP przez Streamable HTTP pod ścieżką `/mcp`.
- SQLite przechowuje mapy, wersje szkiców, zadania i historię. Token Bearer wskazuje autora operacji MCP. Człowiek zatwierdza szkic w lokalnej przeglądarce. API interfejsu przy zapisie sprawdza zgodność nagłówka `Origin` z adresem aplikacji i odrzuca nagłówek `Authorization`.
- Domyślna konfiguracja Docker Compose zawiera lokalnego agenta demonstracyjnego. Opcjonalny obraz zawiera Codex CLI i Claude Code. Dane projektu i konfiguracja kont dostawców mają osobne wolumeny.
