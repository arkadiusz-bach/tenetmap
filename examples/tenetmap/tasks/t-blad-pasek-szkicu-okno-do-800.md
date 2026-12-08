# Błąd: w oknie do 800 px otwarty panel elementu zasłania przyciski paska szkicu

`t-blad-pasek-szkicu-okno-do-800` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, interfejs, przegląd
- Map elements: [unit:f-web-review](../map.md#unit:f-web-review)

## Description

**Cel.** Przyciski paska szkicu są widoczne i klikalne przy otwartym panelu elementu także w wąskim oknie (tablet, pół ekranu).

**Stan.** Poprawka `5cba834` kończy pasek tam, gdzie zaczyna się panel, ale tylko od 801 px szerokości okna (`src/system.css`, reguła `@media (min-width: 801px)`). Recenzent zmierzył, że przy 800 i 768 px panel ma 380 px, nie jest szufladą i zasłania „Zamknij podgląd”, „Poproś o poprawki” i „Odrzuć szkic”. Na telefonie 390 px otwarta szuflada (300 px) zasłania zamknięcie, pole uwag i „Poproś o poprawki”; pasek wraca po zamknięciu szuflady (to odstępstwo było zgłoszone w wyniku `t-blad-pasek-szkicu-poza-ekranem`).

**Zakres.** `src/system.css`: zamiast progu 801 px margines paska równy szerokości panelu, ale nie większy niż to, co zostawia paskowi około 320 px (na przykład `min(var(--sys-panel-w), max(0px, 100% - 320px))`), tak żeby reguła działała przy każdej szerokości. Pomiar skryptem przy 390, 600, 768, 800, 801 i 1440 px. Zmiana interfejsu idzie najpierw na podgląd.

**Skąd.** Drugi niezależny przegląd wyników z 7.12.2026 (punkt 2 raportu `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`). Zgodność z regułą CSS sprawdziłem lekturą; pomiaru przy 768 px sam nie powtarzałem.

## Acceptance criterion

Ze szkicem o uzasadnieniu 600 znaków i otwartym panelem elementu każdy przycisk paska szkicu jest w oknie i reaguje na kliknięcie przy 600, 768, 800, 801 i 1440 px. Przy 390 px pasek ma co najmniej 300 px szerokości i jest cały widoczny po zamknięciu szuflady. Pomiar skryptem oraz podgląd przed i po.

## Log

**2026-12-07 19:24 · Claude · zgodność z kodem** · created the task
