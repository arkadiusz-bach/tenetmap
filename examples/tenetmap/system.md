# System of Tenetmap

The model of the project by services, at map revision 18: the services of the code and what flows between them, then each exchange step by step. A program links to the page of its functions. GitHub draws the diagrams; the tables say the same.

## Architecture

```mermaid
flowchart LR
  s0["Serwer tenetmap"]
  s1["Aplikacja w przeglądarce"]
  s2["mcp-headers"]
  s3["Polecenie tenetmap"]
  s4[("SQLite")]
  s5[["Biblioteki wspólne"]]
  s6[["Budowa, testy i CI"]]
  s7(["Właściciel"])
  s8(["Agenci"])
  s9(["Repozytorium"])
  s10(["GitHub"])
  s11(["claude i codex"])
  s7 -->|"interfejs"| s1
  s1 -->|"HTTP JSON /api, odpytywanie"| s0
  s8 -->|"MCP /mcp i hooki POST /api/hook/*"| s0
  s8 -->|"headersHelper"| s2
  s2 -->|"docker compose exec"| s0
  s3 -->|"HTTP"| s0
  s3 -->|"git, pliki"| s9
  s0 -->|"SQL"| s4
  s0 -->|"REST"| s10
  s0 -->|"proces potomny + MCP"| s11
```

| Service | Kind | Technology | Functions | State |
|---|---|---|---:|---|
| [Serwer tenetmap](system/srv.md) `srv` | service | Go 1.26 · net/http · modernc.org/sqlite | 14 | in the code |
| [Aplikacja w przeglądarce](system/web.md) `web` | service | React 19 · @xyflow/react · Tiptap · esbuild | 5 | in the code |
| [mcp-headers](system/hdr.md) `hdr` | service | Go · headersHelper Claude Code | 1 | in the code |
| [Polecenie tenetmap](system/cli.md) `cli` | service | Go · connect, doctor, export, import | 3 | in the code |
| SQLite `db` | data | plik w wolumenie danych | 0 | from the plan |
| Biblioteki wspólne `lib` | library | wkompilowane w serwer, CLI i mcp-headers | 0 | assumed |
| Budowa, testy i CI `ci` | library | Dockerfile: frontend, server, runtime, providers, agents, standalone; mcp-client do testów | 0 | in the code |
| Właściciel `owner` | external | człowiek w przeglądarce | 0 | assumed |
| Agenci `agent` | external | Claude Code, Codex przez MCP i API | 0 | assumed |
| Repozytorium `git` | external | git na komputerze użytkownika | 0 | assumed |
| GitHub `gh` | external | REST API, PR i recenzje | 0 | assumed |
| claude i codex `ai` | external | procesy potomne panelu | 0 | assumed |

### Exchanges

