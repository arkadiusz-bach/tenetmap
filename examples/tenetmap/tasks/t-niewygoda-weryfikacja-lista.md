# Niewygoda: lista weryfikacji bez filtra stanu i bez akcji

`t-niewygoda-weryfikacja-lista` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: niewygoda, interfejs
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Ze strony „Weryfikacja z kodem” da się wybrać to, co jest do sprawdzenia, i od razu zlecić sprawdzenie.

**Zakres.** Strona pokazuje 135 wierszy w jednej tabeli. Jest filtr miejsca i szukanie tekstu, ale nie ma filtra stanu („założone”, „z planu”, „brak”) ani rodzaju elementu, sortowania ani sum według usługi. Wiersz otwiera tylko panel: nie da się z niego założyć zadania sprawdzenia ani zaznaczyć kilku wierszy naraz.

**Powiązane.** Plan zgodności (etap 3) zastępuje tę listę trzema kolejkami z paczkami pracy; to zadanie jest małą poprawką, którą można zrobić wcześniej albo pominąć, gdy etap 3 ruszy.

## Acceptance criterion

Listę da się zawęzić do jednego stanu i rodzaju, a z zaznaczonych wierszy założyć jedno zadanie przypięte do tych elementów; test JS i sprawdzenie w przeglądarce.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task
