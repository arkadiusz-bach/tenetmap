---
id: z-dziennik
title: "Praca nad zadaniem zostawia historię"
status: accepted
level: project
element: zg-zadania
place: "Założenia projektu"
---

# Praca nad zadaniem zostawia historię

Zmiany stanu zapisują się same, a agent dopisuje wpisy dziennika w trakcie pracy.

## Co obowiązuje
- Każda zmiana stanu zadania (utworzenie, podjęcie, zmiana stanu, wynik, przyjęcie, prośba o poprawki, edycja) sama zapisuje zdarzenie w historii projektu, z autorem i czasem.
- W trakcie pracy agent prowadzi dziennik przez `comment_task`: po każdym ważnym kroku dopisuje krótki wpis rodzaju `progress` (co zrobił), `finding` (co ustalił), `decision` (co wybrał i dlaczego) albo `summary` (stan prac, np. przed przerwą). W `minutes` podaje czas poświęcony na opisany krok (od 1 do 1440), a treść może pisać Markdownem.
- Właściciel dodaje własne komentarze w oknie zadania, w edytorze z paskiem formatowania, który zapisuje Markdown czytelny dla agentów. Komentarz może wołać uczestnika przez `@Nazwa`, a odpowiedź trafia do wątku przez `reply_to`.
- Oś czasu ze stanami, wpisami i czasem pracy widać w szczegółach zadania (**Historia i dziennik pracy**) oraz w zakładce **Zadania** elementu mapy, do którego zadanie jest przypięte.

## Dlaczego
Stan pracy jest przy zadaniu, a nie w sesji agenta. Zamknięty laptop niczego nie gubi, a nawet świeży agent bez pamięci poprzedniej sesji może ruszyć dalej z opisu, kryterium, dziennika i wyniku. Człowiek widzi, co agent zrobił, ustalił i zdecydował.

## Skutki dla kodu i agentów
- Zanim agent przerwie albo skończy turę, zostawia wpis, gdzie skończył i co dalej, z gałęzią i commitami.
- Komentarze właściciela i poprzednie wpisy agent czyta w historii zwracanej przez `get_task`.
- Kod, który zmienia zadanie, dopisuje zdarzenie przez `store.History`.

## Granice i wyjątki
- Komentować może każdy uczestnik projektu, nie tylko wykonawca.
- Dziennik nie zastępuje wyniku: zadanie przechodzi do recenzji tylko przez `record_result`.

## W kodzie
- `internal/store/tasks.go:578` – `CommentTask`, wpis dziennika
- `internal/store/proposals.go:349` – `History`, zapis zdarzenia
- `internal/store/common.go:32` – `TaskCommentKinds`
- `internal/team/tasks.go:1256` – `GetTask`, historia zadania dla agenta
- `src/TaskTimeline.jsx:196` – oś czasu zadania
- `src/app.jsx:2132` – historia zadań w zakładce elementu
