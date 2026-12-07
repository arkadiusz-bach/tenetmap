---
id: z-github-kopia
title: "GitHub jest kopią, nie źródłem prawdy"
status: superseded
level: project
element: zg-technika
place: "Założenia projektu"
superseded_by: z-github-pr
---

# GitHub jest kopią, nie źródłem prawdy

Superseded by [Zadania żyją tylko w aplikacji, GitHub przez PR](z-github-pr.md).

Źródłem prawdy pozostaje aplikacja. Aplikacja nie usuwa z GitHuba issue, komentarzy, etykiet ani plików.

## Co obowiązywało

Do 2026-12-05 projekt połączony z repozytorium miał na GitHubie automatyczną kopię. Właściciel raz podawał repozytorium i token w menu **⋯** projektu (**Integracja z GitHubem…**), potem nie było przycisku synchronizacji. Każde zadanie miało swoje issue: stan, priorytet, wykonawca, miejsce na mapie i własne etykiety jako etykiety, dziennik pracy jako komentarze, wymagane zadania jako powiązania „blocked by”. Przyjęcie wyniku zamykało issue. Mapa, założenia i pełna kopia projektu trafiały do osobnej gałęzi po każdej zatwierdzonej zmianie. Każde pole miało jednego właściciela: aplikacja nadpisywała treść, stan i własne etykiety issue, a etykiety, przypisania i komentarze dodane przez ludzi na GitHubie zostawiała. Komentarze osób z dostępem do repozytorium wracały do historii zadania. Aplikacja niczego na GitHubie nie usuwała. Korzystała z osobistego tokenu właściciela i pytała GitHuba co pół minuty (`github_sync.py`).

## Co to zastąpiło i dlaczego

Zastąpiło je założenie „Zadania żyją tylko w aplikacji, GitHub przez PR” (2026-12-05, commit 9416d7c). Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod, więc GitHub łączy się teraz przez pull requesty, tylko do odczytu.

## Skutki dla kodu i agentów

Lustra już nie ma: usunięto `github_sync.py`, formularz połączenia, znaczki issue na tablicy i w oknie zadania oraz znacznik „z GitHuba” w historii; `get_task` nie zwraca `issue`. Migracja schematu 4 usuwa tabele lustra (`github_config`, `github_issues`, `github_labels`, `github_comments`, `github_writes`, `github_worker`) z `secure_delete`, więc zapisany token zostaje nadpisany w pliku bazy. Lista repozytoriów projektu w **Ustawieniach projektu** została.

## W kodzie

- `internal/store/db.go:64` – `dropGitHubMirror`: migracja 4 usuwa tabele lustra
- `internal/upgrade/upgrade_test.go:199` – `TestUpgradeDropsTheGitHubMirrorAndItsToken`
