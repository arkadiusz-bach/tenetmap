"""Pull requests of a project's GitHub repositories at its tasks: state, commits, CI and reviews. Read only.

A project lists its repositories in its settings (project_settings.py). A background worker reads their pull
requests from GitHub and keeps a copy in the app database, so the interface and agents see at every task the
pull requests that carry its work. Nothing is written to GitHub: every request of this module is a GET. And
what GitHub says never changes a task: a merged pull request closes nothing, a person still accepts the result.

A pull request belongs to a task when

- the task names it: someone pinned it (the task's `pulls`) or the result gave its address (`code.pull_request`),
- its title or the name of its branch holds the ID of the task, or a line of its description names the task
  ("Task: T-12" or "Tenetmap: T-12"; MARK_WORDS also knows the Polish word),
- its newest commit is one of the commits of the task's result.

The last two apply only to pull requests of people who may push to the repository, because in a public
repository anyone can open a pull request with any title.

GitHub is polled: the app runs on its owner's machine, where no webhook reaches it. With the project's
read-only token an unchanged answer costs nothing (a conditional request), so a repository is looked at every
minute. Without a token only public repositories can be read, and an address gets 60 requests an hour, so the
worker keeps to a part of them and looks less often.

The token stays in the app database. The API never returns it and nothing logs it.
"""

from collections import deque
from contextlib import contextmanager
from datetime import datetime, timedelta, timezone
from email.utils import parsedate_to_datetime
import http.client
import json
import os
from pathlib import Path
import re
import sqlite3
import sys
import threading
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request

from i18n import _
import project_settings
import store

API_VERSION = "2026-03-10"
USER_AGENT = "tenetmap"
TIMEOUT = 20
MAX_ANSWER = 30_000_000  # bytes; a page of a hundred pull requests is about four megabytes
POLL = 60  # seconds between two looks at a repository when a token makes unchanged answers free
POLL_ANONYMOUS = 300  # without a token every look counts
ANONYMOUS_HOURLY = 40  # requests an hour the worker allows itself without a token, of the 60 an address gets
# Finished checks of an open pull request are read this often when reading them costs requests: without a
# token, or for a commit with more than a hundred check runs.
SETTLED_CHECKS = 900
CHECK_PAGES = 3  # pages of a hundred check runs that are read for one commit
CHECKS_START = 600  # a commit without any check is expected to get some for this long
RETRY_MISSING = 3600  # how often a pull request that GitHub does not show is asked for again
MAX_BACKOFF = 3600
FIRST_PAGES, MAX_PAGES = 1, 10  # pages of a hundred pull requests: on the first look, and to catch up later
KEEP_DAYS = 90  # a closed pull request of no task leaves the copy this long after its last change
SHOWN_COMMITS, SHOWN_REVIEWS, SHOWN_CHECKS = 30, 30, 40
# In a public repository only these authors' pull requests and reviews count: they may push to it.
TRUSTED = {"OWNER", "MEMBER", "COLLABORATOR"}
TOKEN = re.compile(r"[A-Za-z0-9_]{20,255}")
# Scopes of a classic token that let it change something. A fine-grained token names no scopes.
WRITE_SCOPES = re.compile(r"repo|public_repo|workflow|delete_repo|gist|notifications|codespace|project"
                          r"|(?:write|admin|delete|manage)[:_].+|user")
SHA = re.compile(r"[0-9a-f]{7,40}")
# A line of a pull request's description that names its tasks, e.g. "Task: T-12" or "Zadania: T-12, T-15".
MARK_WORDS = "tasks?|zadani[ea]|tenetmap"
MARK = re.compile(rf"^[ \t>*-]*(?:{MARK_WORDS})[ \t]*:[ \t]*(\S.*)$", re.IGNORECASE | re.MULTILINE)
NOT_MODIFIED = object()


def _api_url():
    return os.environ.get("TENETMAP_GITHUB_API", "https://api.github.com").rstrip("/")


def _now():
    return datetime.now(timezone.utc)


def _iso(moment=None):
    return (moment or _now()).strftime("%Y-%m-%dT%H:%M:%SZ")


def _log(line):
    """One line in the server log. It names the request and GitHub's answer, never the token or a body."""
    print("github: " + line, file=sys.stderr, flush=True)


# --- storage ---------------------------------------------------------------------------------------------------


def _path():
    default = Path(store.__file__).resolve().parent / ".local/map.sqlite3"
    return Path(os.environ.get("MAP_DB", default)).resolve()


@contextmanager
def _db(write=False):
    """A connection for the copy of GitHub. Unlike store._transaction it leaves the generation alone, so the
    worker's bookkeeping does not make every open browser reload; a look that changed what people see moves
    the generation itself (_notify)."""
    path = _path()
    path.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(path, timeout=15, isolation_level=None)
    db.row_factory = sqlite3.Row
    try:
        store._initialize(db, path)
        db.execute("BEGIN IMMEDIATE" if write else "BEGIN")
        yield db
        db.commit()
    finally:
        db.close()  # Closing an uncommitted transaction rolls it back.


def _notify():
    with _db(True) as db:
        db.execute("UPDATE generation SET value=value+1 WHERE id=1")


def _access(db, project_id):
    return db.execute("SELECT token,login,scopes,saved_at FROM github_access WHERE project_id=?",
                      (project_id,)).fetchone()


def _states(db, project_id):
    return {row["repo"]: json.loads(row["state"])
            for row in db.execute("SELECT repo,state FROM github_repos WHERE project_id=?", (project_id,))}


def _save_state(db, project_id, key, state):
    db.execute("""INSERT INTO github_repos(project_id,repo,state) VALUES(?,?,?)
               ON CONFLICT(project_id,repo) DO UPDATE SET state=excluded.state""",
               (project_id, key, store._json(state)))


