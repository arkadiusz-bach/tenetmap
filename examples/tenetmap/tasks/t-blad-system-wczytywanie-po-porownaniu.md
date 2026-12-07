# Błąd: System zostaje na „Wczytywanie…” po „Porównaj z aktualną mapą”

`t-blad-system-wczytywanie-po-porownaniu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: bug, system, interfejs
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Strona Systemu czyta model ponownie zawsze, gdy go zapomniała, bez odświeżania przeglądarki.

**Stan.** Szkic oparty na starszej rewizji ma przycisk „Porównaj z aktualną mapą”. Po kliknięciu strona pokazuje „Wczytywanie…” bez końca; pomaga dopiero odświeżenie przeglądarki. Sprawdzone 2026-12-07 w przeglądarce na prywatnej kopii z kodem 5999ba0 (ten sam kod działa na 8765).

**Przyczyna.** Po decyzji strona zapomina model (`forgetUnits` w `src/SystemPage.jsx`), ale `useUnits` czytał go tylko przy zmianie adresu pokazywanego modelu. Porównanie zostawia ten sam szkic pod tym samym adresem, więc nic nie zaczynało czytania. Ten sam błąd dotyczy każdego miejsca, które woła `forgetUnits` bez zmiany adresu.

**Zakres.** `useUnits` czyta model, kiedy nic o nim nie wiadomo; starsza odpowiedź serwera nigdy nie zastępuje nowszej. Przy okazji: komunikat błędu w edytorach Systemu był szary jak zwykła notatka (reguła okien dialogowych wygrywała z kolorem błędu), dostaje czerwony kolor.

## Acceptance criterion

Po „Porównaj z aktualną mapą” szkic pokazuje się na aktualnej mapie z przyciskiem zatwierdzenia nowej wersji, bez odświeżania przeglądarki; komunikat błędu w edytorze Systemu jest czerwony; sprawdzenie w przeglądarce.

## Result

Strona Systemu czyta model ponownie zawsze, gdy nic o nim nie wie: przy pierwszym użyciu adresu i po każdym `forgetUnits`, także gdy adres pokazywanego modelu się nie zmienił. Starsza odpowiedź serwera nie zastępuje nowszej. Komunikat błędu w edytorach Systemu ma czerwony kolor.

Commit `1db584a` na `claude/project-thread-adyrc9`, czeka na scalenie do `system-krok3` i wdrożenie.

**Kryterium, sprawdzone w przeglądarce na prywatnej kopii** (port 8793, projekt z `examples/tenetmap`), nie na 8765:
- Szkic oparty na starszej rewizji, „Porównaj z aktualną mapą”: przed poprawką strona zostawała na „Wczytywanie…”, po poprawce szkic stoi na aktualnej mapie z przyciskiem „Zatwierdź wersję 3”.
- Formularz elementu z nazwą z samych spacji: komunikat „Wypełnij pole „Nazwa”.” ma kolor `rgb(192, 57, 43)`, czyli czerwień Systemu; notatka pod formularzem zostaje szara.

**Czego nie ma.** Testu automatycznego: zachowanie siedzi w haku Reacta, a testy JS w repozytorium obejmują moduły bez Reacta. Skrypty sprawdzenia w przeglądarce są w `‹katalog roboczy poza repozytorium›/stage1/` (`stale.py`, `errcolor.py`).

## Changes in code

- commit 1db584a Read the model again whenever the System page dropped it

src/SystemPage.jsx: useUnits reads the model in an effect that runs after every render when the cache holds nothing for the key; loadUnits numbers its reads so an older answer is dropped. src/system.css: dialog.sys-edit p.sys-err keeps the error colour. JS tests 103 (102 pass, 1 skipped as before), esbuild build passes; checked in a browser on a private copy.

## Log

**2026-12-07 16:41 · Claude · zgodność z kodem** · created the task

**2026-12-07 16:42 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 16:42 · Claude · zgodność z kodem** · submitted a result

> Strona Systemu czyta model ponownie zawsze, gdy nic o nim nie wie: przy pierwszym użyciu adresu i po każdym `forgetUnits`, także gdy adres pokazywanego modelu się nie zmienił. Starsza odpowiedź serwera nie zastępuje nowszej. Komunikat błędu w edytorach Systemu ma czerwony kolor.
>
> Commit `1db584a` na `claude/project-thread-adyrc9`, czeka na scalenie do `system-krok3` i wdrożenie.
>
> **Kryterium, sprawdzone w przeglądarce na prywatnej kopii** (port 8793, projekt z `examples/tenetmap`), nie na 8765:
> - Szkic oparty na starszej rewizji, „Porównaj z aktualną mapą”: przed poprawką strona zostawała na „Wczytywanie…”, po poprawce szkic stoi na aktualnej mapie z przyciskiem „Zatwierdź wersję 3”.
> - Formularz elementu z nazwą z samych spacji: komunikat „Wypełnij pole „Nazwa”.” ma kolor `rgb(192, 57, 43)`, czyli czerwień Systemu; notatka pod formularzem zostaje szara.
>
> **Czego nie ma.** Testu automatycznego: zachowanie siedzi w haku Reacta, a testy JS w repozytorium obejmują moduły bez Reacta. Skrypty sprawdzenia w przeglądarce są w `‹katalog roboczy poza repozytorium›/stage1/` (`stale.py`, `errcolor.py`).

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-e26b6a447937`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** Recenzent odtworzył błąd i poprawkę w przeglądarce na dwóch prywatnych kopiach z tym samym serwerem: bez `1db584a` strona po „Porównaj z aktualną mapą” stoi na „Wczytywanie…”, a z poprawką pasek szkicu z „Zatwierdź wersję 2” jest po 0,3 s. Komunikat błędu w edytorze ma kolor czerwony. Uwaga: nie ma testu automatycznego (hak Reacta), więc powrót błędu wykryje tylko człowiek albo skrypt spoza repozytorium. Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
