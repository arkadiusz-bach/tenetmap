"""A stand-in for the GitHub REST API, as far as github_pulls.py reads it.

The tests run the integration against this server, so no test ever reaches GitHub. It keeps repositories with
pull requests in memory and answers like GitHub where the integration depends on it: lists sorted by the
last change, conditional requests (an unchanged answer is 304 and free with a token), limits announced in the
usual headers, private repositories hidden from strangers, check runs closed to fine-grained tokens, and
redirects for a renamed repository. It refuses every method but GET and remembers each request, so a test
can check that nothing else was sent.

Run it by hand to try the integration without an account:

    python tests/github_fake.py 8799
    TENETMAP_GITHUB_API=http://127.0.0.1:8799 python server.py

Then list the repository anna/shop in the project settings. It is public; anna/vault is private and opens
with the token "token_anna_0123456789" (classic) or "token_fine_0123456789" (fine-grained).
"""

import hashlib
import json
import re
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit


class Refused(Exception):
    def __init__(self, status, message, headers=None):
        super().__init__(message)
        self.status, self.message, self.headers = status, message, headers or {}


class Repo:
    def __init__(self, fake, full_name, private=False):
        self.fake, self.full_name, self.private = fake, full_name, private
        self.pulls = {}  # number -> pull request
        self.reviews = {}  # number -> [review]
        self.commits = {}  # number -> [commit]
        self.runs = {}  # sha -> [check run]
        self.statuses = {}  # sha -> [status]
        self.workflows = {}  # sha -> [workflow run]

    def _sha(self, text):
        return hashlib.sha1(f"{self.full_name} {text} {self.fake.tick()}".encode()).hexdigest()

    def _touch(self, number):
        self.pulls[number]["updated_at"] = self.fake.now()

    def open_pull(self, title, branch, author="anna", association="OWNER", body="", draft=False, base="main",
                  bot=False, message=None, number=None):
        number = number or max(self.pulls, default=0) + 1
        now = self.fake.now()
        self.pulls[number] = dict(
            number=number, title=title, body=body, state="open", draft=draft, merged_at=None, closed_at=None,
            created_at=now, updated_at=now, author_association=association,
            html_url=f"https://github.com/{self.full_name}/pull/{number}",
            user=dict(login=author, type="Bot" if bot else "User"), requested_reviewers=[], requested_teams=[],
            head=dict(ref=branch, sha=None, repo=dict(full_name=self.full_name, private=self.private)),
            base=dict(ref=base, repo=dict(full_name=self.full_name, private=self.private)))
        self.reviews[number], self.commits[number] = [], []
        self.push(number, message or title)
        return number

    def push(self, number, message, author="anna"):
        """A new commit on the branch of a pull request. Returns its hash."""
        sha = self._sha(message)
        self.commits[number].append(dict(sha=sha, author=dict(login=author), commit=dict(
            message=message, author=dict(name=author.title(), date=self.fake.now()))))
        self.pulls[number]["head"]["sha"] = sha
        self._touch(number)
        return sha

    def edit(self, number, **fields):
        self.pulls[number].update(fields)
        self._touch(number)

    def request_review(self, number, *logins):
        self.pulls[number]["requested_reviewers"] = [dict(login=login) for login in logins]
        self._touch(number)

    def review(self, number, login, state, association="COLLABORATOR", bot=False):
        """state: APPROVED, CHANGES_REQUESTED, COMMENTED or DISMISSED. A review answers a request for it."""
        pull = self.pulls[number]
        review_id = sum(map(len, self.reviews.values())) + 1
        self.reviews[number].append(dict(
            id=review_id, user=dict(login=login, type="Bot" if bot else "User"), state=state,
            submitted_at=self.fake.now(), commit_id=pull["head"]["sha"], author_association=association,
            html_url=f"{pull['html_url']}#pullrequestreview-{review_id}"))
        pull["requested_reviewers"] = [item for item in pull["requested_reviewers"] if item["login"] != login]
        self._touch(number)

    def check(self, sha, name, status="completed", conclusion="success"):
        """A check run for a commit; a run of the same name replaces the earlier one. CI does not touch updated_at."""
        runs = [run for run in self.runs.get(sha, []) if run["name"] != name]
        run_id = self.fake.tick()
        runs.append(dict(id=run_id, name=name, status=status, conclusion=conclusion if status == "completed" else None,
                         html_url=f"https://github.com/{self.full_name}/runs/{run_id}"))
        self.runs[sha] = runs
        workflows = [run for run in self.workflows.get(sha, []) if run["name"] != name]
        workflows.insert(0, dict(id=run_id, workflow_id=sum(map(ord, name)), name=name, status=status, head_sha=sha,
                                 conclusion=conclusion if status == "completed" else None,
                                 html_url=f"https://github.com/{self.full_name}/actions/runs/{run_id}"))
        self.workflows[sha] = workflows

    def status(self, sha, context, state):
        """A commit status of an older CI integration: success, pending, failure or error."""
        statuses = [item for item in self.statuses.get(sha, []) if item["context"] != context]
        statuses.append(dict(context=context, state=state, target_url=f"https://ci.example/{context}"))
        self.statuses[sha] = statuses

    def merge(self, number):
        self.pulls[number].update(state="closed", merged_at=self.fake.now(), closed_at=self.fake.now())
        self._touch(number)

    def close(self, number):
        self.pulls[number].update(state="closed", closed_at=self.fake.now())
        self._touch(number)


