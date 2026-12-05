"""Automatic mirror of a project on GitHub: tasks as issues, the map as files in a branch.

Once the owner connects a project to a repository, a background worker keeps GitHub up to date without
any button. Every task has an issue. Its state, priority, assignee, map elements and own labels are
labels, its work log is issue comments, its prerequisites are "blocked by" links, and an accepted result
closes the issue.
After each approved map revision the map, the rules and a full export of the project are committed to
a branch. Comments that collaborators write on GitHub come back into the task history.

Each field has one owner. The app owns the work state and overwrites it on GitHub. Labels, assignees
and comments that people add on GitHub are theirs and stay untouched. A label of a task has an ordinary
name that people may use on GitHub too, so the mirror takes off an issue only what it put there.

The mirror is a reconciler, not a queue: every pass compares what the app holds with what was last
pushed and sends the difference, so a pause, a restart or a lost network only delays it. Issues and
comments end with hidden markers. A request whose outcome is unknown is checked against them before
it is repeated, so nothing is created twice.

The token stays in the app database. The API never returns it and nothing logs it.
"""

import base64
import hashlib
import http.client
import json
import os
import re
import secrets
import sqlite3
import sys
import threading
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request
from contextlib import contextmanager
from datetime import datetime, timedelta, timezone
from email.utils import parsedate_to_datetime
from pathlib import Path

import i18n
import store
import team
import transfer

API_URL = os.environ.get("TENETMAP_GITHUB_API", "https://api.github.com").rstrip("/")
API_VERSION = "2022-11-28"
USER_AGENT = "tenetmap"
TIMEOUT = 20
UPLOAD_TIMEOUT = 180  # the full export of a large project is several megabytes
MIN_WRITE_INTERVAL = 1.0  # GitHub asks for a second between requests that create content
HOURLY_WRITES = 400  # GitHub allows about 500 such requests an hour per account; the rest stays for the owner
POLL_INTERVAL = 3.0  # how often the worker looks for changes in the app
COMMENTS_INTERVAL = 30.0  # how often it asks GitHub for new comments
FILES_INTERVAL = 15 * 60  # a new map revision is committed at once, task-only changes at most this often
MAX_BODY = 60000  # GitHub refuses issue bodies and comments over 65536 characters
MAX_TITLE = 250
MAX_LABEL = 50
MAX_ELEMENT_LABELS = 6
BRANCH = "tenetmap"
LANGUAGES = ("en", "pl")
# Only text by people the repository trusts is read: their comments reach agents through the task history,
# and only their issues and comments may carry the markers the mirror relies on.
TRUSTED_AUTHORS = {"OWNER", "MEMBER", "COLLABORATOR"}
LEASE = 45  # seconds without a sign of life after which another server process may take the mirror over
NOTIFY_INTERVAL = 5.0  # during a long pass the interface learns about new issues at most this often

REPO = re.compile(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}")
LOGIN = re.compile(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})(?:\[bot\])?")
REF = re.compile(r"[A-Za-z0-9][A-Za-z0-9._/-]{0,99}")
# Hidden markers end everything the mirror writes on GitHub. New ones carry MARKER. Reading accepts any
# name in that place, so issues and comments written before a change of the product's name stay recognized.
MARKER = "tenetmap"
_MARKER_NAME = r"[a-z][a-z0-9-]*"
TASK_MARKER = re.compile(rf"<!-- {_MARKER_NAME}:task (\S+)/(\S+) -->\s*\Z")
EVENTS_MARKER = re.compile(rf"<!-- {_MARKER_NAME}:events (\S+)/(\S+) (\d+)-(\d+) -->\s*\Z")
OUR_MARKER = re.compile(rf"<!-- {_MARKER_NAME}:(?:task|events|note)\b[^>]*-->\s*\Z")
NOTE_MARKER = f"<!-- {MARKER}:note -->"

SCHEMA = (
    """CREATE TABLE IF NOT EXISTS github_config(
       project_id TEXT PRIMARY KEY, repo TEXT NOT NULL, token TEXT NOT NULL DEFAULT '',
       enabled INTEGER NOT NULL DEFAULT 0, api_url TEXT NOT NULL,
       settings TEXT NOT NULL DEFAULT '{}', state TEXT NOT NULL DEFAULT '{}')""",
    # What was last pushed for a task. The repository is part of the key, so a project moved to another
    # repository starts clean there and keeps its bookkeeping for the old one.
    """CREATE TABLE IF NOT EXISTS github_issues(
       project_id TEXT NOT NULL, repo TEXT NOT NULL, task_id TEXT NOT NULL, number INTEGER, issue_id INTEGER,
       url TEXT, pushed TEXT NOT NULL DEFAULT '{}', events INTEGER NOT NULL DEFAULT 0, pending TEXT,
       PRIMARY KEY(project_id, repo, task_id))""",
    """CREATE TABLE IF NOT EXISTS github_labels(
       project_id TEXT NOT NULL, repo TEXT NOT NULL, key TEXT NOT NULL, name TEXT NOT NULL,
       PRIMARY KEY(project_id, repo, key))""",
    """CREATE TABLE IF NOT EXISTS github_comments(
       project_id TEXT NOT NULL, repo TEXT NOT NULL, comment_id INTEGER NOT NULL,
       PRIMARY KEY(project_id, repo, comment_id))""",
    "CREATE TABLE IF NOT EXISTS github_writes(at REAL NOT NULL)",
    "CREATE TABLE IF NOT EXISTS github_worker(id INTEGER PRIMARY KEY CHECK(id=1), owner TEXT NOT NULL, at REAL NOT NULL)",
)

LABEL_COLORS = {"project": "6f42c1", "status:todo": "cfd3d7", "status:in_progress": "1d76db",
                "status:blocked": "d73a4a", "status:review": "fbca04", "owner": "c5def5", "element": "bfdadc",
                "waiting": "f9a03f", "drift": "b60205", "priority:urgent": "d1343f", "priority:high": "e07a1f",
                "priority:medium": "c9a227", "priority:low": "5e8fd6"}
# A label of a task gets the color it has on the task board, which picks it from the name
# (labelColor in src/taskBoard.mjs, the tints of .tlabel in src/taskBoard.css).
TASK_LABEL_COLORS = ("e3edff", "e0f3e8", "fff0d4", "fae3e6", "efe4fb", "dff4f4", "fde6f3", "ebeef3")

