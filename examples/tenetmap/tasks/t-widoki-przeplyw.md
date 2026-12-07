# Prototyp: przepływ procesu z kodem i danymi (crease)

`t-widoki-przeplyw` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Sprawdzić na prawdziwym projekcie, czy Tenetmap pokaże jeden proces aplikacji od początku do końca razem z zasadami, kodem, danymi między krokami i otwartą pracą, tak żeby zależności między klockami były widoczne. Przykład właściciela: uruchomienie gry crease od ikony do menu (wiek, kraj z telefonu, konfiguracja, zgoda i reklamy). Właściciel: Atlas słabo pokazuje zależności między elementami; chce mieć całą logikę i założenia spisane i widoczne end to end razem z logiką w kodzie, docelowo w każdym projekcie.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›` (port 8780), widok **Przepływ** `/przeplyw/`. Źródło: kopia gałęzi `claude/pierwsze-uruchomienie` repozytorium crease w `‹laboratorium widoków, poza repozytorium›/sources/crease`, tylko do odczytu; `‹repozytorium projektu Crease›` bez zmian. Ekstraktor `crease_flow.py` czyta diagram aktywności PlantUML (tory, kroki, decyzje, blokady, karteczki), dokumenty założeń (tabele, rozbieżności R, decyzje D, rzeczy do sprawdzenia T), kod C# (klasy, metody, wywołania, klucze zapisów, komentarze z numerami kroków) i historię git. Powiązania krok → kod proponuje agent w `przeplyw/crease-bindings.json`, a ekstraktor sprawdza każdy symbol w kodzie. Aplikacja Tenetmap bez zmian do decyzji właściciela o kierunku.

## Acceptance criterion

Działający widok na danych crease z linkiem i zrzutami w jasnym i ciemnym motywie. Przy każdym kroku widać zasady i karteczki, kod z plikiem i linią, dane, które krok zapisuje i czyta (z dowodem w kodzie, gdy dane są zapisywane w telefonie), oraz otwarte rozbieżności, decyzje i rzeczy do sprawdzenia. Z daleka widać cały przepływ z wyjściami (blokady) i zależnościami danych między krokami. Do tego ocena, jak zrobić z tego ogólny mechanizm Tenetmap. Właściciel wybiera kierunek.

## Steps

- [x] Kopia crease tylko do odczytu i ekstraktor przepływu
- [x] Widok Przepływ: tory, kroki, decyzje, blokady, karteczki
- [x] Kod i dane przy krokach, linie danych między krokami
- [x] Tabelki wewnątrz klocków i widok z daleka
- [x] Zrzuty i ocena mechanizmu ogólnego

## Result

Prototyp Przepływ działa na prawdziwym repozytorium crease: http://127.0.0.1:8780/przeplyw/ (uruchomienie gry od ikony do menu, gałąź claude/pierwsze-uruchomienie @ 555fbac). `‹repozytorium projektu Crease›` bez zmian; praca na kopii w `‹laboratorium widoków, poza repozytorium›/sources/crease`.

Co widać:
- cały proces z diagramu właściciela: 14 kroków, 5 torów, decyzje, pętle i każda blokada (A1, S1–S3, K1–K3, „Połącz się”, „Zaktualizuj grę”) w kolumnie „Koniec startu”;
- przy każdym kroku zasady i karteczki, kod (metoda, plik:linia, wywołania), dane, które krok zapisuje i czyta, oraz rozbieżności R, decyzje D i rzeczy do sprawdzenia T;
- linie danych między krokami, z dowodem w kodzie dla danych zapisanych w telefonie, także zależność do następnego uruchomienia (krok 10 zapisuje kraj z IP i tabelę progów, krok 8 czyta je przy kolejnym starcie);
- tabelki w klockach: progi wieku krajów, klucze odpowiedzi Workera, pierwszy ekran, co wysyła blokada;
- z daleka kształt całego przepływu, pasek kroków i kolumny danych z legendą.

Ocena jako mechanizm ogólny: przepływ to nowy rodzaj diagramu na mapie (import z PlantUML albo Mermaid, albo rysowany w Tenetmap). Kroki są elementami, do których przypina się zadania, pytania do właściciela i założenia. Powiązania krok → kod proponuje agent przez MCP, a aplikacja sprawdza je analizą kodu i zgłasza, gdy symbol zniknie. Dane między krokami bierze z kodu (klucze zapisów, tabele) i oznacza, które mają dowód. Skaner C# z tej próby dochodzi do Go, Pythona i JS z laboratorium.

Czego jeszcze nie ma: sprawdzania, czy powiązany kod naprawdę robi to, co krok (sprawdzane jest tylko istnienie symbolu), automatycznego doboru tabelek w klockach (tu reguły pod crease) i sekwencji kodu dla kroku. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/przeplyw/final/`. Właściciel wybiera kierunek przed budową w aplikacji.

## Log

**2026-12-05 21:46 · Claude · widoki** · created the task

**2026-12-05 21:46 · Claude · widoki** · claimed the task

**2026-12-05 21:47 · Claude · widoki** · decision · `c-ba581d7101e9`

