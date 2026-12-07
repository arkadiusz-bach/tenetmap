---
id: U-web-2
title: "Każde miejsce, od usługi po krok, ma własny adres."
status: accepted
level: service
element: u-web
place: "Aplikacja w przeglądarce"
state: from the plan
source: "Plan wiki"
---

# Każde miejsce, od usługi po krok, ma własny adres.

Service [Aplikacja w przeglądarce](../system/web.md)

Każde miejsce w wiki i w Systemie, od usługi po pojedynczy krok, ma stały adres w URL. Link można wysłać, odświeżyć stronę i trafić w to samo miejsce, a zadanie przypina się do tego adresu.

## Co obowiązuje
- Plan wiki: „Każde miejsce, od kroku po punkt streszczenia, ma własny adres, jak w prototypie”; po odświeżeniu link do szczegółów kroku otwiera ten sam panel (odbiór W1), a link do punktu streszczenia to samo miejsce (odbiór W4).
- Ustalenia z 6 grudnia, pkt 8: każdy element wiki ma stały adres, który jest kotwicą zadania; zadanie przypina się do usługi, wątku, funkcjonalności, kroku, wymiany, obszaru kodu albo grupy danych.
- Dziś w Systemie: strona to `?project=ID&page=system`, a miejsce to hash: `#u-<usługa>`, `#t-<usługa>-<wątek>`, `#f-<funkcjonalność>`, `#k-<krok>` (własne id kroku albo `k-<funkcjonalność>-<n>`), `#x-<wymiana>`, `#w-<scenariusz>`, `#s-<punkt spotkania wątków>`; listy mają trasy `overview`, `services`, `relations`, `assumptions`, `verification`, `proposals`, `features`, z filtrami po `?` w hashu.
- Zadanie przypina się kotwicą `unit:<adres>`.

## Dlaczego
- Adres jest kotwicą zadania i źródła streszczenia; musi przetrwać zmiany modelu, dlatego krok ma własne id, a nie numer.
- Linki do konkretnych miejsc działały w prototypie i właściciel je przyjął.

## Skutki dla kodu i agentów
- Przy zmianie modelu przez `put_units` zachowuj id istniejących elementów, także kroków: zadania są do nich przypięte (opis narzędzia).
- Nowy typ elementu potrzebuje prefiksu adresu w `routeOf` i w `unitAddress` po stronie serwera.
- Zmiana widoku zapisuje adres przez `history`/hash, a nie w stanie lokalnym.

## Granice i wyjątki
- Proces nie ma dziś adresu w aplikacji: serwer przyjmuje prefiks `p-` w kotwicy, ale `routeOf` i `isUnitAnchor` w przeglądarce go nie znają.
- Punkty streszczeń, obszary kodu i grupy danych jeszcze nie istnieją, więc nie mają adresów (plan W1–W3).
- Serwer nie sprawdza, czy adres w kotwicy istnieje w modelu; zadanie z nieistniejącym adresem pokazuje go tak, jak jest.

## W kodzie
- `src/system.mjs:12` `LIST_ROUTES`; `:51` `routeOf`: hash na trasę albo adres
- `src/system.mjs:19` `stepAddress`: stały adres kroku
- `src/SystemPage.jsx:129` `useSystemRoute` śledzi `hashchange`
- `src/app.jsx:91` `PAGES` z `system`
- `internal/store/units.go:29` `unitAddress`: kotwica `unit:` z prefiksami `upftkxws`
