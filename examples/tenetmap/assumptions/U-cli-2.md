---
id: U-cli-2
title: "connect pokazuje różnicę i zapisuje pliki dopiero po zgodzie."
status: accepted
level: service
element: u-cli
place: "Polecenie tenetmap"
state: in the code
source: "cmd/tenetmap/connect.go:414, :575"
---

# connect pokazuje różnicę i zapisuje pliki dopiero po zgodzie.

Service [Polecenie tenetmap](../system/cli.md)

`tenetmap connect` najpierw pokazuje, co zmieni w repozytorium i na serwerze, a zapisuje dopiero, gdy właściciel się zgodzi.

## Co obowiązuje
- Polecenie uruchomione w repozytorium (`tenetmap connect --project ID`) tworzy albo uzupełnia `.claude/settings.json` (hooki Claude Code), `.codex/hooks.json` (hooki Codex z `additionalContextLimit`), `.mcp.json` i `.codex/config.toml` (serwer MCP `tenetmap`).
- Przed zapisem wypisuje plan: nowe połączenia agentów („Claude · …”, „Codex · …”) z własnym tokenem tylko dla projektu, nowe tokeny w miejsce zgubionych, miejsce pliku tokenu, oraz zunifikowaną różnicę (`diff`) każdego tworzonego lub zmienianego pliku.
- Potem pyta „Zapisać te zmiany? [y/N]” (przyjmuje `t`, `tak`, `y`, `yes`). Bez terminala kończy się błędem i każe użyć `--yes`. `--dry-run` tylko pokazuje zmiany, `--yes` zapisuje bez pytania, `--clients claude|codex` podłącza jeden program.
- Gdy wszystko już jest, mówi, że repozytorium jest podłączone, i niczego nie zmienia. Inne hooki i ustawienia w plikach zostają, wcześniejszy hook Tenetmap jest zastępowany. Połączenia wyłączonego w widoku **Uczestnicy** nie włącza ponownie.
- Tokeny trafiają do `~/.config/tenetmap/headers/` z prawami `0600`, nie do repozytorium.

## Dlaczego
- Zasada roadmapy: Tenetmap nie zmienia repozytoriów projektów bez zgody właściciela; przygotowuje pliki i pokazuje różnicę.
- Pliki repozytorium można zatwierdzić w git, bo nie zawierają tokenów.

## Skutki dla kodu i agentów
- Każdy nowy plik albo zmianę, którą `connect` wprowadza, trzeba dodać do planu i różnicy przed pytaniem, a zapis wykonać po nim.
- Agent nie powinien uruchamiać `connect --yes` bez wyraźnej zgody człowieka.
- Zmiana działania jest pilnowana testami zgodności (54 scenariusze w `cmd/tenetmap/parity_test.go`).

## Granice i wyjątki
- Stan dziś: zrealizowane w kodzie (etap C.3 jest gotowy); oznaczenie „plan” jest nieaktualne.
- Zgoda w samych klientach to osobny krok: Claude Code pyta o serwer MCP z `.mcp.json`, Codex wczytuje pliki tylko w zaufanym projekcie, a hooki po zatwierdzeniu w `/hooks`.
- `tenetmap doctor` niczego nie zapisuje; sprawdza podłączenie i podaje poprawki.

## W kodzie
- `cmd/tenetmap/connect.go:414` `showPlan`: połączenia i różnice plików
- `cmd/tenetmap/connect.go:450` `agree`: pytanie, odmowa bez terminala
- `cmd/tenetmap/connect.go:463` `connect`; `:519` `--dry-run`; `:523` pytanie, gdy brak `--yes`
- `cmd/tenetmap/connect.go:575` zapis plików dopiero po zgodzie
- `cmd/tenetmap/main.go:48` opcje `--yes`, `--dry-run`, `--clients`
