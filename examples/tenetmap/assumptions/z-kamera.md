---
id: z-kamera
title: "Czytanie szczegółów nie rusza kamery"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Czytanie szczegółów nie rusza kamery

Inspektor otwiera się w osobnym oknie i zachowuje geometrię mapy oraz kamerę.

## Co obowiązuje
- Kliknięcie węzła lub strzałki pokazuje szczegóły w inspektorze, który unosi się nad mapą. Czytanie opisu, założeń i komunikatów nie zmienia położenia kart, strzałek ani kamery; dokumentację można przewijać.
- Na komputerze inspektor można umieścić z prawej albo u dołu (wybór zapamiętuje przeglądarka) i powiększyć; na telefonie otwiera się u dołu. Klawisz Escape zamyka panel.
- Nagłówek szczegółów pokazuje po lewej etykietę typu elementu, a po prawej przyciski umiejscowienia, rozmiaru i zamknięcia panelu. Nazwa elementu jest bezpośrednio pod tym wierszem.
- Gdy otwarty jest panel asystenta, inspektor staje obok niego, a nie pod nim.
- Grupa ma własny przełącznik rozwijania i zwijania; animowane przejścia pokazują kierunek przepływu.

## Dlaczego
Czytanie szczegółów nie powinno gubić miejsca na mapie. Gdyby panel zwężał obszar diagramu albo mapa przesuwała się do wybranego elementu, czytelnik traciłby kontekst przy każdym kliknięciu.

## Skutki dla kodu i agentów
- Panel szczegółów ma być nakładką (`position: absolute`) nad obszarem diagramu, a nie kolumną zmieniającą jego rozmiar.
- Widok **System** stosuje tę samą zasadę: jego panel wysuwa się nad stroną jak asystent, a diagramy zachowują miejsce i skalę; szerokość panelu można zmienić przeciągnięciem.

## Granice i wyjątki
- Kamerę przesuwa świadoma nawigacja, nie czytanie: wybór karty w drzewie centruje ją w widocznej części diagramu, wybór grupy kadruje jej karty, kliknięcie licznika zadań przechodzi do karty, a recenzja szkicu dopasowuje kamerę do zmian.
- Rozwinięcie gałęzi w drzewie zachowuje położenie kamery.

## W kodzie
- `src/app.jsx:356` — `detailsAtBottom`, położenie inspektora
- `src/app.jsx:1968` — inspektor `floating-inspector`
- `web/style.css:1505` — `.floating-inspector` jako nakładka
- `src/system.css:386` — `.sys-panel` nad stroną Systemu
- `src/SystemPage.jsx:976` — `usePanelWidth`, szerokość panelu Systemu (HEAD)
