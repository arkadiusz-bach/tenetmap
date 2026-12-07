---
id: U-cli-1
title: "Czytniki działają w tenetmap na komputerze użytkownika, nie na serwerze."
status: accepted
level: service
element: u-cli
place: "Polecenie tenetmap"
state: from the plan
source: "Plan wiki, „Skąd treść”"
---

# Czytniki działają w tenetmap na komputerze użytkownika, nie na serwerze.

Service [Polecenie tenetmap](../system/cli.md)

Odczyt repozytorium do wiki (czytniki dokumentów, kodu i danych) ma działać w poleceniu `tenetmap` na komputerze użytkownika, a nie na serwerze. Serwer dostaje gotowy indeks z numerem commita.

## Co obowiązuje
Według planu wiki („Skąd treść”):
- Polecenie `tenetmap scan` czyta repozytorium w stanie z commita HEAD i wysyła serwerowi indeks z numerem commita. Uruchamia je człowiek albo hook sesji agenta, gdy HEAD zmienił się od ostatniego skanu. Niezapisane zmiany w katalogu roboczym nie trafiają do indeksu.
- Czytniki: dokumenty Markdown (akapity, punkty, wiersze tabel → zdania z trwałym id, ścieżką nagłówków, plikiem i linią; W2), kod Go przez `go/parser` (funkcje, wywołania, zapytania SQL; W2), kod C# skanerem z prototypu przepisanym na Go (W2), dane (`CREATE TABLE`, JSON, klucze zapisów; W3), diagramy PlantUML i Mermaid (W4).
- Czytniki nie wiedzą nic o konkretnym projekcie; to, co od niego zależy, należy do powiązań, które agent pisze szkicem.
- Serwer przy każdym skanie dopasowuje zdania do poprzednich po treści i zostawia im dawne id; zmienione zdanie oznacza do odświeżenia tylko streszczenia, które je cytują.

## Dlaczego
- Kontener serwera ma tylko wolumen z danymi i tak zostaje; serwer nie widzi repozytorium (U-srv-1, U-srv-3).
- Repozytorium jest na komputerze użytkownika, z jego dostępem; nie trzeba dawać serwerowi kluczy do kodu.
- Ryzyko: indeks się starzeje, więc wiki pokazuje commit i czas ostatniego skanu, a hook sesji skanuje po zmianie HEAD.

## Skutki dla kodu i agentów
- Czytnik dopisuje się w `cmd/tenetmap` (Go, bez zależności spoza biblioteki standardowej tam, gdzie się da), a nie w `internal/server`.
- Indeks to odczyt kodu, nie decyzja: nie przechodzi przez recenzję człowieka.

## Granice i wyjątki
- Stan dziś: `tenetmap` ma tylko `connect`, `doctor`, `export` i `import`. Polecenia `scan`, czytników ani tabeli indeksu nie ma w kodzie; to etap W2 planu wiki.
- `tenetmap impact` z roadmapy (etap D) też jeszcze nie istnieje.
- Przebiegi odczytane z kodu to przybliżenie (bez refleksji i zdarzeń silnika); wiki ma je podpisywać „odczytane z kodu”.

## W kodzie
- `cmd/tenetmap/main.go:48` lista poleceń: `connect`, `doctor`, `export`, `import` (bez `scan`)