# The language of the mirror is a setting of the integration, not of the browser that looks at the app:
# labels and comments on GitHub have to read the same for everyone.
TEXTS = {
    "pl": {
        "label.project": "projekt: {name}", "label.owner": "wykonawca: {name}", "label.element": "mapa: {name}",
        "label.status:todo": "stan: do zrobienia", "label.status:in_progress": "stan: w toku",
        "label.status:blocked": "stan: zablokowane", "label.status:review": "stan: do recenzji",
        "label.waiting": "czeka na Ciebie", "label.drift": "założenia zmienione",
        "label.priority:urgent": "priorytet: pilny", "label.priority:high": "priorytet: wysoki",
        "label.priority:medium": "priorytet: średni", "label.priority:low": "priorytet: niski",
        "desc.project": "Zadania projektu prowadzonego w Tenetmap",
        "desc.status": "Stan zadania, ustawia go Tenetmap",
        "desc.owner": "Wykonawca zadania w Tenetmap",
        "desc.element": "Element mapy projektu, do którego przypięto zadanie",
        "desc.waiting": "Wynik albo pytanie czeka na decyzję właściciela",
        "desc.drift": "Założenia zmieniły się po podjęciu zadania",
        "desc.priority": "Priorytet zadania, ustawia go Tenetmap",
        "desc.label": "Etykieta zadania w Tenetmap",
        "status.todo": "Do zrobienia", "status.in_progress": "W toku", "status.blocked": "Zablokowane",
        "status.review": "Do recenzji", "status.done": "Zakończone",
        "priority.urgent": "Pilny", "priority.high": "Wysoki", "priority.medium": "Średni", "priority.low": "Niski",
        "body.intro": "> Zadanie `{task}` z mapy projektu **{project}**. Prowadzi je Tenetmap: stan, wykonawcę "
                      "i treść zmienia aplikacja. Komentarze i własne etykiety dodawaj tutaj, komentarze trafią "
                      "do historii zadania.",
        "body.state": "Stan", "body.priority": "Priorytet", "body.owner": "Wykonawca",
        "body.reviewer": "Recenzent", "body.author": "Autor",
        "body.description": "Opis", "body.criteria": "Kryterium odbioru", "body.map": "Miejsce na mapie",
        "body.depends": "Zależy od", "body.note": "Notatka wykonawcy", "body.result": "Wynik",
        "body.feedback": "Do poprawy", "body.drift": "Założenia zmienione po podjęciu pracy",
        "body.questions": "Pytania do właściciela", "body.no_issue": "jeszcze bez issue",
        "body.revision": "rewizja {revision}",
        "truncated": "… (skrócono, pełna treść jest w aplikacji)",
        "event.task_claimed": "Podjęcie zadania", "event.task_result": "Wynik do recenzji",
        "event.task_accepted": "Wynik przyjęty", "event.task_changes_requested": "Prośba o poprawki",
        "event.question_asked": "Pytanie do właściciela", "event.question_answered": "Odpowiedź na pytanie",
        "event.question_dismissed": "Pytanie zamknięte bez odpowiedzi", "event.note": "Notatka",
        "event.task_reopened": "Zadanie otwarte ponownie", "event.task_deleted": "Zadanie usunięte",
        "event.state": "Stan: {before} → {after}", "event.minutes": "{minutes} min",
        "event.options": "Proponowane odpowiedzi",
        "kind.comment": "Komentarz", "kind.progress": "Postęp", "kind.finding": "Ustalenie",
        "kind.decision": "Decyzja", "kind.summary": "Podsumowanie",
        "removed": "Zadanie usunięto z mapy projektu (rewizja {revision}). Issue zamknięto jako nieplanowane.",
        "closed": "Issue zamknięto jako nieplanowane.",
        "commit": "{project}: rewizja {revision}",
        "readme": "# {project}\n\nKopia projektu `{id}` z Tenetmap, rewizja {revision}. Tę gałąź zapisuje "
                  "aplikacja po każdej zatwierdzonej zmianie mapy, nie edytuj jej ręcznie.\n\n"
                  "- `map.json`: węzły i strzałki mapy\n- `rules.md`: obowiązujące założenia projektu\n"
                  "- `project.json`: pełna kopia z zadaniami, historią i szkicami\n\n"
                  "Aby odtworzyć projekt, pobierz `project.json` i uruchom `tenetmap import project.json`.\n",
        "error.repo": "Podaj repozytorium w postaci właściciel/nazwa, np. anna/projekt.",
        "error.token": "Wklej token dostępu GitHuba.",
        "error.assignee": "Login GitHuba może mieć litery, cyfry i myślniki.",
        "error.branch": "Nazwa gałęzi może mieć litery, cyfry oraz znaki . _ / -.",
        "error.language": "Język kopii na GitHubie: pl albo en.",
        "error.auth": "GitHub odrzucił token. Wygeneruj nowy i wklej go w ustawieniach integracji.",
        "error.not_found": "GitHub nie widzi repozytorium {repo}. Sprawdź nazwę i to, czy token ma do niego dostęp.",
        "error.moved": "Repozytorium {repo} zmieniło nazwę albo właściciela. Wpisz aktualną nazwę.",
        "error.no_issues": "W repozytorium {repo} wyłączono Issues. Włącz je w ustawieniach repozytorium.",
        "error.permission": "Token nie ma uprawnienia do tej operacji. Nadaj mu „Issues: Read and write” "
                            "dla repozytorium {repo}. Odpowiedź GitHuba: {detail}",
        "error.public": "Repozytorium {repo} jest publiczne: zadania, komentarze i kopia mapy byłyby widoczne dla "
                        "wszystkich. Zaznacz zgodę na publiczne repozytorium albo wybierz prywatne.",
        "error.network": "Brak połączenia z GitHubem ({detail}). Ponowię próbę.",
        "error.offline": "Brak połączenia z GitHubem ({detail}). Nic nie zapisano. Sprawdź sieć i zapisz jeszcze raz.",
        "error.github": "GitHub odpowiedział błędem {status}: {detail}",
        "error.internal": "Synchronizacja przerwana przez błąd aplikacji. Szczegóły są w dzienniku serwera.",
        "paused.limit": "GitHub prosi o przerwę (limit żądań). Dokończę o {time} UTC.",
        "paused.budget": "Wysłano {count} zmian w ciągu godziny. Resztę dokończę o {time} UTC, żeby nie "
                         "przekroczyć limitu GitHuba.",
        "warn.backup": "Kopia mapy w gałęzi {branch} nie powstała: {detail}. Token potrzebuje uprawnienia "
                       "„Contents: Read and write”.",
        "warn.assignee": "GitHub nie pozwala przypisać issue do {login}. Ta osoba musi mieć dostęp do repozytorium.",
        "warn.dependencies": "To repozytorium nie obsługuje powiązań „blocked by”. Zależności są w treści issue.",
        "warn.task": "GitHub odrzucił zadanie „{task}”: {detail}. Pozostałe zadania są zsynchronizowane.",
        "error.scopes": "Token klasyczny nie ma zakresu „repo”. Zaznacz ten zakres albo użyj tokenu fine-grained "
                        "z uprawnieniami Issues i Contents: Read and write.",
    },
    "en": {
        "label.project": "project: {name}", "label.owner": "owner: {name}", "label.element": "map: {name}",
        "label.status:todo": "status: to do", "label.status:in_progress": "status: in progress",
        "label.status:blocked": "status: blocked", "label.status:review": "status: in review",
        "label.waiting": "waiting for you", "label.drift": "rules changed",
        "label.priority:urgent": "priority: urgent", "label.priority:high": "priority: high",
        "label.priority:medium": "priority: medium", "label.priority:low": "priority: low",
        "desc.project": "Tasks of a project kept in Tenetmap",
        "desc.status": "Task status, set by Tenetmap",
        "desc.owner": "Who works on the task in Tenetmap",
        "desc.element": "Element of the project map the task is pinned to",
        "desc.waiting": "A result or a question waits for the owner's decision",
        "desc.drift": "Rules changed after the task was claimed",
        "desc.priority": "Task priority, set by Tenetmap",
        "desc.label": "Label of a task in Tenetmap",
        "status.todo": "To do", "status.in_progress": "In progress", "status.blocked": "Blocked",
        "status.review": "In review", "status.done": "Done",
        "priority.urgent": "Urgent", "priority.high": "High", "priority.medium": "Medium", "priority.low": "Low",
        "body.intro": "> Task `{task}` from the map of project **{project}**. Tenetmap keeps it: the app changes "
                      "its status, owner and text. Add comments and your own labels here; comments go to the task "
                      "history.",
        "body.state": "Status", "body.priority": "Priority", "body.owner": "Owner",
        "body.reviewer": "Reviewer", "body.author": "Author",
        "body.description": "Description", "body.criteria": "Acceptance criteria", "body.map": "Place on the map",
        "body.depends": "Depends on", "body.note": "Owner's note", "body.result": "Result",
        "body.feedback": "To fix", "body.drift": "Rules changed since the work started",
        "body.questions": "Questions to the owner", "body.no_issue": "no issue yet",
        "body.revision": "revision {revision}",
        "truncated": "… (shortened, the app has the full text)",
        "event.task_claimed": "Task claimed", "event.task_result": "Result for review",
        "event.task_accepted": "Result accepted", "event.task_changes_requested": "Changes requested",
        "event.question_asked": "Question to the owner", "event.question_answered": "Answer to the question",
        "event.question_dismissed": "Question closed without an answer", "event.note": "Note",
        "event.task_reopened": "Task reopened", "event.task_deleted": "Task deleted",
        "event.state": "Status: {before} → {after}", "event.minutes": "{minutes} min",
        "event.options": "Suggested answers",
        "kind.comment": "Comment", "kind.progress": "Progress", "kind.finding": "Finding",
        "kind.decision": "Decision", "kind.summary": "Summary",
        "removed": "The task was removed from the project map (revision {revision}). The issue is closed as not planned.",
        "closed": "The issue is closed as not planned.",
        "commit": "{project}: revision {revision}",
        "readme": "# {project}\n\nA copy of project `{id}` from Tenetmap, revision {revision}. The app writes this "
                  "branch after every approved map change; do not edit it by hand.\n\n"
                  "- `map.json`: nodes and arrows of the map\n- `rules.md`: the binding project rules\n"
                  "- `project.json`: the full copy with tasks, history and drafts\n\n"
                  "To restore the project, download `project.json` and run `tenetmap import project.json`.\n",
        "error.repo": "Give the repository as owner/name, e.g. anna/project.",
        "error.token": "Paste a GitHub access token.",
        "error.assignee": "A GitHub login has letters, digits and hyphens.",
        "error.branch": "A branch name has letters, digits and the characters . _ / -.",
        "error.language": "Language of the copy on GitHub: pl or en.",
        "error.auth": "GitHub rejected the token. Create a new one and paste it in the integration settings.",
        "error.not_found": "GitHub does not see repository {repo}. Check the name and that the token can reach it.",
        "error.moved": "Repository {repo} was renamed or moved. Enter its current name.",
        "error.no_issues": "Issues are turned off in {repo}. Turn them on in the repository settings.",
        "error.permission": "The token may not do this. Give it “Issues: Read and write” for {repo}. "
                            "GitHub said: {detail}",
        "error.public": "Repository {repo} is public: tasks, comments and the map copy would be visible to everyone. "
                        "Confirm the public repository or choose a private one.",
        "error.network": "No connection to GitHub ({detail}). I will try again.",
        "error.offline": "No connection to GitHub ({detail}). Nothing was saved. Check the network and save again.",
        "error.github": "GitHub answered with error {status}: {detail}",
        "error.internal": "The sync stopped on an application error. The server log has the details.",
        "paused.limit": "GitHub asks for a break (request limit). I will finish at {time} UTC.",
        "paused.budget": "{count} changes were sent within an hour. I will finish the rest at {time} UTC to stay "
                         "under GitHub's limit.",
        "warn.backup": "The map copy in branch {branch} was not written: {detail}. The token needs "
                       "“Contents: Read and write”.",
        "warn.assignee": "GitHub will not assign issues to {login}. That person needs access to the repository.",
        "warn.dependencies": "This repository does not support “blocked by” links. Dependencies are in the issue text.",
        "warn.task": "GitHub refused task “{task}”: {detail}. The other tasks are in sync.",
        "error.scopes": "The classic token lacks the “repo” scope. Tick that scope or use a fine-grained token "
                        "with Issues and Contents: Read and write.",
    },
}


def _t(language, key, **params):
    text = TEXTS.get(language, TEXTS["en"]).get(key) or TEXTS["en"][key]
    return text.format(**params) if params else text


def _now():
    return datetime.now(timezone.utc)


def _iso(moment=None):
    return (moment or _now()).strftime("%Y-%m-%dT%H:%M:%SZ")


def _clock(epoch):
    return datetime.fromtimestamp(epoch, timezone.utc).strftime("%H:%M")


# --- storage ---------------------------------------------------------------------------------------------------

_SHARED = threading.RLock()
_connection = None  # (path, connection)


@contextmanager
def _db(durable=False):
    """The mirror's connection to the app database: one for the process, used by one thread at a time.
    A connection opened for every write would make SQLite fold its write-ahead log into the database
    each time it closed, with a sync to disk; the open one leaves that to SQLite's own schedule.

    Most of the bookkeeping can be found out again from GitHub, so it is not forced to disk on every
    write. durable is for the two notes that cannot: the intent to create something, written before
    the request, and the id of a comment that entered a task history."""
    global _connection
    default = Path(__file__).resolve().parent / ".local/map.sqlite3"
    path = Path(os.environ.get("MAP_DB", default)).resolve()
    with _SHARED:
        if _connection is None or _connection[0] != path:
            if _connection is not None:
                _connection[1].close()
                _connection = None
            path.parent.mkdir(parents=True, exist_ok=True)
            db = sqlite3.connect(path, timeout=15, isolation_level=None, check_same_thread=False)
            db.row_factory = sqlite3.Row
            for statement in SCHEMA:
                db.execute(statement)
            _connection = (path, db)
        db = _connection[1]
        db.execute("PRAGMA synchronous=" + ("FULL" if durable else "NORMAL"))
        try:
            yield db
        finally:
            if db.in_transaction:
                db.execute("ROLLBACK")


