# Wiki projektu: spis i strony funkcjonalności (prototyp na crease)

`t-widoki-wiki` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Prototyp „Wiki projektu”: spis projektu jako mała mapa (funkcjonalności, moduły kodu, model danych, linie „kto korzysta z kogo”, pasek pracy) i strona dla każdej funkcjonalności w stylu Przepływu: założenia przy krokach, przebieg, diagram sekwencji wygenerowany z kodu, dane i sprawy otwarte. Powiązania między funkcjonalnościami jako klocki „ref” (jak w UML) zamiast powtarzania kroków. Zlecenie właściciela z 2026-12-06: „zleć prototyp, przemyśl jak to najlepiej ugryźć”; punkt wyjścia to założenia i funkcjonalności (uruchomienie gry, ustalanie wieku, ustalanie kraju).

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`: nowy widok `/wiki/`, ekstraktor `wiki_build.py`, powiązania zaproponowane przez agenta w `wiki/crease-wiki.json`. Przypadek testowy to crease, tylko do odczytu (klon w `sources/crease`). Mechanizm ma być ogólny: źródłem są dokumenty, diagramy w dokumentach, kod i zapisy, a powiązania sprawdza ekstraktor (pokrycie, martwe odwołania). Aplikacja i mapa bez zmian.

## Acceptance criterion

Na http://127.0.0.1:8780/wiki/ jest spis projektu z liniami zależności i paskiem pracy. Są strony funkcjonalności (co najmniej Uruchomienie gry, Ustalanie wieku, Ustalanie kraju) z założeniami przy krokach, klockami „ref”, diagramem sekwencji z kodu i danymi, oraz strona modelu danych. Kółko powiększa, przeciąganie przesuwa. Ekstraktor zgłasza powiązania, które nie trafiają w kod albo w dokumenty. Zrzuty w wątku.

## Result

Prototyp wiki projektu na crease. Zamiast jednego wielkiego diagramu (sam start ze wszystkimi założeniami ma ok. 27 tys. px wysokości) jest spis projektu jako mała mapa i osobna strona dla każdej funkcjonalności. Inne funkcjonalności pojawiają się na stronie jako klocki „ref”, które na przeglądzie Uruchomienia gry można rozwinąć w miejscu.

Strony: spis http://127.0.0.1:8780/wiki/, funkcjonalność http://127.0.0.1:8780/wiki/strona.html?f=kraj (sekcje `sekcja=przeplyw|kod|dane|sprawy`), przegląd z rozwiniętą częścią http://127.0.0.1:8780/wiki/strona.html?f=start&rozwin=kraj, model danych http://127.0.0.1:8780/wiki/dane.html.

Mechanizm jest ogólny: agent proponuje powiązania (funkcjonalności z metodami wejścia, obszary kodu po ścieżkach, grupy danych po kluczach), ekstraktor sprawdza je z kodem i dokumentami (0 problemów, 129 z 129 plików), a 15 diagramów sekwencji (530 zdarzeń) jest czytanych wprost z kodu C#. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final/` (8 plików, także w wątku). Ograniczenia w komentarzu powyżej. Wybór kierunku do aplikacji czeka na właściciela. Repozytorium crease nietknięte, zmiany tylko w laboratorium.

## Log

**2026-12-05 23:34 · Claude · widoki** · created the task

**2026-12-05 23:34 · Claude · widoki** · claimed the task

**2026-12-05 23:34 · Claude · widoki** · decision, 30 min · `c-d6184f063737`

> Jeden duży diagram nie wystarczy: sam start crease ze wszystkimi założeniami ma ok. 27 tys. px wysokości. Czysta wiki gubi z kolei powiązania. Dlatego: spis jako mała mapa (do znalezienia rzeczy i zobaczenia, kto z kogo korzysta), osobna strona dla każdej funkcjonalności, a połączenia przez klocki „ref” w przebiegach (jak interaction use w UML), linie na spisie i listy „używane w”. Przebieg startu staje się przeglądem złożonym z klocków „ref”, które można rozwinąć w miejscu albo otworzyć jako stronę. Podział startu: Start aplikacji (kroki 0–5), Ustalanie wieku (6–7), Ustalanie kraju (8 i 10), Konfiguracja (9), Wersja gry (11), Zgoda i reklamy (12), Menu (13).

**2026-12-06 00:16 · Claude · widoki** · progress, 120 min · `c-925d74281053`

> Powiązania proponuje agent w `wiki/crease-wiki.json`: 8 funkcjonalności (Uruchomienie gry i jego siedem części) z krokami i metodami wejścia w kodzie, 14 obszarów kodu według ścieżek plików, 7 grup danych według kluczy zapisu. `wiki_build.py` sprawdza je z kodem i dokumentami: 0 problemów, 129 z 129 plików C# należy do obszaru, 24 klucze zapisu, 4 pliki konfiguracji zdalnej, 28 dokumentów. Martwa metoda wejścia, plik spoza obszarów albo klucz, którego nikt nie zapisuje, trafia na listę problemów.

