# Sklep testowy

[English](README.md) · Polski

Nieistniejący sklep internetowy jako przykład mapy scenariuszy (`?page=scenario-map`): dwie osoby, trzy systemy
zewnętrzne, jeden system z siedmioma kontenerami, 30 komponentów i tabel oraz dziewięć scenariuszy (rejestracja,
logowanie, usunięcie konta, dodanie do koszyka, złożenie, opłacenie przez webhook, edycja i anulowanie zamówienia,
wysyłka przez obsługę) ze 180 krokami, gałęziami błędów i ramkami. Treść jest po polsku:
[examples/test-shop](../test-shop/README.pl.md) to ten sam sklep po angielsku, pokazany na zrzutach w README.md
repozytorium, a [examples/demo](../demo/README.pl.md) dodaje do obu założenia, zadania i szkice.

- `model/` (`go run ./examples/sklep-testowy/model`) zapisuje model, `internal/store/pattern/units-sklep-testowy.json`; czytają go testy Go i frontu.
- `load.sh [URL]` zakłada projekt `sklep-testowy` w działającym Tenetmap i wgrywa model. Uruchamiaj go na podglądzie
  z kopią danych.

Model to zwykły model usług z kilkoma dodatkowymi polami: `c4`, `sys` i `parts` przy usłudze, `systems` w korzeniu,
`steps` i `frames` przy scenariuszu. Opisuje je `src/scenarioMap.mjs`. Mapa układa się z nich sama
(zob. [docs/agents.pl.md](../../docs/agents.pl.md#mapa-scenariuszy-układa-się-sama)), więc usługi nie mają `x`, `y`, `w`
ani `h`. To wzór dla każdego projektu: `get_units_example` daje go agentom ze schematem pól, a `put_units` sprawdza te
same zasady (zob. listę kontrolną w docs/agents.pl.md).

Czwarty poziom C4, kod, jest opisany dla komponentów, przez które przechodzą zamówienia: `OrderController`,
`OrderService`, `PaymentService`, `Repository` i `PaymentWebhook` mają `code` (klasy, interfejsy, funkcje i encję
z metodami) oraz `links`, tabele `carts`, `orders`, `order_items`, `payments` i `outbox` mają `cols`, a kroki złożenia
i opłacenia zamówienia wskazują swoje metody w `af` i `bf`. Pozostałe komponenty nie mają poziomu kodu, tak jak
większość komponentów w prawdziwym modelu.

Trzy scenariusze opisują swoją **Logikę** w kodzie (`logic` w scenariuszu, widok Logika na poziomie kodu): złożenie
zamówienia (decyzja o pustym koszyku, pętla po pozycjach koszyka z gałęzią braku towaru, transakcja, limit czasu
bramki), edycja zamówienia (wersja z If-Match, status, dopłata, gdy kwota rośnie, równoległa zmiana) i webhook płatności
(podpis, idempotentny drugi webhook, e-mail w tle).

Logika złożenia zamówienia nie jest pisana ręcznie: generuje się z adnotacji `@logic` w kodzie sklepu w `kod/`
(osobny moduł Go) do `logic.json`, który bierze `model/` razem z wierszami opisanych metod
([docs/logic-from-annotations.pl.md](../../docs/logic-from-annotations.pl.md)). Po zmianie `kod/`:

```sh
go run ./cmd/tenetmap-logic gen --root examples/sklep-testowy/kod --model internal/store/pattern/units-sklep-testowy.json \
  --out examples/sklep-testowy/logic.json && go run ./examples/sklep-testowy/model
```

`go test ./internal/logicgen/` nie przechodzi, dopóki model trzyma inną logikę, niż daje kod.