class FakeGitHub:
    """GitHub with a few repositories and tokens. Start it with start(), reach it at .url."""

    def __init__(self):
        self.lock = threading.RLock()
        self.repos = {}  # full name without case -> Repo
        self.tokens = {}  # token -> dict(login, kind, scopes, repos)
        self.moved = {}  # old full name without case -> (new full name, another host?)
        self.requests = []  # (method, path with query, has token, If-None-Match)
        self.used = {}  # token or "" -> requests counted against the limit
        self.limit = {"": 60}  # requests an hour; a token gets 5000 unless set here
        self.retry_after = None  # seconds: the next request is refused with a secondary limit
        self.broken = 0  # the next requests are answered with a server error
        self.clock = 0
        self.server = None

    def tick(self):
        with self.lock:
            self.clock += 1
            return self.clock

    def now(self):
        """A time that moves with every change, so that later always sorts after earlier."""
        return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(1_780_000_000 + self.tick()))

    def repo(self, full_name, private=False):
        self.repos[full_name.lower()] = Repo(self, full_name, private)
        return self.repos[full_name.lower()]

    def token(self, token, login, kind="classic", scopes=("repo",), repos=None):
        """A classic token reaches every repository of its owner; a fine-grained one only `repos`, and no check runs
        of private repositories."""
        self.tokens[token] = dict(login=login, kind=kind, scopes=list(scopes), repos=repos)

    def rename(self, old, new, elsewhere=False):
        self.repos[new.lower()] = self.repos.pop(old.lower())
        self.repos[new.lower()].full_name = new
        self.moved[old.lower()] = (new, elsewhere)

    def methods(self):
        return {request[0] for request in self.requests}

    def paths(self, start=0):
        return [request[1] for request in self.requests[start:]]

    # --- answers -----------------------------------------------------------------------------------------------

    def _repo(self, name, access):
        key = name.lower()
        if key in self.moved:
            new, elsewhere = self.moved[key]
            host = "http://moved.example" if elsewhere else self.url
            raise Refused(301, "Moved Permanently", {"Location": f"{host}/repos/{new}" + access["rest"]})
        repo = self.repos.get(key)
        token = access["token"]
        allowed = token and (token["repos"] is None or key in {r.lower() for r in token["repos"]})
        if not repo or (repo.private and not allowed):
            raise Refused(404, "Not Found")
        return repo

    def answer(self, path, query, access):
        if path == "/user":
            if not access["token"]:
                raise Refused(401, "Requires authentication")
            return dict(login=access["token"]["login"], type="User")
        match = re.fullmatch(r"/repos/([^/]+/[^/]+)(/.*)", path)
        if not match:
            raise Refused(404, "Not Found")
        access["rest"] = match[2] + (("?" + access["query"]) if access["query"] else "")
        repo, rest = self._repo(match[1], access), match[2]
        page, per_page = int(query.get("page", 1)), int(query.get("per_page", 30))
        cut = lambda items: items[(page - 1) * per_page:page * per_page]  # noqa: E731
        if rest == "/pulls":
            pulls = sorted(repo.pulls.values(), key=lambda pull: pull["updated_at"], reverse=True)
            if query.get("state", "open") != "all":
                pulls = [pull for pull in pulls if pull["state"] == query.get("state", "open")]
            return cut(pulls)
        if found := re.fullmatch(r"/pulls/(\d+)(/reviews|/commits)?", rest):
            number = int(found[1])
            if number not in repo.pulls:
                raise Refused(404, "Not Found")
            if found[2] == "/reviews":
                return cut(repo.reviews[number])
            return cut(repo.commits[number]) if found[2] else repo.pulls[number]
        if found := re.fullmatch(r"/commits/([0-9a-f]+)/(check-runs|status)", rest):
            if found[2] == "status":
                statuses = repo.statuses.get(found[1], [])
                states = {item["state"] for item in statuses}
                state = "failure" if states & {"failure", "error"} else "success" if states == {"success"} else "pending"
                return dict(state=state, statuses=statuses, total_count=len(statuses))
            if repo.private and access["token"] and access["token"]["kind"] == "fine":
                raise Refused(403, "Resource not accessible by personal access token")
            runs = repo.runs.get(found[1], [])
            return dict(total_count=len(runs), check_runs=cut(runs))
        if rest == "/actions/runs":
            runs = repo.workflows.get(query.get("head_sha"), [])
            return dict(total_count=len(runs), workflow_runs=runs)
        raise Refused(404, "Not Found")

    def handle(self, method, target, headers):
        """(status, headers, body) for one request."""
        uri = urlsplit(target)
        query = {key: values[-1] for key, values in parse_qs(uri.query).items()}
        auth = headers.get("Authorization", "")
        key = auth[7:] if auth.startswith("Bearer ") else ""
        with self.lock:
            self.requests.append((method, target, bool(key), headers.get("If-None-Match")))
            if method != "GET":
                return 405, {}, dict(message="The stand-in for GitHub is read only.")
            if key and key not in self.tokens:
                return 401, {}, dict(message="Bad credentials")
            limit = self.limit.get(key, 5000 if key else 60)
            reset = int(time.time()) + 1800
            rate = lambda: {"X-RateLimit-Limit": str(limit), "X-RateLimit-Reset": str(reset),  # noqa: E731
                            "X-RateLimit-Remaining": str(max(0, limit - self.used.get(key, 0)))}
            if self.retry_after is not None:
                wait, self.retry_after = self.retry_after, None
                return 403, {**rate(), "Retry-After": str(wait)}, dict(message="You have exceeded a secondary rate limit.")
            if self.broken:
                self.broken -= 1
                return 502, rate(), dict(message="Server Error")
            if self.used.get(key, 0) >= limit:
                return 403, rate(), dict(message="API rate limit exceeded")
            access = dict(token=self.tokens.get(key), query=uri.query)
            extra = {}
            if key and self.tokens[key]["kind"] == "classic":
                extra["X-OAuth-Scopes"] = ", ".join(self.tokens[key]["scopes"])
            try:
                body = self.answer(uri.path, query, access)
            except Refused as refusal:
                self.used[key] = self.used.get(key, 0) + 1
                return refusal.status, {**rate(), **extra, **refusal.headers}, dict(message=refusal.message)
            raw = json.dumps(body).encode()
            etag = '"' + hashlib.sha256(raw + key.encode()).hexdigest()[:32] + '"'
            if headers.get("If-None-Match") == etag:
                if not key:  # GitHub counts an unchanged answer only for a request without a token
                    self.used[key] = self.used.get(key, 0) + 1
                return 304, {**rate(), **extra, "ETag": etag}, None
            self.used[key] = self.used.get(key, 0) + 1
            return 200, {**rate(), **extra, "ETag": etag}, body

    # --- server ------------------------------------------------------------------------------------------------

    def start(self, port=0):
        fake = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def respond(self):
                size = int(self.headers.get("Content-Length") or 0)
                if size:
                    self.rfile.read(size)
                status, headers, body = fake.handle(self.command, self.path, self.headers)
                raw = b"" if body is None else json.dumps(body).encode()
                self.send_response(status)
                for name, value in headers.items():
                    self.send_header(name, value)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

            do_GET = do_POST = do_PATCH = do_PUT = do_DELETE = respond

        self.server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        return self

    def stop(self):
        self.server.shutdown()
        self.server.server_close()


