# Dane pokazowe dwóch sklepów testowych

[English](README.md) · Polski

Jedno polecenie uruchamia osobny Tenetmap i wypełnia go dwoma sklepami testowymi:
[sklep-testowy](../sklep-testowy/README.pl.md) po polsku i [test-shop](../test-shop/README.pl.md) po angielsku,
każdy z tą samą historią w swoim języku. Te dwa projekty widać na zrzutach w README.md i README.pl.md repozytorium
([scripts/screenshots](../../scripts/screenshots/README.pl.md)).

```sh
sh examples/demo/start.sh          # buduje obraz, uruchamia aplikację na http://127.0.0.1:8811, wgrywa oba sklepy
sh examples/demo/start.sh --stop   # zatrzymuje kontenery; obraz i wolumeny zostają
```

Potrzebny jest tylko Docker i git: aplikacja, program wgrywający i atrapa GitHuba działają w kontenerach
(`tenetmap-readme` i `tenetmap-readme-github`). Dane leżą na osobnym wolumenie (`tenetmap-readme-data`), który każde
uruchomienie tworzy od nowa, więc aplikacja, w której pracujesz, i jej dane zostają nietknięte.
`DEMO_PORT=8812 sh examples/demo/start.sh` zajmuje inny port.

Program wgrywający i atrapa to jeden program w Go, który kompiluje i uruchamia kontener z obrazu
`golang:1.26-bookworm`. To, co zrobił kompilator, zostaje na wolumenie `tenetmap-readme-gocache`, więc wszystko
kompiluje się tylko przy pierwszym uruchomieniu. Po `--stop` zostają obraz `tenetmap-readme:latest` i oba wolumeny;
usuwają je `docker rmi tenetmap-readme` i `docker volume rm tenetmap-readme-data tenetmap-readme-gocache`.

Obraz aplikacji powstaje z commita, na którym jesteś, a program wgrywający, dane pokazowe i modele sklepów są czytane
z plików w ich obecnym stanie. Zmianę danych widać więc przy następnym uruchomieniu, a zmianę aplikacji dopiero po
commicie.

## Co jest w danych pokazowych

Oprócz modelu każdy sklep dostaje:

- dwa repozytoria z kodem sklepu; repozytorium API ma gałęzie dwóch zadań;
- iterację, w której mieści się dzisiejszy dzień, i kamień milowy;
- założenia na trzech poziomach: trzy projektu, dwa usług i jedno kroku;
- trzynaście zadań we wszystkich kolumnach tablicy, z ludźmi i agentami jako wykonawcami, priorytetami, etykietami,
  oszacowaniami i terminami;
- zadanie z zatwierdzonym planem Logiki, Logiką jego gałęzi czekającą na decyzję, dziennikiem pracy agenta
  i wynikiem do odbioru;
- szkic agenta, który zmienia jedno założenie i dodaje drugie;
- pytanie agenta do właściciela oraz zadanie zgłoszone przez agenta, które czeka w triażu.

Ludzie należą do całej instancji, dlatego oba projekty mają tych samych: Annę, właścicielkę, oraz Adama i Daniela.
Daty liczą się od dnia wgrania w strefie czasowej zrzutów (Europe/Warsaw).

## Pliki

- `data.json` to cała historia w obu językach obok siebie: każdy tekst jest parą `{"pl": …, "en": …}`, a wartość bez
  pary jest w obu projektach taka sama.
- `main.go` to program danych pokazowych z dwiema częściami opisanymi niżej: `go run ./examples/demo load [URL]`
  i `go run ./examples/demo github`, z głównego katalogu repozytorium. `start.sh` uruchamia obie w kontenerach,
  więc Go na komputerze nie jest potrzebne.
- `load.go` to program wgrywający: zakłada z `data.json` oba projekty w działającym Tenetmap. To, co w historii robi
  człowiek, idzie przez API interfejsu jako właściciel; to, co robi agent, idzie przez MCP z tokenem tego agenta.
  Dane powstają więc tak, jak tworzy je aplikacja, a historia mówi, kto co zrobił. Program potrzebuje świeżej
  instancji, bo ustawia właściciela, dodaje ludzi i bierze nowe tokeny dwóch wbudowanych agentów: najpierw sprawdza
  i niczego nie zmienia, gdy instancja ma jakiś projekt poza przykładowym, z którym startuje każda nowa. Kończy
  błędem także wtedy, gdy aplikacja nie zrobiła Logiki z kodu repozytorium albo gałęzi.
- `github.go` to atrapa API GitHuba. Tenetmap czyta Logikę projektu z jego repozytoriów na GitHubie, a sklepy ich
  tam nie mają, więc atrapa podaje kod obu sklepów z tej kopii roboczej: repozytorium sklepu to jeden folder jego
  kodu, a gałąź to ten folder z kilkoma zmianami wypisanymi w `data.json`.
- `start.sh` uruchamia to wszystko. Gdy wgrywanie się nie uda, oba kontenery działają dalej, żeby dało się obejrzeć,
  co zostało wgrane; `--stop` je usuwa.

Program wgrywający dodaje do modelu każdego sklepu to, czego same przykłady nie mają: po jednym założeniu dwóch
usług oraz jedną funkcjonalność z krokami, z których jeden ma założenie trzeciego poziomu. Pliki obu przykładów
zostają bez zmian.

Po zmianie `data.json` uruchom ponownie `sh examples/demo/start.sh` i obejrzyj oba projekty, a potem zrób zrzuty od
nowa poleceniem `sh scripts/screenshots/run.sh`, które sprawdza też, czy żaden kadr nie miesza obu języków.
`go test ./examples/demo/` sprawdza, czy linie kodu i węzły Logiki, które wymienia `data.json`, są w obu sklepach.
