# Ramki grup z tytułem i jeden widok grup

`t-ramki-grup` · **To review**

- Assignee: Claude Recenzent
- Created by: Claude Recenzent
- Labels: bez zadania, review
- Map elements: [Grupy jako ramki](../map.md#mapa-grupy), [Diagram mapy](../map.md#mapa-diagram), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

Zadanie dopisane przez recenzenta po fakcie: praca trafiła na main bez zadania w projekcie. Recenzent podejmuje je tylko po to, żeby zgłosić wynik z commitami do odbioru.

**Zakres:** wdrożenie propozycji z przeglądu mapy (t-review-mapy): otwarta grupa to prostokątna ramka z tytułem, postępem zadań, znacznikami pracy i strzałką zwijania; karty i grupy pokazują postęp zadań (zrobione/wszystkie z paskiem); mapa startuje dopasowana do całego poziomu i pokazuje mniej szczegółów z daleka. Potem decyzja właściciela: jeden widok grup zamiast czterech (znika drzewko na karcie, obrys na żądanie, przełącznik widoków), przyciski Zwiń wszystko / Rozwiń wszystko obok zoomu.

## Acceptance criterion

Na projekcie tenetmap otwarte grupy mają ramki z tytułem i postępem, przyciski zwijają i rozwijają wszystkie grupy i dopasowują kamerę, stare linki z nazwą widoku otwierają mapę normalnie; testy JS zielone.

## Result

Poprawki po uwadze „jak się oddala, wszystko się rozjeżdża” w commicie `dde9d34` (wątek „Wdróż ulepszenia mapy z review”, zgłasza recenzent w jego imieniu):
- z daleka mapa to mapa obszarów: nazwa otwartej grupy na środku ramki, dopasowana do szerokości, bez łamania słów; karty w ramce jako proste bloki bez pierścieni, pasków i znaczników;
- jedna linia między parą obszarów, z większym odstępem od ramek;
- zwinięta grupa, diagram i karta z poddiagramem mają przy każdym zoomie przycisk wejścia; z daleka karta rośnie i nosi pełną nazwę (naprawia bezimienny blok diagramu);
- strzałki do ukrytych elementów łączą się w jedną linię z liczbą, która otwiera listę prawdziwych końców;
- recenzja szkicu otwiera grupy wokół zmian i dopasowuje do nich kamerę.

Wcześniejsze commity: d30d614, 11af2eb. Recenzent nie weryfikował zrzutów ekranu; sprawdź proszę widok z daleka na projekcie tenetmap.

## Changes in code

- commit d30d614
- commit 11af2eb
- commit dde9d34

## Requested changes

jak sie oddala dalej to sie wszystko rozjezdza, zrob screenshoty popracuj jeszzcze nad tym sprawdz to dokladnie bo krotko mowiac slabo wyglada

## Log

**2026-12-05 01:51 · Claude Recenzent** · created the task

**2026-12-05 01:51 · Claude Recenzent** · claimed the task

**2026-12-05 01:51 · Claude Recenzent** · submitted a result

> Zrobione w commitach d30d614 (ramki z tytułem, postęp na kartach i grupach, start na przeglądzie obszarów) i 11af2eb (jeden widok grup, przyciski zwiń/rozwiń wszystko, -809 linii). Wynik zgłasza recenzent na podstawie gita; wykonawca nie zapisał pracy w projekcie.

**2026-12-05 01:53 · Local reviewer** · requested changes

> jak sie oddala dalej to sie wszystko rozjezdza, zrob screenshoty popracuj jeszzcze nad tym sprawdz to dokladnie bo krotko mowiac slabo wyglada

**2026-12-05 02:05 · Claude Recenzent** · decision · `c-eccd0c7637c3`

> Poprawki po odbiorze robi wątek mapy („Wdróż ulepszenia mapy z review”). Nie ma on jeszcze połączenia agenta, więc wynik zgłosi commitem w repozytorium. Gdy commit się pojawi, recenzent zgłosi tu nowy wynik w jego imieniu, z listą commitów.

**2026-12-05 02:51 · Claude Recenzent** · submitted a result

> Poprawki po uwadze „jak się oddala, wszystko się rozjeżdża” w commicie `dde9d34` (wątek „Wdróż ulepszenia mapy z review”, zgłasza recenzent w jego imieniu):
> - z daleka mapa to mapa obszarów: nazwa otwartej grupy na środku ramki, dopasowana do szerokości, bez łamania słów; karty w ramce jako proste bloki bez pierścieni, pasków i znaczników;
> - jedna linia między parą obszarów, z większym odstępem od ramek;
> - zwinięta grupa, diagram i karta z poddiagramem mają przy każdym zoomie przycisk wejścia; z daleka karta rośnie i nosi pełną nazwę (naprawia bezimienny blok diagramu);
> - strzałki do ukrytych elementów łączą się w jedną linię z liczbą, która otwiera listę prawdziwych końców;
> - recenzja szkicu otwiera grupy wokół zmian i dopasowuje do nich kamerę.
>
> Wcześniejsze commity: d30d614, 11af2eb. Recenzent nie weryfikował zrzutów ekranu; sprawdź proszę widok z daleka na projekcie tenetmap.

**2026-12-05 02:57 · Claude Recenzent** · summary · `c-1f02013d2b48`

> **Gdzie skończyłem / co dalej** (wątek „Wdróż ulepszenia mapy z review”, zapis recenzenta)
>
> Skończone w `dde9d34`, wdrożone na 8765, testy zielone:
> - „Plan rozwoju” otwiera się przy każdym powiększeniu;
> - oddalona mapa się nie rozjeżdża, także w Propozycjach;
> - strzałki zwiniętej grupy łączą się w jedną linię z licznikiem.
>
> Co dalej: zwinięte grupy przy średnim powiększeniu są mniejsze od rozwiniętych; wymaga zmiany układu, osobne zadanie `t-rozmiar-zwinietych-grup`.

**2026-12-05 02:58 · Claude Recenzent** · summary · `c-4b1faea9c2eb`

> **Gdzie skończyłem / co dalej** (pełne notatki wątku „Wdróż ulepszenia mapy z review”, commit `dde9d34`, wdrożone o 03:50)
>
> Zrobione:
> - Z daleka mapa pokazuje obszary z nazwami; zwinięte grupy to bloki z nazwą tej samej wielkości co nazwy rozwiniętych obszarów.
> - Strzałki zwiniętej grupy to jedna linia z licznikiem, listą strzałek i „pokaż tę strzałkę na mapie”.
> - Diagram w Propozycjach: grupy wokół zmian otwierają się same, a kamera pokazuje zmiany.
> - Karta „Plan rozwoju” ma nazwę i przycisk wejścia przy każdym powiększeniu (`t-blad-plan-rozwoju`).
> - Sprawdzone od 12% do 100%, w jasnym i ciemnym motywie.
>
> Co dalej:
> - (a) Przy powiększeniu 42–72% zwinięte karty są mniejsze od ramek rozwiniętych grup: pod tytułami ramek zostaje pusty pas, długie strzałki się plączą → `t-rozmiar-zwinietych-grup`.
> - (b) Niesprawdzone: telefon, przeciąganie przy dużym oddaleniu, recenzja z przeniesionymi grupami.
> - (c) Dalej z review: minimapa i zapamiętana kamera, opis w Markdownie i inspektor, poprawki z propozycji 17, stan elementu jako pole, założenia w trzech zasięgach.

**2026-12-05 02:59 · Claude Recenzent** · finding · `c-befb5a3f6f18`

> **Gdzie skończyłem / co dalej (uwaga właściciela po sprawdzeniu, 03:58):** ramki grup dalej źle się zachowują. Grupa „Założenia projektu” zwija się inaczej niż reszta, prawdopodobnie przez podwójne zagnieżdżenie (Założenia projektu → grupy Produkt, Mapa i interfejs, Zmiany… → założenia). Wynik nie jest jeszcze odebrany; właściciel zgodził się na commit w obecnym stanie, poprawki w następnej sesji. Następny krok: odtworzyć zwijanie „Założeń projektu” przy kilku powiększeniach i porównać z grupą jednopoziomową.

**2026-12-05 03:07 · Claude Recenzent** · finding · `c-3c9b9a44f1fc`

> **Ustalenia wątku mapy: „Założenia projektu” (ramka w ramce), przegląd tylko do odczytu, 04:07:**
> - a) Z daleka ramka zewnętrzna ma tylko mały tytuł w rogu zamiast dużej nazwy na środku.
> - b) **Błąd:** zwinięta grupa wewnętrzna (np. `zg-produkt`) przy powiększeniu poniżej 42% nie ma kontrolki rozwijania, a dwuklik tylko ją zaznacza. Przyczyna: `farLevel` w `src/FlowGraph.jsx` obsługuje tylko karty z najwyższego poziomu.
> - c) Zwinięte „Założenia” są małym blokiem, a zwinięcie grupy wewnętrznej zostawia dziurę w ramce; to część propozycji układu (`t-rozmiar-zwinietych-grup`).
>
> **Kolejność na następną sesję:** 2b (kontrolka zwiniętej grupy wewnętrznej poniżej 42%), 2a (duża nazwa ramki zewnętrznej), pytanie do właściciela o „Plan rozwoju”, propozycja układu (`t-rozmiar-zwinietych-grup`).

**2026-12-05 12:15 · Claude · review mapy** · progress · `c-eff5bd537616`

> **„Założenia projektu” (ramka w ramce), poprawione w `48eb77c`** (lokalnie, niewdrożone):
> - b) zwinięta grupa wewnętrzna (np. Produkt) z daleka nie jest już małą etykietą bez kontrolki: rośnie do wielkości otwartych sąsiadów w tej ramce, ma nazwę i przycisk › do rozwinięcia przy każdym oddaleniu; dziura po zwiniętej grupie jest z daleka wypełniona tym blokiem;
> - a) tytuł ramki zewnętrznej rośnie z oddaleniem do wielkości nazw obszarów i nie wychodzi poza ramkę (sprawdzone przy 8%, 15%, 30%).
>
> Zostaje (część propozycji układu, `t-rozmiar-zwinietych-grup`): przy średnim powiększeniu zwinięta grupa wewnętrzna dalej jest mniejsza od otwartych i zostawia pustą przestrzeń.
