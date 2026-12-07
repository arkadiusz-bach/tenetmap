---
id: z-repo-zgoda
title: "Nie zmieniamy cudzych repozytoriów bez zgody"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
---

# Nie zmieniamy cudzych repozytoriów bez zgody

Tenetmap przygotowuje pliki i pokazuje różnicę. Zapisuje dopiero po zgodzie właściciela.

## Co obowiązuje

- Tenetmap nie zmienia repozytoriów projektów bez zgody ich właściciela (zasada prowadzenia prac w planie rozwoju). Repozytorium podłącza jego właściciel jednym poleceniem w katalogu repozytorium, `tenetmap connect --project ID`; Tenetmap sam niczego w nim nie zmienia.
- `tenetmap connect` najpierw pokazuje plan: połączenia agentów, które utworzy na serwerze (nowe połączenie, nowy token albo bez zmian), miejsce zapisu tokenu oraz różnicę (unified diff) każdego pliku, który utworzy lub zmieni: `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json`, `.codex/config.toml`. Zapisuje dopiero po odpowiedzi „y”/„tak” na pytanie „Save these changes? [y/N]”; inna odpowiedź kończy się komunikatem, że nic nie zapisano.
- `--dry-run` tylko pokazuje zmiany. `--yes` zapisuje bez pytania (zgoda z góry). Bez terminala polecenie odmawia i każe użyć `--yes`. `--clients claude` albo `--clients codex` ogranicza zmiany do jednego programu. Ponowne uruchomienie niczego nie zmienia, chyba że czegoś brakuje.
- Inne hooki i ustawienia w tych plikach zostają; zastępowany jest tylko wcześniejszy hook Tenetmap. Pliki w repozytorium są po angielsku i nie zawierają tokenów, więc można je zatwierdzić w git.
- Zgoda działa też w klientach: Claude Code przy pierwszym uruchomieniu pyta o serwer MCP z `.mcp.json`, a Codex wczytuje `.codex/hooks.json` i `.codex/config.toml` tylko w zaufanym projekcie, hooki dopiero po zatwierdzeniu w `/hooks`, i każda zmiana pliku hooków wymaga ponownego zatwierdzenia.
- `tenetmap export --md` pisze tylko do pustego katalogu albo do wcześniejszego eksportu (z `project.json`), więc nigdy nie nadpisuje cudzych plików.
- Na GitHubie Tenetmap tylko czyta (każde zapytanie to GET); niczego tam nie zapisuje, a scalony pull request nie zamyka zadania.

## Dlaczego

Repozytorium należy do jego właściciela, a pliki, które dodaje Tenetmap, sterują agentami: hooki to polecenia powłoki uruchamiane przez agenta przy każdej sesji, a `.mcp.json` i `.codex/config.toml` wskazują serwer, z którym agent się łączy. Dlatego właściciel widzi różnicę przed zapisem. Dokumentacja nie podaje szerszego uzasadnienia poza samą zasadą.

## Skutki dla kodu i agentów

- Każda nowa funkcja, która zapisuje do repozytorium projektu, ma ten sam przebieg co `tenetmap connect`: przygotuj pliki, pokaż różnicę, zapisz dopiero po zgodzie (`--dry-run` do podglądu).
- Tenetmap nie robi commitów ani pull requestów. Kod zmienia agent na prośbę człowieka; pull request zadania podpina się przez `link_pull_request`, który tylko zapisuje powiązanie w Tenetmap.

## Granice i wyjątki

- **Eksport** z menu `⋯` w aplikacji: gdy serwer ma kopię roboczą jednego z repozytoriów z ustawień projektu (katalogi z `TENETMAP_REPOS` albo katalog własnej kopii serwera uruchomionego ze źródeł, rozpoznana po zdalnym repozytorium na GitHubie), zapisuje `docs/export` bezpośrednio w tej kopii, bez pokazania różnicy. Zgodą jest samo kliknięcie, a ochroną to, że zapis idzie tylko do pustego katalogu albo wcześniejszego eksportu; aplikacja potem podaje liczbę zmienionych plików i przypomina, żeby trzymać katalog poza gitem. W Dockerze takiej kopii nie ma, więc przeglądarka pobiera zip.
- `tenetmap connect` zapisuje też pliki tokenów poza repozytorium (`~/.config/tenetmap/headers/`) i tworzy połączenia agentów na serwerze; to też jest w planie pokazanym przed zgodą.

## W kodzie

- `cmd/tenetmap/connect.go:463` — `connect`: plan, `--dry-run`, pytanie, zapis
- `cmd/tenetmap/connect.go:414` — `showPlan`, różnica plików i połączeń
- `cmd/tenetmap/connect.go:450` — `agree`, pytanie [y/N], odmowa bez terminala
- `cmd/tenetmap/connect.go:102` — `withHooks`, zachowanie cudzych hooków
- `cmd/tenetmap/transfer.go:34` — `writeExport`, tylko pusty katalog albo wcześniejszy eksport
- `internal/repoexport/write.go:187` — `SaveToRepository`, eksport z menu prosto do kopii repozytorium
- `internal/repoexport/write.go:32` — `Write`, ta sama ochrona po stronie serwera
- `src/app.jsx:618` — `exportProject`, przycisk **Eksport**
