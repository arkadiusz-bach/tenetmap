# Aplikacja w przeglądarce

`u-web` · service · in the code · [System of Tenetmap](../system.md)

- Technology: React 19 · @xyflow/react · Tiptap · esbuild
- Runs as: src/ budowane do web/app.js, serwowane przez serwer
- Where: karta przeglądarki właściciela; pliki z serwera (web/)

## Wątek główny JS

`t-web-ui` · proces: karta przeglądarki · assumed

jeden wątek, kroki po kolei

<a id="f-web-open"></a>
### Otwarcie mapy

`f-web-open` · assumed · entry: src/app.jsx → App (budowa: skrypt build w package.json)

Właściciel widzi mapę projektu z pracą.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Żądania HTTP · API
  participant p3 as Odpytywanie
  Note over p0,p3: 1. Odczytaj projekt z adresu
  p0->>p1: 127.0.0.1:8765/?project=tenetmap
  Note over p0,p3: 2. Pobierz mapę
  p1->>p2: GET mapa
  p2-->>p1: mapa + praca
  Note over p0,p3: 3. Narysuj widok
  p1->>p1: render SVG
  Note over p0,p3: 4. Odpytuj o zmiany
  p3->>p2: GET /api/state co 2,3 s
  p2-->>p1: zmieniony stan
```

1. **Odczytaj projekt z adresu**: Parametr ?project= wybiera projekt, np. tenetmap.
2. **Pobierz mapę**: Jedno żądanie zwraca mapę, zadania, szkice i pytania.
3. **Narysuj widok**: Atlas, Przekrój albo Przepływ, z postępem na kartach i nagłówkach grup.
4. **Odpytuj o zmiany**: Aplikacja nie dostaje zdarzeń: co 2,3 s pyta serwer o stan projektu (GET /api/state, funkcja reload w App) i odświeża widok, gdy stan się zmienił. Bez SSE i WebSocket.

<a id="f-web-review"></a>
### Recenzja szkicu

`f-web-review` · from the plan · entry: widok recenzji

Właściciel zatwierdza konkretną wersję zmian.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Żądania HTTP · API
  Note over p0,p2: 1. Otwórz „Czeka na mnie”
  p0->>p1: Czeka na mnie
  Note over p0,p2: 2. Pokaż różnicę
  p1->>p2: GET szkic
  p2-->>p1: różnica
  Note over p0,p2: 3. Zdecyduj
  p0->>p1: decyzja
  p1->>p2: POST approve / changes / reject
```

1. **Otwórz „Czeka na mnie”**: Lista szkiców, wyników do odbioru i pytań.
2. **Pokaż różnicę**: Różnice na mapie i na liście, zmiany założeń osobno.
3. **Zdecyduj**: Zatwierdź, poproś o poprawki albo odrzuć; założenia potwierdza się osobno.

<a id="f-web-tasks"></a>
### Zadania i odbiór wyniku

`f-web-tasks` · from the plan · entry: karta, strzałka, widok pracy

Człowiek rozdziela pracę z mapy i odbiera wyniki.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Żądania HTTP · API
  Note over p0,p2: 1. Przypnij zadanie
  p0->>p1: Przypnij zadanie
  p1->>p2: POST task {kotwice}
  Note over p0,p2: 2. Śledź postęp
  p2-->>p1: zdarzenia zadań
  Note over p0,p2: 3. Odbierz wynik
  p0->>p1: Przyjmij wynik
  p1->>p2: POST accept
```

1. **Przypnij zadanie**: Z karty, strzałki albo wiki: wykonawca, recenzent, cel, zakres, kryterium odbioru, zależności.
2. **Śledź postęp**: Karta pokazuje aktywne zadania, wyniki do odbioru i blokady; ikona odróżnia człowieka od agenta.
3. **Odbierz wynik**: „Przyjmij wynik” nadaje „Zakończone”; „Poproś o poprawki” wraca do wykonawcy z komentarzem.

<a id="f-web-wiki"></a>
### Wiki

`f-web-wiki` · from the plan · entry: strona Wiki (nowa)

Logika projektu czytana od usług do kroków.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Żądania HTTP · API
  Note over p0,p2: 1. Spis usług
  p0->>p1: otwiera Wiki
  p1->>p2: GET wiki
  Note over p0,p2: 2. Zejdź niżej
  p0->>p1: klik
  Note over p0,p2: 3. Panel z boku
  p1->>p1: inspektor
```

1. **Spis usług**: Usługi jako klocki ze strzałkami wymian; zoom semantyczny.
2. **Zejdź niżej**: Usługa → wątki → funkcjonalność (aktywność) → krok (sekwencja).
3. **Panel z boku**: Opis strony, założenia trzech poziomów i zadania w panelu, poza diagramem.

<a id="f-web-asst"></a>
### Panel asystenta

`f-web-asst` · assumed · entry: panel agenta

Prośba do agenta o zmianę zakresu mapy.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Żądania HTTP · API
  participant p3 as Odpytywanie
  Note over p0,p3: 1. Wybierz zakres i napisz
  p0->>p1: prośba + zakres
  p1->>p2: POST chat
  Note over p0,p3: 2. Postęp na żywo
  p3-->>p1: chat.progress
  Note over p0,p3: 3. Szkic do recenzji
  p3-->>p1: draft.new
```

1. **Wybierz zakres i napisz**: Właściciel zaznacza elementy i pisze prośbę.
2. **Postęp na żywo**: Postęp pracy agenta pojawia się w panelu; można anulować.
3. **Szkic do recenzji**: Zmiany agenta wracają jako szkic do recenzji.