def _cached(db, project_id, key=None):
    """{(repository, number): pull request} of a project, or of one of its repositories."""
    rows = db.execute("SELECT repo,number,data FROM github_pulls WHERE project_id=?" + (" AND repo=?" if key else ""),
                      (project_id, key) if key else (project_id,))
    return {(row["repo"], row["number"]): json.loads(row["data"]) for row in rows}


def _ask(db, project_id, keys, change):
    """Rewrite the state of every repository of a project: the ones in `keys` (those on its list, read or not)
    and the ones that have a state. Each gets `asked` moved: a look that runs right now started before this
    request, so it sees the move and leaves the state alone (sync_project)."""
    states = _states(db, project_id)
    for key in dict.fromkeys([*keys, *states]):
        state = states.get(key) or {}
        _save_state(db, project_id, key, {**change(state), "asked": state.get("asked", 0) + 1})


def _gone(db, project_id):
    """Whether the project was deleted while a look at GitHub ran. What the look kept of it goes as well."""
    if db.execute("SELECT 1 FROM projects WHERE id=?", (project_id,)).fetchone():
        return False
    for table in ("github_repos", "github_pulls"):
        db.execute(f"DELETE FROM {table} WHERE project_id=?", (project_id,))
    return True


def _save_pull(db, project_id, key, pull):
    db.execute("""INSERT INTO github_pulls(project_id,repo,number,data) VALUES(?,?,?,?)
               ON CONFLICT(project_id,repo,number) DO UPDATE SET data=excluded.data""",
               (project_id, key, pull["number"], store._json(pull)))


def _scrub():
    """Cut the write-ahead log of the database, where a token that was just removed could stay for a while.
    SQLite does it by itself once nobody reads the database; readers at work now are waited for."""
    db = sqlite3.connect(_path(), timeout=15, isolation_level=None)
    try:
        db.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchall()
    except sqlite3.Error:
        pass  # SQLite cuts the log at its next checkpoint
    finally:
        db.close()


def forget(project_id):
    """The token and the copy go with a deleted project. The freed pages are overwritten, so the token does
    not stay in the file."""
    with _db(True) as db:
        db.execute("PRAGMA secure_delete=ON")
        for table in ("github_access", "github_repos", "github_pulls"):
            db.execute(f"DELETE FROM {table} WHERE project_id=?", (project_id,))
    _scrub()


# --- GitHub client ---------------------------------------------------------------------------------------------


class GitHubError(Exception):
    """GitHub refused a request."""

    def __init__(self, status, detail=""):
        super().__init__(f"GitHub {status}: {detail}")
        self.status, self.detail = status, detail


class Unreachable(GitHubError):
    def __init__(self, detail):
        super().__init__(0, detail)


class Paused(Exception):
    """A limit asks for a break until `until` (epoch seconds of this machine). reason is "limit" for GitHub's
    own limit and "budget" for the part of it the worker allows itself without a token."""

    def __init__(self, until, reason="limit"):
        super().__init__(reason)
        self.until, self.reason = until, reason


