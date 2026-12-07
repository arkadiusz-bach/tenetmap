---
id: z-jeden-szkic
title: "Jeden szkic obejmuje mapę i poddiagramy"
status: accepted
level: project
element: zg-zmiany
place: "Założenia projektu"
---

# Jeden szkic obejmuje mapę i poddiagramy

Cały zestaw zmian publikuje jedno zatwierdzenie konkretnej wersji.

## Co obowiązuje
- Przy ręcznej edycji jeden szkic obejmuje mapę główną i dowolną liczbę poddiagramów. Poddiagramy są węzłami tego samego dokumentu projektu, więc jedna lista operacji może zmieniać wszystkie poziomy naraz.
- W trakcie edycji można utworzyć rodzica, wejść do jego nowego poddiagramu, dodać w nim węzły i połączyć je strzałką. **Cofnij** wycofuje ostatnią edycję. Robocze zmiany przeglądarka trzyma w pamięci bieżącej karty (`sessionStorage`), także po odświeżeniu.
- **Przejrzyj zmiany** zapisuje szkic na serwerze i pokazuje cały zestaw różnic. Z recenzji można wrócić do pracy (**Kontynuuj edycję**) albo zatwierdzić wersję.
- Każda poprawka szkicu tworzy nową wersję. Zatwierdzenie dotyczy wersji wskazanej w recenzji: gdy istnieje nowsza wersja, gdy mapa zmieniła rewizję albo gdy ponowne zastosowanie operacji daje inne różnice niż pokazane, zatwierdzenie zostaje odrzucone i trzeba odświeżyć porównanie (akcja `rebase` tworzy nową wersję względem bieżącej mapy).
- Zatwierdzenie publikuje cały zestaw jako jedną rewizję mapy, w jednej transakcji, z jednym wpisem historii.

## Dlaczego
Zmiana w projekcie zwykle dotyka kilku poziomów naraz. Jedno zatwierdzenie konkretnej wersji daje pewność, że opublikowane zostało dokładnie to, co człowiek obejrzał, i że mapa nigdy nie stoi w połowie zmiany.

## Skutki dla kodu i agentów
- Agent wysyła przez `propose_map_change` pełną listę operacji (od 1 do 10000) względem `base_revision`. Poprawka to pełna nowa lista z `proposal_id` i `expected_version`, a nie dopisanie operacji.
- Gdy mapa zmieni się w międzyczasie, szkic odnosi się do starej rewizji; zatwierdzenie zwraca konflikt, dopóki szkic nie zostanie porównany z bieżącą mapą.
- Kod publikacji nie może dzielić szkicu na części ani zapisywać operacji po jednej.

## Granice i wyjątki
- Szkic dotyczy jednego projektu. Robocza kopia w przeglądarce jest osobna dla każdego projektu i przepada razem z kartą.
- Usunięcie węzła nadrzędnego obejmuje jego potomków, powiązane strzałki i przypięcia zadań; te skutki są widoczne w różnicach przed zatwierdzeniem.

## W kodzie
- `internal/store/proposals.go:217` – `checkVersion`, zatwierdza się tylko bieżącą wersję
- `internal/store/proposals.go:361` – `Decide`: rewizja, ponowne zastosowanie, porównanie różnic, jedna rewizja
- `internal/store/apply.go:364` – `Apply`, cały zestaw operacji naraz
- `src/useManualDraft.js:98` – `useManualDraft`, roboczy szkic w `sessionStorage`
- `src/app.jsx:1160` – `reviewManual`, wysłanie szkicu do recenzji