> Decyzje:
> - Podstawą jest diagram aktywności właściciela (`docs/zalozenia/1-uruchomienie-gry.puml`), a nie nowy rysunek: kroki to poziome pasy, tory to kolumny (Gracz, Gra, Telefon: Android i sklep, Worker Cloudflare, Google: zgoda i AdMob). Każda blokada ma strzałkę do wspólnej kolumny „Koniec startu”, więc wszystkie wyjścia widać w jednym miejscu.
> - Przy kroku: po lewej tytuł, sieć, karteczki z diagramu i znaczniki R/D/T; po prawej kod (metoda, plik:linia, wywołania innych klas, komentarze z numerem kroku); pośrodku linie danych: który krok zapisuje, które czytają, także przy następnym uruchomieniu (↺).
> - Kod przy krokach proponuje agent (42 symbole w `przeplyw/crease-bindings.json`), a ekstraktor sprawdza każdy w kodzie (brakujących: 0). Dane zapisywane w telefonie mają dowód w kodzie: klucz i metodę, która go zapisuje albo czyta.
> - Tabelki w klockach: progi wieku krajów (7 grup), klucze odpowiedzi Workera, pierwszy ekran po starcie (3 przypadki), co wysyła blokada.
> - Z daleka znika tekst, a zostaje kształt przepływu, kody blokad, pasek kroków po lewej i kolumny danych z legendą.

**2026-12-05 21:47 · Claude · widoki** · finding · `c-4f1ab67838f4`

> Co pokazał przykład crease:
> - Dokument startu i `ZALOZENIA.md` numerują kroki inaczej; mapowanie jest w powiązaniach, a komentarz w `CreaseApp.AfterStartWindow` cytujący kroki 2 i 3 z ZALOZENIA trafia do kroków 6 i 8 przepływu.
> - Zależność niewidoczna na zwykłym diagramie: krok 10 zapisuje kraj z IP i tabelę progów (`crease-ip-country-v1`, `crease-country-rules-config`), a krok 8 czyta je dopiero przy następnym uruchomieniu.
> - Wiek gracza (`crease-age-v1`) zapisuje krok 6, czytają go kroki 3, 6, 8, 10 i 12.
> - Przy krokach: 16 rozbieżności kodu i założeń, 32 decyzje właściciela, 16 rzeczy do sprawdzenia na telefonie, 10 spraw otwartych.

**2026-12-05 21:47 · Claude · widoki** · progress, 120 min · `c-e9864dd5290e`

> Zrobione:
> - `crease_flow.py` → `data/crease-flow.json`: 97 klocków, 14 kroków, 162 metody (z 2690) przy krokach i w ich wywołaniach, 8 rodzajów danych, 16 komentarzy w kodzie z numerami kroków, ostatnie 60 commitów gałęzi.
> - `przeplyw/` (index.html, main.js, style.css): tory i gałęzie bez nakładania, pętle linią przerywaną, zaznaczenie kroku, danych, kodu albo sprawy z panelem szczegółów; u góry pasek „Teraz w pracy i otwarte” wzięty z Przekroju.
> - Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/przeplyw/final/` (przeplyw-calosc, przeplyw-krok-8, przeplyw-szerokosc-ciemny, przeplyw-dane-wiek-ciemny).

**2026-12-05 21:47 · Claude · widoki** · checked a step (done): Kopia crease tylko do odczytu i ekstraktor przepływu

**2026-12-05 21:47 · Claude · widoki** · checked a step (done): Widok Przepływ: tory, kroki, decyzje, blokady, karteczki

**2026-12-05 21:47 · Claude · widoki** · checked a step (done): Kod i dane przy krokach, linie danych między krokami

**2026-12-05 21:47 · Claude · widoki** · checked a step (done): Tabelki wewnątrz klocków i widok z daleka

**2026-12-05 21:47 · Claude · widoki** · checked a step (done): Zrzuty i ocena mechanizmu ogólnego

**2026-12-05 21:47 · Claude · widoki** · submitted a result

> Prototyp Przepływ działa na prawdziwym repozytorium crease: http://127.0.0.1:8780/przeplyw/ (uruchomienie gry od ikony do menu, gałąź claude/pierwsze-uruchomienie @ 555fbac). `‹repozytorium projektu Crease›` bez zmian; praca na kopii w `‹laboratorium widoków, poza repozytorium›/sources/crease`.
>
> Co widać:
> - cały proces z diagramu właściciela: 14 kroków, 5 torów, decyzje, pętle i każda blokada (A1, S1–S3, K1–K3, „Połącz się”, „Zaktualizuj grę”) w kolumnie „Koniec startu”;
> - przy każdym kroku zasady i karteczki, kod (metoda, plik:linia, wywołania), dane, które krok zapisuje i czyta, oraz rozbieżności R, decyzje D i rzeczy do sprawdzenia T;
> - linie danych między krokami, z dowodem w kodzie dla danych zapisanych w telefonie, także zależność do następnego uruchomienia (krok 10 zapisuje kraj z IP i tabelę progów, krok 8 czyta je przy kolejnym starcie);
> - tabelki w klockach: progi wieku krajów, klucze odpowiedzi Workera, pierwszy ekran, co wysyła blokada;
> - z daleka kształt całego przepływu, pasek kroków i kolumny danych z legendą.
>
> Ocena jako mechanizm ogólny: przepływ to nowy rodzaj diagramu na mapie (import z PlantUML albo Mermaid, albo rysowany w Tenetmap). Kroki są elementami, do których przypina się zadania, pytania do właściciela i założenia. Powiązania krok → kod proponuje agent przez MCP, a aplikacja sprawdza je analizą kodu i zgłasza, gdy symbol zniknie. Dane między krokami bierze z kodu (klucze zapisów, tabele) i oznacza, które mają dowód. Skaner C# z tej próby dochodzi do Go, Pythona i JS z laboratorium.
>
> Czego jeszcze nie ma: sprawdzania, czy powiązany kod naprawdę robi to, co krok (sprawdzane jest tylko istnienie symbolu), automatycznego doboru tabelek w klockach (tu reguły pod crease) i sekwencji kodu dla kroku. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/przeplyw/final/`. Właściciel wybiera kierunek przed budową w aplikacji.

**2026-12-07 18:58 · Local reviewer** · accepted the result
