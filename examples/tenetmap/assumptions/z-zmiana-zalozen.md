---
id: z-zmiana-zalozen
title: "Zmiana założenia nie przechodzi niezauważona"
status: accepted
level: project
element: zg-zmiany
place: "Założenia projektu"
---

# Zmiana założenia nie przechodzi niezauważona

Recenzja wyróżnia zmienione założenia, a ich zatwierdzenie wymaga osobnego potwierdzenia. Agent nie zgłosi też wyniku zadania, dopóki nie przeczyta założeń zmienionych w trakcie jego pracy.

## Co obowiązuje
- **Recenzja szkicu.** Każda wersja szkicu ma listę `rule_changes`: dodane, zmienione i usunięte założenia projektu oraz zmienione listy założeń kroków i strzałek. Panel recenzji pokazuje ją nad różnicami. Przycisk zatwierdzenia działa dopiero po zaznaczeniu potwierdzenia, a API `/api/decision` odrzuca `approve` bez `confirm_rules: true`.
- **Lista szkiców i historia.** Szkic zmieniający założenia ma znacznik „Założenia: N”. Zdarzenie zatwierdzenia w historii zapisuje, które założenia zmieniono.
- **Zadania.** `record_result` odrzuca wynik, gdy po podjęciu zadania zmieniły się założenia projektu albo założenia elementów, do których przypięto zadanie. Komunikat wymienia zmiany. Agent czyta je przez `get_rules`, sprawdza wynik i ponawia zgłoszenie z `rules_revision` równym bieżącej rewizji. Zadanie zapisuje tę rewizję. Gdy założenie zmieni się po podjęciu pracy, zadanie dostaje w interfejsie znacznik **Do ponownego sprawdzenia**, a `get_task` zwraca te zmiany w `rules_drift`.
- **Co jest zmianą założenia.** Zmiana nazwy, typu, opisu, treści założeń, statusu, następcy, uzasadnienia albo daty decyzji. Także wejście do zbioru założeń lub wyjście z niego, na przykład przez przeniesienie całej grupy. Przesunięcie karty, etykiety i przeniesienie w obrębie zbioru nie są zmianą.

## Dlaczego
Mapa jest źródłem prawdy dla założeń, więc zmiana założenia zmienia zachowanie wszystkich agentów. Taka zmiana nie może się ukryć wśród przesunięć kart, a praca zaczęta na starych założeniach nie może zostać oddana bez sprawdzenia.

## Skutki dla kodu i agentów
- Po odrzuceniu `record_result` agent czyta zmienione założenia (`get_rules` z `ids`), sprawdza wynik i wysyła go ponownie z `rules_revision`. Nie wolno obchodzić blokady samym podaniem rewizji bez przeczytania zmian.
- Hooki sesji pokazują agentowi zmienione założenia przed kolejnym poleceniem.
- Kod, który dodaje nowe pole wpływające na treść założenia, musi je dopisać do `RuleFields`, inaczej jego zmiana nie będzie wyróżniana.

## Granice i wyjątki
- Wyjątek w kodzie: MCP `put_units` z `approve: true` zatwierdza szkic modelu usług z potwierdzeniem ustawionym na stałe, bez akcji człowieka. Opis narzędzia mówi, że model nie zawiera wiążących założeń projektu (te zmienia się przez `propose_map_change`).
- Szkice zapisane przed śledzeniem założeń dostają `rule_changes` wyliczone w przybliżeniu z samych różnic.
- Blokada wyniku nie ocenia, czy wynik jest zgodny z założeniami; wymusza tylko, by agent je przeczytał.

## W kodzie
- `internal/store/rules.go:486` – `ruleImpact`, lista `rule_changes`
- `internal/store/rules.go:13` – `RuleFields`, pola będące zmianą założenia
- `internal/store/proposals.go:419` – odmowa `approve` bez `confirm_rules`
- `internal/store/tasks.go:776` – `RecordResult`, blokada wyniku przy zmienionych założeniach
- `internal/store/rules.go:611` – `ruleDrift`, zmiany od rewizji podjęcia
- `src/app.jsx:2228` – pole potwierdzenia i zablokowany przycisk zatwierdzenia
- `src/ProposalList.jsx:126` – znacznik „Założenia: N”
