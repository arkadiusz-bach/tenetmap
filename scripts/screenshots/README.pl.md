# Zrzuty ekranu do README

[English](README.md) · Polski

Jedno polecenie robi od nowa osiem zrzutów ekranu do [README.md](../../README.md) i do
[README.pl.md](../../README.pl.md), z danych pokazowych z [examples/demo](../../examples/demo/README.pl.md):

```sh
sh scripts/screenshots/run.sh
```

Uruchamia instancję z danymi pokazowymi na 127.0.0.1:8811, robi każdy ekran po angielsku z projektu `test-shop`
i po polsku z projektu `sklep-testowy`, sprawdza język każdego kadru i zatrzymuje instancję. Gdy każdy kadr i każde
sprawdzenie przeszły, zapisuje `docs/images/en/<nazwa>.webp` i `docs/images/pl/<nazwa>.webp`; w przeciwnym razie pliki
w `docs/images` zostają takie, jakie były. Wszystko działa w kontenerach, więc potrzebny jest tylko Docker i git.

| Plik | Ekran |
| --- | --- |
| `system-map` | mapa Systemu na poziomie kontenerów |
| `sequence` | scenariusz jako diagram sekwencji, z jednym wybranym krokiem |
| `logic` | Logika scenariusza na poziomie kodu: kod gałęzi zadania wobec planu |
| `task-plan` | okno zadania: jego kod, plan, Logika gałęzi do decyzji i dziennik pracy |
| `draft-review` | szkic założeń od agenta w oknie jego zadania |
| `assumptions` | założenia na trzech poziomach |
| `task-board` | tablica zadań |
| `inbox` | skrzynka |

## Jak powstaje kadr

- Okno ma 1440 × 900 w skali 2, a plik to 3/4 tego, czyli 2160 × 1350, w formacie WebP. Strefa czasowa to
  Europe/Warsaw.
- Angielski to przeglądarka w en-US z projektem `test-shop`, polski to przeglądarka w pl-PL z projektem
  `sklep-testowy`. Interfejs bierze język z ciasteczka, a pole daty rysuje sama przeglądarka, dlatego ona też działa
  w tym języku.
- Oba języki przechodzą przez tę samą listę (`SCREENS` w `shots.mjs`): ten sam adres, te same kroki i te same
  sprawdzenia, więc para plików pokazuje jeden ekran w jednym stanie.
- Zegar przeglądarki stoi pięć sekund po wgraniu danych pokazowych, więc czas liczony od teraz („przed chwilą”)
  wygląda tak samo przy każdym uruchomieniu.
- Aplikacja wymienia najpierw czcionki Inter i IBM Plex Mono i żadnej z nich nie dostarcza, więc przeglądarka rysuje
  ją tym, co ma system. Pliki w repozytorium są narysowane czcionkami Segoe UI i Consolas, jak w Windows: `run.sh`
  podaje przeglądarce folder `/mnt/c/Windows/Fonts`, pod którym widzi je WSL, a `FONTS=/ścieżka/do/czcionek` wskazuje
  inny folder. Bez tych dwóch czcionek polecenie się zatrzymuje, bo przy innych czcionkach teksty mają inne szerokości
  i więcej z nich jest skróconych. `FONTS=` (puste) rysuje mimo to czcionkami obrazu; zrób wtedy wszystkie szesnaście
  plików naraz.

## Co zmienia się między uruchomieniami

Każde uruchomienie wgrywa dane pokazowe od nowa, więc zmienia pliki także wtedy, gdy nic innego się nie zmieniło:

- `task-plan`, `draft-review` i `inbox` pokazują ID, które aplikacja nadała szkicom, i czas wgrania;
- `task-board` pokazuje terminy liczone od dnia wgrania, więc zmienia się z dniem;
- w `sequence` i `task-plan` przeglądarka za każdym razem trochę inaczej wygładza krawędzie niektórych liter, czego
  oko nie widzi.

`system-map`, `logic` i `assumptions` wychodzą takie same co do bajta. Nowy plik porównuj więc ze starym wzrokiem,
a nie bajt po bajcie.

## Co jest sprawdzane

`shots.mjs` kończy się błędem, gdy ekran nie pokazuje tego, co opisuje jego akapit w README: każdy ekran wymienia
elementy, które muszą mieścić się w kadrze w całości (`shows`). Wypisuje też teksty, które interfejs skraca
wielokropkiem, i teksty ucięte krawędzią kadru. Tę listę trzeba przeczytać samemu: polecenie nie kończy się przez
nią błędem.

Sprawdzenie (`check/main.go`, program w Go, który `run.sh` kompiluje i uruchamia w kontenerze) czyta tekst każdego
kadru, który `shots.mjs` zapisuje obok pliku PNG w `.local/screenshots/<język>/`:

- angielski kadr nie ma polskich liter, tekstów polskiego sklepu ani polskich tekstów interfejsu;
- polski kadr nie ma tekstów angielskiego sklepu ani tekstów interfejsu zostawionych po angielsku (klucz
  z `locales/pl.json`, którego polskie tłumaczenie jest innym tekstem);
- angielska strona `examples/demo/data.json` nie ma polskich liter.

Trafienie, które jest poprawne, wpisuje się do `expected` w `check/main.go` razem z powodem. Sprawdzenie porównuje
teksty i szuka liter, ale nie czyta: słowo w złym języku, które nie ma polskiej litery i nie występuje w żadnym
tekście sklepów ani interfejsu, przechodzi. Polecenie kończy się błędem, gdy nie przechodzi któryś kadr albo któreś
sprawdzenie.

## Opcje

```sh
REUSE=1 sh scripts/screenshots/run.sh --only inbox,logic --lang pl   # instancja już działa i zostaje; dwa ekrany
sh scripts/screenshots/run.sh --scale 1                              # szybka próba: tylko pliki PNG
DEMO_PORT=8812 sh scripts/screenshots/run.sh                         # inny port instancji z danymi pokazowymi
```

Przy skali 1 pliki w `docs/images` zostają bez zmian, a z `--only` albo `--lang` podmieniane są tylko pliki zrobione
w tym uruchomieniu. Każde uruchomienie najpierw opróżnia `.local/screenshots/<język>/`, więc to, co tam leży, pochodzi
z ostatniego: plik PNG prosto z przeglądarki, tekst kadru i plik WebP.

Nic nie sprawdza, jak kadr wygląda, dlatego po uruchomieniu obejrzyj każdy plik.

## Co zostaje na komputerze

Polecenie zatrzymuje swoje kontenery. Zostawia obraz przeglądarki (`tenetmap-readme-tools`, około 2,7 GB) oraz to,
co zostawiają dane pokazowe: obraz `tenetmap-readme` i wolumeny `tenetmap-readme-data` i `tenetmap-readme-gocache`
([examples/demo](../../examples/demo/README.pl.md)). Usuwają je `docker rmi tenetmap-readme-tools tenetmap-readme`
i `docker volume rm tenetmap-readme-data tenetmap-readme-gocache`; następne uruchomienie tworzy je od nowa.
