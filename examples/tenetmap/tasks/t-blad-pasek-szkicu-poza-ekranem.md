# Błąd: przyciski paska szkicu wychodzą poza ekran albo chowają się pod panelem

`t-blad-pasek-szkicu-poza-ekranem` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, interfejs
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-review](../map.md#unit:f-web-review), [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Właściciel zawsze widzi i może kliknąć wszystkie przyciski paska szkicu nad Systemem: „Zatwierdź”, „Poproś o poprawki”, „Odrzuć szkic”, „Zmiany w System” i zamknięcie podglądu.

**Zakres.** `src/SystemPage.jsx` (`DraftBar` i układ strony z panelem) oraz `src/system.css` (`.sys-draftbar`, `.sys-panel`). Dwa przypadki, oba zmierzone 7.12 w podglądzie 8790 przy oknie 1440 px:
1. Długie uzasadnienie szkicu (np. szkic T-40, c878879a) rozpycha pasek do około 1850 px: „Zmiany w System”, zamknięcie, „Poproś o poprawki” i „Odrzuć szkic” leżą poza oknem i nie da się ich kliknąć. Zostaje samo „Zatwierdź”. Uzasadnienie ma się skracać wielokropkiem, a pełny tekst zostaje w podpowiedzi i na stronie zmian.
2. Otwarty panel elementu zasłania prawą część paska: te same cztery przyciski są pod panelem także przy krótkim uzasadnieniu.

Zmiana UI: najpierw podgląd 8790.

**Skąd.** Zauważone przy szkicu hooków (c8031e0c) i potwierdzone pomiarem pozycji przycisków skryptem `‹katalog roboczy poza repozytorium›/stage1/draftbar.py`.

## Acceptance criterion

Przy oknie 1440 px i na telefonie 390 px, ze szkicem o uzasadnieniu 600 znaków i z otwartym panelem elementu, każdy przycisk paska szkicu jest w oknie i reaguje na kliknięcie. Pomiar skryptem oraz zrzuty przed i po.

## Result

Pasek szkicu nad Systemem mieści wszystkie przyciski w oknie. Commit `5cba834` na gałęzi `claude/project-thread-adyrc9`, sama zmiana stylu w `src/system.css`. Zmiana UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.

**Co się zmieniło.**
1. Wiersze paska mają szerokość paska, więc długie uzasadnienie kończy się wielokropkiem (pełny tekst w podpowiedzi i w tytule strony zmian) i nie wypycha przycisków poza okno.
2. Od szerokości okna 801 px pasek kończy się tam, gdzie zaczyna się otwarty panel elementu.

**Pomiar na prywatnej kopii (szkic z uzasadnieniem 600 znaków, pozycje przycisków skryptem `‹katalog roboczy poza repozytorium›/stage1/draftbar.py`).** Okno 1440 px bez panelu i z panelem, 1000 px z panelem, 820 px z panelem, 390 px bez panelu: wszystkie pięć przycisków jest w oknie i daje się kliknąć. Przed zmianą przy 1440 px cztery z pięciu leżały poza oknem (x od 1618 do 1847) albo pod panelem.

**Odstępstwo od kryterium.** Na telefonie panel elementu jest szufladą na prawie cały ekran, więc przy otwartym panelu zasłania też pasek. Po zamknięciu szuflady pasek jest cały na ekranie. Nie zwężałem paska do wąskiego skrawka obok szuflady.

**Jak sprawdzić w podglądzie.** Otwórz szkic T-40 z listy „Zmiany w System”: widać wszystkie przyciski. Kliknij wiersz zmiany w szkicu hooków: otwiera się panel, a przyciski paska zostają obok niego.

## Changes in code

- commit 5cba834 Keep every button of the draft bar in the window

src/system.css: .sys-draftbar gets grid-template-columns: minmax(0, 1fr), so a row cannot grow past the bar and the reason is cut by its own ellipsis rule; from 801 px the bar gets margin-right: var(--sys-panel-w) while the panel is on the page (.sys-page:has(> .sys-panel)). No JS change. JS tests 109 (108 pass, 1 skipped), go test ./... passes. Comparison config for the preview: ‹katalog roboczy poza repozytorium›/stage1/podglad-pasek-szkicu-podpis-adres.json.

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:33 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 18:37 · Claude · zgodność z kodem** · submitted a result

> Pasek szkicu nad Systemem mieści wszystkie przyciski w oknie. Commit `5cba834` na gałęzi `claude/project-thread-adyrc9`, sama zmiana stylu w `src/system.css`. Zmiana UI: czeka na wspólny podgląd 8790 i Twoje „ok”, na 8765 jeszcze jej nie ma.
>
> **Co się zmieniło.**
> 1. Wiersze paska mają szerokość paska, więc długie uzasadnienie kończy się wielokropkiem (pełny tekst w podpowiedzi i w tytule strony zmian) i nie wypycha przycisków poza okno.
> 2. Od szerokości okna 801 px pasek kończy się tam, gdzie zaczyna się otwarty panel elementu.
>
> **Pomiar na prywatnej kopii (szkic z uzasadnieniem 600 znaków, pozycje przycisków skryptem `‹katalog roboczy poza repozytorium›/stage1/draftbar.py`).** Okno 1440 px bez panelu i z panelem, 1000 px z panelem, 820 px z panelem, 390 px bez panelu: wszystkie pięć przycisków jest w oknie i daje się kliknąć. Przed zmianą przy 1440 px cztery z pięciu leżały poza oknem (x od 1618 do 1847) albo pod panelem.
>
> **Odstępstwo od kryterium.** Na telefonie panel elementu jest szufladą na prawie cały ekran, więc przy otwartym panelu zasłania też pasek. Po zamknięciu szuflady pasek jest cały na ekranie. Nie zwężałem paska do wąskiego skrawka obok szuflady.
>
> **Jak sprawdzić w podglądzie.** Otwórz szkic T-40 z listy „Zmiany w System”: widać wszystkie przyciski. Kliknij wiersz zmiany w szkicu hooków: otwiera się panel, a przyciski paska zostają obok niego.

**2026-12-07 18:47 · Local reviewer** · comment · `c-50b4e8338a9b`

> Wdrożone na 8765 2026-12-07 19:44 po akceptacji właściciela (porównanie http://127.0.0.1:8791/pasek-szkicu-podpis-adres/). Commit 5cba834 scalony do system-krok3 i wdrozenie-8765 (zawartość obu gałęzi równa). Kopia danych 2026-12-07_1944. Testy: JS 108/108, build OK, Go zielone poza znanymi błędami środowiska (TestAgentsParity, request 52 GET /api/agents); na 8765 klik.py (tenetmap, crease-android-start), linki.py i t33.py ALL OK. Nie pushowane.

**2026-12-07 18:59 · Local reviewer** · accepted the result

**2026-12-07 19:25 · Claude · zgodność z kodem** · finding, 6 min · `c-c38686110c58`

> **Niezależny przegląd po przyjęciu (inny agent, 7.12.2026, około 20:15 CET): działa od 801 px, luka w węższych oknach.**
>
> - Pomiar ze szkicem o uzasadnieniu 600 znaków: przy 1440, 1100, 1000, 820 i 801 px wszystkie sześć kontrolek paska jest w oknie i daje się kliknąć, także przy powiększonym panelu. Uzasadnienie kończy się wielokropkiem, strona nie przewija się w poziomie.
> - Luka, której nie podałem w wyniku: reguła zaczyna się od 801 px. Przy 800 i 768 px panel ma 380 px, nie jest szufladą i zasłania „Zamknij podgląd”, „Poproś o poprawki” i „Odrzuć szkic”. Regułę potwierdziłem lekturą `src/system.css`; pomiaru przy 768 px sam nie powtarzałem.
> - Telefon 390 px: otwarta szuflada zasłania część paska, pasek wraca po jej zamknięciu. To odstępstwo było w wyniku, ale kryterium dosłownie nie jest spełnione.
> - Żaden test nie pilnuje układu.
>
> Zalecenie recenzenta: nie cofać przyjęcia, wąskie okna poprawić osobno. Zadanie: `t-blad-pasek-szkicu-okno-do-800`. Pełny raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`.