class _SameHost(urllib.request.HTTPRedirectHandler):
    """GitHub redirects the requests for a renamed repository. urllib would send the token along to any
    address; here only another path of the same API gets it."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if urllib.parse.urlsplit(newurl)[:2] != urllib.parse.urlsplit(req.full_url)[:2]:
            return None
        return super().redirect_request(req, fp, code, msg, headers, newurl)


_OPENER = urllib.request.build_opener(_SameHost)
_ANONYMOUS = deque()  # when this process asked GitHub without a token, within the last hour
_ANONYMOUS_LOCK = threading.Lock()


class Answer:
    def __init__(self, data, etag):
        self.data, self.etag = data, etag


class Client:
    """Reads GitHub. It has no way to send anything but a GET."""

    def __init__(self, api_url, token=""):
        self.api_url, self.token = api_url.rstrip("/"), token
        self.requests = 0
        self.scopes = None  # scopes of a classic token; a fine-grained token sends none
        self.limit = None  # (remaining, limit, reset) of the last answer

    def _budget(self):
        if self.token:
            return
        with _ANONYMOUS_LOCK:
            now = time.time()
            while _ANONYMOUS and _ANONYMOUS[0] <= now - 3600:
                _ANONYMOUS.popleft()
            if len(_ANONYMOUS) >= ANONYMOUS_HOURLY:
                raise Paused(_ANONYMOUS[0] + 3600, "budget")
            _ANONYMOUS.append(now)

    def _seen(self, headers):
        headers = {key.lower(): value for key, value in headers.items()} if headers else {}
        if "x-oauth-scopes" in headers:
            self.scopes = sorted(scope.strip() for scope in headers["x-oauth-scopes"].split(",") if scope.strip())
        if headers.get("x-ratelimit-remaining", "").isdigit() and headers.get("x-ratelimit-limit", "").isdigit():
            self.limit = (int(headers["x-ratelimit-remaining"]), int(headers["x-ratelimit-limit"]),
                          int(headers["x-ratelimit-reset"]) if headers.get("x-ratelimit-reset", "").isdigit() else None)
        return headers

    def get(self, path, params=None, etag=None):
        """The answer to GET path, or NOT_MODIFIED when GitHub still has what `etag` named."""
        self._budget()
        url = self.api_url + path
        if params:
            url += "?" + urllib.parse.urlencode(params)
        headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": API_VERSION,
                   "User-Agent": USER_AGENT}
        if self.token:
            headers["Authorization"] = "Bearer " + self.token
        if etag:
            headers["If-None-Match"] = etag
        self.requests += 1
        try:
            with _OPENER.open(urllib.request.Request(url, headers=headers, method="GET"), timeout=TIMEOUT) as response:
                seen = self._seen(response.headers)
                raw = response.read(MAX_ANSWER + 1)
                if len(raw) > MAX_ANSWER:
                    raise ValueError("the answer is too large")
                return Answer(json.loads(raw) if raw else None, seen.get("etag"))
        except urllib.error.HTTPError as error:
            seen = self._seen(error.headers)
            if error.code == 304:
                return NOT_MODIFIED
            refusal = self._refusal(error, seen)
            _log(f"GET {path} -> {error.code} {getattr(refusal, 'detail', '') or 'rate limit'}")
            raise refusal from None
        except (urllib.error.URLError, http.client.HTTPException, OSError, ValueError) as error:
            reason = str(getattr(error, "reason", error)) or type(error).__name__
            _log(f"GET {path} -> no answer ({reason})")
            raise Unreachable(reason) from None

    @staticmethod
    def _refusal(error, headers):
        try:
            message = str(json.loads(error.read(100_000) or b"{}").get("message") or "")
        except (ValueError, AttributeError, OSError):
            message = ""
        message = " ".join(message.split())[:300] or str(error.reason or "")
        limited = "rate limit" in message.lower() or "abuse" in message.lower()
        if error.code == 429 or (error.code == 403 and (limited or "retry-after" in headers
                                                         or headers.get("x-ratelimit-remaining") == "0")):
            now = time.time()
            if headers.get("retry-after", "").isdigit():
                return Paused(now + max(5, int(headers["retry-after"])))
            if headers.get("x-ratelimit-remaining") == "0" and headers.get("x-ratelimit-reset", "").isdigit():
                # The reset is on GitHub's clock, so the wait is measured on it as well.
                try:
                    there = parsedate_to_datetime(headers.get("date")).timestamp()
                except (TypeError, ValueError, AttributeError):
                    there = now
                return Paused(now + max(5, int(headers["x-ratelimit-reset"]) - there + 1))
            return Paused(now + 60)
        return GitHubError(error.code, message)

    def pages(self, path, params=None, limit=3):
        """The items of a paginated list, a hundred a page, from at most `limit` pages."""
        items = []
        for page in range(1, limit + 1):
            part = self.get(path, {**(params or {}), "per_page": 100, "page": page}).data or []
            items += part
            if len(part) < 100:
                break
        return items


# --- what is kept of GitHub's answers --------------------------------------------------------------------------


def _line(value, limit):
    return " ".join(str(value or "").split())[:limit]


def _web(url):
    return url if isinstance(url, str) and url.startswith("https://") and len(url) <= 500 else None


def _login(user):
    return _line((user or {}).get("login"), 60) or None


def _compact(item):
    """The fields of a pull request that the app shows or links by."""
    head, base, user = item.get("head") or {}, item.get("base") or {}, item.get("user") or {}
    state = "merged" if item.get("merged_at") else "closed" if item.get("state") == "closed" else \
        "draft" if item.get("draft") else "open"
    marks = " ".join(match[1] for match in MARK.finditer(str(item.get("body") or "")[:20000]))
    return dict(
        number=int(item["number"]), title=_line(item.get("title"), 300), url=_web(item.get("html_url")), state=state,
        author=_login(user), bot=user.get("type") == "Bot", association=item.get("author_association"),
        branch=_line(head.get("ref"), 250), head=head.get("sha") if SHA.fullmatch(str(head.get("sha") or "")) else None,
        base=_line(base.get("ref"), 250), created_at=item.get("created_at"), updated_at=item.get("updated_at") or "",
        merged_at=item.get("merged_at"), closed_at=item.get("closed_at"), marks=_line(marks, 300),
        requested=[name for name in map(_login, item.get("requested_reviewers") or []) if name][:20],
        teams=[_line(team.get("slug") or team.get("name"), 60) for team in item.get("requested_teams") or []][:20])


def _review(item):
    user = item.get("user") or {}
    return dict(reviewer=_login(user), bot=user.get("type") == "Bot", state=str(item.get("state") or "").lower(),
                at=item.get("submitted_at"), commit=item.get("commit_id"), url=_web(item.get("html_url")),
                association=item.get("author_association"))


def _commit(item):
    commit = item.get("commit") or {}
    author = commit.get("author") or {}
    return dict(sha=str(item.get("sha") or ""), subject=_line((str(commit.get("message") or "").splitlines() or [""])[0], 200),
                author=_login(item.get("author")) or _line(author.get("name"), 60) or None, at=author.get("date"))


def _run_state(status, conclusion):
    if status != "completed":
        return "pending"
    if conclusion == "success":
        return "success"
    if conclusion in ("neutral", "skipped", "stale"):
        return "skipped"
    return "failure"  # failure, timed_out, cancelled, action_required, startup_failure


def _run(item):
    return dict(name=_line(item.get("name"), 100) or "check", state=_run_state(item.get("status"), item.get("conclusion")),
                url=_web(item.get("html_url")) or _web(item.get("details_url")))


def _status(item):
    state = item.get("state")
    return dict(name=_line(item.get("context"), 100) or "status", url=_web(item.get("target_url")),
                state="success" if state == "success" else "pending" if state == "pending" else "failure")


# --- which pull request belongs to which task ------------------------------------------------------------------


def _matchable(task_id):
    """An ID that can be looked for in a title: T-12 or t-retry-limit, but not a single word like "login"."""
    return len(task_id) >= 3 and re.search(r"[0-9_.:-]", task_id) is not None


def _id_finder(task_ids):
    """A function that returns the task IDs a text names, without regard to letter case."""
    by_fold = {}
    for task_id in task_ids:
        if _matchable(task_id):
            by_fold.setdefault(task_id.casefold(), []).append(task_id)
    if not by_fold:
        return lambda text: []
    # The longest ID first: "t-12-b" must not be read as "t-12".
    names = "|".join(re.escape(name) for name in sorted(by_fold, key=len, reverse=True))
    pattern = re.compile(rf"(?<![A-Za-z0-9])(?:{names})(?![A-Za-z0-9])", re.IGNORECASE)

    def find(text):
        found = []
        for match in pattern.finditer(text or ""):
            same = by_fold[match[0].casefold()]
            for task_id in ([match[0]] if match[0] in same else same):
                if task_id not in found:
                    found.append(task_id)
        return found

    return find


def _trusted(item, private):
    """In a private repository everyone who writes there was let in. In a public one only people who may push count."""
    return bool(private) or item.get("association") in TRUSTED


def _code(task):
    """What the result of a task says about its code. An imported project may hold anything here."""
    code = task.get("code")
    return code if isinstance(code, dict) else {}


def _result_shas(task):
    """The commits a task's result names, as the beginnings of their hashes."""
    shas, commits = [], _code(task).get("commits")
    for line in commits if isinstance(commits, list) else []:
        first = (line.split() or [""])[0].lower() if isinstance(line, str) else ""
        if SHA.fullmatch(first):
            shas.append(first)
    return shas


