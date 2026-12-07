# Błąd: krok pokazuje odnośnik funkcjonalności zamiast własnego

`t-blad-odnosnik-kroku` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: błąd, interfejs
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Krok w stanie „w kodzie” pokazuje miejsce w kodzie, które go potwierdza, a nie miejsce całej funkcjonalności.

**Zakres.** `describe` w `src/system.mjs:143` zwraca dla kroku odnośnik funkcjonalności (`step.v === 'kod' ? f.ref : null`) i pomija pole `ref` kroku, choć serwer je przyjmuje i przechowuje. Na stronie „Weryfikacja z kodem” wszystkie 10 kroków „w kodzie” ma odnośnik swojej funkcjonalności (żaden z 78 kroków nie ma własnego), więc nie wiadomo, która linia potwierdza który krok. Legenda mówi przy tym „potwierdzone, z plikiem i linią”.

**Do rozważenia.** Pokazywać własny odnośnik kroku, a odnośnik funkcjonalności tylko jako podpowiedź. Plan zgodności (etap 2) zastępuje to kotwicami „ścieżka + symbol” na każdym kroku.

## Acceptance criterion

Krok z własnym odnośnikiem pokazuje go w panelu i na liście weryfikacji; krok bez własnego odnośnika nie pokazuje cudzego jako swojego; test w tests/system.test.mjs.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task