**2026-12-06 00:16 · Claude · widoki** · progress, 150 min · `c-1fb05c2451c0`

> Diagramy sekwencji czyta z kodu C# ogólny ekstraktor `cs_seq.py`, bez wiedzy o crease: od metody wejścia idzie po wywołaniach klas projektu i zapisuje wywołania, zapisy i odczyty kluczy, powroty, czekanie, subskrypcje zdarzeń oraz ramki (pętla, „jeśli” z gałęziami „w przeciwnym razie”, callback „potem”, błąd, wybór). Razem 15 przebiegów i 530 zdarzeń. Wywołanie metody wejścia innej funkcjonalności staje się klockiem „ref” z linkiem do jej strony, a powtórzone wywołanie jest wyszarzone z dopiskiem „opisane wyżej”. Przy każdym wierszu stoi plik:linia i linia kodu.

**2026-12-06 00:16 · Claude · widoki** · progress, 180 min · `c-cfce3e021973`

> Strony: spis `/wiki/` jako mała mapa (części startu jako łańcuch klocków „ref” z wyjściami A1, S1–S3, K1–K3; obszary kodu; dane; linie funkcjonalność → obszar → klucz; po najechaniu na obszar łuki „kto kogo używa”), strona funkcjonalności `/wiki/strona.html?f=kraj` (wstęp z relacjami, przepływ z założeniami przy krokach, klocki „ref” sąsiednich części, kod, dane, sprawy otwarte), przegląd `?f=start` z klockami „ref” rozwijanymi w miejscu (`rozwin=kraj`) i model danych `/wiki/dane.html` (źródła zdalne z polami, grupy kluczy z polami, kto zapisuje i kto czyta, z plikiem i wierszem). Kółko powiększa w miejscu kursora, przeciąganie przesuwa. Wszystkie strony bez błędów w konsoli, ciemny motyw sprawdzony.

**2026-12-06 00:16 · Claude · widoki** · finding, 20 min · `c-63a9039fe528`

> Ograniczenia prototypu: pola kluczy zapisu są zgadywane z kodu (12 z 24 kluczy ma pola), w sekwencjach zostaje trochę szumu (opakowania Safe i Add, StartCoroutine), Start aplikacji dotyka 11 obszarów, bo GameData.Load wczytuje wszystkie zapisy, a tematy dokumentów bez własnej strony (gra, iOS, stan wdrożenia, właściciel, nowa gra, parametry, kraje) prowadzą na razie do Przepływu.

**2026-12-06 00:16 · Claude · widoki** · submitted a result

> Prototyp wiki projektu na crease. Zamiast jednego wielkiego diagramu (sam start ze wszystkimi założeniami ma ok. 27 tys. px wysokości) jest spis projektu jako mała mapa i osobna strona dla każdej funkcjonalności. Inne funkcjonalności pojawiają się na stronie jako klocki „ref”, które na przeglądzie Uruchomienia gry można rozwinąć w miejscu.
>
> Strony: spis http://127.0.0.1:8780/wiki/, funkcjonalność http://127.0.0.1:8780/wiki/strona.html?f=kraj (sekcje `sekcja=przeplyw|kod|dane|sprawy`), przegląd z rozwiniętą częścią http://127.0.0.1:8780/wiki/strona.html?f=start&rozwin=kraj, model danych http://127.0.0.1:8780/wiki/dane.html.
>
> Mechanizm jest ogólny: agent proponuje powiązania (funkcjonalności z metodami wejścia, obszary kodu po ścieżkach, grupy danych po kluczach), ekstraktor sprawdza je z kodem i dokumentami (0 problemów, 129 z 129 plików), a 15 diagramów sekwencji (530 zdarzeń) jest czytanych wprost z kodu C#. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final/` (8 plików, także w wątku). Ograniczenia w komentarzu powyżej. Wybór kierunku do aplikacji czeka na właściciela. Repozytorium crease nietknięte, zmiany tylko w laboratorium.

**2026-12-06 01:14 · Claude · widoki** · progress, 5 min · `c-e108c90d1193`

> Właściciel 2026-12-06: kierunek wiki dobry („w kierunku takiego wiki może i warto iść, gdzie wszystko spisane”), ale opisy po lewej były za obszerne, a kolumna karteczek z diagramu powtarzała treść. Poprawki w zadaniu t-wiki-krotkie-opisy. Następny krok: plan wbudowania wiki w aplikację, do pokazania właścicielowi przed budową.

**2026-12-07 18:58 · Local reviewer** · accepted the result