def _named(task):
    """The pull requests a task names itself: [(repository, number, reason)], pinned ones first."""
    pinned = task.get("pulls")
    refs = [(ref, "manual") for ref in map(store.pull_ref, pinned if isinstance(pinned, list) else []) if ref]
    result = store.pull_ref(_code(task).get("pull_request"))
    if result:
        refs.append((result, "result"))
    return [(repo, number, reason) for (repo, number), reason in refs]


def _links(tasks, cached, states):
    """{task ID: [(repository key, number, reason)]}: the pull requests of every task, the strongest reason first."""
    links = {}

    def add(task_id, key, number, reason):
        items = links.setdefault(task_id, [])
        if not any(item[:2] == (key, number) for item in items):
            items.append((key, number, reason))

    for task in tasks:
        for repo, number, reason in _named(task):
            add(task["id"], repo.casefold(), number, reason)
    find = _id_finder([task["id"] for task in tasks])
    shas = [(task["id"], _result_shas(task)) for task in tasks]
    shas = [(task_id, prefixes) for task_id, prefixes in shas if prefixes]
    newest = sorted(cached.items(), key=lambda entry: entry[1].get("updated_at") or "", reverse=True)
    for (key, number), pull in newest:
        if pull.get("missing") or not _trusted(pull, (states.get(key) or {}).get("private")):
            continue
        for reason in ("title", "branch", "marks"):
            for task_id in find(pull.get(reason)):
                add(task_id, key, number, "body" if reason == "marks" else reason)
        for task_id, prefixes in shas:
            if pull.get("head") and any(pull["head"].startswith(prefix) for prefix in prefixes):
                add(task_id, key, number, "commit")
    return links


# --- one look at GitHub ----------------------------------------------------------------------------------------


def _list(client, repo, state, known):
    """Read the pull requests that changed since the last look into `known`."""
    watermark = state.get("watermark")
    params = dict(state="all", sort="updated", direction="desc", per_page=100)
    etag, newest = state.get("etag"), watermark or ""
    for page in range(1, (MAX_PAGES if watermark else FIRST_PAGES) + 1):
        answer = client.get(f"/repos/{repo}/pulls", {**params, "page": page}, etag=state.get("etag") if page == 1 else None)
        if answer is NOT_MODIFIED:
            break
        if page == 1:
            etag = answer.etag
        items = answer.data or []
        caught_up = False
        for item in items:
            pull = _compact(item)
            if watermark and pull["updated_at"] < watermark:
                caught_up = True  # the list is sorted by the time of the last change: the rest is known
                break
            newest = max(newest, pull["updated_at"])
            private = ((item.get("base") or {}).get("repo") or {}).get("private")
            if isinstance(private, bool):
                state["private"] = private
            old = known.get(pull["number"]) or {}
            known[pull["number"]] = {**{k: v for k, v in old.items() if k not in ("missing", "checked_at")}, **pull}
        if caught_up or len(items) < 100:
            break
    state.update(etag=etag, watermark=newest or None)


def _fetch_named(client, repo, numbers, known):
    """Read the pull requests that tasks name but the list did not bring, e.g. old ones."""
    for number in sorted(numbers):
        old = known.get(number)
        if old and not (old.get("missing") and time.time() - old.get("checked_at", 0) >= RETRY_MISSING):
            continue  # known, or GitHub said a while ago that there is no such pull request
        try:
            known[number] = _compact(client.get(f"/repos/{repo}/pulls/{number}").data)
        except GitHubError as error:
            if error.status not in (404, 410):
                raise
            known[number] = dict(number=number, missing=True, checked_at=time.time())


