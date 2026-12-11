# Przykładowe dane: projekt Tenetmap

[English](README.md) · Polski

`examples/tenetmap/` to eksport projektu `tenetmap`, w którym planuje się i buduje samo Tenetmap. Nowa osoba w projekcie i jej agenci dostają z niego ten sam kontekst, z którym pracują opiekunowie:

- **System**: usługi, wątki, funkcje i kroki Tenetmap, każde powiązane z kodem (`project.json`, do odczytu w aplikacji);
- **założenia**, które wiążą pracę, z ich stanem i uzasadnieniem (`assumptions.md`, `assumptions/`);
- **zadania** z opisami, kryteriami odbioru, wynikami i dziennikami (`tasks.md`, `tasks/`);
- **historia** zatwierdzonych zmian i szkice z decyzjami recenzji (`history.md`).

Pliki nie zawierają tokenów, połączeń agentów, ustawień projektu ani adresów e-mail. Przed każdym odświeżeniem `update-tenetmap.sh` uruchamia `go run ./examples/anonymize`: imiona i nazwiska ludzi zamieniają się w ich role (opiekun z `git config user.name` staje się „właściciel”, pozostali pochodzą z pliku `anonymize.local` trzymanego poza gitem), katalogi domowe zamieniają się w opis folderu, a nazwy agentów zostają. Potem skrypt sprawdza, że nie został żaden adres e-mail, ścieżka domowa ani ciąg podobny do tokenu.

## Wczytanie do własnego Tenetmap

1. Uruchom Tenetmap z tego repozytorium: `docker compose up --build -d --wait`.
2. Raz zainstaluj wiersz poleceń: `curl -fsS http://127.0.0.1:8765/install.sh | sh`.
3. Zaimportuj przykład: `examples/import-tenetmap.sh`. Import nigdy nie zastępuje projektu; jeśli masz już projekt `tenetmap`, dodaj `--as tenetmap-example`.
4. Otwórz http://127.0.0.1:8765/?project=tenetmap&page=system. Szkice, które czekały na recenzję, nadal czekają.
5. Podłącz agentów do tego projektu: `tenetmap connect --project tenetmap` w tym repozytorium. Od tej chwili dostają obowiązujące założenia na początku każdej sesji, a `get_rules`, `get_units` i `list_work` odpowiadają przez MCP.

## Aktualność

Źródłem prawdy jest aplikacja, nie te pliki: zmieniaj projekt w Tenetmap i odświeżaj eksport poleceniem `examples/update-tenetmap.sh` (z `TENETMAP_SERVER=…` dla innego adresu). Eksport zależy tylko od danych projektu, więc niezmieniony projekt nie daje różnic. Opiekunowie odświeżają go, gdy zmiana Systemu, założeń albo zadań jest warta udostępnienia, w tym samym commicie co kod, który opisuje; nie przepisuje się go przy każdej zmianie.

To jedyne miejsce, w którym eksport projektu jest celowo w repozytorium, dlatego `examples/tenetmap/README.md`, napisany przez sam eksport, każe trzymać go poza gitem: w tym przykładzie to zdanie nie obowiązuje. Własne projekty trzymaj w `docs/export/` poza gitem, jak mówi README eksportu.
