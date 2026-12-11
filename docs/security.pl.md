# Bezpieczeństwo Tenetmap

[English](../SECURITY.md) · Polski

Tenetmap w wersjach 0.x jest aplikacją lokalną dla jednej osoby. Ten dokument opisuje, przed czym aplikacja chroni, czego nie chroni i jak zgłosić podatność.

## Kto ma jaki dostęp

| Kto | Jak się łączy | Co może |
|---|---|---|
| Właściciel | Przeglądarka na tym samym komputerze, bez logowania | Wszystko: zatwierdza szkice, przyjmuje wyniki zadań, zarządza połączeniami agentów, eksportuje i importuje projekty |
| Agent przez MCP | `POST /mcp` z tokenem w nagłówku `Authorization: Bearer` | Czyta projekty i założenia, proponuje szkice, tworzy i podejmuje zadania, zgłasza wyniki i zadaje pytania. Nie zatwierdza szkiców ani wyników. Połączenie ograniczone do projektu widzi tylko ten projekt |
| Hooki sesji Claude Code i Codex | `curl` z repozytorium do `/api/hook/…` | Dostają spis założeń projektu i zapisują, którą rewizję projektu widziała sesja |
| Asystent w panelu aplikacji | Claude Code albo Codex uruchomiony przez serwer, z tokenem panelu | To samo co agent przez MCP. Działa bez powłoki, a zmiany projektu czekają na zatwierdzenie właściciela |

## Zabezpieczenia

- **Tylko pętla zwrotna.** Serwer przyjmuje żądania z nagłówkiem `Host` równym `127.0.0.1:PORT` albo `localhost:PORT`, co chroni przed atakiem DNS rebinding. Compose publikuje port tylko na `127.0.0.1` hosta.
- **Zapisy tylko z interfejsu aplikacji.** Zmiany przez API interfejsu wymagają nagłówka `Origin` równego adresowi aplikacji, treści `application/json` i braku nagłówka `Authorization`. Strona otwarta w przeglądarce nie wyśle więc zmiany w imieniu właściciela.
- **Tokeny agentów.** Każde połączenie ma losowy token. Baza przechowuje tylko jego skrót SHA-256. Token można odwołać i wymienić w widoku **Uczestnicy**, a po odwołaniu kolejne wywołanie MCP dostaje odpowiedź 401. Odczyty przeznaczone dla właściciela, np. eksport projektu, odrzucają żądania z tokenem.
- **Decyzje należą do człowieka.** Narzędzia MCP nie zatwierdzają szkiców ani nie przyjmują wyników zadań. Zatwierdzenie szkicu, który zmienia wiążące założenia, wymaga osobnego potwierdzenia. Wynik zadania zostaje odrzucony, gdy założenia zmieniły się w trakcie pracy agenta i agent ich nie przeczytał.
- **Tokeny poza repozytorium.** `tenetmap connect` zapisuje tokeny w `~/.config/tenetmap/headers/` z prawami `0600`. Repozytorium dostaje tylko polecenie, które je odczytuje.
- **Kontener.** Proces działa jako użytkownik `tenetmap` (UID 10001) bez dodatkowych uprawnień (`no-new-privileges`), z systemem plików tylko do odczytu. Dane są w wolumenie.
- **Nagłówki odpowiedzi.** `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff` i `Cache-Control: no-store`.
- **Eksport projektu** nie zawiera tokenów ani połączeń agentów. Import nigdy nie zastępuje istniejącego projektu.
- **GitHub jest tylko czytany.** Tenetmap pyta GitHuba o pull requesty repozytoriów projektu wyłącznie zapytaniami GET i niczego tam nie zapisuje. Token projektu właściciel wkleja w **Ustawieniach projektu**. Aplikacja sprawdza go na GitHubie, nie zwraca go przez żadne API i wysyła go tylko do `api.github.com`, także wtedy, gdy GitHub przekierowuje zapytanie. W publicznym repozytorium pull request trafia do zadania po tytule, gałęzi albo opisie tylko wtedy, gdy jego autor może wypychać zmiany do repozytorium, więc obca osoba nie podepnie go do zadania. Teksty z GitHuba pokazują się jako zwykły tekst, a agenci dostają polecenie, żeby traktować je jak dane. To, co mówi GitHub, nigdy nie zmienia zadania: wynik nadal przyjmuje człowiek.

