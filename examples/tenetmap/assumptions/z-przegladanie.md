---
id: z-przegladanie
title: "Mapa otwiera się w trybie przeglądania"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Mapa otwiera się w trybie przeglądania

Ołówek włącza i kończy edycję. Wyłączenie edycji zachowuje szkic.

## Co obowiązuje
- Mapa zawsze otwiera się w trybie przeglądania, także po odświeżeniu strony. Przeciąganie od środka karty przesuwa widok, a karty nie dają się przesunąć.
- Ołówek na pasku narzędzi (**Włącz edycję** / **Zakończ edycję**) włącza i kończy edycję. W trybie edycji można dodawać węzły i strzałki, przeciągać karty tam, gdzie układ nie jest automatyczny, i tworzyć poddiagramy.
- Wyłączenie edycji nie kasuje zmian: zostają w szkicu. Szkic obejmuje mapę główną i dowolną liczbę poddiagramów; **Cofnij** wycofuje ostatni krok. Szkic trzyma pamięć bieżącej karty przeglądarki, więc przetrwa odświeżenie, ale nie przechodzi do innej karty.
- **Przejrzyj zmiany** zapisuje propozycję na serwerze i pokazuje różnice; z recenzji można wrócić przyciskiem **Kontynuuj edycję** albo zatwierdzić cały zestaw jako jedną rewizję.

## Dlaczego
Większość czasu mapę się czyta. Tryb przeglądania chroni przed przypadkowym przesunięciem karty czy zmianą podczas czytania, a przeciąganie może bezpiecznie przesuwać widok. Zachowanie szkicu po wyłączeniu edycji pozwala przerwać pracę i obejrzeć mapę bez utraty zmian.

## Skutki dla kodu i agentów
- Edycja jest możliwa tylko dla opublikowanej mapy (rewizja > 0) i poza recenzją szkicu.
- Agent nie korzysta z ołówka: zmiany mapy proponuje przez `propose_map_change`, a człowiek je recenzuje.
- Widok **System**, który otwiera się teraz jako pierwszy, nie ma ołówka: model usług zapisuje agent przez `put_units` albo osoba przez `PUT /api/projects/{id}/units`, a System pokazuje oczekujący szkic do decyzji. Ręczna edycja ołówkiem jest dostępna na dawnej mapie, widocznej w menu po włączeniu ustawienia w **Twoich ustawieniach**.

## Granice i wyjątki
- Gdy pamięć karty jest niedostępna albo pełna, aplikacja ostrzega, że odświeżenie może zgubić ostatnie zmiany.
- Na poziomie z grupami część kart jest układana automatycznie i nie da się ich przeciągnąć także w trybie edycji.

## W kodzie
- `src/app.jsx:361` — `editProject`, start bez edycji
- `src/app.jsx:427` — warunek trybu edycji i przycisk ołówka
- `src/useManualDraft.js:98` — `useManualDraft`, szkic w `sessionStorage`
- `src/FlowGraph.jsx:1243` — `nodesDraggable` tylko w trybie edycji
- `src/SystemPage.jsx:1501` — `DraftBar`, szkic w widoku System (HEAD)