def _config(project_id):
    with _db() as db:
        row = db.execute("SELECT * FROM github_config WHERE project_id=?", (project_id,)).fetchone()
    if row is None:
        return None
    return dict(row, settings=json.loads(row["settings"]), state=json.loads(row["state"]))


class Superseded(Exception):
    """The owner changed the connection, or another server process took the mirror over, during a pass."""


def _set_state(project_id, epoch=None, **changes):
    """Merge fields into the runtime state of a mirror. None removes a field. A pass names the epoch of
    the connection it started with, and stops when the owner saved another one meanwhile."""
    with _db() as db:
        db.execute("BEGIN IMMEDIATE")
        try:
            row = db.execute("SELECT state FROM github_config WHERE project_id=?", (project_id,)).fetchone()
            state = json.loads(row["state"]) if row else None
            if epoch is not None and (state is None or state.get("epoch") != epoch):
                raise Superseded()
            if state is None:
                return {}
            for key, value in changes.items():
                if value is None:
                    state.pop(key, None)
                else:
                    state[key] = value
            db.execute("UPDATE github_config SET state=? WHERE project_id=?", (store._json(state), project_id))
            return state
        finally:
            db.execute("COMMIT")


_PROCESS = f"{os.getpid()}-{secrets.token_hex(4)}"


def _lease():
    """Only one server process mirrors a database: two would create every issue twice. The process that
    holds the lease renews it before every request; another one takes over once it falls silent."""
    now = time.time()
    with _db() as db:
        row = db.execute("SELECT owner,at FROM github_worker WHERE id=1").fetchone()
        if row and row["owner"] == _PROCESS and now - row["at"] < LEASE / 3:
            return True  # renewed a moment ago
        db.execute("BEGIN IMMEDIATE")
        row = db.execute("SELECT owner,at FROM github_worker WHERE id=1").fetchone()
        mine = row is None or row["owner"] == _PROCESS or now - row["at"] > LEASE
        if mine:
            db.execute("""INSERT INTO github_worker(id,owner,at) VALUES(1,?,?)
                          ON CONFLICT(id) DO UPDATE SET owner=excluded.owner,at=excluded.at""", (_PROCESS, now))
        db.execute("COMMIT")
    return mine


def _generation():
    with _db() as db:
        try:
            return db.execute("SELECT value FROM generation WHERE id=1").fetchone()[0]
        except (sqlite3.OperationalError, TypeError):
            return 0


def _notify_interface():
    """The interface reloads when the generation moves. Bookkeeping writes of the mirror are silent, so a
    pass that changed what the interface shows (issue links, the status of the mirror) moves it itself."""
    with _db() as db:
        try:
            db.execute("UPDATE generation SET value=value+1 WHERE id=1")
        except sqlite3.OperationalError:
            pass


def forget(project_id):
    """Drop the connection of a project with its token and bookkeeping. GitHub keeps its issues."""
    with _db() as db:
        db.execute("BEGIN IMMEDIATE")
        for table in ("github_config", "github_issues", "github_labels", "github_comments"):
            db.execute(f"DELETE FROM {table} WHERE project_id=?", (project_id,))
        db.execute("COMMIT")


# --- GitHub client ---------------------------------------------------------------------------------------------


class GitHubError(Exception):
    """GitHub refused a request. settled is False when the request may still have taken effect."""

    def __init__(self, status, detail="", settled=True, headers=None):
        super().__init__(f"GitHub {status}: {detail}")
        self.status, self.detail, self.settled, self.headers = status, detail, settled, headers or {}


class Unreachable(GitHubError):
    def __init__(self, detail):
        super().__init__(0, detail, settled=False)


class Paused(Exception):
    """GitHub's limits ask for a break until `until` (epoch seconds of this machine). precise is False
    when GitHub did not say for how long."""

    def __init__(self, until, reason="limit", precise=True):
        super().__init__(reason)
        self.until, self.reason, self.precise = until, reason, precise


def _log(line):
    """One line in the server log. It names the request and GitHub's answer, never the token or a body."""
    print("github: " + line, file=sys.stderr, flush=True)


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    # urllib would repeat a redirected POST as a GET and send the token to the new address.
    def redirect_request(self, *args, **kwargs):
        return None


_OPENER = urllib.request.build_opener(_NoRedirect)
_WRITE_LOCK = threading.Lock()
_last_write = 0.0


def _writes_last_hour():
    with _db() as db:
        row = db.execute("SELECT COUNT(*), MIN(at) FROM github_writes WHERE at>=?", (time.time() - 3600,)).fetchone()
    return row[0], row[1]


def _server_time(headers):
    try:
        return parsedate_to_datetime(headers.get("date")).timestamp()
    except (TypeError, ValueError, AttributeError):
        return None


class Client:
    def __init__(self, api_url, token, repo=None):
        self.api_url, self.token, self.repo = api_url.rstrip("/"), token, repo
        self.guard = None  # called before every request; a pass stops through it when it was superseded
        self.skew = 0.0  # GitHub's clock minus ours. The clock of a laptop or of WSL drifts after sleep.
        self.scopes = None  # scopes of a classic token; fine-grained tokens send none

    def repo_path(self, path=""):
        return f"/repos/{self.repo}{path}"

    def now(self):
        """The time on GitHub's clock, which stamps issues and comments."""
        return datetime.fromtimestamp(time.time() + self.skew, timezone.utc)

    def _seen(self, headers):
        headers = {key.lower(): value for key, value in headers.items()} if headers else {}
        moment = _server_time(headers)
        if moment is not None:
            self.skew = moment - time.time()
        if "x-oauth-scopes" in headers:
            self.scopes = {scope.strip() for scope in headers["x-oauth-scopes"].split(",") if scope.strip()}
        return headers

    def call(self, method, path, body=None, params=None, timeout=TIMEOUT):
        if self.guard:
            self.guard()
        url = self.api_url + path
        if params:
            url += "?" + urllib.parse.urlencode(params)
        headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": API_VERSION,
                   "User-Agent": USER_AGENT, "Authorization": "Bearer " + self.token}
        data = None
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode()
            headers["Content-Type"] = "application/json"
        request = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with _OPENER.open(request, timeout=timeout) as response:
                self._seen(response.headers)
                raw = response.read()
                return json.loads(raw) if raw else None
        except urllib.error.HTTPError as error:
            refusal = self._refusal(error, self._seen(error.headers))
            # The owner sees the message in the app; the log adds which request it answered.
            _log(f"{method} {path} -> {error.code} {getattr(refusal, 'detail', '') or 'rate limit'}")
            raise refusal from None
        except (urllib.error.URLError, http.client.HTTPException, OSError, ValueError) as error:
            reason = str(getattr(error, "reason", error)) or type(error).__name__
            _log(f"{method} {path} -> no answer ({reason})")
            raise Unreachable(reason) from None

    @staticmethod
    def _refusal(error, headers):
        try:
            detail = json.loads(error.read() or b"{}")
            message = str(detail.get("message") or "")
            for item in detail.get("errors") or []:
                if isinstance(item, dict):
                    message += " " + " ".join(str(item.get(key)) for key in ("resource", "field", "code", "message")
                                              if item.get(key))
        except (ValueError, AttributeError, OSError):
            message = ""
        message = message.strip()[:300] or str(error.reason or "")
        status = error.code
        limited = "rate limit" in message.lower() or "abuse" in message.lower()
        if status == 429 or (status == 403 and (limited or "retry-after" in headers
                                                 or headers.get("x-ratelimit-remaining") == "0")):
            now = time.time()
            if headers.get("retry-after", "").isdigit():
                return Paused(now + max(5, int(headers["retry-after"])))
            if headers.get("x-ratelimit-remaining") == "0" and headers.get("x-ratelimit-reset", "").isdigit():
                # The reset is on GitHub's clock, so the wait is measured on it as well.
                wait = int(headers["x-ratelimit-reset"]) - (_server_time(headers) or now)
                return Paused(now + max(5, wait + 1))
            return Paused(now + 60, precise=False)
        return GitHubError(status, message, settled=status < 500, headers=headers)

    def get(self, path, params=None):
        return self.call("GET", path, params=params)

    def pages(self, path, params=None, limit=50):
        """Every item of a paginated list, 100 a page."""
        for page in range(1, limit + 1):
            items = self.get(path, {**(params or {}), "per_page": 100, "page": page})
            yield from items
            if len(items) < 100:
                return

    def write(self, method, path, body=None, timeout=TIMEOUT):
        """A request that changes GitHub: spaced out and counted against the hourly budget."""
        global _last_write
        with _WRITE_LOCK:
            count, oldest = _writes_last_hour()
            if count >= HOURLY_WRITES:
                raise Paused(oldest + 3600, "budget")
            wait = _last_write + MIN_WRITE_INTERVAL - time.monotonic()
            if wait > 0:
                time.sleep(wait)
            try:
                return self.call(method, path, body, timeout=timeout)
            finally:
                _last_write = time.monotonic()
                with _db() as db:
                    db.execute("INSERT INTO github_writes VALUES(?)", (time.time(),))


# --- text ------------------------------------------------------------------------------------------------------

_FENCE = re.compile(r" {0,3}(`{3,}|~{3,})")
_MENTION = re.compile(r"(?<![A-Za-z0-9_`])@(?=[A-Za-z0-9])")


def _quiet(text):
    """Text from the app must not notify GitHub users, so a zero-width space breaks every @mention
    outside code. Code is left alone, because people copy it."""
    lines, fence = [], None
    for line in text.split("\n"):
        mark = _FENCE.match(line)
        if fence:
            lines.append(line)
            if mark and mark[1][0] == fence[0] and len(mark[1]) >= len(fence):
                fence = None
        elif mark:
            fence = mark[1]
            lines.append(line)
        else:
            parts = re.split(r"(`+[^`]*`+)", line)
            lines.append("".join(part if index % 2 else _MENTION.sub("@​", part)
                                 for index, part in enumerate(parts)))
    return "\n".join(lines)


