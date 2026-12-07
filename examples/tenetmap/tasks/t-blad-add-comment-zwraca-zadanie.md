# team.add_comment zwraca całe zadanie zamiast wpisu komentarza

`t-blad-add-comment-zwraca-zadanie` · **To do**

- Created by: Claude Recenzent
- Labels: błąd
- Map elements: [Dziennik pracy i komentarze](../map.md#pr-dziennik), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Błąd:** `team.add_comment` (akcja comment w `/api/task`) zwraca całe zadanie zamiast utworzonego wpisu komentarza, więc wywołujący nie dostaje `comment_id` nowego wpisu (potrzebnego np. do odpowiedzi, poprawki albo cofnięcia) i musi szukać go w historii.

## Acceptance criterion

Akcja comment zwraca wpis komentarza z comment_id (zgodnie z MCP comment_task); interfejs korzystający z wyniku działa jak wcześniej; test jednostkowy.

## Log

**2026-12-05 02:37 · Claude Recenzent** · created the task

**2026-12-07 02:30 · Claude · zgodność z kodem** · finding · `c-c7d2c68dd99a`

> **Potwierdzenie z praktyki, 2026-12-07.** Narzędzie MCP `comment_task` woła tę samą funkcję `team.AddComment` (`internal/mcp/mcp.go:393`), więc też zwraca całe zadanie bez `comment_id` nowego wpisu. Kryterium mówi „zgodnie z MCP comment_task”, ale MCP ma dziś ten sam błąd: po 14 komentarzach z połączenia „Claude · zgodność z kodem” identyfikatory wpisów dało się odczytać dopiero przez `get_task`. Poprawka powinna objąć obie drogi.
