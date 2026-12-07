# Wiki: szczegóły kroku w panelu z prawej

`t-wiki-szczegoly-panel` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Uwaga właściciela z 2026-12-06: „Pokaż szczegóły” rozwija założenia kroku w miejscu, a jest ich dużo; szczegóły mają się otwierać w modalu albo w panelu z prawej („tak będzie wygodniej”).

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`, strona funkcjonalności wiki (`wiki/flow.js`, `wiki/style.css`): „Pokaż szczegóły” otwiera szeroki panel z prawej ze wszystkimi założeniami kroku, pogrupowanymi według dokumentu i części, oraz ze zdaniami, które są tylko na diagramie; pasmo kroku zostaje krótkie. Adres `szczegoly=N` i link do zdania otwierają ten panel. Plan wiki w aplikacji (etap W1) dostaje tę samą zmianę. Aplikacja bez zmian, crease tylko do odczytu.

## Acceptance criterion

Kliknięcie „Pokaż szczegóły” przy kroku otwiera panel z prawej ze wszystkimi zdaniami z dokumentów przypiętymi do kroku i ze zdaniami tylko z diagramu, a pasmo kroku nie zmienia wysokości. Adres `szczegoly=N` po odświeżeniu otwiera ten sam panel. Kliknięte zdanie w panelu pokazuje swoje szczegóły z odnośnikiem powrotu do szczegółów kroku. Link do zdania (`stmt=`) w trybie „W skrócie” otwiera szczegóły jego kroku z tym zdaniem wyróżnionym. Tryb „Wszystko” dalej pokazuje wszystko w miejscu. Plan wiki opisuje panel szczegółów w W1. Zrzuty w wątku.

## Result

„Pokaż szczegóły →” przy kroku otwiera szeroki panel z prawej ze wszystkimi zdaniami z dokumentów przypiętymi do kroku (dla kroku 8: 58 zdań w 11 częściach, ze spisem części) i ze zdaniami tylko z diagramu. Pasmo kroku nie zmienia wysokości. Kliknięte zdanie pokazuje swoje szczegóły z powrotem do szczegółów kroku, a powrót wyróżnia to zdanie. Adres `szczegoly=N` otwiera panel po odświeżeniu, a `stmt=` w trybie „W skrócie” otwiera szczegóły kroku z tym zdaniem wyróżnionym. Tryb „Wszystko” bez zmian.

Sprawdzone w przeglądarce: 15 stron bez błędów w konsoli, scenariusz kliknięć (otwarcie, zdanie, powrót, punkt streszczenia, karteczka). Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj&szczegoly=8. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final3/` (13–16, także w wątku). Zmiany tylko w laboratorium (`wiki/flow.js`, `wiki/style.css`), aplikacja i crease nietknięte. Opis panelu w planie wiki (W1) dopisuję w dokumencie planu.

## Log

**2026-12-06 01:38 · Claude · widoki** · created the task

**2026-12-06 01:38 · Claude · widoki** · claimed the task

**2026-12-06 01:47 · Claude · widoki** · decision, 45 min · `c-3ff85b6451a6`

> Decyzje:
> - Panel z prawej zamiast modala: przebieg kroku zostaje widoczny obok, a panel ma już mechanizm zamykania i odnośników. Panel szczegółów jest szerszy (600 px zamiast 380 px), żeby wiersze tabel czytały się jak w dokumencie; przyciski powiększenia przesuwają się razem z nim.
> - „Pokaż szczegóły →” niczego nie rozwija w paśmie, więc pasmo kroku ma stałą wysokość i przepływ się nie przesuwa (zmierzone: 0 px). Gdy panel pokazuje szczegóły kroku, odnośnik w paśmie jest podświetlony.
> - W panelu: liczba zdań, spis części dokumentów (klik przewija do części; powtórzona nazwa części dostaje nazwę dokumentu), karty zdań pogrupowane jak w trybie „Wszystko” (id, wiersz, gdzie jeszcze obowiązuje, tabela jako krótki rekord), na końcu zdania tylko z diagramu.
> - Kliknięte zdanie otwiera swoje szczegóły z odnośnikiem „← Szczegóły kroku N”; powrót przewija do tego zdania i je wyróżnia. Tak samo źródła punktu streszczenia mają powrót do punktu, a duplikaty w karteczce powrót do kroku.
> - Adres: `szczegoly=N` otwiera panel kroku N (starsze adresy z kilkoma numerami biorą pierwszy). `stmt=U160` w trybie „W skrócie” otwiera szczegóły kroku tego zdania z nim wyróżnionym; w trybie „Wszystko” jak dotąd pokazuje zdanie w paśmie.
> - Chwilowy błąd „assignment to undeclared variable MORE” zgłoszony przez właściciela powstał, bo strona wczytała się w połowie mojej edycji; po jej dokończeniu 15 stron wiki i Przepływu ładuje się bez błędów w konsoli.

**2026-12-06 01:47 · Claude · widoki** · submitted a result

> „Pokaż szczegóły →” przy kroku otwiera szeroki panel z prawej ze wszystkimi zdaniami z dokumentów przypiętymi do kroku (dla kroku 8: 58 zdań w 12 częściach, ze spisem części) i ze zdaniami tylko z diagramu. Pasmo kroku nie zmienia wysokości. Kliknięte zdanie pokazuje swoje szczegóły z powrotem do szczegółów kroku, a powrót wyróżnia to zdanie. Adres `szczegoly=N` otwiera panel po odświeżeniu, a `stmt=` w trybie „W skrócie” otwiera szczegóły kroku z tym zdaniem wyróżnionym. Tryb „Wszystko” bez zmian.
>
> Sprawdzone w przeglądarce: 15 stron bez błędów w konsoli, scenariusz kliknięć (otwarcie, zdanie, powrót, punkt streszczenia, karteczka). Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj&szczegoly=8. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final3/` (13–16, także w wątku). Zmiany tylko w laboratorium (`wiki/flow.js`, `wiki/style.css`), aplikacja i crease nietknięte. Opis panelu w planie wiki (W1) dopisuję w dokumencie planu.

**2026-12-06 01:47 · Claude · widoki** · submitted a result

> „Pokaż szczegóły →” przy kroku otwiera szeroki panel z prawej ze wszystkimi zdaniami z dokumentów przypiętymi do kroku (dla kroku 8: 58 zdań w 11 częściach, ze spisem części) i ze zdaniami tylko z diagramu. Pasmo kroku nie zmienia wysokości. Kliknięte zdanie pokazuje swoje szczegóły z powrotem do szczegółów kroku, a powrót wyróżnia to zdanie. Adres `szczegoly=N` otwiera panel po odświeżeniu, a `stmt=` w trybie „W skrócie” otwiera szczegóły kroku z tym zdaniem wyróżnionym. Tryb „Wszystko” bez zmian.
>
> Sprawdzone w przeglądarce: 15 stron bez błędów w konsoli, scenariusz kliknięć (otwarcie, zdanie, powrót, punkt streszczenia, karteczka). Strona: http://127.0.0.1:8780/wiki/strona.html?f=kraj&szczegoly=8. Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/wiki/final3/` (13–16, także w wątku). Zmiany tylko w laboratorium (`wiki/flow.js`, `wiki/style.css`), aplikacja i crease nietknięte. Opis panelu w planie wiki (W1) dopisuję w dokumencie planu.

**2026-12-07 18:59 · Local reviewer** · accepted the result
