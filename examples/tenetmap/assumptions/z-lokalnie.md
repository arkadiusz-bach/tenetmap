---
id: z-lokalnie
title: "Interfejs działa tylko lokalnie"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Interfejs działa tylko lokalnie

Interfejs nie ma logowania, więc nie wolno go wystawiać w sieci. Tryb zespołowy wymaga logowania i TLS.

## Co obowiązuje

- Człowiek otwiera lokalny adres aplikacji (np. `http://127.0.0.1:8765/`) i od razu ma wszystkie operacje interfejsu: edycję, panel asystenta, zatwierdzanie szkiców, przyjmowanie wyników, zarządzanie połączeniami agentów, eksport i import. Uwierzytelnianie tokenami dotyczy tylko połączeń MCP. Aplikacja nie używa ciasteczek do uwierzytelniania człowieka (ciasteczko służy tylko wyborowi języka).
- **Tylko pętla zwrotna**: serwer przyjmuje żądania z nagłówkiem `Host` równym `127.0.0.1:PORT` albo `localhost:PORT` (ochrona przed DNS rebinding); jeśli żądanie ma `Origin`, też musi wskazywać jeden z tych adresów przez `http://`. Compose publikuje port tylko na `127.0.0.1` hosta.
- **Zapisy tylko z interfejsu**: zapis przez API interfejsu wymaga nagłówka `Origin` równego `http://<Host>`, treści `application/json` i braku nagłówka `Authorization`. Przeglądarka ustawia `Origin` przy zapisie ze strony aplikacji, więc obca strona nie wyśle zmiany w imieniu właściciela.
- Odczyty przeznaczone dla właściciela (np. eksport projektu, ustawienia projektu, stan dostępu agentów, rozmowy z asystentem) odrzucają żądania z tokenem.
- **MCP** (`POST /mcp`) wymaga `Authorization: Bearer <token-agenta>`; baza trzyma tylko skrót SHA-256 tokenu, a wyłączony token dostaje 401. Hooki sesji (`/api/hook/…`) wymagają zgodnego `Origin` i albo braku tokenu, albo ważnego tokenu agenta.

## Dlaczego

Tenetmap 0.x to aplikacja lokalna dla jednej osoby. Brak logowania upraszcza pracę właściciela, ale oznacza, że **dostęp do portu daje uprawnienia właściciela**. Dlatego portu nie wolno wystawiać w sieci, przez tunel ani przez odwrotne proxy. Interfejs ufa każdemu, kto ma dostęp do lokalnego portu, co plan rozwoju wymienia jako ryzyko.

## Skutki dla kodu i agentów

- Nowa trasa zapisu w API interfejsu przechodzi przez to samo sprawdzenie `Origin` i braku `Authorization`; trasa tylko dla właściciela odrzuca token.
- Agent działa wyłącznie przez MCP i swój token; narzędzia MCP nie zatwierdzają szkiców ani nie przyjmują wyników zadań.
- **Granica ochrony**: nagłówki `Host` i `Origin` chronią przed stronami w przeglądarce, ale lokalny proces (np. `curl`) ustawi je dowolnie. Agent z powłoką, który celowo obejdzie MCP, mógłby zatwierdzić własny szkic. Zatwierdzanie przez człowieka chroni przed pomyłkami agentów, nie przed agentem działającym wbrew poleceniom. Ryzyko ogranicza piaskownica bez sieci dla poleceń powłoki agenta (Codex `workspace-write` domyślnie wyłącza sieć, Claude Code ma tryb sandbox z listą dozwolonych adresów). Hooki i MCP uruchamia klient, nie polecenia agenta; po włączeniu piaskownicy `tenetmap doctor` sprawdza, czy nadal łączą się z mapą.
- Sprawdzenie `Host` porównuje port z portem serwera, więc przy publikacji pod innym portem hosta niż port serwera żądania z przeglądarki zostaną odrzucone (wniosek z kodu).

## Granice i wyjątki

- Procesy tego samego użytkownika mogą odczytać pliki tokenów, bazę i kopie eksportu.
- Treść mapy trafia do dostawców modeli, z których korzystają agenci; na mapie nie zapisuje się haseł ani kluczy.
- **Tryb zespołowy** (serwer dla wielu osób) wymaga logowania i TLS. Nie jest zbudowany: plan rozwoju zapowiada serwer zespołowy z logowaniem po pierwszych użytkownikach, a hostowany tryb zespołowy dla GitHuba z GitHub App i webhookami.

## W kodzie

- `internal/server/server.go:375` – `local`: dozwolone `Host` i `Origin` (pętla zwrotna, port serwera)
- `internal/server/server.go:387` – `owner`: żądanie bez nagłówka `Authorization`
- `internal/server/server.go:445` – zapis wymaga `owner(r)` i `Origin == http://<Host>`
- `internal/server/server.go:530` – `body`: wymagane `application/json` i limit rozmiaru
- `internal/server/server.go:552` – `mcp`: token Bearer dla `/mcp`
- `internal/server/server.go:599` – `get`: `ownerOnly` dla odczytów właściciela
- `internal/server/server.go:916` – `hook`: `Origin` i token albo jego brak
- `internal/server/server.go:192` – nagłówki CSP, `X-Frame-Options: DENY`, `nosniff`, `no-store`
- `compose.yaml:9` – port tylko na `127.0.0.1`
