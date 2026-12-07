---
id: z-odbior
title: "Wynik zadania odbiera człowiek"
status: accepted
level: project
element: zg-zadania
place: "Założenia projektu"
---

# Wynik zadania odbiera człowiek

Agent zgłasza wynik do recenzji, a człowiek wybiera Przyjmij wynik albo Poproś o poprawki.

## Co obowiązuje
- Wykonawca zgłasza wynik przez `record_result`, który ustawia stan „Do recenzji”. Wynik może zawierać `code` z `commits`, `pull_request` i `summary` (co robią zmiany i jakie testy przeszły); w oknie zadania widać to jako **Zmiany w kodzie**.
- Zadanie kończy człowiek. **Przyjmij wynik** ustawia stan „Zakończone” i zapisuje, kto i kiedy przyjął. **Poproś o poprawki** wymaga komentarza, przywraca stan „W toku” i przekazuje komentarz agentowi w `review_feedback`. Agent poprawia pracę i zgłasza nowy wynik z nowym `request_id`.
- To samo działa na tablicy: przeciągnięcie karty z „Do recenzji” na „Zakończone” przyjmuje wynik, a z powrotem na „W toku” prosi o poprawki.
- Decyzje w przeglądarce podpisuje imię właściciela z widoku **Uczestnicy**, a do tego czasu „Recenzent lokalny”. Każde połączenie agenta ma własny token, który można wyłączyć, i opcjonalnie dostęp do jednego projektu.

## Dlaczego
Agent może uznać pracę za skończoną, choć nie spełnia ona kryterium odbioru. O tym, czy praca jest skończona, decyduje człowiek.

## Skutki dla kodu i agentów
- Agent nie ustawi stanu `done` ani `review` przez `update_task`; wynik zgłasza tylko `record_result`. Po prośbie o poprawki czyta `review_feedback` w `get_task` i wysyła nowy wynik z nowym `request_id` (ten sam `request_id` z tym samym wynikiem zwraca już zapisany wynik).
- Recenzja agenta (`submit_review`, werdykt `ok`, `concerns` albo `blocking`) tylko doradza: wynik nadal odbiera człowiek.
- `create_task` z `reviewer` wskazuje osobę, która odbiera wynik; musi to być aktywna osoba z widoku **Uczestnicy**.

## Granice i wyjątki
- Scalony pull request na GitHubie nie zamyka zadania; Tenetmap tylko czyta GitHuba.
- Kod nie ogranicza decyzji do osoby z pola `reviewer`: decyzję zapisuje każde działanie z lokalnej przeglądarki, pod imieniem właściciela.
- Zakończone zadanie właściciel może ponownie otworzyć, przenosząc je na tablicy do innej kolumny.

## W kodzie
- `internal/store/tasks.go:776` – `RecordResult`, stan „Do recenzji”
- `internal/team/tasks.go:19` – `review`, przyjęcie albo poprawki z komentarzem
- `internal/team/tasks.go:74` – `ReviewTask`, decyzja właściciela
- `internal/store/tasks.go:509` – `update_task` odrzuca `review` i `done`
- `src/TaskPanel.jsx:449` – przyciski **Przyjmij wynik** i **Poproś o poprawki**
- `internal/team/members.go:217` – `OwnerName`, podpis decyzji