def _read_checks(client, repo, pull, state):
    """The results of CI for the newest commit of a pull request: check runs and commit statuses."""
    sha, details = pull["head"], pull.setdefault("details", {})
    old = details.get("checks") or {}
    checks = dict(old) if old.get("for") == sha else {"for": sha, "since": time.time()}
    if state.get("checks", "runs") == "runs":
        try:
            path = f"/repos/{repo}/commits/{sha}/check-runs"
            # The ETag of the first page says nothing about the pages after it, so a commit with more than a
            # hundred check runs is read whole every time (and less often once they finished: _checks_due).
            whole = checks.get("runs_pages", 1) > 1
            answer = client.get(path, {"per_page": 100}, etag=None if whole else checks.get("runs_etag"))
            if answer is not NOT_MODIFIED:
                data, page = answer.data or {}, 1
                runs = list(data.get("check_runs") or [])
                while len(runs) < (data.get("total_count") or 0) and page < CHECK_PAGES:
                    page += 1
                    more = (client.get(path, {"per_page": 100, "page": page}).data or {}).get("check_runs") or []
                    if not more:
                        break
                    runs += more
                checks.update(runs=[_run(item) for item in runs], runs_etag=answer.etag, runs_pages=page)
        except Paused:
            raise
        except GitHubError as error:
            if isinstance(error, Unreachable) or error.status >= 500:
                raise
            if error.status == 403 and client.token:
                # A fine-grained token cannot read check runs of a private repository. Workflow runs of
                # GitHub Actions say the same about the CI most repositories use.
                state["checks"] = "actions"
            else:
                checks.update(runs=[], runs_etag=None)  # e.g. a commit that is gone after a forced push
    if state.get("checks") == "actions":
        try:
            answer = client.get(f"/repos/{repo}/actions/runs", {"head_sha": sha, "per_page": 100},
                                etag=checks.get("runs_etag"))
            if answer is not NOT_MODIFIED:
                latest = {}
                for item in (answer.data or {}).get("workflow_runs") or []:  # newest first
                    latest.setdefault(item.get("workflow_id"), item)
                checks.update(runs=[_run(item) for item in latest.values()], runs_etag=answer.etag)
        except Paused:
            raise
        except GitHubError as error:
            if isinstance(error, Unreachable) or error.status >= 500:
                raise
            state["checks"] = "denied" if error.status == 403 else state["checks"]
            checks.update(runs=[], runs_etag=None)
    if state.get("statuses", "read") == "read":
        try:
            answer = client.get(f"/repos/{repo}/commits/{sha}/status", {"per_page": 100}, etag=checks.get("status_etag"))
            if answer is not NOT_MODIFIED:
                checks.update(statuses=[_status(item) for item in (answer.data or {}).get("statuses") or []],
                              status_etag=answer.etag)
        except Paused:
            raise
        except GitHubError as error:
            if isinstance(error, Unreachable) or error.status >= 500:
                raise
            if error.status == 403 and client.token:
                state["statuses"] = "denied"
            checks.update(statuses=[], status_etag=None)
    checks.update(at=time.time(), closed=pull["state"] in ("merged", "closed"))
    details["checks"] = checks


def _checks_due(pull, anonymous):
    """Whether the CI results of a linked pull request should be read in this look."""
    checks = (pull.get("details") or {}).get("checks") or {}
    if not pull.get("head"):
        return False
    if checks.get("for") != pull["head"]:
        return True
    if pull["state"] in ("merged", "closed"):
        return not checks.get("closed")  # once more after it closed, then it stays
    if not anonymous and checks.get("runs_pages", 1) == 1:
        return True  # an unchanged answer is free
    state, now = _checks_view(checks)["state"], time.time()
    running = state == "pending" or (state == "none" and now - checks.get("since", 0) < CHECKS_START)
    return running or now - checks.get("at", 0) >= SETTLED_CHECKS


def _read_details(client, repo, pull, state):
    """Reviews, commits and CI of a pull request that belongs to a task."""
    details = pull.setdefault("details", {})
    number = pull["number"]
    if details.get("reviews_for") != pull["updated_at"]:
        # Any change of a pull request moves its updated_at, most of them leave the reviews as they were.
        path = f"/repos/{repo}/pulls/{number}/reviews"
        answer = client.get(path, {"per_page": 100, "page": 1}, etag=details.get("reviews_etag"))
        if answer is not NOT_MODIFIED:
            items, page = answer.data or [], 1
            while len(items) == 100 * page and page < 3:
                page += 1
                items += client.get(path, {"per_page": 100, "page": page}).data or []
            reviews = [item for item in map(_review, items) if item["state"] != "pending"]
            details.update(reviews=reviews[-SHOWN_REVIEWS:], reviews_etag=answer.etag)
        details["reviews_for"] = pull["updated_at"]
    if pull.get("head") and details.get("commits_for") != pull["head"]:
        commits = [_commit(item) for item in client.pages(f"/repos/{repo}/pulls/{number}/commits")]
        details.update(commits=commits[-SHOWN_COMMITS:], commit_count=len(commits), commits_for=pull["head"])
    if _checks_due(pull, not client.token):
        _read_checks(client, repo, pull, state)


def _problem(error):
    """A refusal as the repository's state keeps it; the text is written when someone looks (_problem_text)."""
    if isinstance(error, Unreachable):
        return dict(code="network", detail=error.detail[:200])
    if error.status == -1:
        return dict(code="internal")
    if error.status == 401:
        return dict(code="auth")
    if error.status in (403, 404, 410, 451):
        return dict(code="not_found" if error.status != 403 else "forbidden", detail=error.detail[:200])
    if error.status in (301, 302, 307, 308):
        return dict(code="moved")
    return dict(code="github", status=error.status, detail=error.detail[:200])


def _shown(pull, private):
    """What people see of a pull request, as one text: a look that leaves it alone does not reload the interface."""
    return "missing" if pull.get("missing") else store._json(_pull_view("", pull, "", private))


def _sync_repo(project_id, repo, state, client, tasks):
    """One look at a repository; the state is updated in place. Returns whether what people see changed,
    also when GitHub refused a later request: (changed, refusal or None)."""
    key = repo.casefold()
    with _db() as db:
        known = {number: pull for (_key, number), pull in _cached(db, project_id, key).items()}
    stored = {number: store._json(pull) for number, pull in known.items()}
    before = {number: _shown(pull, state.get("private")) for number, pull in known.items()}
    refusal = None
    try:
        _list(client, repo, state, known)
        named = {number for task in tasks for name, number, _reason in _named(task) if name.casefold() == key}
        _fetch_named(client, repo, named, known)
        cached = {(key, number): pull for number, pull in known.items()}
        linked = {number for items in _links(tasks, cached, {key: state}).values()
                  for name, number, _reason in items if name == key}
        for number in sorted(linked):
            if not known[number].get("missing"):
                _read_details(client, repo, known[number], state)
    except (Paused, GitHubError) as error:
        refusal = error
    except Exception:  # an answer this code does not understand must not stop the other repositories
        traceback.print_exc()
        refusal = GitHubError(-1, "internal")
    # What was read before a refusal is kept: the next look continues from it.
    with _db(True) as db:
        for number, pull in known.items():
            if store._json(pull) != stored.get(number):
                _save_pull(db, project_id, key, pull)
    return {number: _shown(pull, state.get("private")) for number, pull in known.items()} != before, refusal


