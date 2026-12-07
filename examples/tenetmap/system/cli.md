# Polecenie tenetmap

`u-cli` · service · in the code · [System of Tenetmap](../system.md)

- Technology: Go · connect, doctor, export, import
- Runs as: na komputerze użytkownika (dziś nie ma go w PATH)
- Where: komputer osoby albo agenta; instaluje go /install.sh

## Jeden wątek

`t-cli-cli` · proces: jedno polecenie · assumed

kroki po kolei

<a id="f-cli-scan"></a>
### tenetmap scan

`f-cli-scan` · not in the code · entry: podpolecenie scan (planowane)

Serwer ma indeks repozytorium przy konkretnym commicie, bez dostępu do repozytorium.

```mermaid
sequenceDiagram
  participant p0 as tenetmap
  participant p1 as Repozytorium
  participant p2 as Żądania HTTP · API
  participant p3 as Warstwa zapisu
  participant p4 as SQLite
  Note over p0,p4: 1. Odczytaj HEAD
  p0->>p1: rev-parse HEAD, ls-tree
  p1-->>p0: commit + pliki
  Note over p0,p4: 2. Uruchom czytniki
  p0->>p0: czytniki
  Note over p0,p4: 3. Wyślij indeks
  p0->>p2: POST indeks {commit}
  Note over p0,p4: 4. Zapisz i przelicz
  p2->>p3: saveIndex()
  p3->>p4: INSERT indeks
  p3->>p3: przelicz podpisy
```

1. **Odczytaj HEAD**: Czyta pliki w stanie z commita HEAD; niezapisane zmiany nie trafiają do indeksu.
2. **Uruchom czytniki**: Markdown, Go (go/parser) i C# dają zdania, funkcje, wywołania i zapytania.
3. **Wyślij indeks**: Indeks z numerem commita idzie na serwer.
4. **Zapisz i przelicz**: Osobna tabela indeksu; trwałe id zdań; podpisy streszczeń liczone od nowa.

<a id="f-cli-export"></a>
### tenetmap export --md

`f-cli-export` · in the code · entry: podpolecenie export

Dokumentacja projektu w Markdown z diagramami Mermaid.

```mermaid
sequenceDiagram
  participant p0 as tenetmap
  participant p1 as Żądania HTTP · API
  Note over p0,p1: 1. Pobierz mapę i wiki
  p0->>p1: GET mapa + wiki
  p1-->>p0: JSON
  Note over p0,p1: 2. Złóż Markdown
  p0->>p0: render .md
  Note over p0,p1: 3. Zapisz pliki
  p0->>p0: zapis
```

1. **Pobierz mapę i wiki**: Dokument mapy i strony wiki z serwera.
2. **Złóż Markdown**: Dziś: Markdown i project.json bez diagramów (repoexport/render.go:182). Plan: bloki usług, aktywności i sekwencje jako Mermaid.
3. **Zapisz pliki**: Pliki trafiają do wskazanego katalogu.

<a id="f-cli-connect"></a>
### tenetmap connect i doctor

`f-cli-connect` · in the code · entry: podpolecenia connect, doctor

Repozytorium podłączone jednym poleceniem.

```mermaid
sequenceDiagram
  participant p0 as tenetmap
  participant p1 as Repozytorium
  participant p2 as Żądania HTTP · API
  Note over p0,p2: 1. Pokaż różnicę
  p0->>p1: czytaj pliki konfiguracji
  Note over p0,p2: 2. Zapisz po zgodzie
  p0->>p1: zapis
  Note over p0,p2: 3. Sprawdź połączenie
  p0->>p2: GET health + get_rules
```

1. **Pokaż różnicę**: Przygotowuje .claude/settings.json, .codex/hooks.json i .mcp.json i pokazuje różnicę.
2. **Zapisz po zgodzie**: Zapisuje pliki po potwierdzeniu w terminalu.
3. **Sprawdź połączenie**: doctor sprawdza serwer, token, hooki i to, czy agent dostaje spis założeń.
