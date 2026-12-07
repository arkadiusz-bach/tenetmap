---
id: z-odpowiedz
title: "Odpowiedź wiąże dopiero jako założenie"
status: accepted
level: project
element: zg-zmiany
place: "Założenia projektu"
---

# Odpowiedź wiąże dopiero jako założenie

Odpowiedź na pytanie agenta wiąże agentów po dopisaniu jej do mapy jako założenia i zatwierdzeniu szkicu.

## Co obowiązuje
- Gdy mapa i założenia nie rozstrzygają decyzji, agent nie zgaduje. `ask_owner` zapisuje pytanie przypięte do elementu mapy (`element_id`), zadania (`task_id`) albo obu. W `options` agent podaje rozważane odpowiedzi (najwyżej 6), a w `context` to, co już wie. Ponowienie z tym samym `request_id` zwraca to samo pytanie.
- Człowiek odpowiada w aplikacji (wybiera jedną z propozycji agenta albo wpisuje własną) albo zamyka pytanie bez odpowiedzi. Pytania widać w sekcji **Pytania do Ciebie** w widoku **Praca zespołu**, w zakładce **Zadania** inspektora i w oknie zadania.
- Agent odczytuje stan i odpowiedź przez `get_question` albo `list_questions` z `mine: true`, a pytania przy elemencie widzi też w `get_element_context`. Do tego czasu wykonuje pracę, która nie zależy od odpowiedzi.
- Odpowiedź wskazuje kierunek, ale nie jest założeniem. Wiąże agentów dopiero wtedy, gdy człowiek dopisze ją do mapy. Przycisk **Zapisz jako założenie** przygotowuje szkic, który dopisuje tekst do założeń elementu, do którego przypięto pytanie; założenie obowiązuje po zatwierdzeniu tego szkicu.

## Dlaczego
Odpowiedź w wątku dotyczy jednej sytuacji i jednego agenta. Żeby wiązała wszystkich, musi trafić do źródła prawdy, czyli na mapę, i przejść tę samą recenzję co każda zmiana założeń.

## Skutki dla kodu i agentów
- Agent traktuje odpowiedź jako wskazówkę do bieżącej pracy, a nie jako regułę dla innych zadań. Wiążące są tylko założenia z `get_rules` i z kontekstu elementu.
- Szkic z odpowiedzi to zwykły szkic z panelu (operacja `update` listy `assumptions` elementu); zmienia założenia elementu, więc jego zatwierdzenie wymaga potwierdzenia zmiany założeń. Pytanie zapamiętuje `draft_id`, a interfejs prowadzi do tego szkicu.

## Granice i wyjątki
- Zapisać jako założenie można tylko odpowiedź (stan `answered`) na pytanie przypięte do elementu, który jest na mapie. Pytanie przypięte wyłącznie do zadania nie ma tej opcji.
- Odpowiedź trafia do listy założeń elementu, a nie jako osobny węzeł założenia projektu. Założenie projektu trzeba dodać zwykłą edycją mapy.

## W kodzie
- `internal/team/questions.go:112` – `AskOwner`
- `internal/team/questions.go:251` – `AnswerQuestion`, odpowiedź albo zamknięcie
- `internal/team/questions.go:296` – `DraftRule`, szkic z odpowiedzi
- `internal/server/server.go:1100` – akcja `draft_rule` z przeglądarki
- `src/Questions.jsx:21` – `RuleFromAnswer`, przycisk **Zapisz jako założenie**