def _prune(project_id, repos, tasks):
    """Drop the copy of repositories that left the project, and of old closed pull requests of no task."""
    keys = {repo.casefold() for repo in repos}
    cutoff = _iso(_now() - timedelta(days=KEEP_DAYS))
    with _db(True) as db:
        states, cached = _states(db, project_id), _cached(db, project_id)
        linked = {item[:2] for items in _links(tasks, cached, states).values() for item in items}
        for key in set(states) - keys:
            db.execute("DELETE FROM github_repos WHERE project_id=? AND repo=?", (project_id, key))
        for (key, number), pull in cached.items():
            old = pull.get("state") in ("merged", "closed") and (pull.get("updated_at") or "") < cutoff
            if key not in keys or ((old or pull.get("missing")) and (key, number) not in linked):
                db.execute("DELETE FROM github_pulls WHERE project_id=? AND repo=? AND number=?",
                           (project_id, key, number))


_SYNC = threading.Lock()


def _state_shown(state):
    return (state.get("error"), state.get("paused_until"), state.get("paused_reason"), state.get("checks"),
            state.get("statuses"), bool(state.get("synced_at")))


def _pause(db, project_id, repos, states, refusal):
    """A limit belongs to the token, or to the address, so every repository of the project waits for it:
    the newest refusal says how long. Returns whether that changed what people see."""
    until, changed = _iso(datetime.fromtimestamp(refusal.until, timezone.utc)), False
    for repo in repos:
        key = repo.casefold()
        state = states.get(key) or {}
        changed |= (state.get("paused_until"), state.get("paused_reason")) != (until, refusal.reason)
        # A repository that GitHub refuses keeps its own, longer wait.
        longer = state.get("next_at", 0) if state.get("error") else 0
        state.update(paused_until=until, paused_reason=refusal.reason, next_at=max(longer, refusal.until))
        _save_state(db, project_id, key, state)
    return changed


def sync_project(project_id, force=False):
    """Look at GitHub for a project: every repository whose time has come, or all of them with force.
    Returns the number of requests made."""
    with _SYNC:
        repos = [entry["repo"] for entry in project_settings.repos(project_id)]
        with _db() as db:
            access, states = _access(db, project_id), _states(db, project_id)
        now = time.time()
        due = [repo for repo in repos if force or (states.get(repo.casefold()) or {}).get("next_at", 0) <= now]
        if not due and set(states) <= {repo.casefold() for repo in repos}:
            return 0
        try:
            tasks = store.map_data(project_id)["tasks"]
        except store.NotFound:
            return 0
        client = Client(_api_url(), access["token"] if access else "")
        interval = POLL if client.token else POLL_ANONYMOUS
        visible = False
        for repo in due:
            key = repo.casefold()
            state = states.setdefault(key, {})
            shown, asked = _state_shown(state), state.get("asked", 0)
            changed, refusal = _sync_repo(project_id, repo, state, client, tasks)
            if isinstance(refusal, Paused):
                pass  # the pause is written below, for every repository of the project
            elif refusal:
                failures = state.get("failures", 0) + 1
                # A wrong name or a rejected token does not get better by itself: each try comes later.
                state.update(error=_problem(refusal), failures=failures,
                             next_at=time.time() + min(MAX_BACKOFF, interval * 2 ** min(failures, 6)))
            else:
                state.update(error=None, failures=0, synced_at=_iso(), next_at=time.time() + interval)
                state.pop("paused_until", None)
                state.pop("paused_reason", None)
            visible |= changed
            with _db(True) as db:
                if _gone(db, project_id):
                    return client.requests
                stored = _states(db, project_id)
                if (stored.get(key) or {}).get("asked", 0) == asked:
                    _save_state(db, project_id, key, state)
                    stored[key] = state
                    visible |= shown != _state_shown(state)
                # Otherwise someone asked for a look, or changed the token, while this one ran. The state they
                # left stands, and the look they asked for is due now: it has the last word.
                if isinstance(refusal, Paused):
                    visible |= _pause(db, project_id, repos, stored, refusal)
            if isinstance(refusal, Paused):
                break
        _prune(project_id, repos, tasks)
        if visible:
            _notify()
        return client.requests


# --- what the interface and agents see -------------------------------------------------------------------------


def _checks_view(checks):
    items = [*(checks.get("runs") or []), *(checks.get("statuses") or [])]
    count = lambda state: sum(1 for item in items if item["state"] == state)  # noqa: E731
    failed, pending, passed = count("failure"), count("pending"), count("success") + count("skipped")
    state = "failure" if failed else "pending" if pending else "success" if items else "none"
    order = {"failure": 0, "pending": 1, "success": 2, "skipped": 3}
    return dict(state=state, passed=passed, failed=failed, pending=pending,
                items=sorted(items, key=lambda item: (order[item["state"]], item["name"].casefold()))[:SHOWN_CHECKS])


