"""Builds units.json, a minimal System model of the project crease-android-start in the form of the test shop
(examples/sklep-testowy): C4 elements and three scenarios from the old model (old-units.json, the model by services
with threads and functions read from the preview on 2026-12-09). It is a placeholder: the owner decided that agents
describe the game anew over MCP (get_units_example, put_units), so it keeps only what people rely on: the service ids
with their assumptions, and scenarios for the old functions their tasks were pinned to.

usage: python3 build_units.py   (then check and send it, see ../README.md)
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OLD = json.load(open(os.path.join(HERE, 'old-units.json'), encoding='utf-8'))['units']
OLD_SVC = {s['id']: s for s in OLD['services']}


def svc(id, c4, d, parts=(), sys=None):
    old = OLD_SVC[id]
    # No procs: left out, they stay as the map has them, so the old views keep their threads until the switch.
    s = {'id': id, 'n': old['n'], 'k': old['k'], 'c4': c4, 'tech': old.get('tech', ''), 'd': d, 'as': old.get('as', [])}
    for key in ('as_meta', 'v', 'ref', 'sh', 'run'):
        if key in old:
            s[key] = old[key]
    if sys:
        s['sys'] = sys
    if parts:
        s['parts'] = list(parts)
    return s


def comp(id, n, d, file=None):
    p = {'id': id, 'n': n, 'k': 'comp', 'd': d}
    if file:
        p['file'] = file
    return p


def step(a, b, l, k='call', d='', **extra):
    s = {'a': a, 'b': b, 'l': l, 'k': k, 'd': d or l}
    s.update(extra)
    return s


G = 'gra'
services = [
    svc('gracz', 'person', 'Człowiek z telefonem z Androidem; ma co najmniej 13 lat.'),
    svc('android', 'ext', 'System telefonu i sklep Google Play: uruchamia grę, podaje kraj karty SIM i sieci, sygnał wieku.'),
    svc('google', 'ext', 'SDK zgody (UMP) i reklam (AdMob) w pakiecie z reklamami.'),
    svc('gra', 'cont', 'Gra na Androida w Unity 6: start, wiek gracza, konfiguracja z Workera, zgoda i reklamy, menu.',
        sys='crease', parts=[
            comp('start', 'Start', 'Ładuje dane i zapisy, przygotowuje ekrany i pokazuje ekran startowy z logo.',
                 'unity/Assets/Crease/Game'),
            comp('wiek', 'Wiek i dokumenty', 'Sprawdza zapisany wiek i akceptację dokumentów, pyta sklep o sygnał wieku.'),
            comp('konfiguracja', 'Konfiguracja', 'Kraj z telefonu i z IP, progi wieku i min_build z Workera.'),
            comp('reklamy', 'Zgoda i reklamy', 'Stan zgody w Google i start AdMob dla wieku i kraju.'),
            comp('menu', 'Menu', 'Pierwszy ekran po starcie: menu, wstęp albo przerwana sesja Wyzwań.'),
        ]),
    svc('worker', 'cont', 'Worker Cloudflare wydający konfigurację: kraj z IP, progi wieku, min_build, klucze reklam.',
        sys='crease'),
    svc('edytor', 'cont', 'Edytor Unity buduje pakiet .aab; strażnicy budowy pilnują, czego w pakiecie nie ma.',
        sys='crease'),
    svc('narzedzia', 'cont', 'Skrypty w Pythonie i Node: budowa prototypu, grafika i audyt dla gry na Androida.',
        sys='crease'),
    svc('web', 'cont', 'Prototyp gry w przeglądarce (dist/index.html), z którego przeniesiono logikę do Unity.',
        sys='crease'),
]

scenarios = [
    # replaces f-gra-start, f-gra-play, f-gra-access, f-gra-ads and w-start
    {'id': 'start', 'n': 'Uruchomienie gry', 'g': 'Gracz',
     'd': 'Od dotknięcia ikony do menu: ekran startowy, wiek gracza, konfiguracja i reklamy.', 'v': 'zal',
     # the fields of the old views, kept until the switch
     **{k: OLD['scenarios'][0][k] for k in ('lanes', 'm', 'execution', 'details') if k in OLD['scenarios'][0]},
     'steps': [
         step('gracz', 'android', 'Dotyka ikony gry'),
         step('android', G + '/start', 'Uruchamia proces gry', d='Android tworzy proces; silnik Unity rysuje obraz startowy.'),
         step(G + '/start', G + '/start', 'Dane, zapisy i ekrany', 'self'),
         step(G + '/start', 'gracz', 'Ekran startowy z logo', 'ret'),
         step(G + '/start', G + '/wiek', 'Sprawdź wiek i dokumenty'),
         step(G + '/wiek', 'android', 'Sygnał wieku ze sklepu (plan)'),
         step(G + '/start', G + '/konfiguracja', 'Kraj i konfiguracja', d='Zob. scenariusz Konfiguracja gry.'),
         step(G + '/start', G + '/reklamy', 'Zgoda i reklamy'),
         step(G + '/reklamy', 'google', 'Stan zgody, start AdMob'),
         step(G + '/start', G + '/menu', 'Otwórz menu'),
         step(G + '/menu', 'gracz', 'Menu', 'ret'),
         step(G + '/wiek', 'gracz', 'Blokada wieku', 'ret', 'Wiek poniżej progu kończy start blokadą.',
              err='Za młody gracz', after=5),
         step(G + '/konfiguracja', 'gracz', 'Zaktualizuj grę', 'ret', 'Numer kompilacji niższy niż min_build.',
              err='Stara wersja', after=7),
     ],
     'frames': [{'t': 'opt', 'c': 'pakiet z SDK reklam', 'a': 8, 'b': 9}]},
    # replaces f-gra-config and f-worker-config
    {'id': 'konfiguracja', 'n': 'Konfiguracja gry', 'g': 'Gracz',
     'd': 'Gra ustala kraj i pobiera progi wieku oraz min_build z Workera; bez sieci czeka na ekranie „Połącz się”.',
     'v': 'zal', 'steps': [
         step(G + '/konfiguracja', 'android', 'Kraj karty SIM i sieci'),
         step('android', G + '/konfiguracja', 'Kody krajów', 'ret'),
         step(G + '/konfiguracja', 'worker', 'GET /v1/config', http='GET /v1/config'),
         step('worker', 'worker', 'Kraj z IP', 'self', 'Cloudflare podaje kraj (w USA stan); nic nie zapisuje.'),
         step('worker', G + '/konfiguracja', 'country, country_rules, min_build', 'ret'),
         step(G + '/konfiguracja', G + '/konfiguracja', 'Kraj i wiek jeszcze raz', 'self'),
         step(G + '/konfiguracja', 'gracz', 'Ekran „Połącz się”', 'ret', 'Bez odpowiedzi w 10 s gra czeka na sieć.',
              err='Brak sieci', after=3),
     ],
     'frames': []},
    # replaces the build of the package (edytor), no old function
    {'id': 'budowa', 'n': 'Budowa pakietu do Google Play', 'g': 'Wydanie',
     'd': 'Edytor Unity buduje pakiet .aab; strażnicy przerywają budowę z AD_ID, Firebase albo statystykami.', 'v': 'zal',
     'steps': [
         step('edytor', 'edytor', 'Strażnicy budowy', 'self'),
         step('edytor', G + '/start', 'Pakiet .aab', 'async', 'Kompilacja gry bez AD_ID, Firebase i statystyk.'),
         step('edytor', 'edytor', 'Przerwij budowę', 'self', 'Pakiet z zakazanym SDK nie powstaje.', err='Zakazane SDK',
              after=1),
     ],
     'frames': []},
]

project = dict(OLD['project'])
project['n'] = 'Crease na Androidzie'
project['d'] = ('Gra logiczna origami na Androida. Ten model jest tymczasowy: agenci opiszą projekt od nowa przez MCP '
                '(get_units_example, put_units) w formie Sklepu testowego.')

units = {
    'format': 'units/1',
    'about': 'Crease na Androidzie: tymczasowy model C4 ze scenariuszami; do opisania od nowa przez agentów.',
    'project': project,
    'systems': [{'id': 'crease', 'n': 'Crease', 'd': 'Gra i to, co ją buduje i konfiguruje.'}],
    'services': services,
    'scenarios': scenarios,
}

if __name__ == '__main__':
    with open(os.path.join(HERE, 'units.json'), 'w', encoding='utf-8') as out:
        json.dump(units, out, ensure_ascii=False, indent=1)
        out.write('\n')
    print(len(services), 'services,', sum(len(s.get('parts', [])) for s in services), 'parts,', len(scenarios),
          'scenarios,', sum(len(s['steps']) for s in scenarios), 'steps')