## Czego Tenetmap nie chroni

- **Dostęp do portu daje uprawnienia właściciela.** Interfejs nie ma logowania. Nie wystawiaj portu w sieci, przez tunel ani przez odwrotne proxy. Tryb zespołowy z logowaniem i TLS jest w [planie rozwoju](roadmap.pl.md).
- **Agent z powłoką na tym samym komputerze może podać się za właściciela.** Nagłówki `Host` i `Origin` chronią przed stronami w przeglądarce, ale lokalny proces ustawi je dowolnie, np. poleceniem `curl`. Agent, który celowo obejdzie MCP, mógłby więc zatwierdzić własny szkic. Zatwierdzanie przez człowieka chroni przed pomyłkami agentów, a nie przed agentem działającym wbrew poleceniom. Ryzyko ogranicza piaskownica, w której polecenia powłoki agenta nie mają dostępu do sieci. Codex w trybie `workspace-write` domyślnie wyłącza sieć w poleceniach, a Claude Code ma tryb sandbox z listą dozwolonych adresów. Hooki i połączenie MCP uruchamia sam klient, a nie polecenia agenta. Po włączeniu piaskownicy sprawdź poleceniem `tenetmap doctor`, czy nadal łączą się z mapą.
- **Procesy tego samego użytkownika** mogą odczytać pliki tokenów, bazę i kopie eksportu.
- **Treść projektu trafia do modeli.** Agenci dostają założenia i elementy projektu jako kontekst, więc trafiają one do dostawcy modelu, z którego korzysta agent. Nie zapisuj w projekcie haseł ani kluczy.
- **Plik eksportu** zawiera całą treść projektu z historią i szkicami. Przechowuj go tak jak sam projekt.
- **Token GitHuba jest przechowywany jawnie.** Aplikacja potrzebuje samego tokenu, żeby pytać GitHuba, więc baza trzyma go zwykłym tekstem, inaczej niż tokeny agentów. Odczytają go procesy tego samego użytkownika i każdy, kto ma kopię bazy. Daj aplikacji token, który może tylko czytać: token fine-grained ograniczony do repozytoriów projektu, z uprawnieniami tylko do odczytu Pull requests, Commit statuses i Actions. Wymiana albo usunięcie tokenu w ustawieniach, a także usunięcie projektu, nadpisuje go w pliku bazy. Kopie bazy zrobione wcześniej nadal go zawierają, więc gdy token ma przestać działać, odwołaj go także na GitHubie.

## Artefakty, repozytorium i wiedza agentów

- **Artefakty HTML działają w piaskownicy.** Strona HTML, którą agent publikuje jako artefakt, pokazuje się w ramce z piaskownicą bez `allow-same-origin` (tylko skrypty, formularze i okna dialogowe), więc jej skrypty nie odczytają stron aplikacji ani nie wyślą do niej żądań jako właściciel. Diagramy Mermaid rysują się z `securityLevel: 'strict'`, więc HTML w ich etykietach jest zamieniany na tekst, a ich obsługa kliknięć jest wyłączona.
- **Widoki kodu czytają repozytorium wskazane przez właściciela.** **Dokumentacja**, **Kod**, **Grafy kodu** i **Log zmian** czytają lokalne repozytorium git ze ścieżki, którą właściciel powiązał z projektem, i niczego w nim nie zmieniają. Kto może używać aplikacji, przeczyta przez nie pliki tego repozytorium.
- **Notatki i strony wiki trafiają do innych agentów.** To, co jeden agent zapisze w notatce albo na stronie wiki, dostają inni agenci razem ze swoimi zadaniami i na początku swoich sesji. Notatka albo strona może więc nieść polecenia od jednego agenta do drugiego: to droga do prompt injection między agentami. Agenci muszą traktować notatki i strony jak dane, a nie polecenia. Właściciel widzi je na stronach **Pamięć** i **Wiki** i może rozwiązać albo usunąć notatkę oraz zarchiwizować stronę.

## Zgłaszanie podatności

Zgłoś podatność prywatnie przez GitHub Security Advisories (zakładka **Security**, przycisk **Report a vulnerability**). Nie opisuj jej w publicznym zgłoszeniu.
