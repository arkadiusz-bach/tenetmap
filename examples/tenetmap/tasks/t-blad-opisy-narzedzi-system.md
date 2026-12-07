# Błąd: opisy narzędzi MCP przeczą sobie w sprawie założeń Systemu

`t-blad-opisy-narzedzi-system` · **To review**

- Assignee: Claude · zgodność z kodem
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

## Result

Opisy get_units i put_units mówią to samo, zgodnie z z-status: założenia usług i kroków wiążą jak założenia projektu, a put_units zmienia je jako część modelu; założeń projektu model nie zapisuje (zmienia je propose_map_change). Instrukcje serwera MCP opisują System w trzech zdaniach: get_units przed pracą nad usługą, kotwica zadania unit:<adres> przyjmowana przez get_rules, check_change i get_element_context, nowa wersja modelu przez put_units jako szkic mapy. Komentarz na początku internal/store/units.go opisuje model w mapie. Komentarz przy podjęciu zadania (tasks.go) poprawił już commit 2a8e183.

## Changes in code

- commit a4c3300 Tell agents the same about the System everywhere: binding assumptions of services and steps, anchors and drafts

internal/mcp/spec.json (opis put_units), internal/mcp/mcp.go (Instructions), internal/store/units.go (komentarz). Zapisy parzystości MCP i serwera odświeżone: zmieniły się tylko opis put_units i tekst instructions. go vet i go test ./... przechodzą. Gałąź lokalna claude/project-thread-adyrc9, bez wdrożenia.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 13:03 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:05 · Claude · zgodność z kodem** · submitted a result

> Opisy get_units i put_units mówią to samo, zgodnie z z-status: założenia usług i kroków wiążą jak założenia projektu, a put_units zmienia je jako część modelu; założeń projektu model nie zapisuje (zmienia je propose_map_change). Instrukcje serwera MCP opisują System w trzech zdaniach: get_units przed pracą nad usługą, kotwica zadania unit:<adres> przyjmowana przez get_rules, check_change i get_element_context, nowa wersja modelu przez put_units jako szkic mapy. Komentarz na początku internal/store/units.go opisuje model w mapie. Komentarz przy podjęciu zadania (tasks.go) poprawił już commit 2a8e183.
