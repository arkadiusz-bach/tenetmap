"""Builds units.json, the System model of Tenetmap itself in the form of the test shop (examples/sklep-testowy): C4
from the context to the components and the code, and scenarios as sequences of steps, with the logic of three of
them in the code.

It is written from the code of this repository (internal/, cmd/, src/, Dockerfile, compose*.yaml) and from the old
model by services (old-units.json: services with processes and threads, functions with steps, exchanges and
scenarios with m), which it replaces scenario by scenario: the comment above each scenario names the old functions
and scenarios it replaces, so their tasks can move to it (README.md has the whole table).

What the model leaves out on purpose:
- functions, sync, exchanges, participants and features: put_units keeps them as the map has them;
- procs of the services: a list left out stays, so the old threads keep their functions until the switch;
- x, y, w and h: the scenario map lays everything out by itself.

The line numbers are not typed in: each line of code is found in the source by a piece of its text (loc), so the
code level and the logic say the real lines of the checkout the script runs in, and a piece that is gone stops the
script instead of leaving a wrong line in the model.

usage: python3 build_units.py   (then check it, see README.md)
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, '..', '..', '..'))
OUT = os.path.join(HERE, 'units.json')
OLD = json.load(open(os.path.join(HERE, 'old-units.json'), encoding='utf-8'))['units']
OLD_SVC = {s['id']: s for s in OLD['services']}
OLD_SC = {s['id']: s for s in OLD['scenarios']}

# --- the source: lines found by a piece of their text -------------------------------------------------------------

_files = {}


def _lines(path):
    if path not in _files:
        with open(os.path.join(ROOT, path), encoding='utf-8') as f:
            _files[path] = f.read().split('\n')
    return _files[path]


def loc(path, piece, after=None):
    """The number and the text of the first line of path holding piece, after the line holding after (if given)."""
    lines = _lines(path)
    start = 0
    if after:
        start = next((i for i, line in enumerate(lines) if after in line), None)
        if start is None:
            raise SystemExit(f'{path}: no line holds {after!r}')
    for i in range(start, len(lines)):
        if piece in lines[i]:
            return i + 1, lines[i].strip()
    raise SystemExit(f'{path}: no line holds {piece!r}' + (f' after {after!r}' if after else ''))


def line(path, piece, after=None):
    return loc(path, piece, after)[0]


# --- the elements (as in examples/sklep-testowy/build_units.py) -----------------------------------------------------

KEEP = ('as_meta', 'v', 'ref', 'sh', 'run', 'unit', 'where', 'code', 'tests', 'data')


def svc(id, c4, d, k=None, tech=None, sys=None, parts=()):
    # The name, the kind, the technology and the assumptions (as, as_meta) come from the old model as they are: tasks
    # and assumptions are pinned to these services. No procs: left out, they stay as the map has them.
    old = OLD_SVC[id]
    s = {'id': id, 'n': old['n'], 'k': k or old['k'], 'c4': c4, 'tech': tech or old.get('tech', ''), 'd': d,
         'as': old.get('as', [])}
    for key in KEEP:
        if key in old:
            s[key] = old[key]
    if sys:
        s['sys'] = sys
    if parts:
        s['parts'] = list(parts)
    return s


def comp(id, n, d, file=None, api=None, test=None, code=(), links=()):
    p = {'id': id, 'n': n, 'k': 'comp', 'd': d}
    if code:
        p['code'] = list(code)
    if links:
        p['links'] = [{'a': a, 'b': b, 'k': k} for a, b, k in links]
    if file:
        p['file'] = file
    if api:
        p['api'] = api
    if test:
        p['test'] = test
    return p


def table(id, d, file, sql, cols=()):
    t = {'id': id, 'n': id, 'k': 'table', 'd': d, 'sql': sql, 'file': file}
    if cols:
        t['cols'] = list(cols)
    return t


def col(n, t, pk=False, fk=None):
    c = {'n': n, 't': t}
    if pk:
        c['pk'] = True
    if fk:
        c['fk'] = fk
    return c


# The code level: classes (class), functions (func) and their methods (m), each at the line that declares it.
def code(id, k, d, file, decl, m=()):
    c = {'id': id, 'n': id, 'k': k, 'd': d, 'file': file, 'line': line(file, decl)}
    if m:
        c['m'] = [{'n': n, 'sig': sig, 'line': line(file, piece)} for n, sig, piece in m]
    return c


def func(id, d, file, sig, decl=None):
    # A function is code with one method of its own name, so a step and the logic can name it as id or id.id.
    decl = decl or 'func ' + id + '('
    return code(id, 'func', d, file, decl, m=[(id, sig, decl)])


SERVER = 'internal/server/server.go'
MCP = 'internal/mcp/mcp.go'
PROPOSALS = 'internal/store/proposals.go'
SYSTEM = 'internal/store/system.go'
STYLE = 'internal/store/unitstyle.go'
TASKS = 'internal/store/tasks.go'
DB = 'internal/store/db.go'
PROJECT = 'internal/store/project.go'
MEMBERS = 'internal/team/members.go'


def meth(name, sig):
    return (name, sig, 'func (s *Server) ' + name + '(')


services = [
    svc('owner', 'person', 'Właściciel projektu przy mapie w przeglądarce: rozdziela pracę, odbiera wyniki, zatwierdza '
        'szkice i założenia. Uruchamia serwer i polecenie tenetmap.'),
    svc('agent', 'ext', 'Claude Code i Codex w repozytoriach osób: dostają założenia przez hooki sesji, pracują '
        'przez MCP (/mcp) z tokenem swojego połączenia.'),
    svc('git', 'ext', 'Repozytorium git na komputerze użytkownika: pliki połączenia (hooki, .mcp.json), eksport do '
        'docs/ i kod, który indeksuje Atlas.'),
    svc('gh', 'ext', 'GitHub REST API: pull requesty, CI i recenzje przy zadaniach; tylko odczyt, z tokenem projektu '
        'albo bez niego.'),
    svc('ai', 'ext', 'Programy claude i codex uruchamiane przez serwer jako procesy potomne panelu asystenta (obraz '
        'z agentami); łączą się z /mcp tokenem panelu.'),
    svc('srv', 'cont', 'Jeden proces Go: aplikacja i jej API, punkt MCP dla agentów, hooki sesji, pętla GitHuba i '
        'rozmowy asystenta. Dane w SQLite w wolumenie /data.', sys='tenetmap', parts=[
            comp('main', 'tenetmap-server', 'Start: flagi i katalog danych, Init serwera, pętle w tle, nasłuch i '
                 'zamknięcie po sygnale.', 'cmd/tenetmap-server/main.go', code=[
                     func('main', 'Program serwera: health, backup albo serwer.', 'cmd/tenetmap-server/main.go',
                          'main()')]),
            comp('http', 'Server (router)', 'net/http bez frameworka: przyjmuje tylko lokalne żądania (Host i '
                 'Origin), kieruje /mcp, /api/*, hooki i pliki aplikacji.', SERVER, api='/api/*, /mcp, /api/hook/*',
                 test='internal/server/parity_test.go', code=[
                     code('Server', 'class', 'Serwer HTTP: trasy, właściciel (bez Authorization) i agenci (token).',
                          SERVER, 'type Server struct', m=[
                              meth('Init', 'Init(ctx) error'),
                              meth('ServeHTTP', 'ServeHTTP(w, r)'),
                              meth('local', 'local(ctx, r)'),
                              meth('route', 'route(ctx, r, post) (*answer, error)'),
                              meth('units', 'units(ctx, r, project, q) (*answer, error)'),
                              meth('mcp', 'mcp(ctx, r, post) (*answer, error)'),
                              meth('state', 'state(ctx, r, q) (*answer, error)'),
                              meth('hook', 'hook(ctx, r, path, q, d) (*answer, error)'),
                              meth('post', 'post(ctx, path, q, d) (*answer, error)'),
                              meth('task', 'task(ctx, d) (any, error)')]),
                 ]),
            comp('static', 'Pliki aplikacji', 'Serwuje web/ (app.js, style, locales) z ETag i gzip, oraz /install.sh.',
                 'internal/server/static.go'),
            comp('mcp', 'Punkt MCP', 'JSON-RPC 2025 i 2026-07-28: lista narzędzi, sprawdzenie argumentów, '
                 'wywołanie narzędzia jako agent połączenia.', MCP, api='POST /mcp', test='internal/mcp/tasks_test.go', code=[
                     func('HandleHTTP', 'Wersja protokołu z nagłówka i jedna wiadomość JSON-RPC.', MCP,
                          'HandleHTTP(ctx, message, headers, actor, baseURL, scope) (int, py.Dict, error)'),
                     func('callTool', 'Jedno narzędzie: get_rules, claim_task, propose_map_change, put_units…', MCP,
                          'callTool(ctx, name, a, actor, baseURL, scope) (any, error)'),
                 ], links=[('HandleHTTP', 'callTool', 'calls')]),
            comp('team', 'Członkowie i zadania właściciela', 'Połączenia agentów z tokenami (SHA-256), tablica '
                 'właściciela, komentarze, odbiór wyników, pytania.', 'internal/team/members.go', code=[
                     func('Authenticate', 'Aktywne połączenie agenta dla tokenu, albo nic.', MEMBERS,
                          'Authenticate(ctx, token) (py.Dict, error)'),
                     func('ReviewTask', 'Decyzja właściciela o wyniku: accept albo request_changes.',
                          'internal/team/tasks.go', 'ReviewTask(ctx, projectID, taskID, actor, decision, feedback, '
                          'expectedUpdatedAt) (py.Dict, error)'),
                 ]),
            comp('hooks', 'Hooki sesji', 'SessionStart, UserPromptSubmit i Stop agentów: spis założeń, zmiana '
                 'rewizji, pasujące założenia i to, co czeka.', 'internal/hooks/hooks.go',
                 api='POST /api/hook/session-start, /prompt, /stop'),
            comp('zalozenia', 'Założenia', 'Spis wiążących założeń z rewizją (get_rules) i dopasowanie opisu zmiany '
                 '(check_change).', 'internal/store/rules.go'),
            comp('szkice', 'Szkice mapy', 'Każda zmiana mapy jako szkic z wersjami; zatwierdza człowiek, mapa '
                 'dostaje nową rewizję.', PROPOSALS, test='internal/store/proposals_test.go', code=[
                     func('Propose', 'Szkic albo jego nowa wersja na rewizji bazowej.', PROPOSALS,
                          'Propose(ctx, projectID, baseRevision, operations, author, reason, opts) (py.Dict, error)'),
                     func('applyWithImpact', 'Operacje na kopii mapy: zmiany i zmiany założeń.', PROPOSALS,
                          'applyWithImpact(ctx, data, operations) ([]any, []any, error)'),
                     func('storeVersion', 'Zapis wersji szkicu i jego stanu pending.', PROPOSALS,
                          'storeVersion(tx, item) (py.Dict, error)'),
                     func('Decide', 'Decyzja recenzenta: approve, reject, request_changes albo rebase.', PROPOSALS,
                          'Decide(ctx, id, version, action, reviewer, feedback, confirmRules) (py.Dict, error)'),
                 ], links=[('Propose', 'applyWithImpact', 'calls'), ('Propose', 'storeVersion', 'calls')]),
            comp('model', 'Model Systemu', 'Model według usług w mapie: odczyt, sprawdzenie (check_only), zapis '
                 'jako szkic, zmiany pojedynczych elementów i reguły diagramów.', SYSTEM,
                 test='internal/store/unitstyle_test.go', code=[
                     func('ProposeUnits', 'Cały model jako szkic mapy (put_units).', SYSTEM,
                          'ProposeUnits(ctx, projectID, units, actor, reason, expected, approve) (py.Dict, error)'),
                     func('CheckUnits', 'Sprawdzenie modelu bez zapisu (check_only).', STYLE,
                          'CheckUnits(ctx, projectID, units) (py.Dict, error)'),
                     func('CheckUnitStyle', 'Reguły diagramów Systemu: błędy i ostrzeżenia ze ścieżką pola.', STYLE,
                          'CheckUnitStyle(ctx, units) (errs, warns []any)'),
                     func('keepMissingParts', 'Części, których piszący nie wysłał, zostają jak w mapie.',
                          'internal/store/unitchecks.go', 'keepMissingParts(ctx, units, data) (py.Dict, []any, error)'),
                     func('UnitsToElements', 'Model na węzły i krawędzie mapy.', SYSTEM,
                          'UnitsToElements(ctx, units) ([]py.Dict, []py.Dict, error)'),
                     func('systemOperations', 'Operacje, które zmieniają System mapy w model.', SYSTEM,
                          'systemOperations(data, nodes, edges) []any'),
                     func('ProposeUnitChange', 'Zmiana pojedynczych elementów po adresach (propose_unit_change).',
                          'internal/store/unitchange.go', 'ProposeUnitChange(ctx, projectID, actor, c) (py.Dict, error)'),
                 ], links=[('ProposeUnits', 'keepMissingParts', 'calls'), ('ProposeUnits', 'CheckUnitStyle', 'calls'),
                           ('ProposeUnits', 'UnitsToElements', 'calls'), ('ProposeUnits', 'systemOperations', 'calls'),
                           ('CheckUnits', 'keepMissingParts', 'calls'), ('CheckUnits', 'CheckUnitStyle', 'calls')]),
            comp('zadania', 'Zadania agentów', 'Podjęcie zadania, postęp, wynik do recenzji; agent nie nadaje '
                 '„Zakończone”.', TASKS, test='internal/mcp/tasks_test.go', code=[
                     func('ClaimTask', 'Agent zostaje wykonawcą i zaczyna zadanie.', TASKS,
                          'ClaimTask(ctx, projectID, taskID, actor) (py.Dict, error)'),
                     func('Prerequisites', 'Zadania, od których zależy, muszą być zamknięte.', TASKS,
                          'Prerequisites(ctx, data, task) error'),
                     func('RecordResult', 'Wynik wykonawcy do recenzji, gdy założenia się nie zmieniły.', TASKS,
                          'RecordResult(ctx, projectID, taskID, actor, result, requestID, rulesRevision, code) '
                          '(py.Dict, error)'),
                 ], links=[('ClaimTask', 'Prerequisites', 'calls'), ('RecordResult', 'Prerequisites', 'calls')]),
            comp('baza', 'Dostęp do bazy', 'SQLite (modernc.org/sqlite) w WAL: transakcje zapisu BEGIN IMMEDIATE, '
                 'dokument projektu w JSON, generacja, na którą czekają widoki.', DB, code=[
                     func('Transaction', 'Transakcja; zapis, który coś zmienił, podbija generację.', DB,
                          'Transaction(ctx, write, fn) error'),
                     func('Project', 'Dokument projektu z tabeli projects.', PROJECT, 'Project(tx, key) (py.Dict, error)'),
                     func('Save', 'Zapis dokumentu projektu.', DB, 'Save(tx, data) error'),
                     func('UISnapshot', 'Jedna generacja stanu dla przeglądarki.', PROJECT,
                          'UISnapshot(ctx, projectID, since, hasSince) (py.Dict, error)'),
                 ]),
            comp('inbox', 'Skrzynki', 'Co czeka na właściciela (Czeka na mnie) i na agenta (get_inbox, hooki).',
                 'internal/inbox/inbox.go'),
            comp('review', 'Recenzje agentów', 'Kolejka recenzji, brief i werdykt recenzenta-agenta (submit_review).',
                 'internal/review/review.go'),
            comp('pulls', 'GitHub', 'Pętla w tle co 60 s: PR, CI i recenzje repozytoriów projektu przy zadaniach; '
                 'tylko odczyt.', 'internal/pulls/views.go', api='GET/POST /api/github'),
            comp('agents', 'Asystent i dostęp agentów', 'Rozmowy panelu z claude i codex jako procesami potomnymi, '
                 'logowanie Codex, historia i koszt uruchomień.', 'internal/agents/assistant.go',
                 api='/api/assistant, /api/agents/login'),
            comp('atlas', 'Atlas', 'Indeks kodu z git (symbole, wywołania), strony wiki z wersjami, wiedza i notatki '
                 'agentów; osobny plik atlas.sqlite3.', 'internal/atlas/store.go', api='/api/atlas/*'),
            comp('transfer', 'Eksport i import', 'Projekt ze szkicami i historią do JSON, Markdown z project.json do '
                 'repozytorium, import z pliku.', 'internal/transfer/transfer.go', api='/api/project/export*, /import'),
            comp('settings', 'Ustawienia projektu', 'Lista repozytoriów projektu z celem i gałęzią.',
                 'internal/settings/settings.go', api='/api/project/settings'),
        ]),
    svc('web', 'cont', 'Aplikacja React w karcie przeglądarki właściciela, z plików, które serwuje serwer; nie dostaje '
        'zdarzeń, odpytuje /api/state co 2,3 s.', sys='tenetmap', parts=[
            comp('app', 'App', 'Powłoka aplikacji: projekt z adresu, odpytywanie stanu, strony, menu i modalne okna.',
                 'src/app.jsx', test='tests/address.test.mjs'),
            comp('system', 'Strona System', 'Usługi, wątki, funkcje i kroki; propozycje (szkice) i pasek szkicu z '
                 'decyzją.', 'src/SystemPage.jsx'),
            comp('scenariusze', 'Mapa scenariuszy', 'C4 od kontekstu do kodu, sekwencja i logika scenariusza.',
                 'src/ScenarioMapPage.jsx', test='tests/scenarioMap.test.mjs'),
            comp('tablica', 'Tablica zadań', 'Kolumny, kolejność, lista, filtry; dodawanie i przesuwanie zadań.',
                 'src/TaskBoard.jsx'),
            comp('panel-zadania', 'Okno zadania', 'Opis, kryterium, komentarze, wynik i jego odbiór.',
                 'src/TaskPanel.jsx'),
            comp('skrzynka', 'Czeka na mnie', 'Wyniki do odbioru, szkice, pytania i wzmianki.', 'src/InboxPage.jsx'),
            comp('wiki', 'Wiki', 'Strony wiedzy projektu: spis, czytanie, edycja z historią.',
                 'src/knowledge/WikiPage.jsx'),
            comp('asystent', 'Panel asystenta', 'Prośba do Claude albo Codex o zmianę zakresu mapy, postęp na żywo.',
                 'src/AgentPanel.jsx'),
            comp('dostep', 'Dostęp agentów', 'Programy i logowania claude i codex na serwerze, logowanie Codex '
                 'kodem urządzenia.', 'src/AgentAccess.jsx'),
            comp('ustawienia', 'Ustawienia projektu', 'Repozytoria projektu i dostęp do GitHuba.',
                 'src/ProjectSettings.jsx'),
        ]),
    svc('db', 'cont', 'SQLite w wolumenie danych (/data, poza kontenerem .local/): map.sqlite3 z mapą, szkicami, '
        'członkami i sesjami hooków oraz atlas.sqlite3 z indeksem kodu i wiki.', k='baza',
        tech='SQLite (modernc.org/sqlite), WAL', sys='tenetmap', parts=[
            table('projects', 'Dokument projektu w JSON: węzły i krawędzie mapy (z Systemem), zadania, historia, '
                  'rewizja.', DB, 'id PRIMARY KEY, name, revision, body', cols=[
                      col('id', 'TEXT', pk=True), col('name', 'TEXT'), col('revision', 'INTEGER'), col('body', 'TEXT')]),
            table('generation', 'Jeden licznik: podbija go każdy zapis, który coś zmienił; aplikacja pyta o niego.',
                  DB, 'id PRIMARY KEY, value', cols=[col('id', 'INTEGER', pk=True), col('value', 'INTEGER')]),
            table('proposals', 'Szkice: bieżąca wersja i stan (pending, approved, rejected, changes_requested).', DB,
                  'id PRIMARY KEY, project_id, version, status, feedback, updated', cols=[
                      col('id', 'TEXT', pk=True), col('project_id', 'TEXT', fk='projects.id'), col('version', 'INTEGER'),
                      col('status', 'TEXT'), col('feedback', 'TEXT'), col('updated', 'TEXT')]),
            table('versions', 'Każda wersja szkicu z operacjami i różnicą (JSON).', DB,
                  'proposal_id, number, body, PRIMARY KEY(proposal_id, number)', cols=[
                      col('proposal_id', 'TEXT', pk=True, fk='proposals.id'), col('number', 'INTEGER', pk=True),
                      col('body', 'TEXT')]),
            table('decisions', 'Decyzje recenzentów o wersjach szkiców, z rewizją mapy po zatwierdzeniu.', DB,
                  'proposal_id, number, action, reviewer, feedback, at, revision', cols=[
                      col('proposal_id', 'TEXT', fk='proposals.id'), col('number', 'INTEGER'), col('action', 'TEXT'),
                      col('reviewer', 'TEXT'), col('feedback', 'TEXT'), col('at', 'TEXT'), col('revision', 'INTEGER')]),
            table('results', 'Wyniki agentów po request_id: powtórzone zgłoszenie nic nie zmienia.', DB,
                  'project_id, actor, request_id, task_id, result, PRIMARY KEY(project_id, actor, request_id)', cols=[
                      col('project_id', 'TEXT', pk=True), col('actor', 'TEXT', pk=True), col('request_id', 'TEXT', pk=True),
                      col('task_id', 'TEXT'), col('result', 'TEXT')]),
            table('members', 'Ludzie i połączenia agentów; token tylko jako skrót SHA-256.', DB,
                  'id PRIMARY KEY, name, kind, guardian, environment, project_id, token_hash UNIQUE, builtin, '
                  'internal, created, revoked, last_seen', cols=[
                      col('id', 'TEXT', pk=True), col('name', 'TEXT'), col('kind', 'TEXT'), col('project_id', 'TEXT'),
                      col('token_hash', 'TEXT UNIQUE'), col('revoked', 'TEXT'), col('last_seen', 'TEXT')]),
            table('hook_sessions', 'Rewizja założeń, którą widziała każda sesja agenta, i jej ostatni kontakt.', DB,
                  'project_id, session_id, client, revision, started_at, seen_at', cols=[
                      col('project_id', 'TEXT', pk=True), col('session_id', 'TEXT', pk=True), col('client', 'TEXT'),
                      col('revision', 'INTEGER'), col('started_at', 'TEXT'), col('seen_at', 'TEXT')]),
            table('github_access', 'Token GitHuba projektu (tylko odczyt).', DB,
                  'project_id PRIMARY KEY, token, login, scopes, saved_at'),
            table('github_repos', 'Stan odczytu każdego repozytorium: ETag, pauza po limicie.', DB,
                  'project_id, repo, state'),
            table('github_pulls', 'Kopia PR z CI i recenzjami.', DB, 'project_id, repo, number, data'),
            table('project_units', 'Model według usług projektu, zanim System trafił do mapy.', DB,
                  'project_id PRIMARY KEY, revision, updated_by, updated_at, body'),
            table('assistant_runs', 'Uruchomienia asystenta: model, czas, tokeny, koszt, kroki, szkice.',
                  'internal/agents/usage.go', 'id PRIMARY KEY, project_id, provider, model, message, started_at, '
                  'finished_at, state, error, steps, drafts, tasks, tokens, cost_usd, conversation_id, events'),
            table('project_repos', 'Repozytoria projektu z celem i gałęzią.', 'internal/settings/settings.go',
                  'project_id, position, repo, purpose, branch'),
            table('repos', 'atlas.sqlite3: katalog repozytorium projektu i ostatni indeks.', 'internal/atlas/store.go',
                  'project_id PRIMARY KEY, root_path, default_branch, last_indexed_sha, last_indexed_at'),
            table('branch_index', 'atlas.sqlite3: indeks każdej gałęzi z HEAD i liczbami.', 'internal/atlas/store.go',
                  'project_id, branch, head_sha, indexed_at, file_count, symbol_count'),
            table('files', 'atlas.sqlite3: pliki z gałęzi z treścią; symbole w blob_symbols, wywołania w code_edges.',
                  'internal/atlas/store.go', 'project_id, branch, path, language, sha256, blob_sha, content'),
            table('pages', 'atlas.sqlite3: strony wiki projektu.', 'internal/atlas/pages.go',
                  'id PRIMARY KEY, project_id, slug UNIQUE, kind, title, summary, body, version, updated_by', cols=[
                      col('id', 'TEXT', pk=True), col('project_id', 'TEXT'), col('slug', 'TEXT'), col('title', 'TEXT'),
                      col('body', 'TEXT'), col('version', 'INTEGER'), col('updated_at', 'TEXT')]),
            table('page_revisions', 'atlas.sqlite3: każda wersja strony wiki.', 'internal/atlas/pages.go',
                  'page_id, version, title, summary, body, author, note, created_at, appended'),
            table('memories', 'atlas.sqlite3: notatki i przekazania agentów przy zadaniach.', 'internal/atlas/store.go',
                  'id PRIMARY KEY, project_id, scope, category, title, content, task_id'),
        ]),
    svc('cli', 'cont', 'Polecenie tenetmap na komputerze osoby albo agenta: podłącza repozytorium (connect, doctor), '
        'drukuje założenia (rules), eksportuje i importuje projekty. Rozmawia z serwerem przez HTTP.',
        tech='Go · connect, doctor, rules, export, import', sys='tenetmap', parts=[
            comp('connect', 'connect', 'Plan połączenia: hooki, serwer MCP, połączenia agentów; różnica i zapis po '
                 'zgodzie.', 'cmd/tenetmap/connect.go', test='cmd/tenetmap/parity_test.go'),
            comp('doctor', 'doctor', 'Sprawdza serwer, połączenia, hooki i to, czy sesje dostały spis założeń.',
                 'cmd/tenetmap/doctor.go'),
            comp('rules', 'rules', 'Założenia projektu tak, jak dostają je agenci (tylko odczyt).', 'cmd/tenetmap/rules.go'),
            comp('transfer', 'export, import', 'Projekt do pliku JSON albo Markdown w katalogu; import z pliku.',
                 'cmd/tenetmap/transfer.go'),
            comp('klient', 'Klient serwera', 'Żądania HTTP do serwera z Origin lokalnego interfejsu.',
                 'cmd/tenetmap/server.go'),
        ]),
    svc('hdr', 'cont', 'Mały program headersHelper dla Claude Code: wypisuje nagłówek Authorization z tokenem '
        'wbudowanego połączenia agenta, więc .mcp.json nie trzyma tokenu.', sys='tenetmap', parts=[
            comp('naglowki', 'mcp-headers', 'Nazwa połączenia z argumentu, token z TENETMAP_TOKEN, .local/ albo '
                 'z kontenera, JSON z nagłówkiem.', 'cmd/mcp-headers/main.go', test='cmd/mcp-headers/main_test.go'),
        ]),
    svc('lib', 'cont', 'Biblioteki Go wkompilowane w serwer, polecenie tenetmap i mcp-headers; nie działają same, '
        'nie mają własnego procesu.', k='usluga', sys='tenetmap', parts=[
            comp('ojson', 'ojson', 'JSON z zachowaną kolejnością kluczy, zgodny z dawnym Pythonem.', 'internal/ojson/ojson.go'),
            comp('py', 'py', 'Wartości jak w Pythonie: Dict, porównania, prawdziwość.', 'internal/py/py.go'),
            comp('pydiff', 'pydiff', 'Różnice tekstów jak difflib.', 'internal/pydiff/pydiff.go'),
            comp('i18n', 'i18n', 'Komunikaty po angielsku z tłumaczeniem z locales/*.json (assets.go).',
                 'internal/i18n/i18n.go'),
            comp('apperr', 'apperr', 'Błędy aplikacji z kodem HTTP: invalid, conflict, not found, forbidden.',
                 'internal/apperr/apperr.go'),
            comp('toml', 'toml', 'Odczyt i zapis .codex/config.toml dla tenetmap connect.', 'internal/toml/toml.go'),
        ]),
    svc('ci', 'cont', 'Budowa i sprawdzenie: Dockerfile z etapami frontend, server, runtime, providers, agents, '
        'standalone; GitHub Actions; testy end-to-end z klientem MCP. Nie działa w uruchomionej aplikacji.',
        k='usluga', sys='tenetmap', parts=[
            comp('dockerfile', 'Dockerfile', 'Testy i esbuild frontendu, go build programów, obraz runtime jako '
                 'użytkownik tenetmap, obraz z agentami.', 'Dockerfile'),
            comp('compose', 'compose', 'compose.yaml: port tylko na 127.0.0.1, wolumen data, system plików tylko do '
                 'odczytu; compose.agents.yaml dokłada agent-home.', 'compose.yaml'),
            comp('workflow', 'CI', 'go vet, go test, testy node, build i obraz standalone na GitHub Actions.',
                 '.github/workflows/ci.yml'),
            comp('e2e', 'Testy e2e', 'Przeglądarka i klient MCP (cmd/mcp-client, internal/mcpclient) na żywym '
                 'serwerze.', 'tests/e2e/main.go'),
        ]),
]

# --- the scenarios --------------------------------------------------------------------------------------------------
# A step may carry a tag (python only): frames, branches (after) and the logic name steps by tags, and scenario()
# turns them into the numbers of the steps.


def step(a, b, l, k='call', d='', http=None, sql=None, err=None, af=None, bf=None, tag=None):
    s = {'a': a, 'b': b, 'l': l, 'k': k, 'd': d}
    for key, value in (('http', http), ('sql', sql), ('err', err), ('af', af), ('bf', bf)):
        if value:
            s[key] = value
    if tag:
        s['_tag'] = tag
    return s


def ret(a, b, l, d='', http=None, err=None, af=None, bf=None, tag=None):
    return step(a, b, l, 'ret', d, http=http, err=err, af=af, bf=bf, tag=tag)


def self_(a, l, d='', err=None, af=None, bf=None, tag=None):
    return step(a, a, l, 'self', d, err=err, af=af, bf=bf, tag=tag)


# The nodes of the logic (src/scenarioLogic.mjs); at is (file, piece[, after]): the line and its text come from there.
LANE_FILE = {}


def _where(n, lane, at):
    if at:
        path = at[0]
        n['line'], n['code'] = loc(*at)
        if LANE_FILE.get(lane) != path:
            n['file'] = path
    return n


def act(lane, l, at=None, s=(), k='act', to=None):
    n = {'t': k, 'in': lane, 'l': l}
    if to:
        n['to'] = to
    if s:
        n['s'] = list(s)
    return _where(n, lane, at)


def call(lane, l, to, at=None, s=()):
    return act(lane, l, at, s, 'call', to)


def end(lane, l, k='ok', at=None, s=(), v=None):
    n = act(lane, l, at, s, 'end')
    n['k'] = k
    if v:
        n['v'] = v
    return n


def when(lane, c, *brs, at=None, s=()):
    n = {'t': 'if', 'in': lane, 'c': c, 'br': list(brs)}
    if s:
        n['s'] = list(s)
    return _where(n, lane, at)


def br(g, *do, v=None):
    b = {'g': g, 'do': list(do)}
    if v:
        b['v'] = v
    return b


def region(t, lane, c, *do, at=None):
    n = {'t': t, 'in': lane, 'c': c, 'do': list(do)}
    return _where(n, lane, at)


def lanes(*items):
    out = []
    for lid, el, path in items:
        LANE_FILE[lid] = path
        out.append({'id': lid, 'el': el})
    return out


scenarios = []
OLD_KEYS = ('lanes', 'm', 'execution', 'details', 'entry', 'goal', 'alternative', 'v', 'life', 'n', 'd')


def scenario(id, n, g, d, steps, frames=(), after=None, logic=None, v='kod'):
    tags = {}
    for i, s in enumerate(steps, 1):
        tag = s.pop('_tag', None)
        if tag:
            if tag in tags:
                raise SystemExit(f'{id}: the tag {tag} repeats')
            tags[tag] = i
    num = lambda t: t if isinstance(t, int) else tags[t]
    main = [s for s in steps if not s.get('err')]
    if any(s.get('err') for s in steps[:len(main)]):
        raise SystemExit(f'{id}: the error branches go after the main path')
    for name, at in (after or {}).items():
        next(s for s in steps if s.get('err') == name)['after'] = num(at)

    def fix(nodes):
        for node in nodes:
            if 's' in node:
                node['s'] = [num(x) for x in node['s']]
            fix(node.get('do', []))
            for b in node.get('br', []):
                fix(b.get('do', []))
    if logic:
        fix(logic['nodes'])
    sc = {'id': id, 'n': n, 'g': g, 'd': d, 'v': v, 'm': []}
    # The fields of the old views stay on a scenario that keeps its id, as they are, until the switch.
    for key in OLD_KEYS:
        if id in OLD_SC and key in OLD_SC[id]:
            sc[key] = OLD_SC[id][key]
    sc['steps'] = steps
    sc['frames'] = [{'t': t, 'c': c, 'a': num(a), 'b': num(b)} for t, c, a, b in frames]
    if logic:
        sc['logic'] = logic
    scenarios.append(sc)


AG, OW = 'agent', 'owner'
S = lambda p: 'srv/' + p
W = lambda p: 'web/' + p
D = lambda p: 'db/' + p
C = lambda p: 'cli/' + p
SEL_BODY = 'SELECT body FROM projects WHERE id=?'
SAVE_BODY = 'INSERT INTO projects(id,name,revision,body) VALUES(?,?,?,?)\n  ON CONFLICT(id) DO UPDATE SET ' \
            'name=excluded.name,revision=excluded.revision,body=excluded.body'
LOCAL = 'Origin: http://127.0.0.1:8765'

# replaces f-hdr-naglowki, f-hdr-start / w-sesja
scenario('sesja', 'Start sesji agenta', 'Agent', 'Agent zaczyna pracę ze spisem założeń i swoją skrzynką.', [
    step(AG, 'hdr/naglowki', 'headersHelper: mcp-headers agent-b', d='Claude Code uruchamia program, gdy łączy się z '
         '/mcp; dotyczy wbudowanych połączeń (tenetmap connect zapisuje zamiast niego odczyt pliku nagłówka).',
         tag='helper'),
    self_('hdr/naglowki', 'Token: TENETMAP_TOKEN, .local/<nazwa>.token albo /data w kontenerze',
          'Pierwsze trafienie wygrywa; docker compose exec ma najwyżej 8 s.', tag='token'),
    ret('hdr/naglowki', AG, 'Nagłówek Authorization', http='{"Authorization": "Bearer …"}', tag='helper-end'),
    step(AG, S('http'), 'POST /api/hook/session-start', d='Hook SessionStart: curl zapisany przez tenetmap connect '
         'wysyła JSON zdarzenia; także po /clear i streszczeniu kontekstu.', bf='Server.hook',
         http='POST /api/hook/session-start?project=tenetmap&client=claude\n' + LOCAL +
         '\n{"session_id": "5f1c…", "source": "startup"}', tag='hook'),
    step(S('http'), S('team'), 'Authenticate(token z pliku nagłówka)', d='Bez tokenu hook też działa: zamiast skrzynki '
         'agenta dostaje otwarte wzmianki.', af='Server.hook', bf='Authenticate', tag='auth'),
    step(S('http'), S('hooks'), 'SessionStart()', af='Server.hook'),
    step(S('hooks'), S('zalozenia'), 'ProjectRules()', d='Wiążące założenia z bieżącą rewizją mapy.'),
    step(S('zalozenia'), D('projects'), 'SELECT body', sql=SEL_BODY),
    step(S('hooks'), D('hook_sessions'), 'Zapamiętaj rewizję sesji', d='Wiersze starsze niż 30 dni znikają.',
         sql='INSERT INTO hook_sessions(project_id,session_id,client,revision,started_at,seen_at) VALUES(?,?,?,?,?,?)\n'
             '  ON CONFLICT(project_id,session_id) DO UPDATE SET revision=excluded.revision, seen_at=excluded.seen_at'),
    step(S('hooks'), S('inbox'), 'Agent(): co czeka na agenta'),
    step(S('hooks'), S('atlas'), 'Plan projektu i wiedza dla agentów', d='hooks.Knowledge = mcp.SessionKnowledge.'),
    ret(S('http'), AG, 'Spis założeń i to, co czeka', d='Zwykły tekst, najwyżej 9000 znaków: Claude Code zachowuje '
        '10 000 znaków wyjścia hooka.', http='200 OK\nContent-Type: text/plain; charset=utf-8'),
    step(AG, S('mcp'), 'MCP get_inbox, list_work', d='Dalej agent pracuje przez /mcp z tokenem.'),
    ret('hdr/naglowki', AG, 'Błąd: brak klucza; połączenie MCP nie powstaje', err='Brak tokenu'),
    ret(S('http'), AG, '403: obcy Origin', http='403 Forbidden', err='Obcy Origin'),
    self_(AG, 'curl nie łączy się: ostrzeżenie zamiast spisu', 'Polecenie hooka zawsze kończy się kodem 0.',
          err='Serwer nie działa'),
], frames=[('opt', 'wbudowane połączenie', 'helper', 'helper-end'), ('opt', 'hook wysłał token', 'auth', 'auth')],
    after={'Brak tokenu': 'token', 'Obcy Origin': 'hook', 'Serwer nie działa': 'hook'})

# replaces f-hdr-prompt, f-srv-http-stop
scenario('podpowiedz', 'Podpowiedź przy poleceniu i nowości przy zatrzymaniu', 'Agent',
         'Przy każdym poleceniu agent dostaje zmianę rewizji, pasujące założenia i nowości; przed końcem tury '
         'wraca do pracy, gdy coś do niego przyszło.', [
    step(AG, S('http'), 'POST /api/hook/prompt', bf='Server.hook',
         http='POST /api/hook/prompt?project=tenetmap&client=claude\n' + LOCAL +
         '\n{"session_id": "5f1c…", "prompt": "Popraw zapis wyniku…"}'),
    step(S('http'), S('hooks'), 'Prompt()', af='Server.hook'),
    step(S('hooks'), D('hook_sessions'), 'Rewizja i seen_at sesji',
         sql='SELECT revision, seen_at FROM hook_sessions WHERE project_id=? AND session_id=?', tag='seen'),
    step(S('hooks'), S('zalozenia'), 'ProjectRules(since_revision)', d='Pełna treść założeń zmienionych od rewizji, '
         'którą sesja widziała.', tag='since'),
    step(S('zalozenia'), D('projects'), 'SELECT body', sql=SEL_BODY, tag='since-end'),
    step(S('hooks'), S('zalozenia'), 'CheckChange(pierwsze 1500 znaków)', d='Najwyżej 4 założenia i tylko przy '
         'wyraźnym dopasowaniu.', tag='match'),
    step(S('hooks'), S('inbox'), 'Agent(): nowości od seen_at'),
    step(S('hooks'), D('hook_sessions'), 'Nowa rewizja i seen_at',
         sql='UPDATE hook_sessions SET revision=?, seen_at=? WHERE project_id=? AND session_id=?'),
    ret(S('http'), AG, 'Ostrzeżenie, pasujące założenia, nowości', d='Najwyżej 9000 znaków; pusta odpowiedź, gdy nic '
        'z tego nie ma.', http='200 OK\nContent-Type: text/plain; charset=utf-8'),
    step(AG, S('http'), 'POST /api/hook/stop', d='Agent ma skończyć turę.', bf='Server.hook',
         http='POST /api/hook/stop?project=tenetmap&client=claude\n{"session_id": "5f1c…", "stop_hook_active": false}',
         tag='stop'),
    step(S('http'), S('hooks'), 'Stop()', d='Bez tokenu albo przy stop_hook_active odpowiedź jest pusta.'),
    step(S('hooks'), S('inbox'), 'Co przyszło w trakcie tury', tag='turn'),
    step(S('hooks'), D('hook_sessions'), 'seen_at = teraz', d='Ta sama rzecz nie wstrzyma agenta drugi raz.'),
    ret(S('http'), AG, 'decision: block z treścią nowości', http='200 OK\n{"decision": "block", "reason": "…"}',
        tag='stop-end'),
    step(S('hooks'), S('zalozenia'), 'Spis jak na starcie', d='Sesja bez spisu na starcie (serwer nie działał) '
         'dostaje spis, plan i wiedzę.', err='Spóźniony start'),
    ret(S('http'), AG, 'Pusto: agent kończy turę', err='Nic nowego'),
], frames=[('opt', 'zmiana rewizji', 'since', 'since-end'), ('opt', 'polecenie ma tekst', 'match', 'match'),
           ('opt', 'przed końcem tury', 'stop', 'stop-end')],
    after={'Spóźniony start': 'seen', 'Nic nowego': 'turn'})

# replaces f-srv-http-rules
scenario('zalozenia', 'Założenia dla agenta', 'Agent', 'Agent zna wiążące założenia bez czytania całej mapy i '
         'sprawdza opis zmiany przed pracą.', [
    step(AG, S('http'), 'POST /mcp get_rules', bf='Server.mcp',
         http='POST /mcp\nAuthorization: Bearer …\n{"method": "tools/call", "params": {"name": "get_rules", '
              '"arguments": {"project_id": "tenetmap"}}}'),
    step(S('http'), S('mcp'), 'callTool(get_rules)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('zalozenia'), 'RulesPage()', af='callTool'),
    step(S('zalozenia'), D('projects'), 'SELECT body', sql=SEL_BODY),
    ret(S('zalozenia'), S('mcp'), 'Założenia „Obowiązuje” z rewizją', bf='callTool'),
    ret(S('mcp'), AG, 'Strona założeń (next_cursor)'),
    step(AG, S('http'), 'POST /mcp check_change', bf='Server.mcp',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "check_change", "arguments": '
              '{"project_id": "tenetmap", "description": "zmiana zapisu wyniku"}}}'),
    step(S('http'), S('mcp'), 'callTool(check_change)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('zalozenia'), 'CheckChange(opis, limit 8, min_score 0,45)', af='callTool'),
    self_(S('zalozenia'), 'Dopasuj słowa opisu do założeń', 'Synonimów nie łączy.', tag='match'),
    step(S('mcp'), S('atlas'), 'Wiedza i strony wiki do zmiany', d='enrichCheckChangeWithAtlas.', af='callTool'),
    ret(S('mcp'), AG, 'Pasujące założenia i wiedza'),
    ret(S('mcp'), AG, 'Pusta lista: zmiana nie dotyka założeń', err='Brak dopasowania'),
], after={'Brak dopasowania': 'match'})

# replaces f-cli-connect
scenario('polaczenie', 'Podłączenie repozytorium', 'Agent', 'Właściciel podłącza repozytorium jednym poleceniem: '
         'hooki sesji i serwer MCP dla Claude Code i Codex, połączenia agentów z tokenami poza repozytorium.', [
    step(OW, C('connect'), 'tenetmap connect --project tenetmap'),
    step(C('connect'), C('klient'), 'alive()'),
    step(C('klient'), S('http'), 'GET /healthz', http='GET /healthz', tag='alive'),
    step(C('connect'), S('http'), 'GET /api/rules', d='Projekt musi istnieć.'),
    step(C('connect'), S('http'), 'GET /api/state: członkowie', http='GET /api/state?project=tenetmap'),
    step(C('connect'), 'git', 'Czyta .claude/settings.json, .codex/hooks.json, .mcp.json, .codex/config.toml'),
    self_(C('connect'), 'Plan: połączenia agentów i różnica plików'),
    ret(C('connect'), OW, 'Różnica i pytanie „Zapisać?”', tag='ask'),
    step(OW, C('connect'), 'tak'),
    step(C('connect'), S('http'), 'POST /api/members: połączenie agenta',
         http='POST /api/members\n{"action": "add", "kind": "agent", "name": "…", "project_id": "tenetmap"}'),
    step(S('http'), S('team'), 'Nowy członek i token'),
    step(S('team'), D('members'), 'INSERT members', sql='INSERT INTO members(id,name,kind,guardian,environment,'
         'project_id,token_hash,created) VALUES(?,?,?,?,?,?,?,?)', d='W bazie tylko skrót tokenu.'),
    self_(C('connect'), 'Nagłówek do ~/.config/tenetmap/headers (0600)', 'Token nigdy nie trafia do repozytorium.'),
    step(C('connect'), 'git', 'Zapisuje hooki (session-start, prompt, stop) i serwer MCP'),
    step(OW, C('doctor'), 'tenetmap doctor'),
    step(C('doctor'), S('http'), 'GET /api/connection, /api/hook/status'),
    ret(C('doctor'), OW, '✓ serwer, token, hooki, spis na starcie sesji'),
    ret(C('connect'), OW, '„Tenetmap does not answer”, kod 2', err='Serwer nie działa'),
    step(OW, C('connect'), 'nie', err='Brak zgody'),
    ret(C('connect'), OW, '„Nothing was saved”, kod 1', err='Brak zgody'),
], after={'Serwer nie działa': 'alive', 'Brak zgody': 'ask'})

LOGIC_PODJECIE = {'lanes': lanes(('h', 'srv/http#Server', SERVER), ('t', 'srv/team#Authenticate', MEMBERS),
                                 ('m', 'srv/mcp#callTool', MCP), ('c', 'srv/zadania#ClaimTask', TASKS),
                                 ('q', 'srv/zadania#Prerequisites', TASKS)), 'nodes': [
    act('h', 'Token z nagłówka Authorization', (SERVER, 'if strings.HasPrefix(auth, "Bearer ") {',
                                                 'func (s *Server) mcp('), s=['req']),
    call('h', 'Uwierzytelnij agenta', 'Authenticate', (SERVER, 'team.Authenticate(ctx, auth[7:])',
                                                         'func (s *Server) mcp('), s=['auth']),
    act('t', 'Połączenie po skrócie tokenu', (MEMBERS, 'r, err := Connection(ctx, token)'), s=['sel', 'member']),
    when('h', 'jest aktywne połączenie?', br('tak'), br('nie', end('h', '401 An agent token is required', 'err',
         (SERVER, 'return failure(401', 'func (s *Server) mcp('), s=['e401', 'e401b']), v='Odwołany token'),
         at=(SERVER, 'if member == nil {', 'func (s *Server) mcp(')),
    call('h', 'JSON-RPC tools/call', 'HandleHTTP', (SERVER, 'mcp.HandleHTTP(ctx, message, r.Header'), s=['rpc']),
    call('m', 'claim_task', 'ClaimTask', (MCP, 'task, err := store.ClaimTask(ctx, project, arg("task_id"), actor)'),
         s=['claim']),
    region('tx', 'c', 'transakcja zapisu (BEGIN IMMEDIATE): z dwóch agentów wygrywa jeden',
           act('c', 'Wczytaj projekt', (TASKS, 'data, err := Project(tx, projectID)', 'func ClaimTask('), s=['load']),
           act('c', 'Znajdź zadanie', (TASKS, 'task, err := Task(ctx, data, taskID)', 'func ClaimTask(')),
           when('c', 'już moje i w toku?', br('nie'), br('tak', end('c', 'zadanie bez zmian', 'ok',
                (TASKS, 'result = task', 'func ClaimTask('))),
                at=(TASKS, 'if py.Equal(owner, actor) && task.Value("status") == "in_progress" {')),
           when('c', 'ma innego wykonawcę?', br('nie'), br('tak', end('c', 'conflict: The task already has an assignee',
                'err', (TASKS, 'return conflict(ctx, "The task already has an assignee'), s=['busy', 'busy2']),
                v='Zajęte'), at=(TASKS, 'if owner != nil && owner != "" && !py.Equal(owner, actor) {')),
           when('c', 'status = todo?', br('tak'), br('nie', end('c', 'conflict: not available to claim', 'err',
                (TASKS, 'return conflict(ctx, "The task is not available to claim.")'))),
                at=(TASKS, 'if task.Value("status") != "todo" {', 'func ClaimTask(')),
           call('c', 'Zależności zamknięte?', 'Prerequisites', (TASKS, 'if err := Prerequisites(ctx, data, task); '
                'err != nil {', 'func ClaimTask('), s=['check']),
           when('q', 'są niezamknięte zależności?', br('nie'), br('tak', end('q', 'conflict: Finish these tasks first',
                'err', (TASKS, 'return conflict(ctx, "Finish these tasks first'), s=['deps', 'deps2']),
                v='Niedokończone zależności'), at=(TASKS, 'if len(unfinished) > 0 {')),
           when('c', 'właściciel ustawił limit WIP?', br('nie'), br('tak', act('c', 'Policz zadania w toku',
                (TASKS, 'for _, item := range Dicts(List(data, "tasks")) {', 'if limit := BoardSettings(data).Value("wip_per_owner")'))),
                at=(TASKS, 'if limit := BoardSettings(data).Value("wip_per_owner"); py.Truthy(limit) {')),
           region('loop', 'c', 'dla każdej kotwicy zadania',
                  act('c', 'Założenia elementu i otoczenia', (TASKS, 'rules.Set(key, elementAssumptions(data, key, '
                      'element))', 'func ClaimTask('), s=['rules']),
                  at=(TASKS, 'for _, anchor := range StrList(task.Value("anchors")) {', 'func ClaimTask(')),
           act('c', 'owner = agent, status in_progress', (TASKS, 'task.Set("status", "in_progress")', 'func ClaimTask(')),
           act('c', 'claimed_revision i claimed_assumptions', (TASKS, 'task.Set("claimed_revision", data.Value("revision"))'),
               s=['rules']),
           act('c', 'Historia: task_claimed', (TASKS, 'History(data, "task_claimed", actor, "task_id", taskID)')),
           act('c', 'Zapisz dokument projektu', (TASKS, 'if err := Save(tx, data); err != nil {', 'func ClaimTask('),
               s=['save']),
           at=(TASKS, 'err := Transaction(ctx, true, func(tx *Tx) error {', 'func ClaimTask(')),
    end('m', 'zadanie z planem', 'ok', (MCP, 'return withTaskPlan(ctx, project, task, task)'), s=['back', 'rpc-end', 'end']),
]}

# replaces f-srv-http-claim
scenario('podjecie', 'Podjęcie zadania', 'Zadania', 'Dokładnie jeden agent zajmuje zadanie i wie, na której '
         'rewizji założeń pracuje.', [
    step(AG, S('http'), 'POST /mcp claim_task', bf='Server.mcp',
         http='POST /mcp\nAuthorization: Bearer …\n{"jsonrpc": "2.0", "method": "tools/call", "params": '
              '{"name": "claim_task", "arguments": {"project_id": "tenetmap", "task_id": "TEN-52"}}}', tag='req'),
    step(S('http'), S('team'), 'Authenticate(token)', af='Server.mcp', bf='Authenticate', tag='auth'),
    step(S('team'), D('members'), 'Połączenie po skrócie tokenu', af='Authenticate', tag='sel',
         sql="SELECT id,name,project_id,last_seen FROM members\n  WHERE token_hash=? AND kind='agent' AND revoked IS NULL"),
    ret(D('members'), S('team'), 'członek: name, project_id', bf='Authenticate', tag='member'),
    ret(S('team'), S('http'), 'agent', af='Authenticate', bf='Server.mcp'),
    step(S('http'), S('mcp'), 'HandleHTTP → callTool(claim_task)', af='Server.mcp', bf='HandleHTTP', tag='rpc'),
    step(S('mcp'), S('zadania'), 'ClaimTask(project, task, actor)', af='callTool', bf='ClaimTask', tag='claim'),
    step(S('zadania'), D('projects'), 'BEGIN IMMEDIATE; SELECT body', af='ClaimTask', sql=SEL_BODY, tag='load'),
    self_(S('zadania'), 'Bez wykonawcy, status todo, zależności, limit WIP', af='ClaimTask', bf='Prerequisites',
          tag='check'),
    self_(S('zadania'), 'Założenia kotwic → claimed_assumptions', 'claimed_revision porówna potem zgłoszenie wyniku.',
          af='ClaimTask', tag='rules'),
    step(S('zadania'), D('projects'), 'UPDATE body; COMMIT', af='ClaimTask', sql=SAVE_BODY,
         d='Zapis podbija generację: otwarte aplikacje odświeżą tablicę.', tag='save'),
    ret(S('zadania'), S('mcp'), 'zadanie w toku', af='ClaimTask', bf='callTool', tag='back'),
    ret(S('mcp'), S('http'), 'wynik JSON-RPC', af='callTool', bf='Server.mcp', tag='rpc-end'),
    ret(S('http'), AG, '200: zadanie z założeniami elementów', af='Server.mcp', tag='end',
        http='200 OK\n{"result": {"content": [{"type": "text", "text": "{\\"id\\": \\"TEN-52\\", \\"status\\": '
             '\\"in_progress\\", \\"claimed_revision\\": 41, …}"}]}}'),
    ret(D('members'), S('team'), 'brak wiersza: token odwołany', err='Odwołany token', tag='e401'),
    ret(S('http'), AG, '401 + WWW-Authenticate: Bearer', http='401 Unauthorized\nWWW-Authenticate: Bearer',
        err='Odwołany token', tag='e401b'),
    ret(S('zadania'), S('mcp'), 'conflict: The task already has an assignee', af='ClaimTask', bf='callTool',
        err='Zajęte', tag='busy'),
    ret(S('mcp'), AG, 'isError: zadanie ma wykonawcę', err='Zajęte', tag='busy2'),
    ret(S('zadania'), S('mcp'), 'conflict: Finish these tasks first', af='ClaimTask', bf='callTool',
        err='Niedokończone zależności', tag='deps'),
    ret(S('mcp'), AG, 'isError: najpierw zależności', err='Niedokończone zależności', tag='deps2'),
], frames=[('alt', 'token aktywny', 'member', 'member'), ('alt', 'token odwołany', 'e401', 'e401b'),
           ('alt', 'ktoś był pierwszy', 'busy', 'busy2'), ('alt', 'zależności otwarte', 'deps', 'deps2')],
    after={'Odwołany token': 'sel', 'Zajęte': 'check', 'Niedokończone zależności': 'check'}, logic=LOGIC_PODJECIE)

# replaces f-srv-http-result
scenario('wynik', 'Zgłoszenie wyniku', 'Zadania', 'Wynik agenta czeka na odbiór człowieka i nie przechodzi, gdy '
         'założenia zmieniły się w trakcie pracy. Agent nie może nadać „Zakończone” (update_task done odmawia).', [
    step(AG, S('http'), 'POST /mcp record_result', bf='Server.mcp',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "record_result", "arguments": {"task_id": '
              '"TEN-52", "result": "…", "request_id": "r-7", "rules_revision": 41, "code": {"commits": ["…"]}}}}'),
    step(S('http'), S('team'), 'Authenticate(token)', af='Server.mcp', bf='Authenticate'),
    step(S('http'), S('mcp'), 'callTool(record_result)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('zadania'), 'RecordResult()', af='callTool', bf='RecordResult'),
    step(S('zadania'), D('results'), 'Czy ten request_id już był?', af='RecordResult', tag='repeat',
         sql='SELECT task_id,result FROM results WHERE project_id=? AND actor=? AND request_id=?'),
    step(S('zadania'), D('projects'), 'SELECT body', af='RecordResult', sql=SEL_BODY),
    self_(S('zadania'), 'Tylko wykonawca; status in_progress albo review', af='RecordResult', tag='owner'),
    self_(S('zadania'), 'ruleDrift od claimed_revision', 'Założenia elementów zadania zmienione po podjęciu?',
          af='RecordResult', tag='drift'),
    step(S('zadania'), D('results'), 'INSERT results', af='RecordResult', sql='INSERT INTO results VALUES(?,?,?,?,?)'),
    step(S('zadania'), D('projects'), 'UPDATE body: status review, wynik, komentarz, historia', af='RecordResult',
         sql=SAVE_BODY, d='Wszystko w jednej transakcji albo wcale.'),
    ret(S('zadania'), S('mcp'), 'zadanie „Do recenzji”', af='RecordResult', bf='callTool'),
    step(S('mcp'), S('atlas'), 'Notatka przekazania przy zadaniu', d='withHandoff: następny agent ją dostanie.',
         af='callTool'),
    ret(S('mcp'), AG, 'Wynik czeka na odbiór'),
    step(W('app'), S('http'), 'GET /api/state?since=<generacja>', d='Co 2,3 s; bez SSE i WebSocket.', bf='Server.state',
         tag='poll'),
    ret(S('http'), W('app'), 'Nowa generacja: wynik w „Czeka na mnie”', af='Server.state', tag='poll-end'),
    ret(S('zadania'), S('mcp'), 'ten sam request_id: zadanie bez zmian', err='Powtórzone żądanie'),
    ret(S('zadania'), S('mcp'), 'forbidden: Only the assignee can update this task', err='Nie wykonawca'),
    ret(S('mcp'), AG, 'isError', err='Nie wykonawca'),
    ret(S('zadania'), S('mcp'), 'conflict: Assumptions changed after revision …', err='Założenia zmienione'),
    ret(S('mcp'), AG, 'isError: get_rules z ids, wynik z nowym rules_revision', err='Założenia zmienione'),
], frames=[('bg', 'aplikacja odpytuje', 'poll', 'poll-end')],
    after={'Powtórzone żądanie': 'repeat', 'Nie wykonawca': 'owner', 'Założenia zmienione': 'drift'})

# replaces f-web-tasks / w-zadanie
scenario('zadanie', 'Zadanie od przypięcia do odbioru', 'Zadania', '', [
    step(OW, W('tablica'), 'Nowe zadanie: cel, zakres, kryterium, kotwice'),
    step(W('tablica'), S('http'), 'POST /api/task {action: create}', bf='Server.task',
         http='POST /api/task\n' + LOCAL + '\n{"project_id": "tenetmap", "action": "create", "label": "…", '
              '"anchors": ["w-wynik"], "criteria": "…"}'),
    step(S('http'), S('team'), 'AddTask()', af='Server.task'),
    step(S('team'), D('projects'), 'UPDATE body: nowe zadanie', sql=SAVE_BODY),
    ret(S('http'), W('tablica'), '200 + zadanie'),
    step(AG, S('mcp'), 'POST /mcp list_work, get_inbox', d='Przez Server.mcp z tokenem agenta.'),
    ret(S('mcp'), AG, 'Zadania do podjęcia'),
    step(AG, S('mcp'), 'POST /mcp claim_task', d='Szczegóły: scenariusz „Podjęcie zadania”.'),
    step(AG, S('mcp'), 'POST /mcp comment_task (postęp, decyzje)'),
    step(S('mcp'), S('team'), 'AddComment()'),
    step(AG, S('mcp'), 'POST /mcp record_result', d='Szczegóły: scenariusz „Zgłoszenie wyniku”.'),
    step(W('app'), S('http'), 'GET /api/state (odpytywanie)', bf='Server.state'),
    ret(S('http'), W('app'), 'Wynik „Do recenzji”', af='Server.state'),
    step(OW, W('panel-zadania'), 'Przyjmij wynik', tag='decide'),
    step(W('panel-zadania'), S('http'), 'POST /api/task {action: review, decision: accept}', bf='Server.task',
         http='POST /api/task\n{"action": "review", "task_id": "TEN-52", "decision": "accept"}'),
    step(S('http'), S('team'), 'ReviewTask(accept)', af='Server.task', bf='ReviewTask'),
    step(S('team'), D('projects'), 'UPDATE body: status done', af='ReviewTask', sql=SAVE_BODY),
    ret(S('http'), W('panel-zadania'), '200: „Zakończone”'),
    step(OW, W('panel-zadania'), 'Poproś o poprawki', err='Poprawki'),
    step(W('panel-zadania'), S('http'), 'POST /api/task {decision: request_changes, feedback}', err='Poprawki'),
    step(S('team'), D('projects'), 'UPDATE body: w toku, uwagi dla wykonawcy', sql=SAVE_BODY, err='Poprawki'),
], frames=[('alt', 'wynik dobry', 'decide', 18), ('alt', 'potrzebne poprawki', 19, 21)],
    after={'Poprawki': 13}, v='kod')

LOGIC_SZKIC = {'lanes': lanes(('h', 'srv/http#Server', SERVER), ('m', 'srv/mcp#callTool', MCP),
                              ('p', 'srv/szkice#Propose', PROPOSALS), ('v', 'srv/szkice#storeVersion', PROPOSALS),
                              ('d', 'srv/szkice#Decide', PROPOSALS)), 'nodes': [
    call('m', 'propose_map_change', 'Propose', (MCP, 'item, err := store.Propose(ctx, arg("project_id")'), s=['call']),
    act('p', 'Rewizja bazowa', (PROPOSALS, 'baseNumber, err := Revision(ctx, baseRevision)')),
    region('tx', 'p', 'transakcja zapisu (BEGIN IMMEDIATE)',
           act('p', 'Wczytaj mapę', (PROPOSALS, 'data, err := base(tx, projectID, projectName)'), s=['load']),
           when('p', 'mapa na base_revision?', br('tak'), br('nie', end('p', 'conflict: mapa jest już na nowszej '
                'rewizji', 'err', (PROPOSALS, 'return conflict(ctx, "The map is already at revision'),
                s=['newer', 'newer2']), v='Mapa nowsza'),
                at=(PROPOSALS, '} else if !py.Equal(data.Value("revision"), baseNumber) {')),
           call('p', 'Operacje na kopii: różnica i zmiany założeń', 'applyWithImpact',
                (PROPOSALS, 'changes, ruleChanges, err := applyWithImpact(ctx, data, operations)'), s=['diff']),
           act('p', 'Nowy id szkicu', (PROPOSALS, 'id = UUIDHex()', 'func Propose(')),
           call('p', 'Zapisz wersję', 'storeVersion', (PROPOSALS, 'result, err = storeVersion(tx, item)')),
           act('v', 'INSERT versions', (PROPOSALS, 'INSERT INTO versions VALUES'), s=['ver']),
           act('v', 'INSERT proposals … pending', (PROPOSALS, 'INSERT INTO proposals VALUES'), s=['prop']),
           at=(PROPOSALS, 'err = Transaction(ctx, true, func(tx *Tx) error {', 'func Propose(')),
    end('m', 'szkic z adresem recenzji', 'ok', (MCP, 'return withReviewURL(item, baseURL), nil',
                                                'case "propose_map_change":'), s=['back', 'agent']),
    call('h', 'POST /api/decision', 'Decide', (SERVER, 'result, err = store.Decide(ctx, field(d, "id")'),
         s=['post', 'decide']),
    region('tx', 'd', 'transakcja zapisu',
           act('d', 'Wczytaj szkic i sprawdź wersję', (PROPOSALS, 'item, err := proposalTx(tx, id, nil)', 'func Decide('),
               s=['read']),
           when('d', 'action = approve?',
                br('tak',
                   when('d', 'zmienia założenia bez confirm_rules?', br('nie'), br('tak', end('d', 'invalid: potwierdź '
                        'zmianę założeń', 'err', (PROPOSALS, 'return invalid(ctx, "This version changes assumptions'),
                        s=['rules', 'rules2']), v='Bez potwierdzenia założeń'),
                        at=(PROPOSALS, 'if len(ruleChanges) > 0 && !confirmRules {')),
                   act('d', 'Wczytaj mapę', (PROPOSALS, 'data, err := base(tx, item.Value("project_id")',
                                             'if action == "approve" {')),
                   when('d', 'mapa wciąż na base_revision?', br('tak'), br('nie', end('d', 'conflict: mapa się '
                        'zmieniła, odśwież porównanie', 'err', (PROPOSALS, 'return conflict(ctx, "The map has changed.'),
                        s=['changed', 'changed2']), v='Mapa zmieniona'),
                        at=(PROPOSALS, 'if !py.Equal(data.Value("revision"), item.Value("base_revision")) {')),
                   act('d', 'Zastosuj operacje', (PROPOSALS, 'changes, err := Apply(ctx, data, item.Value("operations"))'),
                       s=['apply']),
                   act('d', 'Rewizja + 1', (PROPOSALS, 'data.Set("revision", next)')),
                   act('d', 'Historia: approved', (PROPOSALS, 'History(data, "approved", reviewer')),
                   act('d', 'Zapisz mapę', (PROPOSALS, 'if err := Save(tx, data); err != nil {', 'func Decide('),
                       s=['save'])),
                br('request_changes', act('d', 'stan changes_requested', s=['fix3']), v='Poprawki'),
                at=(PROPOSALS, 'if action == "approve" {', 'func Decide(')),
           act('d', 'INSERT decisions', (PROPOSALS, 'INSERT INTO decisions VALUES'), s=['dec']),
           act('d', 'UPDATE proposals SET status', (PROPOSALS, 'UPDATE proposals SET status=?'), s=['status']),
           at=(PROPOSALS, 'err := Transaction(ctx, true, func(tx *Tx) error {', 'func Decide(')),
    end('h', '200: nowa rewizja', 'ok', (SERVER, 'return data(200, result), nil', 'func (s *Server) post('), s=['done']),
]}

# replaces f-srv-http-draft, f-web-review / w-szkic
scenario('szkic', 'Zmiana założenia przez szkic', 'Model', '', [
    step(AG, S('http'), 'POST /mcp propose_map_change', bf='Server.mcp',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "propose_map_change", "arguments": '
              '{"project_id": "tenetmap", "base_revision": 41, "operations": [{"op": "update", …}], "reason": "…"}}}'),
    step(S('http'), S('team'), 'Authenticate(token)', af='Server.mcp', bf='Authenticate'),
    step(S('http'), S('mcp'), 'callTool(propose_map_change)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('szkice'), 'Propose(base_revision, operacje)', af='callTool', bf='Propose', tag='call'),
    step(S('szkice'), D('projects'), 'BEGIN IMMEDIATE; SELECT body', af='Propose', sql=SEL_BODY, tag='load'),
    self_(S('szkice'), 'Różnica i zmiany założeń', 'Mapa się nie zmienia; szkic obejmuje wiele poddiagramów.',
          af='Propose', bf='applyWithImpact', tag='diff'),
    step(S('szkice'), D('versions'), 'INSERT versions', af='storeVersion', sql='INSERT INTO versions VALUES(?,?,?)',
         tag='ver'),
    step(S('szkice'), D('proposals'), 'INSERT proposals (pending)', af='storeVersion', tag='prop',
         sql='INSERT INTO proposals VALUES(?,?,?,?,?,?)\n  ON CONFLICT(id) DO UPDATE SET version=excluded.version, '
             'status=excluded.status, …'),
    ret(S('szkice'), S('mcp'), 'szkic', af='Propose', bf='callTool', tag='back'),
    ret(S('mcp'), AG, 'id, wersja, adres recenzji', tag='agent'),
    step(W('app'), S('http'), 'GET /api/state (odpytywanie)', bf='Server.state'),
    ret(S('http'), W('system'), 'Szkic w Propozycjach i na pasku szkicu', af='Server.state'),
    step(OW, W('system'), 'Różnica na mapie i lista zmian, założenia osobno', tag='look'),
    step(OW, W('system'), 'Zatwierdź; potwierdź zmianę założeń'),
    step(W('system'), S('http'), 'POST /api/decision {action: approve, confirm_rules}', bf='Server.post', tag='post',
         http='POST /api/decision\n' + LOCAL + '\n{"id": "9c1e…", "version": 2, "action": "approve", '
              '"confirm_rules": true}'),
    step(S('http'), S('szkice'), 'Decide(approve)', af='Server.post', bf='Decide', tag='decide'),
    step(S('szkice'), D('proposals'), 'Szkic i jego wersja', af='Decide', tag='read',
         sql='SELECT … FROM proposals JOIN versions ON … WHERE id=?'),
    self_(S('szkice'), 'Operacje na bieżącej mapie; te same zmiany?', af='Decide', tag='apply'),
    step(S('szkice'), D('projects'), 'UPDATE body: rewizja + 1, historia approved', af='Decide', sql=SAVE_BODY,
         d='Zadania ze zmienionymi założeniami dostają znacznik rozjazdu.', tag='save'),
    step(S('szkice'), D('decisions'), 'INSERT decisions', af='Decide', sql='INSERT INTO decisions VALUES(?,?,?,?,?,?,?)',
         tag='dec'),
    step(S('szkice'), D('proposals'), 'status approved', af='Decide', tag='status',
         sql='UPDATE proposals SET status=?,feedback=?,updated=? WHERE id=?'),
    ret(S('http'), W('system'), '200: nowa rewizja mapy', af='Server.post', tag='done'),
    step('agent', S('http'), 'Inny agent: POST /api/hook/prompt', d='Przy następnym poleceniu.', bf='Server.hook',
         tag='other'),
    ret(S('http'), 'agent', 'Ostrzeżenie: założenia zmieniły się, pełna treść', af='Server.hook', tag='other-end'),
    ret(S('szkice'), S('mcp'), 'conflict: The map is already at revision …', err='Mapa nowsza', tag='newer'),
    ret(S('mcp'), AG, 'isError: pobierz mapę i porównaj zmiany', err='Mapa nowsza', tag='newer2'),
    ret(S('szkice'), S('http'), 'invalid: Confirm the change of the assumptions', err='Bez potwierdzenia założeń',
        tag='rules'),
    ret(S('http'), W('system'), '400', http='400 Bad Request', err='Bez potwierdzenia założeń', tag='rules2'),
    ret(S('szkice'), S('http'), 'conflict: The map has changed', err='Mapa zmieniona', tag='changed'),
    ret(S('http'), W('system'), '409: odśwież porównanie (rebase)', http='409 Conflict', err='Mapa zmieniona',
        tag='changed2'),
    step(OW, W('system'), 'Poproś o poprawki', err='Poprawki'),
    step(W('system'), S('http'), 'POST /api/decision {action: request_changes, feedback}', err='Poprawki'),
    step(S('szkice'), D('proposals'), 'status changes_requested', err='Poprawki', tag='fix3',
         sql='UPDATE proposals SET status=?,feedback=?,updated=? WHERE id=?'),
], frames=[('alt', 'mapa na base_revision', 'diff', 'agent'), ('opt', 'inny agent przy następnym poleceniu', 'other',
                                                                   'other-end'),
           ('alt', 'mapa nowsza', 'newer', 'newer2'), ('alt', 'bez potwierdzenia założeń', 'rules', 'rules2'),
           ('alt', 'mapa zmieniona po szkicu', 'changed', 'changed2')],
    after={'Mapa nowsza': 'load', 'Bez potwierdzenia założeń': 'read', 'Mapa zmieniona': 'apply', 'Poprawki': 'look'},
    logic=LOGIC_SZKIC)

LOGIC_MODEL = {'lanes': lanes(('m', 'srv/mcp#callTool', MCP), ('c', 'srv/model#CheckUnits', STYLE),
                              ('s', 'srv/model#CheckUnitStyle', STYLE), ('u', 'srv/model#ProposeUnits', SYSTEM),
                              ('p', 'srv/szkice#Propose', PROPOSALS)), 'nodes': [
    when('m', 'check_only?',
         br('tak',
            call('m', 'Sprawdź bez zapisu', 'CheckUnits', (MCP, 'return store.CheckUnits(ctx', 'case "put_units":'),
                 s=['check']),
            act('c', 'Wczytaj mapę', (STYLE, 'data, err := MapData(ctx, projectID)', 'func CheckUnits('), s=['cload']),
            when('c', 'mapa ma System?', br('tak', call('c', 'Dołóż brakujące części', 'keepMissingParts',
                 (STYLE, 'keepMissingParts(ctx, body, data)', 'func CheckUnits('), s=['ckeep'])), br('nie'),
                 at=(STYLE, 'SystemRoot) != nil {', 'func CheckUnits(')),
            region('loop', 'c', 'checkUnits, checkExecutionFlow',
                   act('c', 'Kształt list i przepływ funkcji', (STYLE, 'if err := check(ctx, body); err != nil {'),
                       s=['cshape']),
                   at=(STYLE, 'for _, check := range []func(context.Context, py.Dict) error{checkUnits, '
                       'checkExecutionFlow} {')),
            call('c', 'Reguły diagramów', 'CheckUnitStyle', (STYLE, 'style, warns := CheckUnitStyle(ctx, body)'),
                 s=['cstyle']),
            act('s', 'Systemy, usługi, części i kod', (STYLE, 'for i, s := range Dicts(List(units, "services")) {',
                                                      'func CheckUnitStyle(')),
            act('s', 'Kroki: końce, af/bf, gałęzie, ramki', (STYLE, 'for i, sc := range Dicts(List(units, '
                                                             '"scenarios")) {', 'func CheckUnitStyle(')),
            act('s', 'Logika: tory, węzły, to', (STYLE, 'walk(lpath+".nodes", Dicts(List(logic, "nodes")))')),
            end('c', '{ok, errors, warnings, kept}; nic nie zapisano', 'ok',
                (STYLE, 'out := py.NewDict("ok", len(errs) == 0', 'func CheckUnits('), s=['cback', 'cagent'])),
         br('nie',
            call('m', 'Zapisz jako szkic', 'ProposeUnits', (MCP, 'return store.ProposeUnits(ctx, project, arg("units")'),
                 s=['put']),
            act('u', 'Wczytaj mapę', (SYSTEM, 'data, err := MapData(ctx, projectID)', 'func ProposeUnits('),
                s=['load']),
            when('u', 'jest expected_revision?', br('tak'), br('nie', end('u', 'invalid: podaj expected_revision',
                 'err', (SYSTEM, 'return nil, invalid(ctx, "Give expected_revision', 'func ProposeUnits('),
                 s=['noexp']), v='Bez expected_revision'), at=(SYSTEM, 'if expected == nil {', 'func ProposeUnits(')),
            call('u', 'Dołóż brakujące części', 'keepMissingParts',
                 (SYSTEM, 'body, kept, err = keepMissingParts(ctx, body, data)'), s=['keep']),
            call('u', 'Reguły diagramów', 'CheckUnitStyle', (SYSTEM, 'styleErrs, warnings := CheckUnitStyle(ctx, body)'),
                 s=['style']),
            when('u', 'są błędy?', br('nie'), br('tak', end('u', 'styleRefusal: problemy ze ścieżkami', 'err',
                 (SYSTEM, 'return nil, styleRefusal(ctx, styleErrs)'), s=['bad', 'bad2']), v='Model łamie reguły'),
                 at=(SYSTEM, 'if len(styleErrs) > 0 {')),
            act('u', 'Węzły i krawędzie mapy', (SYSTEM, 'nodes, edges, err := UnitsToElements(ctx, body)',
                                                'func ProposeUnits(')),
            act('u', 'Operacje na Systemie mapy', (SYSTEM, 'ops := systemOperations(data, nodes, edges)',
                                                   'func ProposeUnits('), s=['ops']),
            when('u', 'brak operacji?', br('nie'), br('tak', end('u', '„The map already has this model”', 'ok',
                 (SYSTEM, 'out.Set("note", t(ctx, "The map already has this model', 'func ProposeUnits('),
                 s=['same']), v='Bez zmian'), at=(SYSTEM, 'if len(ops) == 0 {', 'func ProposeUnits(')),
            call('u', 'Szkic mapy', 'Propose', (SYSTEM, 'draft, err := Propose(ctx, projectID, base, ops'),
                 s=['propose']),
            act('p', 'INSERT versions, proposals', (PROPOSALS, 'result, err = storeVersion(tx, item)'), s=['store']),
            end('u', 'model + proposal {id, wersja, operacje}', 'ok',
                (SYSTEM, 'out.Set("proposal", py.NewDict("id", draft.Value("id")', 'func ProposeUnits('),
                s=['back', 'agent'])),
         at=(MCP, 'if py.Truthy(arg("check_only")) {', 'case "put_units":')),
]}

# no old function: the model written by an agent (put_units, check_only, propose_unit_change)
scenario('model', 'Model Systemu od agenta', 'Model', 'Agent sprawdza model bez zapisu (check_only), zapisuje go '
         'jako szkic (put_units) albo zmienia jeden element (propose_unit_change); serwer pilnuje reguł diagramów '
         'Systemu, a części, których agent nie wysłał, zostają jak w mapie.', [
    step(AG, S('http'), 'POST /mcp put_units {check_only: true}', bf='Server.mcp', tag='req',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "put_units", "arguments": {"project_id": '
              '"tenetmap", "units": {…}, "check_only": true}}}'),
    step(S('http'), S('mcp'), 'callTool(put_units)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('model'), 'CheckUnits(project, units)', af='callTool', bf='CheckUnits', tag='check'),
    step(S('model'), D('projects'), 'SELECT body: System mapy', af='CheckUnits', sql=SEL_BODY, tag='cload'),
    self_(S('model'), 'Brakujące części zostają (kept)', af='CheckUnits', bf='keepMissingParts', tag='ckeep'),
    self_(S('model'), 'checkUnits, checkExecutionFlow, UnitsToElements', af='CheckUnits', bf='UnitsToElements',
          tag='cshape'),
    self_(S('model'), 'CheckUnitStyle: reguły diagramów', af='CheckUnits', bf='CheckUnitStyle', tag='cstyle'),
    ret(S('model'), S('mcp'), 'ok, errors[path], warnings, kept', af='CheckUnits', bf='callTool', tag='cback'),
    ret(S('mcp'), AG, 'Nic nie zapisano', tag='cagent'),
    step(AG, S('http'), 'POST /mcp put_units {expected_revision}', bf='Server.mcp', tag='put0',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "put_units", "arguments": {"project_id": '
              '"tenetmap", "units": {…}, "expected_revision": 41, "reason": "…"}}}'),
    step(S('http'), S('mcp'), 'callTool(put_units)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('model'), 'ProposeUnits()', af='callTool', bf='ProposeUnits', tag='put'),
    step(S('model'), D('projects'), 'SELECT body', af='ProposeUnits', sql=SEL_BODY, tag='load'),
    self_(S('model'), 'Brakujące części zostają; checkSteps', af='ProposeUnits', bf='keepMissingParts', tag='keep'),
    self_(S('model'), 'CheckUnitStyle', af='ProposeUnits', bf='CheckUnitStyle', tag='style'),
    self_(S('model'), 'UnitsToElements → systemOperations', af='ProposeUnits', bf='systemOperations', tag='ops'),
    step(S('model'), S('szkice'), 'Propose(operacje Systemu)', af='ProposeUnits', bf='Propose', tag='propose'),
    step(S('szkice'), D('proposals'), 'INSERT versions, proposals', af='storeVersion', tag='store',
         sql='INSERT INTO versions VALUES(?,?,?); INSERT INTO proposals VALUES(?,?,?,?,?,?) …'),
    ret(S('model'), S('mcp'), 'model + proposal {id, wersja, operacje}', af='ProposeUnits', bf='callTool', tag='back'),
    ret(S('mcp'), AG, 'Szkic czeka na recenzję', tag='agent'),
    step(AG, S('http'), 'POST /mcp propose_unit_change', bf='Server.mcp', tag='one',
         http='POST /mcp\n{"method": "tools/call", "params": {"name": "propose_unit_change", "arguments": '
              '{"operations": [{"op": "update", "address": "w-wynik", "values": {…}}], "expected_revision": 41}}}'),
    step(S('http'), S('mcp'), 'callTool(propose_unit_change)', af='Server.mcp', bf='callTool'),
    step(S('mcp'), S('model'), 'ProposeUnitChange(operacje na adresach)', af='callTool', bf='ProposeUnitChange'),
    step(S('model'), S('szkice'), 'Propose(Build: operacje z bieżącej mapy)', af='ProposeUnitChange', bf='Propose',
         tag='build', d='Element zmieniony od expected_revision jest odrzucany.'),
    step(S('szkice'), D('proposals'), 'INSERT versions, proposals', af='storeVersion'),
    ret(S('mcp'), AG, 'Szkic elementu', tag='one-end'),
    ret(S('model'), S('mcp'), 'invalid: Give expected_revision', err='Bez expected_revision', tag='noexp'),
    ret(S('model'), S('mcp'), 'The model breaks the rules (problems: n)', d='Najwyżej 20 problemów, każdy ze ścieżką '
        'pola; check_only daje wszystkie.', err='Model łamie reguły', tag='bad'),
    ret(S('mcp'), AG, 'isError: popraw i sprawdź z check_only', err='Model łamie reguły', tag='bad2'),
    ret(S('model'), S('mcp'), 'note: The map already has this model', err='Bez zmian', tag='same'),
    ret(S('szkice'), S('mcp'), 'conflict: element zmienił się po expected_revision', err='Element zmieniony'),
], frames=[('opt', 'najpierw sprawdzenie', 'req', 'cagent'), ('alt', 'cały model', 'put0', 'agent'),
           ('alt', 'jeden element', 'one', 'one-end')],
    after={'Bez expected_revision': 'load', 'Model łamie reguły': 'style', 'Bez zmian': 'ops',
           'Element zmieniony': 'build'}, logic=LOGIC_MODEL)

# replaces f-web-open, f-srv-http-api
scenario('otwarcie', 'Otwarcie mapy', 'Właściciel', 'Właściciel widzi projekt z pracą; aplikacja nie dostaje zdarzeń, '
         'tylko co 2,3 s pyta o generację i odświeża widok, gdy się zmieniła.', [
    step(OW, W('app'), 'Otwiera http://127.0.0.1:8765/?project=tenetmap'),
    step(W('app'), S('static'), 'GET /, /app.js, /locales/pl.json', d='ETag i gzip.'),
    step(W('app'), S('http'), 'GET /api/state?project=tenetmap', bf='Server.state', http='GET /api/state?project=tenetmap'),
    self_(S('http'), 'Host i Origin z 127.0.0.1 albo localhost', 'Interfejs nie ma logowania.', af='Server.local',
          tag='local'),
    step(S('http'), S('baza'), 'UISnapshot()', af='Server.state', bf='UISnapshot'),
    step(S('baza'), D('generation'), 'Generacja', af='UISnapshot', sql='SELECT value FROM generation WHERE id=1'),
    step(S('baza'), D('projects'), 'Projekty i dokument otwartego', af='UISnapshot',
         sql='SELECT id,name,revision FROM projects ORDER BY rowid; ' + SEL_BODY),
    step(S('baza'), D('proposals'), 'Szkice z ich wersjami', af='UISnapshot',
         sql="SELECT p.id, p.version, p.status, json_extract(v.body,'$.reason') … FROM proposals p JOIN versions v …"),
    step(S('http'), S('team'), 'Members(), OwnerName()', af='Server.state'),
    step(S('http'), S('pulls'), 'Summary(): PR przy zadaniach', af='Server.state'),
    ret(S('http'), W('app'), '200: projekt, zadania, szkice, członkowie, generacja', af='Server.state'),
    self_(W('app'), 'Rysuje stronę: System, tablicę albo scenariusze'),
    step(W('app'), S('http'), 'GET /api/state?since=<generacja>', d='setInterval(poll, 2300).', bf='Server.state',
         tag='poll'),
    step(S('http'), S('baza'), 'UISnapshot(since)', af='Server.state', bf='UISnapshot'),
    ret(S('http'), W('app'), '{unchanged: true}', d='Gdy generacja ta sama; inaczej cały stan.', tag='poll-end'),
    ret(S('http'), W('app'), '403: The server accepts only local requests', http='403 Forbidden', err='Obcy host'),
], frames=[('bg', 'odpytywanie co 2,3 s', 'poll', 'poll-end')], after={'Obcy host': 'local'})

# replaces f-srv-http-wiki, f-web-wiki
scenario('wiki', 'Wiki projektu', 'Wiedza', 'Właściciel czyta i pisze strony wiki z historią wersji; agent czyta je '
         'przez MCP przed pracą. (Dawne wiki od usług do kroków to dziś strona System.)', [
    step(OW, W('wiki'), 'Otwiera Wiki'),
    step(W('wiki'), S('http'), 'GET /api/atlas/pages?project_id=tenetmap'),
    step(S('http'), S('atlas'), 'ListPages()'),
    step(S('atlas'), D('pages'), 'SELECT pages', sql='SELECT … FROM pages WHERE project_id=? AND archived_at=\'\''),
    ret(S('http'), W('wiki'), 'Spis stron'),
    step(W('wiki'), S('http'), 'GET /api/atlas/page?project_id=tenetmap&slug=…'),
    step(S('http'), S('atlas'), 'GetPage()'),
    step(S('atlas'), D('page_revisions'), 'Strona i jej wersje'),
    ret(S('http'), W('wiki'), 'Treść, wersje, linki'),
    step(OW, W('wiki'), 'Edytuje i zapisuje'),
    step(W('wiki'), S('http'), 'POST /api/atlas/pages', http='POST /api/atlas/pages\n' + LOCAL +
         '\n{"project_id": "tenetmap", "slug": "…", "title": "…", "body": "…", "base_version": 3}'),
    step(S('http'), S('atlas'), 'SavePage()', tag='save'),
    step(S('atlas'), D('page_revisions'), 'INSERT page_revisions; UPDATE pages'),
    ret(S('http'), W('wiki'), '200: wersja + 1'),
    step(AG, S('http'), 'POST /mcp wiki {action: get, slug}'),
    step(S('http'), S('mcp'), 'callTool(wiki) → callWiki(get)'),
    step(S('mcp'), S('atlas'), 'GetPage()'),
    ret(S('mcp'), AG, 'Strona z wersją'),
    ret(S('atlas'), S('http'), 'ktoś zapisał stronę w międzyczasie', err='Zapis w międzyczasie'),
    ret(S('http'), W('wiki'), '409: edytor pokazuje nowszą wersję', http='409 Conflict', err='Zapis w międzyczasie'),
], after={'Zapis w międzyczasie': 'save'})

# replaces f-srv-gh-sync
scenario('github', 'Synchronizacja z GitHubem', 'Serwer', 'Pętla w tle odczytuje PR, CI i recenzje repozytoriów '
         'projektu; ten zapis nie podbija generacji, bo nie zmienia pracy, tylko jej kopię.', [
    step(S('main'), S('pulls'), 'pulls.Start(): gorutyna', 'async', tag='start'),
    self_(S('pulls'), 'Czekaj: takt 60 s albo Wake()', 'Wake: nowy token, lista repozytoriów, przypięty PR.'),
    step(S('pulls'), D('project_repos'), 'Repozytoria projektu',
         sql='SELECT repo,purpose,branch FROM project_repos WHERE project_id=? ORDER BY position'),
    step(S('pulls'), D('github_access'), 'Token tylko do odczytu (może go nie być)'),
    step(S('pulls'), 'gh', 'GET /repos/{repo}/pulls', http='GET https://api.github.com/repos/arkadiusz-bach/tenetmap/pulls'
         '?state=all\nIf-None-Match: "…"', d='Bez tokenu 60 żądań na godzinę na adres.'),
    ret('gh', S('pulls'), '200 albo 304 Not Modified', tag='gh'),
    step(S('pulls'), 'gh', 'GET checks, reviews', d='readChecks, readDetails dla PR przy zadaniach.'),
    step(S('pulls'), D('github_pulls'), 'Zapisz PR z CI i recenzjami'),
    step(S('pulls'), D('github_repos'), 'Stan repozytorium: ETag, czas', tag='done'),
    step(W('app'), S('http'), 'GET /api/state', bf='Server.state'),
    step(S('http'), S('pulls'), 'Summary()', af='Server.state'),
    ret(S('http'), W('app'), 'PR, CI i recenzje przy zadaniach', af='Server.state'),
    self_(S('pulls'), 'TENETMAP_GITHUB=off: pętla nie startuje', err='Wyłączone'),
    ret('gh', S('pulls'), '403/429: limit żądań', err='Limit GitHuba'),
    step(S('pulls'), D('github_repos'), 'Pauza do resetu limitu', err='Limit GitHuba'),
], frames=[('bg', 'pętla w tle', 'start', 'done')], after={'Wyłączone': 'start', 'Limit GitHuba': 'gh'})

# replaces f-srv-login-codex
scenario('logowanie-codex', 'Logowanie Codex', 'Właściciel', 'Codex jest zalogowany kodem urządzenia, zanim panel '
         'go uruchomi; Claude loguje się w Claude Code.', [
    step(OW, W('dostep'), 'Zaloguj Codex'),
    step(W('dostep'), S('http'), 'POST /api/agents/login {provider: openai}', bf='Server.post'),
    step(S('http'), S('agents'), 'StartLogin()', af='Server.post', tag='start'),
    step(S('agents'), 'ai', 'codex login --device-auth', 'async', d='Osobny proces; watch() czyta jego wyjście.',
         tag='proc'),
    ret('ai', S('agents'), 'Adres i kod urządzenia', d='Najwyżej 10 s.'),
    ret(S('http'), W('dostep'), 'Adres i kod'),
    ret(W('dostep'), OW, 'Pokazuje kod'),
    step(OW, 'ai', 'Potwierdza kod na stronie logowania'),
    ret('ai', S('agents'), 'Proces kończy się kodem 0', 'async'),
    step(W('dostep'), S('http'), 'GET /api/agents/login (odpytywanie)', tag='poll'),
    step(S('http'), S('agents'), 'LoginState()'),
    ret(S('http'), W('dostep'), 'Zalogowany', tag='poll-end'),
    ret(S('agents'), S('http'), 'The server has no codex program', err='Brak programu'),
    ret(S('agents'), S('http'), 'Codex gave no sign-in code', err='Brak kodu'),
], frames=[('bg', 'odpytywanie', 'poll', 'poll-end')], after={'Brak programu': 'start', 'Brak kodu': 'proc'})

# replaces f-srv-asst-run, f-web-asst / w-asystent
scenario('asystent', 'Rozmowa z asystentem w panelu', 'Właściciel', '', [
    step(OW, W('asystent'), 'Wybiera zakres i pisze prośbę'),
    step(W('asystent'), S('http'), 'POST /api/assistant', bf='Server.post',
         http='POST /api/assistant\n' + LOCAL + '\n{"provider": "Claude", "project_id": "tenetmap", "message": "…", '
              '"conversation_id": "…"}'),
    step(S('http'), S('agents'), 'StartAssistant()', af='Server.post'),
    self_(S('agents'), 'Zalogowany? Polecenie z tokenem panelu i MCP', tag='ready'),
    step(S('agents'), 'ai', 'Uruchom claude albo codex (proces potomny)', 'async', d='Limit 10 minut; po nim proces '
         'jest zabijany.', tag='run'),
    ret(S('http'), W('asystent'), '200: id uruchomienia'),
    step('ai', S('http'), 'POST /mcp: get_units, get_rules, propose_map_change', d='Token panel-claude albo '
         'panel-codex.', tag='work'),
    step(S('http'), S('mcp'), 'callTool()'),
    step(S('mcp'), S('szkice'), 'Propose(): szkic do recenzji'),
    ret('ai', S('agents'), 'Linie JSON: postęp, wynik, koszt', 'async', tag='work-end'),
    step(W('asystent'), S('http'), 'GET /api/assistant?id=…&after=n', tag='poll'),
    ret(S('http'), W('asystent'), 'Nowe zdarzenia'),
    step(S('agents'), D('assistant_runs'), 'Historia: model, czas, tokeny, koszt, szkice',
         sql='INSERT INTO assistant_runs(id, project_id, provider, model, …) VALUES(…)'),
    ret(W('asystent'), OW, 'Odpowiedź i link do szkicu'),
    ret(S('agents'), S('http'), 'neither signed in nor has an API key', err='Niezalogowany'),
    ret(S('http'), W('asystent'), '400: zaloguj na stronie Dostęp agentów', err='Niezalogowany'),
    step(OW, W('asystent'), 'Anuluj', err='Anulowanie'),
    step(W('asystent'), S('http'), 'POST /api/assistant/cancel', err='Anulowanie'),
    step(S('agents'), 'ai', 'kill', err='Anulowanie'),
], frames=[('bg', 'praca agenta', 'work', 'work-end')], after={'Niezalogowany': 'ready', 'Anulowanie': 'poll'})

# replaces f-cli-scan / w-skan
scenario('skan', 'Skan repozytorium', 'Wiedza', '', [
    step(OW, W('app'), 'Indeksuj kod (Atlas)', d='Polecenia tenetmap scan nie ma: indeks buduje serwer, który widzi '
         'katalog repozytorium (serwer ze źródeł albo zamontowany katalog).'),
    step(W('app'), S('http'), 'POST /api/atlas/index', http='POST /api/atlas/index\n' + LOCAL +
         '\n{"project_id": "tenetmap", "branch": "main"}'),
    step(S('http'), S('atlas'), 'IndexBranch()'),
    step(S('atlas'), D('repos'), 'root_path repozytorium', sql='SELECT root_path, … FROM repos WHERE project_id=?',
         tag='repo'),
    step(S('atlas'), 'git', 'git rev-parse HEAD; git ls-files', d='Inna gałąź: git ls-tree i cat-file bez ruszania '
         'katalogu roboczego.'),
    ret('git', S('atlas'), 'HEAD i lista plików'),
    self_(S('atlas'), 'Czytniki: Go (go/parser), TypeScript, Python', 'Symbole, wywołania, odwołania; pliki z '
          'sekretami pomijane.'),
    step(S('atlas'), D('files'), 'Pliki, symbole i krawędzie kodu', d='Bloby z treścią są wspólne między gałęziami.'),
    step(S('atlas'), D('branch_index'), 'HEAD gałęzi, liczba plików i symboli'),
    ret(S('http'), W('app'), 'Raport: pliki, symbole, czas'),
    step(AG, S('mcp'), 'POST /mcp query_code, get_repo_map', d='Agent czyta indeks przez MCP.'),
    ret(S('atlas'), S('http'), 'no repository path configured', err='Brak repozytorium'),
    ret(S('http'), W('app'), '400', http='400 Bad Request', err='Brak repozytorium'),
], after={'Brak repozytorium': 'repo'})

# replaces f-cli-export
scenario('eksport', 'Eksport projektu', 'Właściciel', 'tenetmap export zapisuje projekt jako Markdown z '
         'project.json do katalogu repozytorium (--md) albo jako jeden plik JSON ze szkicami i historią.', [
    step(OW, C('transfer'), 'tenetmap export --project tenetmap --md docs/export', tag='cmd'),
    step(C('transfer'), S('http'), 'GET /api/project/export/files?project=tenetmap', tag='get'),
    step(S('http'), S('transfer'), 'repoexport.Files()'),
    step(S('transfer'), D('projects'), 'SELECT body', sql=SEL_BODY),
    self_(S('transfer'), 'Markdown i project.json', 'Dziś bez diagramów Mermaid.'),
    ret(S('http'), C('transfer'), '200 {files}'),
    step(C('transfer'), 'git', 'Zapisuje pliki do katalogu', d='writeExport: tylko zmienione.'),
    ret(C('transfer'), OW, 'Exported N files; changed: M'),
    step(C('transfer'), S('http'), 'GET /api/project/export?project=tenetmap', err='Bez --md'),
    step(S('http'), S('transfer'), 'transfer.Export(): mapa, szkice, wyniki', err='Bez --md'),
    self_(C('transfer'), 'Zapisuje tenetmap-r<rewizja>.json', err='Bez --md'),
    ret(S('http'), C('transfer'), '404: projekt nie istnieje', err='Błąd serwera'),
    ret(C('transfer'), OW, 'The server answered …, kod 2', err='Błąd serwera'),
], after={'Bez --md': 'cmd', 'Błąd serwera': 'get'})

# replaces f-srv-main-start, f-srv-stop
scenario('start-serwera', 'Start i zamknięcie serwera', 'Serwer', 'Serwer jest gotowy do przyjmowania żądań aplikacji, '
         'agentów i polecenia tenetmap, a po sygnale kończy pracę czysto.', [
    step(OW, S('main'), 'docker compose up -d', d='CMD tenetmap-server --host 0.0.0.0 --port 8765 --root /app; port '
         'wystawiony tylko na 127.0.0.1.'),
    self_(S('main'), 'Flagi --port, --host, --root; MAP_STATE_DIR', af='main', tag='flags'),
    step(S('main'), S('http'), 'server.New(), Init()', af='main', bf='Server.Init'),
    self_(S('http'), 'Tokeny wbudowanych agentów w /data/<nazwa>.token (0600)', af='Server.Init'),
    step(S('http'), S('baza'), 'store.Projects(): otwórz bazę, WAL, migracje', af='Server.Init'),
    step(S('baza'), D('projects'), 'CREATE TABLE IF NOT EXISTS …; PRAGMA user_version', d='Migracje do schematu 6.',
         sql='PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS projects(…); PRAGMA user_version=6', tag='schema'),
    step(S('http'), S('team'), 'RegisterBuiltin(): połączenia agentów', af='Server.Init'),
    step(S('team'), D('members'), 'Skróty tokenów wbudowanych połączeń', tag='members'),
    step(S('main'), S('pulls'), 'pulls.Start()', 'async', af='main', tag='bg'),
    step(S('main'), S('team'), 'StartIterationCloser()', 'async', af='main', tag='bg-end'),
    step(S('main'), S('http'), 'httpServer.Serve(listener)', af='main', bf='Server.ServeHTTP',
         d='Każde żądanie dostaje własną gorutynę.'),
    step(OW, S('main'), 'SIGTERM (docker compose stop)', 'async', tag='stop'),
    step(S('main'), S('http'), 'Shutdown(limit 5 s)', af='main'),
    step(S('main'), S('atlas'), 'CloseDefault()', af='main'),
    step(S('main'), S('baza'), 'store.Close()', af='main', tag='stop-end'),
    ret(S('main'), OW, '--host musi być 127.0.0.1 albo 0.0.0.0; kod 2', err='Zła flaga'),
    ret(S('baza'), S('main'), 'The database has schema n…', d='Baza z nowszej wersji Tenetmap.', err='Nowszy schemat'),
    self_(S('main'), 'net.Listen: port zajęty, kod 1', err='Port zajęty'),
], frames=[('bg', 'gorutyny w tle', 'bg', 'bg-end'), ('opt', 'po sygnale', 'stop', 'stop-end')],
    after={'Zła flaga': 'flags', 'Nowszy schemat': 'schema', 'Port zajęty': 'members'})

ORDER = ['otwarcie', 'zadanie', 'podjecie', 'wynik', 'szkic', 'model', 'sesja', 'podpowiedz', 'zalozenia',
         'polaczenie', 'asystent', 'logowanie-codex', 'wiki', 'skan', 'eksport', 'github', 'start-serwera']
scenarios.sort(key=lambda s: ORDER.index(s['id']))

# The project keeps what the old model says of it (its name, branch and the assumptions of the whole project).
project = dict(OLD['project'])
project['n'] = 'Tenetmap'
project['d'] = ('Mapa projektu, w której ludzie i agenci planują i budują oprogramowanie: System z kodem, wiążące '
                'założenia, zadania i szkice zmian zatwierdzane przez człowieka.')

# The logic generated from @logic annotations in the code (branch claude/logika-z-adnotacji) replaces the logic
# written here for the scenarios it names, and may add the code its lanes and calls need:
#   {"scenarios": {"<scenario id>": {lanes, nodes}}, "code": {"<service>/<part>": [code items]}}
# Without the file the model keeps its own logic. The merged model is checked by put_units like any other.
ANNOTATED = os.path.expanduser('~/tenetmap-views/mapa-scenariuszy/logika-z-adnotacji.json')
if os.path.exists(ANNOTATED):
    extra = json.load(open(ANNOTATED, encoding='utf-8'))
    for sc_id, logic in (extra.get('scenarios') or {}).items():
        next(sc for sc in scenarios if sc['id'] == sc_id)['logic'] = logic
    for address, items in (extra.get('code') or {}).items():
        sid, pid = address.split('/')
        part = next(p for p in next(s for s in services if s['id'] == sid)['parts'] if p['id'] == pid)
        have = {c['id']: i for i, c in enumerate(part.setdefault('code', []))}
        for item in items:
            if item['id'] in have:
                part['code'][have[item['id']]] = item
            else:
                part['code'].append(item)

# The assumptions written on the steps of the old functions have no step of their own in the new model (a step of a
# scenario holds none): each joins the assumptions of the service its function ran in, with the old step as its
# source, so none is lost. The old steps stay in the map until the switch.
STEP_AS = []
for f in OLD['functions']:
    for i, st in enumerate(f.get('steps', [])):
        for j, text in enumerate(st.get('as') or []):
            STEP_AS.append((f.get('svc'), st.get('id') or 'k-%s-%d' % (f['id'], i + 1), j, text))
for svc_id, step_id, j, text in STEP_AS:
    service = next(s for s in services if s['id'] == svc_id)
    service['as'] = list(service['as']) + [{'id': 'K-%s-%d' % (step_id[2:], j + 1), 't': text,
                                             'src': 'krok %s (dawna funkcja)' % step_id, 'v': 'zal'}]

units = {
    'format': 'units/1',
    'about': 'Tenetmap według kodu: C4 od kontekstu do komponentów i kodu oraz scenariusze jako sekwencje kroków, '
             'w formie sklepu testowego. Źródło: examples/system-models/tenetmap/build_units.py.',
    'project': project,
    'systems': [{'id': 'tenetmap', 'n': 'Tenetmap', 'd': 'Wszystko, co działa u użytkownika: serwer w kontenerze z '
                 'bazą SQLite, aplikacja w przeglądarce, polecenie tenetmap i mcp-headers, biblioteki i budowa.'}],
    'services': services,
    'scenarios': scenarios,
}

# The old addresses and the new ones that replace them (repin.json, for ../repin.py): a function and its steps go to the
# scenario that replaces it; a process or a thread to the scenario of its only work, else to its service.
REPLACES = {
    'start-serwera': ['srv-main-start', 'srv-stop'], 'otwarcie': ['srv-http-api', 'web-open'],
    'podjecie': ['srv-http-claim'], 'wynik': ['srv-http-result'], 'szkic': ['srv-http-draft', 'web-review'],
    'zalozenia': ['srv-http-rules'], 'wiki': ['srv-http-wiki', 'web-wiki'], 'github': ['srv-gh-sync'],
    'asystent': ['srv-asst-run', 'web-asst'], 'logowanie-codex': ['srv-login-codex'], 'zadanie': ['web-tasks'],
    'skan': ['cli-scan'], 'eksport': ['cli-export'], 'polaczenie': ['cli-connect'], 'sesja': ['hdr-naglowki', 'hdr-start'],
    'podpowiedz': ['hdr-prompt', 'srv-http-stop'],
}
THREADS = {'t-srv-stop': 'w-start-serwera', 't-srv-main': 'w-start-serwera', 't-srv-gh': 'w-github',
           't-srv-asst': 'w-asystent', 't-srv-login': 'w-logowanie-codex', 't-hdr-hook': 'w-sesja'}


def repin():
    by_fn = {fn: 'w-' + sc for sc, fns in REPLACES.items() for fn in fns}
    out = {}
    for f in OLD['functions']:
        out['f-' + f['id']] = by_fn[f['id']]
        for i, st in enumerate(f.get('steps', []), 1):
            out[st.get('id') or 'k-%s-%d' % (f['id'], i)] = by_fn[f['id']]
    for sv in OLD['services']:
        for p in sv.get('procs', []):
            out['p-%s-%s' % (sv['id'], p['id'])] = 'u-' + sv['id']
            for th in p.get('threads', []):
                key = 't-%s-%s' % (sv['id'], th['id'])
                out[key] = THREADS.get(key, 'u-' + sv['id'])
    for sc in OLD['scenarios']:
        out['w-' + sc['id']] = 'w-' + sc['id']
    missing = sorted({v for v in out.values() if v.startswith('w-')} - {'w-' + s['id'] for s in scenarios})
    if missing:
        raise SystemExit('no scenario for ' + ', '.join(missing))
    return out


if __name__ == '__main__':
    with open(OUT, 'w', encoding='utf-8') as out:
        json.dump(units, out, ensure_ascii=False, indent=1)
        out.write('\n')
    with open(os.path.join(HERE, 'repin.json'), 'w', encoding='utf-8') as out:
        json.dump(repin(), out, ensure_ascii=False, indent=1, sort_keys=True)
        out.write('\n')
    parts = sum(len(s.get('parts', [])) for s in services)
    print(len(services), 'services,', parts, 'parts,', len(scenarios), 'scenarios,',
          sum(len(s['steps']) for s in scenarios), 'steps,', sum(1 for s in scenarios if 'logic' in s),
          'scenarios with logic')