| From | To | How | What |
|---|---|---|---|
| Właściciel | Aplikacja w przeglądarce | interfejs | kliknięcia, decyzje, recenzje |
| Aplikacja w przeglądarce | Serwer tenetmap | HTTP JSON /api, odpytywanie | mapa, szkice, zadania, decyzje co 3–30 s |
| Agenci | Serwer tenetmap | MCP /mcp i hooki POST /api/hook/* | get_rules, check_change, zadania, wyniki, szkice; hooki: założenia na starcie sesji, ich zmiany przed poleceniem, nowości przy zatrzymaniu |
| Agenci | mcp-headers | headersHelper | nagłówki MCP z tokenem agenta |
| mcp-headers | Serwer tenetmap | docker compose exec | token z /data, gdy nie ma go w zmiennej ani w pliku |
| Polecenie tenetmap | Serwer tenetmap | HTTP | indeks repozytorium, eksport |
| Polecenie tenetmap | Repozytorium | git, pliki | stan z HEAD |
| Serwer tenetmap | SQLite | SQL | dokument mapy, szkice, zadania, historia, indeks |
| Serwer tenetmap | GitHub | REST | stan PR, recenzje |
| Serwer tenetmap | claude i codex | proces potomny + MCP | prośba i zakres → postęp, szkic |

## Exchanges step by step

<a id="w-sesja"></a>
### Start sesji agenta

Agent zaczyna pracę ze spisem założeń i swoją skrzynką.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as mcp-headers
  participant p2 as Serwer
  participant p3 as SQLite
  Note over p0,p3: Nagłówki MCP z tokenem, 1. Przyjmij nazwę połączenia
  p0->>p1: headersHelper
  Note over p0,p3: Nagłówki MCP z tokenem, 3. Wypisz nagłówek
  p1-->>p0: nagłówek z tokenem
  Note over p0,p3: Spis założeń na starcie sesji, 1. Przyjmij zdarzenie hooka
  p0->>p2: POST /api/hook/session-start
  Note over p0,p3: Spis założeń na starcie sesji, 2. Zbierz spis i zapamiętaj sesję
  p2->>p3: założenia + sesja
  Note over p0,p3: Spis założeń na starcie sesji, 3. Odeślij spis jako kontekst
  p2-->>p0: spis założeń i to, co czeka
  Note over p0,p3: Założenia dla agenta, 1. Podaj spis założeń
  p0->>p2: MCP get_inbox, list_work
```

<a id="w-zadanie"></a>
### Zadanie od przypięcia do odbioru

Człowiek przypina zadanie, agent je wykonuje, człowiek odbiera wynik.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Serwer
  participant p3 as SQLite
  participant p4 as Agent
  Note over p0,p4: Zadania i odbiór wyniku, 1. Przypnij zadanie
  p0->>p1: Przypnij zadanie (cel, zakres, kryterium)
  p1->>p2: POST task
  p2->>p3: INSERT task
  Note over p0,p4: Podjęcie zadania, 1. Uwierzytelnij agenta
  p4->>p2: claim_task
  Note over p0,p4: Podjęcie zadania, 2. Zajmij zadanie atomowo
  p2->>p3: UPDATE … WHERE claimed_by IS NULL
  Note over p0,p4: Podjęcie zadania, 4. Zwróć kontekst
  p2-->>p4: zadanie + założenia
  Note over p0,p4: Zgłoszenie wyniku, 1. Uwierzytelnij agenta
  p4->>p2: record_result
  Note over p0,p4: Zgłoszenie wyniku, 3. Porównaj rewizję założeń
  p2->>p3: rewizja bez zmian? zapis wyniku
  Note over p0,p4: Zgłoszenie wyniku, 6. Powiadom aplikację
  p1->>p2: odpytanie: wynik do odbioru
  Note over p0,p4: Zadania i odbiór wyniku, 3. Odbierz wynik
  p0->>p1: Przyjmij wynik
  p1->>p2: POST accept
  p2->>p3: status = zakończone
```

<a id="w-szkic"></a>
### Zmiana założenia przez szkic

Agent proponuje zmianę, właściciel ją zatwierdza, inni agenci dostają ostrzeżenie.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Serwer
  participant p2 as SQLite
  participant p3 as Aplikacja
  participant p4 as Właściciel
  Note over p0,p4: Szkic zmiany i zatwierdzenie, 1. Przyjmij szkic
  p0->>p1: propose_map_change
  p1->>p2: INSERT szkic
  Note over p0,p4: Szkic zmiany i zatwierdzenie, 2. Policz różnicę
  p3->>p1: odpytanie: „Czeka na mnie”
  Note over p0,p4: Recenzja szkicu, 2. Pokaż różnicę
  p4->>p3: recenzja różnicy
  Note over p0,p4: Recenzja szkicu, 3. Zdecyduj
  p4->>p3: Zatwierdź + potwierdź założenie
  Note over p0,p4: Szkic zmiany i zatwierdzenie, 4. Zatwierdź wersję
  p3->>p1: POST /api/decision approve
  Note over p0,p4: Szkic zmiany i zatwierdzenie, 5. Podbij rewizję
  p1->>p2: rewizja + 1, znaczniki zadań
  Note over p0,p4: Podpowiedź przy poleceniu, 1. Przyjmij polecenie
  p0->>p1: kolejne polecenie
  Note over p0,p4: Podpowiedź przy poleceniu, 2. Ostrzeż o nowej rewizji
  p1-->>p0: ostrzeżenie o zmianie
```

<a id="w-skan"></a>
### Skan repozytorium

tenetmap scan wysyła indeks; streszczenia do odświeżenia trafiają do skrzynki agenta.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as tenetmap
  participant p2 as Repozytorium
  participant p3 as Serwer
  participant p4 as SQLite
  Note over p0,p4: tenetmap scan, 1. Odczytaj HEAD
  p0->>p1: tenetmap scan (hook po zmianie HEAD)
  p1->>p2: HEAD + pliki
  Note over p0,p4: tenetmap scan, 2. Uruchom czytniki
  p1->>p1: czytniki MD, Go, C#35;
  Note over p0,p4: tenetmap scan, 3. Wyślij indeks
  p1->>p3: POST indeks {commit}
  Note over p0,p4: tenetmap scan, 4. Zapisz i przelicz
  p3->>p4: INSERT indeks
  p3->>p3: przelicz podpisy
  Note over p0,p4: Założenia dla agenta, 1. Podaj spis założeń
  p0->>p3: get_inbox
  p3-->>p0: streszczenia do odświeżenia
```

<a id="w-asystent"></a>
### Rozmowa z asystentem w panelu

Właściciel prosi agenta w panelu; zmiany wracają jako szkic.

```mermaid
sequenceDiagram
  participant p0 as Właściciel
  participant p1 as Aplikacja
  participant p2 as Serwer
  participant p3 as claude / codex
  participant p4 as SQLite
  Note over p0,p4: Panel asystenta, 1. Wybierz zakres i napisz
  p0->>p1: prośba + zakres
  p1->>p2: POST chat
  Note over p0,p4: Rozmowa z asystentem, 2. Zbierz zakres
  p2->>p4: zakres + pasujące założenia
  Note over p0,p4: Rozmowa z asystentem, 3. Uruchom agenta
  p2->>p3: exec claude / codex
  Note over p0,p4: Założenia dla agenta, 1. Podaj spis założeń
  p3->>p2: MCP get_rules
  Note over p0,p4: Rozmowa z asystentem, 4. Przekaż postęp
  p3-->>p2: postęp
  p1->>p2: odpytanie postępu (useAssistant.js:90)
  Note over p0,p4: Szkic zmiany i zatwierdzenie, 1. Przyjmij szkic
  p3->>p2: propose_map_change
  Note over p0,p4: Panel asystenta, 3. Szkic do recenzji
  p2->>p1: szkic do recenzji
```
