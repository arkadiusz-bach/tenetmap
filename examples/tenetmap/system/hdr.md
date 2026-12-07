# mcp-headers

`u-hdr` · service · in the code · [System of Tenetmap](../system.md)

- Technology: Go · headersHelper Claude Code
- Runs as: uruchamiany przez Claude Code przy połączeniu MCP jako headersHelper z .mcp.json; wypisuje nagłówek Authorization z tokenem agenta
- Where: komputer agenta; Claude Code uruchamia go przy połączeniu MCP

## Jeden wątek

`t-hdr-hook` · proces: na połączenie MCP · in the code

kroki po kolei

<a id="f-hdr-naglowki"></a>
### Nagłówki MCP z tokenem

`f-hdr-naglowki` · in the code · entry: headersHelper w .mcp.json: mcp-headers <nazwa połączenia>

Claude Code łączy się z MCP z tokenem agenta, a .mcp.json nie zawiera tokenu.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as mcp-headers
  participant p2 as Serwer
  Note over p0,p2: 1. Przyjmij nazwę połączenia
  p0->>p1: mcp-headers #lt;nazwa#gt;
  p1->>p1: nazwa poprawna?
  Note over p0,p2: 2. Znajdź token
  p1->>p1: TENETMAP_TOKEN albo .local/#lt;nazwa#gt;.token
  p1->>p2: docker compose exec: cat /data/#lt;nazwa#gt;.token
  p2-->>p1: token
  Note over p0,p2: 3. Wypisz nagłówek
  p1-->>p0: Authorization: Bearer #lt;token#gt;
```

1. **Przyjmij nazwę połączenia**: Claude Code uruchamia program, gdy łączy się z serwerem MCP, a .mcp.json podaje go jako headersHelper. Argument to nazwa wbudowanego połączenia agenta (bez argumentu agent-b). Nazwa inna niż małe litery, cyfry i myślnik kończy program błędem.
2. **Znajdź token**: Pierwsze trafienie wygrywa: zmienna TENETMAP_TOKEN, plik .local/<nazwa>.token serwera uruchomionego ze źródeł, na końcu plik /data/<nazwa>.token z działającego kontenera (najwyżej 8 s). Katalog Tenetmap to TENETMAP_ROOT albo pierwszy katalog z compose.yaml nad programem lub nad katalogiem bieżącym.
3. **Wypisz nagłówek**: Program wypisuje JSON z nagłówkiem Authorization, a Claude Code dołącza go do żądań MCP. Gdy tokenu nie da się odczytać albo jest pusty, program kończy się błędem i połączenie MCP nie powstaje.