def _inline(text):
    """One line of plain text inside Markdown."""
    return _quiet(re.sub(r"\s+", " ", str(text)).strip())


def _clip(text, limit, language):
    note = "\n\n" + _t(language, "truncated")
    return text if len(text) <= limit else text[: limit - len(note)].rstrip() + note


def _label_text(text):
    # A comma would split the name in GitHub's label filters.
    text = re.sub(r"\s+", " ", str(text).replace(",", " ")).strip()
    return text if len(text) <= MAX_LABEL else text[: MAX_LABEL - 1].rstrip() + "…"


def _task_labels(task):
    """Labels of a task under the names GitHub takes, each once: GitHub tells label names apart without
    regard to letter case."""
    names = []
    for value in task.get("labels") or []:
        name = _label_text(value) if isinstance(value, str) else ""
        if name and name.casefold() not in {known.casefold() for known in names}:
            names.append(name)
    return names


def _task_label_color(name):
    number = 0
    for char in name.lower():
        number = (number * 31 + ord(char)) & 0xFFFFFFFF
    return TASK_LABEL_COLORS[number % len(TASK_LABEL_COLORS)]


def _blob_sha(content):
    return hashlib.sha1(b"blob %d\0" % len(content) + content).hexdigest()


def _pretty(value):
    return (json.dumps(value, ensure_ascii=False, indent=1, sort_keys=True) + "\n").encode()


def task_marker(project_id, task_id):
    return f"<!-- {MARKER}:task {project_id}/{task_id} -->"


def events_marker(project_id, task_id, start, end):
    return f"<!-- {MARKER}:events {project_id}/{task_id} {start}-{end} -->"


def task_events(data, task_id):
    """The history of one task in the order it happened; the position of an event is its stable number."""
    return [event for event in data["history"] if event.get("task_id") == task_id
            and str(event.get("event", "")).startswith(("task_", "question_"))]


# --- one pass over one project ---------------------------------------------------------------------------------


