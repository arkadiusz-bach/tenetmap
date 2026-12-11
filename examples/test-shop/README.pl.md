# Sklep testowy po angielsku

[English](README.md) · Polski

Angielska kopia sklepu testowego z [examples/sklep-testowy](../sklep-testowy/README.pl.md): ten sam nieistniejący
sklep internetowy, z tymi samymi dwiema osobami, trzema systemami zewnętrznymi, siedmioma kontenerami, 30 komponentami
i tabelami oraz dziewięcioma scenariuszami o 180 krokach, w którym każdy tekst widoczny w aplikacji jest po angielsku.
Powstała dla dokumentacji: zrzuty w [README.md](../../README.md) repozytorium pokazują ten projekt, więc interfejs
i dane są na nich w jednym języku. Polski sklep zostaje wzorem każdego modelu (`get_units_example`) i to jego czytają
testy.

- `model/` (`go run ./examples/test-shop/model`) zapisuje model, `units.json`. To bliźniak programu, który buduje
  model polskiego sklepu, z każdym tekstem i każdym ID po angielsku.
- `load.sh [URL]` zakłada projekt `test-shop` w działającym Tenetmap i wgrywa model; potrzebuje `curl`. Uruchamiaj
  go na podglądzie z kopią danych.
- `code/` to kod sklepu (osobny moduł Go) z adnotacjami `@logic` po angielsku. Logika złożenia zamówienia generuje się
  z niego do `logic.json`, który bierze `model/`
  ([docs/logic-from-annotations.pl.md](../../docs/logic-from-annotations.pl.md)).

Od polskiego sklepu różni się tylko językiem: nazwy i opisy, ID osób, systemów zewnętrznych, kontenerów,
komponentów i scenariuszy (`customer`, `gateway`, `place-order`), teksty Logiki z gałęziami `yes` i `no`, komunikaty
dla klienta oraz kilka lokalnych szczegółów (EUR zamiast PLN, płatność kartą zamiast BLIK-iem, przykładowy adres
e-mail). Nazwy z kodu (klasy, funkcje, tabele, ścieżki API, SQL) są w obu takie same.

`go test ./internal/logicgen/` nie przechodzi, gdy oba modele przestają mieć tę samą strukturę, gdy ten model trzyma
inną logikę, niż daje kod, oraz gdy znajduje w tym sklepie polski tekst: polską literę, błąd albo nazwę gałęzi taką
samą w obu modelach, `tak` i `nie` samego generatora. Polskie słowo bez polskich liter w nazwie albo opisie
przechodzi, dlatego zmianę tekstów trzeba przeczytać, zanim trafi do repozytorium.
`go test ./examples/test-shop/model/` nie przechodzi, gdy `units.json` nie jest tym, co daje program.

Po zmianie `code/`:

```sh
go run ./cmd/tenetmap-logic gen --root examples/test-shop/code --model examples/test-shop/units.json \
  --out examples/test-shop/logic.json && go run ./examples/test-shop/model
```

Generator nazywa obie gałęzie `if` po polsku (`tak` i `nie`), jeśli adnotacja ich nie nazwie, dlatego każdy `if`
w `code/` je podaje, na przykład `then=yes else=no`.

[examples/demo](../demo/README.pl.md) dodaje do obu sklepów założenia, zadania, szkice i pracę agentów, tak jak
pokazują je zrzuty.
