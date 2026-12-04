# Bezpieczeństwo Tenetmap

[English](../SECURITY.md) · Polski

Tenetmap w wersjach 0.x jest aplikacją lokalną dla jednej osoby. Ten dokument opisuje, przed czym aplikacja chroni, czego nie chroni i jak zgłosić podatność.

## Kto ma jaki dostęp

| Kto | Jak się łączy | Co może |
|---|---|---|
| Właściciel | Przeglądarka na tym samym komputerze, bez logowania | Wszystko: zatwierdza szkice, przyjmuje wyniki zadań, zarządza połączeniami agentów, eksportuje i importuje projekty |
| Agent przez MCP | `POST /mcp` z tokenem w nagłówku `Authorization: Bearer` | Czyta mapy i założenia, proponuje szkice, tworzy i podejmuje zadania, zgłasza wyniki i zadaje pytania. Nie zatwierdza szkiców ani wyników. Połączenie ograniczone do projektu widzi tylko ten projekt |
| Hooki sesji Claude Code i Codex | `curl` z repozytorium do `/api/hook/…` | Dostają spis założeń projektu i zapisują, którą rewizję mapy widziała sesja |
| Asystent w panelu aplikacji | Claude Code albo Codex uruchomiony przez serwer, z tokenem panelu | To samo co agent przez MCP. Działa bez powłoki, a zmiany mapy czekają na zatwierdzenie właściciela |
| Osoby z dostępem do repozytorium na GitHubie, gdy projekt jest z nim połączony | Komentarz w issue zadania | Ich komentarze trafiają do historii zadania, którą czytają agenci. Nie zmieniają mapy, założeń ani stanu zadań |

## Zabezpieczenia

- **Tylko pętla zwrotna.** Serwer przyjmuje żądania z nagłówkiem `Host` równym `127.0.0.1:PORT` albo `localhost:PORT`, co chroni przed atakiem DNS rebinding. Compose publikuje port tylko na `127.0.0.1` hosta.
- **Zapisy tylko z interfejsu aplikacji.** Zmiany przez API interfejsu wymagają nagłówka `Origin` równego adresowi aplikacji, treści `application/json` i braku nagłówka `Authorization`. Strona otwarta w przeglądarce nie wyśle więc zmiany w imieniu właściciela.
- **Tokeny agentów.** Każde połączenie ma losowy token. Baza przechowuje tylko jego skrót SHA-256. Token można odwołać i wymienić w widoku **Uczestnicy**, a po odwołaniu kolejne wywołanie MCP dostaje odpowiedź 401. Odczyty przeznaczone dla właściciela, np. eksport projektu, odrzucają żądania z tokenem.
- **Decyzje należą do człowieka.** Narzędzia MCP nie zatwierdzają szkiców ani nie przyjmują wyników zadań. Zatwierdzenie szkicu, który zmienia wiążące założenia, wymaga osobnego potwierdzenia. Wynik zadania zostaje odrzucony, gdy założenia zmieniły się w trakcie pracy agenta i agent ich nie przeczytał.
- **Tokeny poza repozytorium.** `tenetmap connect` zapisuje tokeny w `~/.config/tenetmap/headers/` z prawami `0600`. Repozytorium dostaje tylko polecenie, które je odczytuje.
- **Kontener.** Proces działa jako użytkownik `tenetmap` (UID 10001) bez dodatkowych uprawnień (`no-new-privileges`), z systemem plików tylko do odczytu. Dane są w wolumenie.
- **Nagłówki odpowiedzi.** `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff` i `Cache-Control: no-store`.
- **Eksport projektu** nie zawiera tokenów ani połączeń agentów. Import nigdy nie zastępuje istniejącego projektu.
- **Integracja z GitHubem** jest wyłączona, dopóki właściciel nie poda repozytorium i tokenu. Ustawia ją tylko interfejs właściciela. Token nie wraca w żadnej odpowiedzi API, nie trafia do dziennika serwera, do agentów ani do eksportu projektu, a odłączenie integracji usuwa go z bazy. Serwer wysyła token tylko pod adres API GitHuba i nie podąża za przekierowaniami. Publiczne repozytorium wymaga osobnej zgody. Commity kopii mapy mają adres noreply konta na GitHubie, nigdy jego adres e-mail. Do historii zadań trafiają tylko komentarze właściciela repozytorium, członków organizacji i współpracowników. Wzmianki `@login` w treści wysyłanej na GitHuba są unieszkodliwiane, żeby synchronizacja nikogo nie powiadamiała.

## Czego Tenetmap nie chroni

- **Dostęp do portu daje uprawnienia właściciela.** Interfejs nie ma logowania. Nie wystawiaj portu w sieci, przez tunel ani przez odwrotne proxy. Tryb zespołowy z logowaniem i TLS jest w [planie rozwoju](roadmap.pl.md).
- **Agent z powłoką na tym samym komputerze może podać się za właściciela.** Nagłówki `Host` i `Origin` chronią przed stronami w przeglądarce, ale lokalny proces ustawi je dowolnie, np. poleceniem `curl`. Agent, który celowo obejdzie MCP, mógłby więc zatwierdzić własny szkic. Zatwierdzanie przez człowieka chroni przed pomyłkami agentów, a nie przed agentem działającym wbrew poleceniom. Ryzyko ogranicza piaskownica, w której polecenia powłoki agenta nie mają dostępu do sieci. Codex w trybie `workspace-write` domyślnie wyłącza sieć w poleceniach, a Claude Code ma tryb sandbox z listą dozwolonych adresów. Hooki i połączenie MCP uruchamia sam klient, a nie polecenia agenta. Po włączeniu piaskownicy sprawdź poleceniem `tenetmap doctor`, czy nadal łączą się z mapą.
- **Procesy tego samego użytkownika** mogą odczytać pliki tokenów, bazę i kopie eksportu.
- **Treść mapy trafia do modeli.** Agenci dostają założenia i elementy mapy jako kontekst, więc trafiają one do dostawcy modelu, z którego korzysta agent. Nie zapisuj na mapie haseł ani kluczy.
- **Plik eksportu** zawiera całą treść projektu z historią i szkicami. Przechowuj go tak jak samą mapę.
- **Token GitHuba jest zapisany w bazie jawnym tekstem.** Odczyta go każdy, kto ma dostęp do wolumenu danych, pliku bazy albo jej kopii. Używaj tokenu fine-grained ograniczonego do jednego repozytorium, z uprawnieniami Issues i Contents, i odwołaj go na GitHubie, gdy baza mogła trafić w obce ręce.
- **Treść projektu trafia na GitHuba.** Po połączeniu zadania, dziennik pracy, mapa, założenia i pełny eksport projektu są w repozytorium i widzi je każdy, kto ma do niego dostęp. Odłączenie integracji niczego stamtąd nie usuwa.
- **Komentarze z GitHuba to tekst od innych osób.** Każdy, kto ma prawo zapisu w połączonym repozytorium, może napisać komentarz, który agent przeczyta w historii zadania. Dawaj dostęp do repozytorium tylko osobom, którym ufasz tak jak sobie przy pracy z agentami.

## Zgłaszanie podatności

Zgłoś podatność prywatnie przez GitHub Security Advisories (zakładka **Security**, przycisk **Report a vulnerability**). Nie opisuj jej w publicznym zgłoszeniu.
