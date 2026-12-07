# Błąd: opisy narzędzi MCP przeczą sobie w sprawie założeń Systemu

`t-blad-opisy-narzedzi-system` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: błąd, agenci
- Map elements: [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules)

## Description

**Cel.** Agent dostaje jedną, spójną informację, które założenia Systemu go wiążą i jak pracować z Systemem.

**Zakres.**
- `get_units` mówi o założeniach usług i kroków „are binding like them”, a `put_units` „The model does not hold binding assumptions” (`internal/mcp/spec.json`). Komentarz w `internal/store/tasks.go:464` powtarza drugą wersję i na tej podstawie podjęcie zadania pomija założenia elementów Systemu. Według założenia `z-status` listy założeń na elementach wiążą zawsze.
- Instrukcje serwera MCP (`Instructions`, `internal/mcp/mcp.go:74`) nie wspominają o Systemie, `get_units`, adresach elementów ani kotwicy `unit:<adres>`. Agent, który czyta tylko instrukcje, nie wie, że System istnieje.

**Powiązane.** `t-blad-kotwica-unit` naprawia zachowanie; to zadanie naprawia opis.

## Acceptance criterion

Opisy get_units i put_units mówią to samo o założeniach usług i kroków, zgodnie z z-status. Instrukcje serwera MCP opisują System w dwóch albo trzech zdaniach: get_units przed pracą nad usługą, kotwica zadania, zmiany szkicem. Testy MCP przechodzą.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task
