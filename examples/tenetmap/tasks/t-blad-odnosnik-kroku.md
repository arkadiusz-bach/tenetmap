# Błąd: krok pokazuje odnośnik funkcjonalności zamiast własnego

`t-blad-odnosnik-kroku` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: błąd, interfejs
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Krok w stanie „w kodzie” pokazuje miejsce w kodzie, które go potwierdza, a nie miejsce całej funkcjonalności.

**Zakres.** `describe` w `src/system.mjs:143` zwraca dla kroku odnośnik funkcjonalności (`step.v === 'kod' ? f.ref : null`) i pomija pole `ref` kroku, choć serwer je przyjmuje i przechowuje. Na stronie „Weryfikacja z kodem” wszystkie 10 kroków „w kodzie” ma odnośnik swojej funkcjonalności (żaden z 78 kroków nie ma własnego), więc nie wiadomo, która linia potwierdza który krok. Legenda mówi przy tym „potwierdzone, z plikiem i linią”.

**Do rozważenia.** Pokazywać własny odnośnik kroku, a odnośnik funkcjonalności tylko jako podpowiedź. Plan zgodności (etap 2) zastępuje to kotwicami „ścieżka + symbol” na każdym kroku.

## Acceptance criterion

Krok z własnym odnośnikiem pokazuje go w panelu i na liście weryfikacji; krok bez własnego odnośnika nie pokazuje cudzego jako swojego; test w tests/system.test.mjs.

## Result

Krok pokazuje własny odnośnik do kodu (pole `ref` kroku) w panelu i na liście „Weryfikacja z kodem”. Odnośnik funkcjonalności jest w panelu tylko podpowiedzią z etykietą „Jego funkcjonalność w kodzie:”, a krok „w kodzie” bez własnego pliku i linii pokazuje, co sprawdzić. Skutek na żywym modelu: 10 kroków „w kodzie” nie ma własnego odnośnika, więc lista weryfikacji pokaże przy nich wskazówkę zamiast linii funkcjonalności; to prawdziwa luka do uzupełnienia (etap 2 planu: kotwice na każdym kroku).

## Changes in code

- commit b3de677 Show a step's own place in the code, and its function's only as a labelled hint

src/system.mjs describe: ref kroku = step.ref, nowe fnRef = ref funkcjonalności; src/SystemPage.jsx: wiersz podpowiedzi i warunek „Do sprawdzenia z kodem” dla kroku bez własnego ref; tłumaczenie w locales/pl.json i zapis parzystości serwera. tests/system.test.mjs: krok bez ref nie bierze ref funkcjonalności (także w verificationList), krok z ref pokazuje swój. node --test tests/*.test.mjs: 163 przeszło, 1 pominięty; ten pominięty (model z UNITS_FILE) przeszedł na kopii żywego modelu Tenetmap. esbuild buduje src/app.jsx. go test internal/i18n i internal/server przechodzą. Bez sprawdzenia w przeglądarce; gałąź lokalna, bez wdrożenia.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 13:02 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:03 · Claude · zgodność z kodem** · submitted a result

> Krok pokazuje własny odnośnik do kodu (pole `ref` kroku) w panelu i na liście „Weryfikacja z kodem”. Odnośnik funkcjonalności jest w panelu tylko podpowiedzią z etykietą „Jego funkcjonalność w kodzie:”, a krok „w kodzie” bez własnego pliku i linii pokazuje, co sprawdzić. Skutek na żywym modelu: 10 kroków „w kodzie” nie ma własnego odnośnika, więc lista weryfikacji pokaże przy nich wskazówkę zamiast linii funkcjonalności; to prawdziwa luka do uzupełnienia (etap 2 planu: kotwice na każdym kroku).

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-7622e470fa76`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** Test JS `every kind of address describes its element` nie przechodzi po przywróceniu starej reguły. Recenzent sprawdził w przeglądarce na prywatnej kopii to, czego w wyniku nie sprawdzałem: krok bez własnego odnośnika pokazuje podpisaną podpowiedź „Jego funkcjonalność w kodzie”, znaczek „bez odnośnika” i „Do weryfikacji z kodem”, a krok z własnym odnośnikiem pokazuje go ze znaczkiem „potwierdzone”. Uwaga do danych: „bez odnośnika” jest 10 z 11 kroków „w kodzie” w Tenetmap i wszystkie 12 w crease-android-start (wynik podawał tylko Tenetmap). To luka danych, nie błąd tej zmiany. Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