def _review_view(pull, private):
    """The verdict of the review: each reviewer's last word counts, and one who was asked again is waited for."""
    details = pull.get("details") or {}
    requested = [name for name in pull.get("requested") or []]
    last, shown = {}, []
    for review in details.get("reviews") or []:
        name = review.get("reviewer")
        if not name or review["state"] not in ("approved", "changes_requested", "commented", "dismissed"):
            continue
        counts = _trusted(review, private) and not review.get("bot")
        stale = bool(pull.get("head") and review.get("commit") and review["commit"] != pull["head"])
        shown.append(dict(reviewer=name, state=review["state"], at=review.get("at"), url=review.get("url"),
                          stale=stale, counts=counts))
        if counts and review["state"] != "commented":
            last[name] = review["state"]
    verdicts = {name: state for name, state in last.items() if name not in requested and state != "dismissed"}
    if "changes_requested" in verdicts.values():
        state = "changes_requested"
    elif "approved" in verdicts.values():
        state = "approved"
    elif requested or pull.get("teams"):
        state = "review_requested"
    else:
        state = "commented" if shown else "none"
    return dict(state=state, reviews=shown[-SHOWN_REVIEWS:], requested=[*requested, *(pull.get("teams") or [])])


def _pull_view(repo, pull, reason, private):
    details = pull.get("details") or {}
    return dict(
        repo=repo, number=pull["number"], url=pull.get("url"), title=pull.get("title"), state=pull["state"],
        author=pull.get("author"), branch=pull.get("branch"), base=pull.get("base"), head=pull.get("head"),
        created_at=pull.get("created_at"), updated_at=pull.get("updated_at"), merged_at=pull.get("merged_at"),
        closed_at=pull.get("closed_at"), link=reason, checks=_checks_view(details.get("checks") or {}),
        review=_review_view(pull, private),
        commits=[dict(sha=item["sha"][:7], subject=item["subject"], author=item.get("author"), at=item.get("at"))
                 for item in details.get("commits") or []],
        commit_count=details.get("commit_count", 0))


def _unknown_view(repo, number, reason, why):
    """A pull request a task names that the app cannot show: its repository is not on the project's list
    ("unlisted"), GitHub does not show it ("missing"), or it was not read yet ("waiting")."""
    return dict(repo=repo, number=number, url=f"https://github.com/{repo}/pull/{number}", state="unknown",
                unknown=why, link=reason)


def _problem_text(problem, repo, connected):
    code = problem.get("code")
    if code == "auth":
        return _("GitHub rejected the token of this project. Create a new one and paste it in the project settings.")
    if code == "not_found":
        if connected:
            return _("GitHub does not show the repository {repo} to this token. Check the name and that the token "
                     "may read it.", repo=repo)
        return _("GitHub does not show the repository {repo}. Check the name; a private repository needs a "
                 "read-only token in the project settings.", repo=repo)
    if code == "forbidden":
        return _("The token may not read the pull requests of {repo}. Give it the permission “Pull requests: "
                 "Read-only”. GitHub's answer: {detail}", repo=repo, detail=problem.get("detail") or "403")
    if code == "moved":
        return _("The repository {repo} has moved. Put its current name in the project settings.", repo=repo)
    if code == "network":
        return _("No connection to GitHub ({detail}). The next try comes by itself.", detail=problem.get("detail") or "")
    if code == "internal":
        return _("Tenetmap could not read the answer of GitHub for {repo}. The details are in the server log.", repo=repo)
    return _("GitHub answered with error {status}: {detail}", status=problem.get("status") or "",
             detail=problem.get("detail") or "")


def _repo_view(repo, state, connected):
    view = dict(repo=repo, waiting=not state.get("synced_at") and not state.get("error"))
    if state.get("error"):
        view["error"] = _problem_text(state["error"], repo, connected)
    if state.get("paused_until") and state["paused_until"] > _iso():
        view.update(paused_until=state["paused_until"], paused_reason=state.get("paused_reason") or "limit")
    return view


def _load(project_id):
    repos = [entry["repo"] for entry in project_settings.repos(project_id)]
    with _db() as db:
        return repos, _access(db, project_id), _states(db, project_id), _cached(db, project_id)


def _task_views(tasks, repos, states, cached):
    names = {repo.casefold(): repo for repo in repos}
    views = {}
    typed = {(task["id"], repo.casefold(), number): repo for task in tasks for repo, number, _reason in _named(task)}
    for task_id, items in _links(tasks, cached, states).items():
        for key, number, reason in items:
            pull = cached.get((key, number))
            if key not in names:
                if (task_id, key, number) not in typed:
                    continue  # read before its repository left the list
                view = _unknown_view(typed[task_id, key, number], number, reason, "unlisted")
            elif not pull or pull.get("missing"):
                view = _unknown_view(names[key], number, reason, "missing" if pull else "waiting")
            else:
                view = _pull_view(names[key], pull, reason, (states.get(key) or {}).get("private"))
            views.setdefault(task_id, []).append(view)
    return views


def summary(project_id, tasks):
    """The pull requests of every task and the state of each repository, for the interface. None for a
    project without repositories whose tasks name no pull request."""
    repos, access, states, cached = _load(project_id)
    views = _task_views(tasks, repos, states, cached)
    if not repos and not views:
        return None
    return dict(tasks=views, connected=bool(access),
                repos=[_repo_view(repo, states.get(repo.casefold()) or {}, bool(access)) for repo in repos])


def task_pulls(project_id, task):
    """The pull requests of one task, for agents: the state without the lists that only people read."""
    tasks = store.map_data(project_id)["tasks"]
    repos, _access_row, states, cached = _load(project_id)
    result = []
    for view in _task_views(tasks, repos, states, cached).get(task["id"], []):
        if view["state"] != "unknown":
            checks = view["checks"]
            view = {**{key: value for key, value in view.items() if key != "commits"},
                    "checks": {**checks, "items": [item for item in checks["items"] if item["state"] in ("failure", "pending")]}}
        result.append(view)
    return result


