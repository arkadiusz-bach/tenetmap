# mcp-headers

`u-hdr` · service · in the code · [System of Tenetmap](../system.md)

- Technology: Go · hook Claude Code i Codex
- Runs as: uruchamiany przez agenta przy zdarzeniach sesji
- Where: komputer agenta; Claude Code uruchamia go przy połączeniu MCP

## Jeden wątek

`t-hdr-hook` · proces: na zdarzenie · assumed

kroki po kolei

<a id="f-hdr-start"></a>
### Spis założeń na starcie sesji

`f-hdr-start` · from the plan · entry: hook SessionStart

Agent zaczyna sesję ze spisem wiążących założeń.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as mcp-headers
  participant p2 as Żądania HTTP · API
  Note over p0,p2: 1. Odbierz zdarzenie
  p0->>p1: SessionStart (stdin)
  Note over p0,p2: 2. Pobierz spis
  p1->>p2: GET spis + rewizja
  p2-->>p1: spis
  Note over p0,p2: 3. Wstrzyknij do kontekstu
  p1-->>p0: additionalContext
```

1. **Odbierz zdarzenie**: Claude Code albo Codex uruchamia hook i podaje JSON zdarzenia.
2. **Pobierz spis**: Spis założeń i bieżąca rewizja z serwera.
3. **Wstrzyknij do kontekstu**: Spis trafia do kontekstu sesji agenta.

<a id="f-hdr-prompt"></a>
### Podpowiedź przy poleceniu

`f-hdr-prompt` · from the plan · entry: hook UserPromptSubmit

Agent widzi pasujące założenia i zmianę rewizji przy każdym poleceniu.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as mcp-headers
  participant p2 as Żądania HTTP · MCP
  Note over p0,p2: 1. Odbierz polecenie
  p0->>p1: UserPromptSubmit
  Note over p0,p2: 2. Dopasuj założenia
  p1->>p2: check_change(treść)
  p2-->>p1: pasujące
  Note over p0,p2: 3. Ostrzeż o nowej rewizji
  p1-->>p0: pasujące + ostrzeżenie
```

1. **Odbierz polecenie**: Hook dostaje treść polecenia użytkownika.
2. **Dopasuj założenia**: check_change dla treści polecenia.
3. **Ostrzeż o nowej rewizji**: Gdy rewizja założeń zmieniła się od startu sesji, agent dostaje ostrzeżenie z różnicą.
