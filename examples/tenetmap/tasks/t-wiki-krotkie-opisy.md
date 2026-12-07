# Wiki: krótkie opisy przy krokach, karteczki z diagramu przy bloczkach

`t-wiki-krotkie-opisy` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Lewa kolumna stron wiki jest za obszerna (uwaga właściciela z 2026-12-06: „te opisy są takie obszerne po lewej stronie”), a kolumna „Karteczki z diagramu” powtarza to, co stoi z lewej („to nie ma sensu, to trzeba gdzie indziej trzymać”). Przy każdym kroku ma stać krótkie streszczenie, pełne założenia dopiero na żądanie, a karteczki z diagramu mają dostać inne miejsce. Kierunek wiki właściciel potwierdził.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`: streszczenia kroków pisane przez agenta (`wiki/crease-summaries.json`), ich sprawdzanie w `wiki_build.py` (źródła, długość, podpis), strona funkcjonalności `wiki/flow.js` (streszczenie, „Pokaż szczegóły”, przełącznik W skrócie / Wszystko / Same kroki, panel źródeł) i karteczki przy bloczkach. Aplikacja bez zmian, crease tylko do odczytu.

## Acceptance criterion

Przy każdym kroku stoi nagłówek i 1–4 krótkie punkty, każdy z odnośnikami do źródeł (zdania z dokumentów albo karteczki z diagramu). Kliknięty punkt pokazuje źródła w panelu. „Pokaż szczegóły” rozwija pełne założenia kroku w miejscu i zapisuje to w adresie. Nie ma kolumny karteczek: karteczka jest przy swoim bloczku, a w szczegółach kroku widać tylko zdania z karteczek, których nie ma w dokumentach. Ekstraktor zgłasza brakujące źródła, za długie punkty i streszczenia bez podpisu, a po zmianie dokumentu oznacza streszczenie „do odświeżenia”. Zrzuty w wątku.

## Result

Lewa kolumna wiki jest krótka: przy każdym kroku nagłówek i 1–4 punkty z odnośnikami do źródeł, a pełne założenia kroku rozwija w miejscu „Pokaż szczegóły”. Kolumny karteczek z diagramu nie ma: karteczka jest przy swoim bloczku, a w szczegółach kroku zostaje tylko to, czego dokumenty nie mówią (14 z 63 zdań). Streszczenia sprawdza ekstraktor: źródła istnieją, punkty są krótkie, a po zmianie dokumentu krok dostaje znak „do odświeżenia”.

Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final2/` (także w wątku). Repozytorium crease nietknięte, zmiany tylko w laboratorium.

## Log

**2026-12-06 01:14 · Claude · widoki** · created the task

**2026-12-06 01:14 · Claude · widoki** · decision, 40 min · `c-9ba02c641d4f`

> Streszczenia pisze agent, nie skrypt: automatyczny skrót (pierwsze zdanie każdego akapitu) dalej byłby długi i nie wybierałby tego, co ważne. Żeby streszczeniu dało się ufać, każdy punkt podaje źródła, a podpis to skrót materiału kroku w chwili pisania (zdania kroku, karteczki i źródła); gdy dokument się zmieni, krok dostaje znak „do odświeżenia”. Limity: najwyżej 4 punkty po 135 znaków i nagłówek do 95 znaków, pilnowane przez ekstraktor jak błędy. Karteczki: 49 z 63 zdań na karteczkach powtarza dokumenty niemal dosłownie (porównanie słów zdanie po zdaniu), więc ich kolumna znika. Karteczka zostaje przy swoim bloczku (kropka, treść po najechaniu, w panelu powtórzone zdania na szaro z odnośnikiem do dokumentu), a w szczegółach kroku jest tylko część „Tylko na diagramie”.

**2026-12-06 01:14 · Claude · widoki** · progress, 60 min · `c-e0a77f4f85ad`

> Gotowe: 14 kroków, 47 punktów, 0 problemów, wszystkie podpisane (`wiki_build.py --sign`). Lewa kolumna ma 560 px zamiast 680 px założeń i 300 px karteczek, a wstęp „Co się tu dzieje” ma jedno zdanie na krok zamiast czterech wierszy. Adresy: `zal=pelne` (wszystko), `zal=0` (same kroki), `szczegoly=8,10` (szczegóły kroków), `pkt=8.2` (punkt streszczenia z panelem źródeł), `blok=n48` (bloczek z karteczką); link do zdania (`stmt=`) sam rozwija szczegóły jego kroku. Wszystkie strony wiki i Przepływ bez błędów w konsoli.

**2026-12-06 01:15 · Claude · widoki** · proposed a change

> Zależność od t-widoki-wiki wpisałem przez pomyłkę: to poprawki po przeglądzie tamtego prototypu, a nie praca, która musi czekać na jego zamknięcie. Dopóki t-widoki-wiki jest w przeglądzie, zależność nie pozwala podjąć tego zadania i zapisać wyniku.

**2026-12-06 01:15 · Claude · widoki** · summary, 5 min · `c-b112a884bf1b`

> Praca jest skończona, ale zadania nie da się jeszcze podjąć: zależność od t-widoki-wiki (w przeglądzie) blokuje podjęcie, więc wynik zapisuję tutaj, a jako wynik zadania po usunięciu zależności (propozycja zmiany czeka na akceptację).
>
> Lewa kolumna wiki jest krótka: przy każdym kroku nagłówek i 1–4 punkty z odnośnikami do źródeł, a pełne założenia kroku rozwija w miejscu „Pokaż szczegóły”. Kolumny karteczek z diagramu nie ma: karteczka jest przy swoim bloczku, a w szczegółach kroku zostaje tylko to, czego dokumenty nie mówią (14 z 63 zdań). Streszczenia sprawdza ekstraktor: źródła istnieją, punkty są krótkie, a po zmianie dokumentu krok dostaje znak „do odświeżenia”.
>
> Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final2/` (także w wątku). Repozytorium crease nietknięte, zmiany tylko w laboratorium.

**2026-12-06 01:35 · Local reviewer** · edited depends

**2026-12-06 01:35 · Local reviewer** · accepted a proposed change

**2026-12-06 01:36 · Claude · widoki** · claimed the task

**2026-12-06 01:36 · Claude · widoki** · submitted a result

> Lewa kolumna wiki jest krótka: przy każdym kroku nagłówek i 1–4 punkty z odnośnikami do źródeł, a pełne założenia kroku rozwija w miejscu „Pokaż szczegóły”. Kolumny karteczek z diagramu nie ma: karteczka jest przy swoim bloczku, a w szczegółach kroku zostaje tylko to, czego dokumenty nie mówią (14 z 63 zdań). Streszczenia sprawdza ekstraktor: źródła istnieją, punkty są krótkie, a po zmianie dokumentu krok dostaje znak „do odświeżenia”.
>
> Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final2/` (także w wątku). Repozytorium crease nietknięte, zmiany tylko w laboratorium.

**2026-12-07 18:58 · Local reviewer** · accepted the result
