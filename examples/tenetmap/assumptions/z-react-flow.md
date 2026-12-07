---
id: z-react-flow
title: "Diagram rysuje React Flow"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Diagram rysuje React Flow

Wydajność sprawdzamy na dużej mapie, m.in. przy rozwijaniu grup i przechodzeniu do ukrytego elementu. Do rysowania diagramu używamy biblioteki React Flow (`@xyflow/react`).

## Co obowiązuje

- Diagram mapy (karty, strzałki, grupy, poziomy szczegółów) rysuje React Flow w wersji `@xyflow/react` 12.12.1. Biblioteki używa tylko `src/FlowGraph.jsx` (komponenty `ReactFlow`, `ReactFlowProvider`, `ViewportPortal`, `BaseEdge`, `EdgeLabelRenderer`, `Handle` i inne).
- Przy mapach z ponad 100 węzłami widocznymi na poziomie React Flow renderuje tylko elementy w kadrze (`onlyRenderVisibleElements`).
- Wydajność sprawdza próba dużej mapy: `docker compose exec tenetmap mcp-client large-map` składa przez MCP propozycję diagramu z 1000 węzłami i 899 strzałkami jako nowy projekt. Po otwarciu linku i akceptacji szkicu wyszukuje się np. `step-900`; kliknięcie wyniku rozwija jego grupy.

## Dlaczego

React Flow daje gotowe przesuwanie, powiększanie, uchwyty i warstwy strzałek, a reszta (układ grup, trasy strzałek, poziomy szczegółów) jest budowana w projekcie. Duża mapa to przypadek graniczny, więc jest mierzona. Wyniki z README (Chromium 141 headless pod WSL, mediany z pięciu lokalnych prób, widok 1024 × 640, czas od renderowania lub kliknięcia do aktualizacji DOM i dwóch kolejnych klatek, bez sieci):

- wyświetlenie zwiniętej mapy (10 węzłów / 9 strzałek widocznych): 66 ms,
- rozwinięcie grupy (19 / 17): 50 ms,
- wyszukanie i podświetlenie grupy: 50 ms,
- przejście do ukrytego kroku (38 / 34): 50 ms,
- pełne otwarcie linku do ukrytego elementu w świeżej sesji przy 1280 × 800: 283 ms.

## Skutki dla kodu i agentów

- Zmiany w rysowaniu mapy idą przez `src/FlowGraph.jsx` i jego moduły pomocnicze (układ, trasy strzałek), a nie przez drugą bibliotekę grafów.
- Po większej zmianie rysowania warto powtórzyć próbę dużej mapy: rozwijanie grup i przejście do ukrytego elementu to scenariusze, które mają pozostać szybkie.
- Zgodnie z preferencją projektu gotowe biblioteki służą do pojedynczych elementów (diagram, edytor Tiptap); widoki w rodzaju tablicy zadań i przeciąganie kart są budowane samodzielnie.

## Granice i wyjątki

- Pomiary wykonano przed dodaniem osadzonych sekwencji i widoku pojedynczego poddiagramu; dla obecnego kodu nie zostały powtórzone (stan na README).
- Inne widoki (tablica zadań, graf zależności zadań, strona System) nie importują `@xyflow/react`.

## W kodzie

- `src/FlowGraph.jsx:3` – import komponentów z `@xyflow/react`
- `src/FlowGraph.jsx:1235` – komponent `<ReactFlow>` mapy
- `src/FlowGraph.jsx:1249` – `onlyRenderVisibleElements` przy ponad 100 węzłach
- `src/FlowGraph.jsx:1397` – klasa `Graph`, którą tworzy `src/app.jsx`
- `internal/mcpclient/client.go:387` – `LargeMap`: generator mapy z 1000 węzłami
- `cmd/mcp-client/main.go:115` – polecenie `large-map`
- `package.json:17` – zależność `@xyflow/react` 12.12.1