class Mirror:
    def __init__(self, cfg, client=None):
        self.cfg, self.pid, self.repo = cfg, cfg["project_id"], cfg["repo"]
        self.settings, self.state = cfg["settings"], cfg["state"]
        self.epoch = self.state.get("epoch")
        self.language = self.settings.get("language") if self.settings.get("language") in LANGUAGES else "en"
        self.client = client or Client(cfg["api_url"], cfg["token"], cfg["repo"])
        self.client.guard = self.check
        self.assignee = self.settings.get("assignee") or ""
        self.visible = False  # this pass changed something the interface shows
        self.again = False  # this pass left work that only another full pass finishes
        self.notified = time.monotonic()
        # Warnings about single tasks are found anew in every pass; the others stay until their cause is gone.
        self.warnings = {key: text for key, text in (self.state.get("warnings") or {}).items()
                         if not key.startswith("task:")}
        if not self.assignee:
            self.warnings.pop("assignee", None)

    def t(self, key, **params):
        return _t(self.language, key, **params)

    def check(self):
        """Before every request: stop when the owner changed the connection under this pass, or when
        another server process mirrors this database now."""
        cfg = _config(self.pid)
        if cfg is None or not cfg["enabled"] or cfg["state"].get("epoch") != self.epoch or not _lease():
            raise Superseded()

    def remember(self, **changes):
        self.state = _set_state(self.pid, self.epoch, **changes)

    # bookkeeping

    def load_rows(self):
        with _db() as db:
            rows = db.execute("SELECT * FROM github_issues WHERE project_id=? AND repo=?",
                              (self.pid, self.repo)).fetchall()
            labels = db.execute("SELECT key,name FROM github_labels WHERE project_id=? AND repo=?",
                                (self.pid, self.repo)).fetchall()
        self.rows = {row["task_id"]: dict(row, pushed=json.loads(row["pushed"]),
                                          pending=json.loads(row["pending"]) if row["pending"] else None)
                     for row in rows}
        self.labels = {row["key"]: row["name"] for row in labels}

    def save_row(self, task_id, durable=False, **fields):
        row = self.rows.setdefault(task_id, dict(task_id=task_id, number=None, issue_id=None, url=None,
                                                 pushed={}, events=0, pending=None))
        row.update(fields)
        with _db(durable) as db:
            db.execute("""INSERT INTO github_issues(project_id,repo,task_id,number,issue_id,url,pushed,events,pending)
                          VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(project_id,repo,task_id) DO UPDATE SET
                          number=excluded.number,issue_id=excluded.issue_id,url=excluded.url,pushed=excluded.pushed,
                          events=excluded.events,pending=excluded.pending""",
                       (self.pid, self.repo, task_id, row["number"], row["issue_id"], row["url"],
                        store._json(row["pushed"]), row["events"],
                        store._json(row["pending"]) if row["pending"] else None))
        return row

    def save_label(self, key, name):
        self.labels[key] = name
        with _db() as db:
            db.execute("""INSERT INTO github_labels VALUES(?,?,?,?) ON CONFLICT(project_id,repo,key)
                          DO UPDATE SET name=excluded.name""", (self.pid, self.repo, key, name))

    def issue_path(self, row, tail=""):
        return self.client.repo_path(f"/issues/{row['number']}{tail}")

    def linked(self, task_id):
        row = self.rows.get(task_id)
        return row if row and row["number"] else None

    def attempt(self, task_id, pending, method, path, body):
        """A request that must not happen twice. The intent is written down first; it stays when the
        request ends without an answer, and the next pass then looks at GitHub before repeating it."""
        self.save_row(task_id, durable=True, pending=pending)
        try:
            return self.client.write(method, path, body)
        except GitHubError as error:
            if error.settled:
                self.save_row(task_id, pending=None)
            raise
        except (Paused, Superseded):
            self.save_row(task_id, pending=None)  # refused before it reached GitHub's data
            raise

    def tick(self):
        """Something the interface shows has changed. A long first pass tells it now and then, so issue
        links appear while the pass still runs."""
        self.visible = True
        if time.monotonic() - self.notified > NOTIFY_INTERVAL:
            self.notified = time.monotonic()
            _notify_interface()

    # what the app holds

    def read(self):
        data = self.data = store.map_data(self.pid)
        self.tasks = {task["id"]: task for task in data["tasks"]}
        self.elements = {item["id"]: item for item in data["nodes"] + data["edges"]}
        self.questions = {item["id"]: item for item in data.get("questions", [])}
        self.owner_name = team.owner_name()
        self.open_questions = {}
        for item in self.questions.values():
            if item.get("status") == "open" and item.get("task_id"):
                self.open_questions.setdefault(item["task_id"], []).append(item)
        self.drift = {task["id"]: store._task_drift(data, task) for task in data["tasks"]}
        self.events = {task_id: task_events(data, task_id) for task_id in self.tasks}
        self.spelling = {}  # a label of tasks as the first task that has it writes it
        for task in data["tasks"]:
            for name in _task_labels(task):
                self.spelling.setdefault(name.casefold(), name)

    def status_name(self, status):
        return self.t("status." + status) if status in store.TASK_STATES else str(status)

    def element_name(self, key):
        item = self.elements.get(key)
        if item is None:
            return key
        if item.get("label"):
            return item["label"]
        if "source" in item:
            return f"{self.element_name(item['source'])} → {self.element_name(item['target'])}"
        return key

    def waits(self, task):
        review = task["status"] == "review" and task.get("reviewer") in (None, "", self.owner_name)
        return review or bool(self.open_questions.get(task["id"]))

    def label_keys(self, task):
        keys = ["project"]
        if task["status"] != "done":
            keys.append("status:" + task["status"])
        if task.get("priority") in store.TASK_PRIORITIES:
            keys.append("priority:" + task["priority"])
        if task.get("owner"):
            keys.append("owner:" + task["owner"])
        keys += ["element:" + key for key in task.get("anchors", [])[:MAX_ELEMENT_LABELS] if key in self.elements]
        keys += ["label:" + name.casefold() for name in _task_labels(task)]
        if task["status"] != "done" and self.waits(task):
            keys.append("waiting")
        if self.drift.get(task["id"]):
            keys.append("drift")
        return keys

    def label_spec(self, key):
        kind, _, value = key.partition(":")
        if kind == "label":  # the owner's own name, as it is on the task board
            name = self.spelling.get(value, value)
            return name, _task_label_color(name), self.t("desc.label")[:100]
        if kind == "project":
            name = self.t("label.project", name=self.data["name"])
        elif kind in ("status", "priority"):
            name = self.t("label." + key)
        elif kind == "owner":
            name = self.t("label.owner", name=value)
        elif kind == "element":
            name = self.t("label.element", name=self.element_name(value))
        else:
            name = self.t("label." + kind)
        color = LABEL_COLORS.get(key) or LABEL_COLORS[kind]
        return _label_text(name), color, self.t("desc." + kind)[:100]

    def body(self, task):
        t, pid = self.t, self.pid
        facts = [f"**{t('body.state')}:** {self.status_name(task['status'])}"]
        if task.get("priority") in store.TASK_PRIORITIES:
            facts.append(f"**{t('body.priority')}:** {t('priority.' + task['priority'])}")
        for field, key in (("owner", "body.owner"), ("reviewer", "body.reviewer"), ("created_by", "body.author")):
            if task.get(field):
                facts.append(f"**{t(key)}:** {_inline(task[field])}")
        parts = [t("body.intro", task=task["id"], project=_inline(self.data["name"])), " · ".join(facts)]

        def section(key, text):
            if text and str(text).strip():
                parts.append(f"### {t(key)}\n\n{text}")

        budget = MAX_BODY // 4
        section("body.description", _clip(_quiet(task.get("description") or ""), budget, self.language))
        section("body.criteria", _clip(_quiet(task.get("criteria") or ""), budget // 2, self.language))
        section("body.map", "\n".join(f"- {_inline(self.element_name(key))} (`{key}`)"
                                      for key in task.get("anchors", []) if key in self.elements))
        depends = []
        for key in task.get("depends", []):
            other, row = self.tasks.get(key), self.linked(key)
            label = _inline(other["label"]) if other else key
            if row:
                depends.append(f"- #{row['number']} {label} (`{key}`)")
            else:
                depends.append(f"- {label} (`{key}`) · {t('body.no_issue')}")
        section("body.depends", "\n".join(depends))
        questions = []
        for item in self.open_questions.get(task["id"], []):
            questions.append(f"- **{_inline(item['asked_by'])}:** {_inline(item['question'])}")
            questions += [f"  - {_inline(option)}" for option in item.get("options", [])]
        section("body.questions", "\n".join(questions))
        section("body.note", _clip(_quiet(task.get("note") or ""), budget // 2, self.language))
        section("body.result", _clip(_quiet(task.get("result") or ""), budget, self.language))
        section("body.feedback", _clip(_quiet(task.get("review_feedback") or ""), budget // 2, self.language))
        section("body.drift", "\n".join(
            f"- {_inline(item['label'] or item['id'])} (`{item['id']}`, "
            f"{t('body.revision', revision=item['changed_revision'])})" for item in self.drift.get(task["id"], [])[:20]))
        marker = task_marker(pid, task["id"])
        return _clip("\n\n".join(parts), MAX_BODY - len(marker) - 2, self.language) + "\n\n" + marker

    def wanted(self, task):
        done = task["status"] == "done"
        return dict(title=_inline(task["label"])[:MAX_TITLE], body=self.body(task),
                    state="closed" if done else "open", reason="completed" if done else None,
                    labels=self.label_keys(task),
                    assign=bool(self.assignee) and not done and self.waits(task))

    def fingerprint(self, want):
        """What an issue should look like, in one value. It holds label names, not keys, so a renamed
        label reaches every issue that carries it."""
        return hashlib.sha256(store._json(dict(want, labels=self.label_names(want["labels"]))).encode()).hexdigest()

    # labels

    def shared(self, name):
        """Another project mirrored into this repository uses a label of this name, so it is not ours to rename."""
        with _db() as db:
            names = db.execute("SELECT name FROM github_labels WHERE repo=? AND project_id<>?",
                               (self.repo, self.pid)).fetchall()
        return name.casefold() in {row["name"].casefold() for row in names}

    def ensure_labels(self):
        needed = []
        for want in self.want.values():
            needed += [key for key in want["labels"] if key not in needed]
        needed.sort(key=lambda key: key.startswith("label:"))  # the mirror's own names are settled first
        taken = {name.casefold(): key for key, name in self.labels.items() if not key.startswith("retired:")}
        existing = None  # the labels of the repository, asked for once and only when one may be missing
        for key in needed:
            name, color, description = self.label_spec(key)
            base, number = name, 1
            while taken.get(name.casefold(), key) != key:  # two elements with one name still get two labels
                number += 1
                suffix = f" ·{number}"
                name = base[: MAX_LABEL - len(suffix)] + suffix
            current = self.labels.get(key)
            if current == name:
                continue
            if current is not None and key.startswith("label:") and current.casefold() == name.casefold():
                continue  # the same label to GitHub; the repository keeps its spelling, color and description
            renamed = False
            if current is not None:
                taken.pop(current.casefold(), None)
                retire = True
                if not self.shared(current):
                    try:
                        path = self.client.repo_path("/labels/" + urllib.parse.quote(current, safe=""))
                        self.client.write("PATCH", path, {"new_name": name, "color": color, "description": description})
                        renamed = True
                        if existing is not None:
                            existing.pop(current.casefold(), None)
                            existing[name.casefold()] = name
                    except GitHubError as error:
                        if error.status not in (404, 422):
                            raise
                        retire = error.status == 422  # 404: removed on GitHub by hand, so no issue carries it
                if not renamed and retire:
                    # The old label stays on GitHub: another project uses it, or the new name already
                    # exists there. Our issues drop it as they are updated.
                    self.save_label("retired:" + current.casefold(), current)
            if not renamed:
                if existing is None:
                    existing = {label["name"].casefold(): label["name"]
                                for label in self.client.pages(self.client.repo_path("/labels"))}
                found = existing.get(name.casefold())
                if found is None:
                    try:
                        self.client.write("POST", self.client.repo_path("/labels"),
                                          {"name": name, "color": color, "description": description})
                    except GitHubError as error:
                        if error.status != 422:  # 422: someone made a label of this name just now; it is adopted
                            raise
                    existing[name.casefold()] = name
                elif key.startswith("label:"):
                    name = found  # a label that the repository already has is adopted as it is written there
            taken[name.casefold()] = key
            self.save_label(key, name)

    def drop_retired(self):
        """Every issue has its current labels now, so retired names are nobody's business any more."""
        retired = [key for key in self.labels if key.startswith("retired:")]
        if retired:
            with _db() as db:
                db.executemany("DELETE FROM github_labels WHERE project_id=? AND repo=? AND key=?",
                               [(self.pid, self.repo, key) for key in retired])
            for key in retired:
                del self.labels[key]

    def label_names(self, keys):
        return [self.labels[key] for key in keys if key in self.labels]

    # issues

    def find_issues(self):
        """Issues of this project that already exist in the repository, by the marker at the end of the body.
        The oldest issue with a marker is the one the mirror made; a later one is somebody's copy of its text."""
        name = self.labels.get("project") or self.label_spec("project")[0]
        found = {}
        for issue in self.client.pages(self.client.repo_path("/issues"), {"labels": name, "state": "all",
                                                                          "sort": "created", "direction": "asc"}):
            mark = TASK_MARKER.search(issue.get("body") or "")
            if (mark and mark[1] == self.pid and "pull_request" not in issue
                    and issue.get("author_association") in TRUSTED_AUTHORS):
                found.setdefault(mark[2], issue)
        return found

    def adopt(self, task_id, issue):
        """Link an issue found on GitHub. Its comments tell how much of the history it already holds."""
        posted = 0
        for comment in self.client.pages(self.client.repo_path(f"/issues/{issue['number']}/comments")):
            mark = EVENTS_MARKER.search(comment.get("body") or "")
            if (mark and (mark[1], mark[2]) == (self.pid, task_id)
                    and comment.get("author_association") in TRUSTED_AUTHORS):
                posted = max(posted, int(mark[4]))
        self.tick()
        return self.save_row(task_id, number=issue["number"], issue_id=issue["id"], url=issue["html_url"],
                             pushed={}, events=posted, pending=None)

    def ensure_issue(self, task):
        task_id = task["id"]
        row = self.rows.get(task_id)
        if row and row["number"]:
            return row
        if row and row["pending"] and row["pending"].get("op") == "create":
            # The last attempt ended without an answer. The issue may exist, so look before creating another.
            issue = self.find_issues().get(task_id)
            if issue:
                return self.adopt(task_id, issue)
        want = self.want[task_id]
        issue = self.attempt(task_id, dict(op="create"), "POST", self.client.repo_path("/issues"),
                             {"title": want["title"], "body": want["body"],
                              "labels": self.label_names(want["labels"])})
        row = self.save_row(task_id, number=issue["number"], issue_id=issue["id"], url=issue["html_url"],
                            pushed={}, events=0, pending=None)
        self.tick()
        if want["state"] == "open" and not want["assign"]:
            row["pushed"] = {"fp": self.fingerprint(want), **self.own_labels(want)}
            self.save_row(task_id)
        return row

    def exists(self, row):
        """Whether the issue of a row is still in the repository. A deleted issue answers 404 or 410,
        one moved to another repository answers with a redirect."""
        try:
            self.client.get(self.issue_path(row))
        except GitHubError as error:
            if error.status in (301, 404, 410):
                return False
            raise
        return True

    def vanished(self, row, error):
        """Whether a refusal means that the issue itself is gone while the repository is in reach. Only
        then may the task get a new issue: a token that lost access answers 404 as well."""
        if error.status not in (301, 404, 410):
            return False
        repository = self.client.get(self.client.repo_path())  # raises when the repository is out of reach
        if not repository.get("has_issues", True):
            raise GitHubError(410, "Issues are disabled")
        return not self.exists(row)

    def recreate(self, task):
        """The issue of a task was deleted on GitHub or moved away. The task still exists, so it gets a
        new issue with its whole history. Issues that point at the old one follow in the next pass."""
        self.save_row(task["id"], number=None, issue_id=None, url=None, pushed={}, events=0, pending=None)
        self.again = True
        self.ensure_issue(task)
        self.update_issue(task)

    def step(self, task, action, signature):
        """One step for one task. An issue that vanished from GitHub is made anew and the step repeats.
        A refusal that concerns this task alone is noted and the pass goes on with the others; the step
        is not tried again until its input, the signature, changes."""
        task_id, name = task["id"], action.__name__
        refused = (self.rows.get(task_id) or {}).get("pushed", {}).get("refused") or {}
        if name in refused and refused[name][0] == signature:
            self.warnings["task:" + task_id] = self.t("warn.task", task=_inline(task["label"]), detail=refused[name][1])
            return
        try:
            try:
                action(task)
            except GitHubError as error:
                row = self.linked(task_id)
                if not (row and self.vanished(row, error)):
                    raise
                self.recreate(task)
                action(task)
        except GitHubError as error:
            if error.status != 422:
                raise
            row = self.save_row(task_id)
            row["pushed"] = {**row["pushed"], "refused": {**(row["pushed"].get("refused") or {}),
                                                         name: [signature, error.detail]}}
            self.save_row(task_id)
            self.warnings["task:" + task_id] = self.t("warn.task", task=_inline(task["label"]), detail=error.detail)

    def own_labels(self, want):
        """The labels of a task that an issue carries because the mirror put them there."""
        names = [self.labels[key] for key in want["labels"] if key.startswith("label:") and key in self.labels]
        return {"labels": names} if names else {}

    def update_issue(self, task):
        task_id = task["id"]
        row, want = self.rows[task_id], self.want[task_id]
        fingerprint = self.fingerprint(want)
        if row["pushed"].get("fp") == fingerprint:
            return
        issue = self.client.get(self.issue_path(row))
        patch = {}
        if issue.get("title") != want["title"]:
            patch["title"] = want["title"]
        if (issue.get("body") or "") != want["body"]:
            patch["body"] = want["body"]
        if issue.get("state") != want["state"] or (want["state"] == "closed"
                                                   and issue.get("state_reason") != want["reason"]):
            patch["state"] = want["state"]
            patch["state_reason"] = want["reason"] if want["state"] == "closed" else "reopened"
        remote = [label["name"] if isinstance(label, dict) else label for label in issue.get("labels", [])]
        names = self.label_names(want["labels"])
        # The labels of state are the mirror's alone. A label of a task can also be one that people use on
        # GitHub, so the mirror takes off an issue only those that it put there itself.
        ours = {name.casefold() for key, name in self.labels.items() if not key.startswith("label:")}
        ours |= {name.casefold() for name in [*names, *(row["pushed"].get("labels") or [])]}
        target = [name for name in remote if name.casefold() not in ours] + names
        if sorted(name.casefold() for name in target) != sorted(name.casefold() for name in remote):
            patch["labels"] = target
        if self.assignee:
            logins = [user["login"] for user in issue.get("assignees") or []]
            assigned = self.assignee.casefold() in {login.casefold() for login in logins}
            if want["assign"] and not assigned:
                patch["assignees"] = logins + [self.assignee]
            elif not want["assign"] and assigned:
                patch["assignees"] = [login for login in logins if login.casefold() != self.assignee.casefold()]
        if patch:
            try:
                self.client.write("PATCH", self.issue_path(row), patch)
                if "assignees" in patch:
                    self.warnings.pop("assignee", None)
            except GitHubError as error:
                if error.status != 422 or "assignees" not in patch or "assignees" not in error.detail:
                    raise
                # GitHub assigns only people with access to the repository. The rest of the change still goes.
                self.warnings["assignee"] = self.t("warn.assignee", login=self.assignee)
                patch.pop("assignees")
                if patch:
                    self.client.write("PATCH", self.issue_path(row), patch)
        row["pushed"] = {**{k: v for k, v in row["pushed"].items() if k == "blocked_by"}, "fp": fingerprint,
                         **self.own_labels(want)}
        self.save_row(task_id)

    # comments

    def event_block(self, event, old):
        t, kind = self.t, event.get("event")
        if event.get("origin"):
            return None  # a comment written on GitHub is already there
        head, text = [f"**{_inline(event.get('actor') or '?')}**"], ""
        if kind == "task_comment":
            head.append(t("kind." + event.get("kind", "progress")) if event.get("kind") in store.TASK_COMMENT_KINDS
                        else t("kind.progress"))
            if event.get("minutes"):
                head.append(t("event.minutes", minutes=event["minutes"]))
            text = event.get("comment") or ""
        elif kind in ("task_updated", "task_reopened"):
            if kind == "task_reopened":
                head.append(t("event.task_reopened"))
            if event.get("before") != event.get("after"):
                head.append(t("event.state", before=self.status_name(event.get("before")),
                              after=self.status_name(event.get("after"))))
            elif kind == "task_updated":
                head.append(t("event.note"))
            text = event.get("note") or ""
        elif kind == "task_result":
            head.append(t("event.task_result"))
            text = event.get("result") or ""
        elif kind in ("task_accepted", "task_changes_requested"):
            head.append(t("event." + kind))
            text = event.get("feedback") or ""
        elif kind in ("question_asked", "question_answered", "question_dismissed"):
            head.append(t("event." + kind))
            item = self.questions.get(event.get("question_id")) or {}
            question = item.get("question") or event.get("label") or ""
            if kind == "question_asked":
                text = question
                if item.get("options"):
                    text += f"\n\n{t('event.options')}:\n" + "\n".join(f"- {option}" for option in item["options"])
                if item.get("context"):
                    text += "\n\n" + item["context"]
            else:
                text = "\n".join("> " + line for line in question.split("\n"))
                if item.get("answer"):
                    text += "\n\n" + item["answer"]
        elif kind == "task_claimed":
            head.append(t("event.task_claimed"))
        else:
            # A task created, edited or deleted shows on the issue itself, in its text, labels and state.
            # So does the outcome of an event that the app got later and the mirror has no words for yet.
            return None
        if old and event.get("time"):
            head.append(str(event["time"])[:16].replace("T", " ") + " UTC")
        block = " · ".join(head)
        if text.strip():
            block += "\n\n" + _clip(_quiet(text.strip()), MAX_BODY - 2000, self.language)
        return block

    def comment_chunks(self, task_id, start):
        """New events of a task as comment texts. One comment holds as many events as fit, so a burst
        of updates costs one request."""
        events = self.events[task_id]
        cutoff = _now() - timedelta(minutes=10)
        chunks, blocks, first, size = [], [], start, 0

        def close(end):
            if blocks:
                chunks.append((first, end, "\n\n---\n\n".join(blocks)))

        for index in range(start, len(events)):
            event = events[index]
            try:
                old = datetime.fromisoformat(str(event.get("time")).replace("Z", "+00:00")) < cutoff
            except ValueError:
                old = False
            block = self.event_block(event, old)
            if block is None:
                continue
            if blocks and size + len(block) > MAX_BODY - 500:
                close(index)
                blocks, first, size = [], index, 0
            blocks.append(block)
            size += len(block) + 10
        close(len(events))
        return chunks

    def comment_exists(self, row, pending):
        wanted = (self.pid, row["task_id"], str(pending["from"]), str(pending["to"]))
        for comment in self.client.pages(self.issue_path(row, "/comments")):
            mark = EVENTS_MARKER.search(comment.get("body") or "")
            if mark and mark.groups() == wanted and comment.get("author_association") in TRUSTED_AUTHORS:
                return True
        return False

    def post_events(self, task):
        task_id = task["id"]
        row = self.rows[task_id]
        pending = row["pending"]
        if pending and pending.get("op") == "comment":
            # The last attempt ended without an answer; the comment may already be there.
            if self.comment_exists(row, pending):
                row = self.save_row(task_id, events=pending["to"], pending=None)
            else:
                row = self.save_row(task_id, pending=None)
        total = len(self.events[task_id])
        if row["events"] >= total:
            return
        for start, end, text in self.comment_chunks(task_id, row["events"]):
            self.attempt(task_id, {"op": "comment", "from": start, "to": end}, "POST",
                         self.issue_path(row, "/comments"),
                         {"body": text + "\n\n" + events_marker(self.pid, task_id, start, end)})
            self.save_row(task_id, events=end, pending=None)
        if row["events"] < total:  # the rest of the history needs no comment
            self.save_row(task_id, events=total)

    # dependencies

    def link_dependencies(self, task):
        if self.state.get("dependencies") == "unsupported":
            return
        task_id = task["id"]
        row = self.rows[task_id]
        have = dict(row["pushed"].get("blocked_by") or {})
        want = {key: self.rows[key]["issue_id"] for key in task.get("depends", []) if self.linked(key)}
        if have == want:
            return
        base = self.issue_path(row, "/dependencies/blocked_by")
        for key, issue_id in want.items():
            if have.get(key) == issue_id:
                continue
            try:
                self.client.write("POST", base, {"issue_id": issue_id})
            except GitHubError as error:
                if error.status in (404, 410):
                    if not self.exists(row):
                        raise  # this issue is gone: step() makes a new one and repeats
                    if not self.exists(self.rows[key]):
                        # The issue of the prerequisite is gone. Its task notices that in the next pass.
                        self.rows[key]["pushed"].pop("fp", None)
                        self.save_row(key)
                        self.again = True
                        continue
                    # Both issues exist, so this GitHub has no dependencies. The issue text lists them too.
                    self.remember(dependencies="unsupported")
                    self.warnings["dependencies"] = self.t("warn.dependencies")
                    return
                if error.status != 422:  # 422: already linked
                    raise
            have[key] = issue_id
            row["pushed"]["blocked_by"] = have
            self.save_row(task_id)
        for key, issue_id in list(have.items()):
            if key in want:
                continue
            try:
                self.client.write("DELETE", f"{base}/{issue_id}")
            except GitHubError as error:
                if error.status not in (404, 410, 422):
                    raise
            have.pop(key)
            row["pushed"]["blocked_by"] = have
            self.save_row(task_id)

    def farewell(self, task_id):
        """What the issue of a task that left the project says last: who deleted the task, when the history knows."""
        for event in reversed(task_events(self.data, task_id)):
            if event.get("event") == "task_deleted":
                return f"**{_inline(event.get('actor') or '?')}** · {self.t('event.task_deleted')}\n\n{self.t('closed')}"
            if event.get("event") == "task_created":
                break  # this task was made after the last deletion, and left the project some other way
        return self.t("removed", revision=self.data["revision"])

    def close_removed(self):
        """A task removed from the project keeps its issue as a record, closed as not planned. When a task
        with the same ID comes back, update_issue opens that issue again."""
        for task_id, row in list(self.rows.items()):
            if task_id in self.tasks or not row["number"] or row["pushed"].get("removed") == 2:
                continue
            try:
                if not row["pushed"].get("removed"):
                    self.client.write("PATCH", self.issue_path(row), {"state": "closed", "state_reason": "not_planned"})
                    self.save_row(task_id, pushed={"removed": 1})
                self.client.write("POST", self.issue_path(row, "/comments"),
                                  {"body": self.farewell(task_id) + "\n\n" + NOTE_MARKER})
            except GitHubError as error:
                if error.status not in (301, 404, 410):
                    raise
            self.save_row(task_id, pushed={"removed": 2})

    # files in the branch

    def files(self):
        document = transfer.export_project(self.pid)
        project = document["project"]
        # The export stamps the time it was made. The copy has to change only when the project does.
        times = [event.get("time") for event in project.get("history", []) if event.get("time")]
        document["exported_at"] = max(times) if times else None
        chart = {key: project[key] for key in ("id", "name", "revision", "nodes", "edges")}
        rules = store.rules_markdown(store.project_rules(self.pid, full=True))
        readme = self.t("readme", project=project["name"], id=self.pid, revision=project["revision"])
        return {f"{self.pid}/README.md": readme.encode(), f"{self.pid}/map.json": _pretty(chart),
                f"{self.pid}/rules.md": rules.encode(), f"{self.pid}/project.json": _pretty(document)}

    def backup(self, generation):
        """Commit the map, the rules and the full export to the branch when they changed."""
        if not self.settings.get("backup", True):
            self.warnings.pop("backup", None)
            return
        if generation is not None and self.state.get("files_generation") == generation:
            return
        now, revision = time.time(), self.data["revision"]
        if self.state.get("files_revision") == revision and now - self.state.get("files_at", 0) < FILES_INTERVAL:
            return
        if now - self.state.get("files_failed_at", 0) < FILES_INTERVAL:
            return  # the token may not write files; asking again in every pass would only use up requests
        branch = self.settings.get("branch") or BRANCH
        try:
            commit = self.commit_files(branch, self.files(), self.t("commit", project=self.data["name"],
                                                                     revision=revision))
        except GitHubError as error:
            if error.status not in (403, 404, 409, 422):
                raise
            self.warnings["backup"] = self.t("warn.backup", branch=branch, detail=error.detail or error.status)
            self.remember(files_generation=generation, files_failed_at=now)
            return
        self.warnings.pop("backup", None)
        changes = dict(files_generation=generation, files_revision=revision, files_at=now, files_failed_at=None)
        if commit:
            changes["files_commit"] = commit
        self.remember(**changes)

    def commit_files(self, branch, files, message):
        client, git = self.client, self.client.repo_path("/git")
        ref = "/ref/heads/" + urllib.parse.quote(branch, safe="/")
        parent, base_tree, remote = None, None, {}
        signature = _identity(client.api_url, client.get("/user"))
        try:
            parent = client.get(git + ref)["object"]["sha"]
        except GitHubError as error:
            if error.status == 409:
                # An empty repository has no objects yet, and only the contents API can make the first commit.
                client.write("PUT", client.repo_path("/contents/README.md"),
                             {"message": "Tenetmap", "content": base64.b64encode(b"# Tenetmap\n").decode(),
                              **({"committer": signature} if signature else {})})
            elif error.status != 404:
                raise
        if parent:
            base_tree = client.get(f"{git}/commits/{parent}")["tree"]["sha"]
            tree = client.get(f"{git}/trees/{base_tree}", {"recursive": 1})
            remote = {item["path"]: item["sha"] for item in tree.get("tree", []) if item.get("type") == "blob"}
        changed = {path: content for path, content in files.items() if remote.get(path) != _blob_sha(content)}
        if not changed:
            return None
        entries = []
        for path, content in changed.items():
            blob = client.write("POST", git + "/blobs", {"content": base64.b64encode(content).decode(),
                                                         "encoding": "base64"}, timeout=UPLOAD_TIMEOUT)
            entries.append({"path": path, "mode": "100644", "type": "blob", "sha": blob["sha"]})
        tree = client.write("POST", git + "/trees", {"tree": entries, **({"base_tree": base_tree} if base_tree else {})})
        commit = client.write("POST", git + "/commits", {"message": message, "tree": tree["sha"],
                                                         "parents": [parent] if parent else [],
                                                         **({"author": signature} if signature else {})})
        if parent:
            client.write("PATCH", git + "/refs/heads/" + urllib.parse.quote(branch, safe="/"), {"sha": commit["sha"]})
        else:
            client.write("POST", git + "/refs", {"ref": "refs/heads/" + branch, "sha": commit["sha"]})
        return commit["sha"]

    # comments written on GitHub

    def pull_comments(self):
        """Bring comments that people wrote on GitHub into the task history, once each."""
        if time.time() - self.state.get("comments_at", 0) < COMMENTS_INTERVAL:
            return
        since = self.state.get("comments_since")
        if since is None:  # comments older than the connection are not the app's business
            self.remember(comments_since=_iso(self.client.now() - timedelta(minutes=5)), comments_at=time.time())
            return
        by_number = {row["number"]: task_id for task_id, row in self.rows.items() if row["number"]}
        path = self.client.repo_path("/issues/comments")
        comments = list(self.client.pages(path, {"since": since, "sort": "updated", "direction": "asc"}))
        # The next question starts a little before this one was asked, on GitHub's clock: a comment seen
        # twice is skipped by its id, a comment never seen would be lost.
        following = _iso(self.client.now() - timedelta(minutes=5))
        for comment in comments:
            body = comment.get("body") or ""
            number = str(comment.get("issue_url", "")).rsplit("/", 1)[-1]
            task_id = by_number.get(int(number)) if number.isdigit() else None
            if (task_id is None or not body.strip() or OUR_MARKER.search(body)
                    or (self.tasks is not None and task_id not in self.tasks)
                    or comment.get("author_association") not in TRUSTED_AUTHORS):
                continue  # ours, not about a task, or from a stranger whose text agents must not read
            with _db() as db:
                known = db.execute("SELECT 1 FROM github_comments WHERE project_id=? AND repo=? AND comment_id=?",
                                   (self.pid, self.repo, comment["id"])).fetchone()
            if known:
                continue
            login = (comment.get("user") or {}).get("login") or "github"
            mine = login.casefold() in {name.casefold() for name in (self.assignee, self.state.get("login") or "") if name}
            actor = self.owner_name if mine else f"{login} (GitHub)"
            try:
                store.comment_task(self.pid, task_id, actor, body.strip()[:16000], "comment",
                                   origin=dict(service="github", url=comment.get("html_url"), author=login))
            except store.NotFound:
                continue  # the task left the project
            with _db(durable=True) as db:
                db.execute("INSERT OR IGNORE INTO github_comments VALUES(?,?,?)", (self.pid, self.repo, comment["id"]))
        self.remember(comments_since=following, comments_at=time.time())

    # the pass

    def run(self, generation=None, comments_only=False):
        self.check()
        self.load_rows()
        if comments_only:  # nothing changed in the app since the last pass
            self.tasks, self.owner_name = None, team.owner_name()
            return self.pull_comments()
        self.read()
        tasks = list(self.data["tasks"])
        if not self.rows and tasks:
            # A first pass, or bookkeeping lost with the database: link what the repository already holds.
            for task_id, issue in self.find_issues().items():
                if task_id in self.tasks:
                    self.adopt(task_id, issue)
        # Labels come from the tasks alone. Issue bodies name the issues of prerequisites, so they are
        # rendered once those exist; a task can depend only on tasks created before it.
        self.want = {task["id"]: dict(labels=self.label_keys(task)) for task in tasks}
        self.ensure_labels()
        for task in tasks:
            self.want[task["id"]] = self.wanted(task)
            self.step(task, self.ensure_issue, self.fingerprint(self.want[task["id"]]))
        live = [task for task in tasks if self.linked(task["id"])]
        for task in live:
            self.want[task["id"]] = self.wanted(task)
            self.step(task, self.update_issue, self.fingerprint(self.want[task["id"]]))
        self.drop_retired()
        for task in live:
            self.step(task, self.post_events, len(self.events[task["id"]]))
        for task in live:
            self.step(task, self.link_dependencies, sorted(task.get("depends", [])))
        self.close_removed()
        self.backup(generation)
        self.pull_comments()


# --- settings and status ---------------------------------------------------------------------------------------


def _html_url(api_url, repo):
    host = urllib.parse.urlsplit(api_url)
    base = "https://github.com" if host.netloc == "api.github.com" else f"{host.scheme}://{host.netloc}"
    return f"{base}/{repo}"


def _identity(api_url, user):
    """Who signs the commits of the copy: the account, under the address GitHub gives every account for
    keeping its own e-mail private. A commit that names nobody may get the account's real address from
    GitHub, and the branch of a public repository would show it to everyone."""
    host = (urllib.parse.urlsplit(api_url).hostname or "").removeprefix("api.")
    login, number = user.get("login"), user.get("id")
    if not (host and login and number):
        return None
    return {"name": user.get("name") or login, "email": f"{number}+{login}@users.noreply.{host}"}


def view(project_id):
    """The connection of a project as the owner sees it in the settings. Never the token."""
    cfg = _config(project_id)
    if cfg is None:
        return dict(configured=False, enabled=False, repo="", token_set=False, assignee="", backup=True,
                    branch=BRANCH, language=i18n.current(), allow_public=False, status=dict(phase="off"))
    settings, state = cfg["settings"], cfg["state"]
    with _db() as db:
        linked = db.execute("SELECT COUNT(*) FROM github_issues WHERE project_id=? AND repo=? AND number IS NOT NULL",
                            (project_id, cfg["repo"])).fetchone()[0]
    status = dict(phase=state.get("phase") or ("syncing" if cfg["enabled"] else "off"), message=state.get("message"),
                  synced_at=state.get("synced_at"), retry_at=state.get("retry_at"), issues=linked,
                  warnings=list((state.get("warnings") or {}).values()), login=state.get("login"),
                  private=state.get("private"), files_commit=state.get("files_commit"))
    if not cfg["enabled"]:
        status["phase"] = "off"
    return dict(configured=True, enabled=bool(cfg["enabled"]), repo=cfg["repo"],
                repo_url=_html_url(cfg["api_url"], cfg["repo"]), token_set=bool(cfg["token"]),
                assignee=settings.get("assignee") or "", backup=settings.get("backup", True),
                branch=settings.get("branch") or BRANCH, language=settings.get("language") or "en",
                allow_public=bool(settings.get("allow_public")), status=status)


def summary(project_id):
    """What every view of the project needs: the state of the mirror and the issue of each task."""
    cfg = _config(project_id)
    if cfg is None:
        return None
    state = cfg["state"]
    with _db() as db:
        rows = db.execute("SELECT task_id,number,url FROM github_issues WHERE project_id=? AND repo=? "
                          "AND number IS NOT NULL AND json_extract(pushed,'$.removed') IS NULL",
                          (project_id, cfg["repo"])).fetchall()
        label = db.execute("SELECT name FROM github_labels WHERE project_id=? AND repo=? AND key='project'",
                           (project_id, cfg["repo"])).fetchone()
    phase = (state.get("phase") or "syncing") if cfg["enabled"] else "off"
    repo_url = _html_url(cfg["api_url"], cfg["repo"])
    result = dict(enabled=bool(cfg["enabled"]), repo=cfg["repo"], repo_url=repo_url, phase=phase,
                  message=state.get("message") if cfg["enabled"] else None,
                  warnings=list((state.get("warnings") or {}).values()) if cfg["enabled"] else [],
                  synced_at=state.get("synced_at"), retry_at=state.get("retry_at") if cfg["enabled"] else None,
                  issues={row["task_id"]: dict(number=row["number"], url=row["url"]) for row in rows})
    if label:  # every issue of this project, open or closed, as a filter on GitHub
        query = urllib.parse.urlencode({"q": f'is:issue label:"{label["name"]}"'})
        result["issues_url"] = f"{repo_url}/issues?{query}"
    return result


def issue_of(project_id, task_id):
    """The issue of one task, for agents that want to mention it in a commit or a pull request."""
    cfg = _config(project_id)
    if cfg is None:
        return None
    with _db() as db:
        row = db.execute("SELECT number,url FROM github_issues WHERE project_id=? AND repo=? AND task_id=? "
                         "AND number IS NOT NULL", (project_id, cfg["repo"], task_id)).fetchone()
    return dict(number=row["number"], url=row["url"], repo=cfg["repo"]) if row else None


def _refusal_text(language, error, repo):
    """What the owner should read when GitHub refuses, and whether another try can help by itself."""
    if isinstance(error, Unreachable):
        return "network", _t(language, "error.network", detail=error.detail), True
    if error.status == 401:
        return "auth", _t(language, "error.auth"), False
    if error.status == 404:
        return "not_found", _t(language, "error.not_found", repo=repo), False
    if error.status in (301, 302, 307, 308):
        return "moved", _t(language, "error.moved", repo=repo), False
    if error.status == 410:
        return "no_issues", _t(language, "error.no_issues", repo=repo), False
    if error.status == 403:
        return "permission", _t(language, "error.permission", repo=repo, detail=error.detail), False
    return "github", _t(language, "error.github", status=error.status, detail=error.detail), error.status >= 500


# What a pass learns and a new connection, or a retry, has to find out again.
RUNTIME_STATE = ("phase", "message", "code", "retry_at", "failures", "pauses", "warnings", "generation",
                 "dependencies", "files_generation", "files_failed_at")


def _repo_name(value):
    text = str(value or "").strip()
    text = re.sub(r"^(https?://)?(www\.)?github\.com/", "", text)
    text = re.sub(r"(\.git)?/*$", "", text)
    return text


def configure(project_id, data):
    """Save the connection of a project. Enabling it checks the token and the repository at once, so a
    wrong token or a missing permission is reported while the owner still looks at the form."""
    store._id(project_id)
    store.map_data(project_id)  # NotFound for a project that does not exist
    current = _config(project_id)
    settings = dict(current["settings"]) if current else {}
    language = data.get("language", settings.get("language", i18n.current()))
    if language not in LANGUAGES:
        raise ValueError(_t(i18n.current(), "error.language"))
    repo = _repo_name(data.get("repo", current["repo"] if current else ""))
    if not REPO.fullmatch(repo):
        raise ValueError(_t(language, "error.repo"))
    token = str(data.get("token") or "").strip() or (current["token"] if current else "")
    if not token or re.search(r"\s", token) or len(token) > 1000:
        raise ValueError(_t(language, "error.token"))
    assignee = str(data.get("assignee", settings.get("assignee", "")) or "").strip().lstrip("@")
    if assignee and not LOGIN.fullmatch(assignee):
        raise ValueError(_t(language, "error.assignee"))
    branch = str(data.get("branch", settings.get("branch", BRANCH)) or BRANCH).strip()
    if not REF.fullmatch(branch) or ".." in branch or branch.endswith(("/", ".")):
        raise ValueError(_t(language, "error.branch"))
    enabled = bool(data.get("enabled", current["enabled"] if current else True))
    settings.update(language=language, assignee=assignee, branch=branch,
                    backup=bool(data.get("backup", settings.get("backup", True))),
                    allow_public=bool(data.get("allow_public", settings.get("allow_public", False))))
    same = bool(current) and current["repo"].casefold() == repo.casefold()
    if same:
        repo = current["repo"]
    api_url = API_URL
    state = dict(current["state"]) if same else {}
    for key in RUNTIME_STATE:
        state.pop(key, None)
    # A pass that runs now belongs to the old connection. The new epoch stops it at its next request.
    state["epoch"] = secrets.token_hex(6)
    if enabled:
        client = Client(api_url, token, repo)
        try:
            user = client.get("/user")
            if client.scopes is not None and not client.scopes & {"repo", "public_repo"}:
                raise ValueError(_t(language, "error.scopes"))
            found = client.get(client.repo_path())
            if not found.get("has_issues", True):
                raise ValueError(_t(language, "error.no_issues", repo=repo))
            if not found.get("private") and not settings["allow_public"]:
                raise ValueError(_t(language, "error.public", repo=repo))
            # A token without the Issues permission is the usual mistake, and reading costs nothing.
            client.get(client.repo_path("/issues"), {"per_page": 1, "state": "all"})
        except Paused as pause:
            raise ValueError(_t(language, "paused.limit", time=_clock(pause.until))) from None
        except Unreachable as error:  # the form is still open and nothing was stored, so nothing retries
            raise ValueError(_t(language, "error.offline", detail=error.detail)) from None
        except GitHubError as error:
            raise ValueError(_refusal_text(language, error, repo)[1]) from None
        state.update(login=user.get("login"), private=bool(found.get("private")))
        repo = found.get("full_name") or repo  # GitHub's own spelling of the name
    with _db() as db:
        db.execute("""INSERT INTO github_config(project_id,repo,token,enabled,api_url,settings,state)
                      VALUES(?,?,?,?,?,?,?) ON CONFLICT(project_id) DO UPDATE SET repo=excluded.repo,
                      token=excluded.token,enabled=excluded.enabled,api_url=excluded.api_url,
                      settings=excluded.settings,state=excluded.state""",
                   (project_id, repo, token, int(enabled), api_url, store._json(settings), store._json(state)))
    _notify_interface()
    wake()
    return view(project_id)


def disconnect(project_id):
    forget(project_id)
    _notify_interface()
    return view(project_id)


def retry(project_id):
    """Try again now instead of waiting out a pause or an error."""
    _set_state(project_id, retry_at=None, failures=None, pauses=None, generation=None, files_generation=None,
               files_failed_at=None, dependencies=None)
    wake()
    return view(project_id)


# --- worker ----------------------------------------------------------------------------------------------------

_wake = threading.Event()
_worker = None


def wake():
    _wake.set()


def sync_project(project_id, client=None, force=False):
    """One pass for one project. Returns the state it left; errors and pauses become that state."""
    cfg = _config(project_id)
    if cfg is None or not cfg["enabled"]:
        return None
    state, language = cfg["state"], cfg["settings"].get("language", "en")
    now = time.time()
    if not force and state.get("retry_at") and now < state["retry_at"]:
        return state
    generation = _generation()
    # Task-only changes wait for the next commit of the files; that commit is due even when nothing else changes.
    files_due = (cfg["settings"].get("backup", True) and state.get("files_generation") != generation
                 and now - max(state.get("files_at", 0), state.get("files_failed_at", 0)) >= FILES_INTERVAL)
    unchanged = (state.get("phase") == "ok" and state.get("generation") == generation and not files_due
                 and not force)
    if unchanged and now - state.get("comments_at", 0) < COMMENTS_INTERVAL:
        return state
    mirror = Mirror(cfg, client)
    before = (state.get("phase"), state.get("message"), tuple((state.get("warnings") or {}).values()))
    try:
        try:
            mirror.run(generation, comments_only=unchanged)
            changes = dict(phase="ok", message=None, code=None, retry_at=None, failures=None, pauses=None,
                           generation=None if mirror.again else generation, synced_at=_iso(),
                           warnings=mirror.warnings or None)
        except store.NotFound:
            forget(project_id)  # the project was deleted
            return None
        except Paused as pause:
            pauses = int(state.get("pauses") or 0) + 1
            # Without a time from GitHub the break grows, as its documentation asks.
            until = pause.until if pause.precise else now + min(3600, 60 * 2 ** (pauses - 1))
            message = (_t(language, "paused.budget", count=_writes_last_hour()[0], time=_clock(until))
                       if pause.reason == "budget" else _t(language, "paused.limit", time=_clock(until)))
            changes = dict(phase="paused", message=message, code=pause.reason, retry_at=until, pauses=pauses,
                           warnings=mirror.warnings or None)
        except GitHubError as error:
            code, message, transient = _refusal_text(language, error, cfg["repo"])
            failures = int(state.get("failures") or 0) + 1
            delay = min(600, 15 * 2 ** min(failures - 1, 6)) if transient else 900
            changes = dict(phase="error", message=message, code=code, retry_at=now + delay, failures=failures,
                           warnings=mirror.warnings or None)
        except Superseded:
            raise
        except Exception:
            traceback.print_exc()
            changes = dict(phase="error", message=_t(language, "error.internal"), code="internal", retry_at=now + 60,
                           warnings=mirror.warnings or None)
        state = _set_state(project_id, mirror.epoch, **changes)
    except Superseded:
        if mirror.visible:
            _notify_interface()
        return None  # the next pass works with the connection as it is now
    after = (state.get("phase"), state.get("message"), tuple((state.get("warnings") or {}).values()))
    if mirror.visible or before != after:
        _notify_interface()
    return state


def run_once():
    """One pass over every connected project."""
    with _db() as db:
        configs = db.execute("SELECT project_id,enabled FROM github_config").fetchall()
        try:
            existing = {row["id"] for row in db.execute("SELECT id FROM projects")} if configs else set()
        except sqlite3.OperationalError:
            return  # the server has not created its tables yet
    if not configs or not _lease():
        return  # nothing is connected, or another server process mirrors this database
    with _db() as db:
        db.execute("DELETE FROM github_writes WHERE at<?", (time.time() - 3600,))
    for row in configs:
        if row["project_id"] not in existing:
            forget(row["project_id"])  # the project was deleted, and its token goes with it
        elif row["enabled"]:
            sync_project(row["project_id"])


def _loop():
    while True:
        try:
            run_once()
        except Exception:
            traceback.print_exc()
        _wake.wait(POLL_INTERVAL)
        _wake.clear()


def start():
    """Start the background worker once. The server calls it at startup."""
    global _worker
    if _worker is None or not _worker.is_alive():
        _worker = threading.Thread(target=_loop, name="github-sync", daemon=True)
        _worker.start()
    return _worker