def demo():
    """Two repositories of Anna: a public shop with pull requests in every state, and a private vault."""
    fake = FakeGitHub()
    fake.token("token_anna_0123456789", "anna")
    fake.token("token_fine_0123456789", "anna", kind="fine", scopes=(), repos=["anna/shop", "anna/vault"])
    shop = fake.repo("anna/shop")
    retry = shop.open_pull("T-1 Retry a declined payment", "anna/t-1-payment-retry",
                           body="Retries a declined payment up to three times.\n\nTask: T-1")
    sha = shop.push(retry, "Limit the retries to three attempts")
    shop.check(sha, "tests")
    shop.check(sha, "lint")
    shop.status(sha, "deploy/preview", "success")
    shop.review(retry, "bartek", "APPROVED")
    cart = shop.open_pull("Cart with a discount (T-2)", "anna/cart-discount", draft=True)
    shop.check(shop.pulls[cart]["head"]["sha"], "tests", status="in_progress")
    refund = shop.open_pull("Refund after a declined payment", "anna/t-3-refund")
    shop.check(shop.pulls[refund]["head"]["sha"], "tests", conclusion="failure")
    shop.review(refund, "bartek", "CHANGES_REQUESTED")
    merged = shop.open_pull("T-4 Parcel lockers", "anna/t-4-lockers")
    shop.check(shop.pulls[merged]["head"]["sha"], "tests")
    shop.review(merged, "bartek", "APPROVED")
    shop.merge(merged)
    shop.open_pull("T-1 Free money", "mallory/free-money", author="mallory", association="NONE")
    vault = fake.repo("anna/vault", private=True)
    keys = vault.open_pull("T-1 Rotate the signing keys", "anna/t-1-rotate-keys")
    vault.check(vault.pulls[keys]["head"]["sha"], "tests")
    return fake


if __name__ == "__main__":
    running = demo().start(int(sys.argv[1]) if len(sys.argv) > 1 else 8799)
    print(f"A stand-in for GitHub: {running.url}\nRepositories: anna/shop (public), anna/vault (private)", flush=True)
    try:
        threading.Event().wait()
    except KeyboardInterrupt:
        pass