def view(project_id):
    """The connection of a project to GitHub as its settings page shows it. Never the token."""
    store.map_data(project_id)  # NotFound for a project that does not exist
    repos, access, states, cached = _load(project_id)
    scopes = json.loads(access["scopes"]) if access and access["scopes"] else None
    listed = []
    for repo in repos:
        key = repo.casefold()
        state = states.get(key) or {}
        listed.append({**_repo_view(repo, state, bool(access)), "synced_at": state.get("synced_at"),
                       "private": state.get("private"), "checks": state.get("checks", "runs"),
                       "statuses": state.get("statuses", "read"),
                       "pulls": sum(1 for (name, _n), pull in cached.items() if name == key and not pull.get("missing"))})
    return dict(project_id=project_id, connected=bool(access), login=access["login"] if access else None,
                saved_at=access["saved_at"] if access else None,
                # A classic token cannot be limited to reading: say so, the owner may prefer a fine-grained one.
                can_write=bool(scopes and any(WRITE_SCOPES.fullmatch(scope) for scope in scopes)),
                interval=POLL if access else POLL_ANONYMOUS, repos=listed)


# --- the owner's settings --------------------------------------------------------------------------------------


def _keys(project_id):
    return [entry["repo"].casefold() for entry in project_settings.repos(project_id)]


def _restart(db, project_id, keys):
    """Forget what depends on the token, so the next look reads everything with the new one."""
    _ask(db, project_id, keys, lambda state: {k: v for k, v in state.items() if k in ("watermark", "private", "synced_at")})


def set_token(project_id, token):
    """Keep the read-only token of a project, after GitHub confirmed it. An empty token disconnects."""
    store._id(project_id)
    store.map_data(project_id)
    token = token.strip() if isinstance(token, str) else ""
    keys = _keys(project_id)
    if not token:
        with _db(True) as db:
            db.execute("PRAGMA secure_delete=ON")
            db.execute("DELETE FROM github_access WHERE project_id=?", (project_id,))
            _restart(db, project_id, keys)
        _scrub()
        _notify()
        wake()
        return view(project_id)
    if not TOKEN.fullmatch(token):
        raise ValueError(_("This does not look like a GitHub token. Paste the whole token, without spaces."))
    client = Client(_api_url(), token)
    try:
        user = client.get("/user").data or {}
    except Paused:
        raise ValueError(_("GitHub asks for a break (request limit). Try again in a few minutes.")) from None
    except Unreachable as error:
        raise ValueError(_("No connection to GitHub ({detail}). The token was not saved.", detail=error.detail)) from None
    except GitHubError as error:
        if error.status == 401:
            raise ValueError(_("GitHub rejected the token. Create a new one and paste it here.")) from None
        raise ValueError(_("GitHub answered with error {status}: {detail}", status=error.status,
                           detail=error.detail)) from None
    with _db(True) as db:
        db.execute("PRAGMA secure_delete=ON")  # a token this one replaces is overwritten in the file
        db.execute("""INSERT INTO github_access(project_id,token,login,scopes,saved_at) VALUES(?,?,?,?,?)
                   ON CONFLICT(project_id) DO UPDATE SET token=excluded.token,login=excluded.login,
                   scopes=excluded.scopes,saved_at=excluded.saved_at""",
                   (project_id, token, _login(user) or "", store._json(client.scopes) if client.scopes is not None else None,
                    _iso()))
        _restart(db, project_id, keys)
    _scrub()
    _notify()
    wake()
    return view(project_id)


def look(project_id, retry_denied=False):
    """Make the worker look at the repositories of a project now, e.g. after a pull request was pinned to
    a task. A pause that GitHub asked for still holds."""
    def due(state):
        state = dict(state)
        if not (state.get("paused_until") and state["paused_until"] > _iso()):
            state["next_at"] = 0
        for name in ("checks", "statuses"):
            if retry_denied and state.get(name) == "denied":
                del state[name]
        return state

    keys = _keys(project_id)
    with _db(True) as db:
        _ask(db, project_id, keys, due)
    wake()


def refresh(project_id):
    """The owner asks for a look at GitHub now. What the token was refused before is tried again: the owner
    may have given it more permissions."""
    store.map_data(project_id)
    look(project_id, retry_denied=True)
    return view(project_id)


def configure(project_id, data):
    """The owner's actions on the settings page: token (set or remove) and refresh."""
    action = data.get("action")
    if action == "token":
        return set_token(project_id, data.get("token"))
    if action == "refresh":
        return refresh(project_id)
    raise ValueError(_("Unknown operation on the GitHub connection."))


# --- background worker -----------------------------------------------------------------------------------------

_WAKE = threading.Event()
_started = False


def wake():
    """Something changed that the worker should not wait for: a token, the list of repositories, a pinned pull request."""
    _WAKE.set()


def run_once():
    """Look at GitHub for every project. Returns the seconds until the next look is due."""
    soonest = time.time() + POLL
    for project in store.projects():
        sync_project(project["id"])  # without repositories it only drops the copy of those that left the list
        with _db() as db:
            for state in _states(db, project["id"]).values():
                soonest = min(soonest, state.get("next_at", 0))
    return max(5.0, min(POLL, soonest - time.time()))


def _loop():
    while True:
        try:
            delay = run_once()
        except Exception:
            traceback.print_exc()
            delay = POLL
        _WAKE.wait(delay)
        _WAKE.clear()


def start():
    """Start the worker of this process, once."""
    global _started
    if _started or os.environ.get("TENETMAP_GITHUB", "on") == "off":
        return
    _started = True
    threading.Thread(target=_loop, name="github-pulls", daemon=True).start()
