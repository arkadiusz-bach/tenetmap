"""A stand-in for the GitHub REST API, as far as github_sync.py uses it.

The tests run the mirror against this server, so no test ever reaches GitHub. It keeps repositories in
memory and answers like GitHub does where the mirror depends on it: labels are unique without regard to
case, renaming a label renames it on every issue, an unknown assignee is a validation error, an empty
repository refuses Git objects, and limits are announced through the usual headers.

Run it by hand to try the integration without an account:

    python tests/github_fake.py 8799
    TENETMAP_GITHUB_API=http://127.0.0.1:8799 python server.py

Then connect repository anna/projekt with token "token-anna" in the project menu.
"""

import base64
import hashlib
import json
import re
import sys
import threading
import time
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, unquote, urlsplit


OFFSET = 0.0  # how far the clock of this GitHub runs ahead of the machine, in seconds


def _now():
    return datetime.fromtimestamp(time.time() + OFFSET, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _sha(kind, content):
    return hashlib.sha1(kind.encode() + b" %d\0" % len(content) + content).hexdigest()


class Refused(Exception):
    def __init__(self, status, message, errors=None, headers=None):
        super().__init__(message)
        self.status, self.message, self.errors, self.headers = status, message, errors, headers or {}


class Repo:
    def __init__(self, full_name, private=True, has_issues=True, empty=False, dependencies=True):
        self.full_name, self.private, self.has_issues = full_name, private, has_issues
        self.dependencies = dependencies  # False: a GitHub without "blocked by" links
        self.labels = {}  # name without case -> label
        self.issues = {}  # number -> issue
        self.comments = {}  # id -> comment
        self.blocked_by = {}  # number -> ids of the issues that block it
        self.objects = {}  # sha -> ("blob", bytes) | ("tree", {path: blob sha}) | ("commit", {...})
        self.refs = {}  # "heads/main" -> commit sha
        self.assignable = set()  # logins that may be assigned, without case
        if not empty:
            self.commit("heads/main", {"README.md": b"# " + full_name.encode() + b"\n"}, "Initial commit")

    def blob(self, content):
        sha = _sha("blob", content)
        self.objects[sha] = ("blob", content)
        return sha

    def tree(self, files):
        sha = _sha("tree", json.dumps(files, sort_keys=True).encode())
        self.objects[sha] = ("tree", dict(files))
        return sha

    def commit(self, ref, files, message, parent=None, author=None):
        tree = self.tree({path: self.blob(content) for path, content in files.items()})
        body = dict(tree=tree, parents=[parent] if parent else [], message=message, author=author)
        sha = _sha("commit", json.dumps(body, sort_keys=True).encode())
        self.objects[sha] = ("commit", body)
        self.refs[ref] = sha
        return sha

    def files(self, branch):
        """Path -> content of a branch, as a clone would have it."""
        commit = self.objects[self.refs["heads/" + branch]][1]
        return {path: self.objects[sha][1] for path, sha in self.objects[commit["tree"]][1].items()}

    def _commits(self, branch):
        sha = self.refs.get("heads/" + branch)
        while sha:
            commit = self.objects[sha][1]
            yield commit
            sha = commit["parents"][0] if commit["parents"] else None

    def history(self, branch):
        """Commit messages of a branch, newest first."""
        return [commit["message"] for commit in self._commits(branch)]

    def authors(self, branch):
        """Name and e-mail on every commit of a branch, newest first."""
        return [(commit["author"]["name"], commit["author"]["email"]) for commit in self._commits(branch)
                if commit["author"]]

    def issue_labels(self, number):
        return [self.labels[key]["name"] for key in self.issues[number]["labels"]]

    def bodies(self, number):
        return [comment["body"] for comment in self.comments.values() if comment["issue"] == number]


class FakeGitHub:
    """GitHub with a few repositories and tokens. Start it with start(), reach it at .url."""

    def __init__(self):
        self.lock = threading.RLock()
        self.repos = {}
        self.tokens = {}  # token -> dict(login, id, name, issues, contents, repos)
        self.accounts = {}  # login -> id
        self.moved = {}  # old full name without case -> new full name
        self.faults = []
        self.log = []  # (method, path) of every request, in order
        self.authorizations = []  # every Authorization header seen
        self.ids = 1000
        self.server = None

    # setup

    def add_repo(self, full_name, **options):
        repo = self.repos[full_name.casefold()] = Repo(full_name, **options)
        return repo

    def add_token(self, token, login, issues=True, contents=True, repos=None, scopes=None, name=None):
        """A fine-grained token with the given permissions, or a classic one when scopes are named."""
        self.accounts.setdefault(login, len(self.accounts) + 17)
        self.tokens[token] = dict(login=login, id=self.accounts[login], name=name, issues=issues, contents=contents,
                                  scopes=scopes, repos=None if repos is None else {repo.casefold() for repo in repos})

    def repo(self, full_name):
        return self.repos[full_name.casefold()]

    def fail(self, method, path, status, message="", headers=None, times=1, errors=None):
        """Refuse the next matching requests without doing them."""
        self.faults.append(dict(method=method, path=re.compile(path), status=status, message=message,
                                headers=headers or {}, errors=errors, times=times, drop=False))

    def drop(self, method, path, times=1):
        """Do the next matching requests, then cut the connection before the answer."""
        self.faults.append(dict(method=method, path=re.compile(path), times=times, drop=True))

    def writes(self):
        return [(method, path) for method, path in self.log if method != "GET"]

    def comment(self, full_name, number, login, body, association="OWNER"):
        """A comment written on GitHub by a person."""
        with self.lock:
            return self._comment(self.repo(full_name), number, login, body, association)

    def issue(self, full_name, login, title, body="", association="NONE", labels=()):
        """An issue opened on GitHub by a person."""
        with self.lock:
            repo = self.repo(full_name)
            created = self.issue_create(repo, dict(login=login), {}, dict(title=title, body=body, labels=list(labels)))[1]
            repo.issues[created["number"]]["association"] = association
            return created["number"]

    def start(self):
        fake = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def date_time_string(self, timestamp=None):
                return super().date_time_string(time.time() + OFFSET if timestamp is None else timestamp)

            def handle_one(self):
                fake.answer(self)

            do_GET = do_POST = do_PATCH = do_PUT = do_DELETE = handle_one

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.01}, daemon=True).start()
        return self

    def stop(self):
        if self.server:
            self.server.shutdown()
            self.server.server_close()

    # one request

    def answer(self, handler):
        uri = urlsplit(handler.path)
        path, method = uri.path, handler.command
        query = {key: values[-1] for key, values in parse_qs(uri.query).items()}
        size = int(handler.headers.get("Content-Length") or 0)
        body = json.loads(handler.rfile.read(size)) if size else None
        drop = False
        with self.lock:
            self.log.append((method, path))
            authorization = handler.headers.get("Authorization") or ""
            self.authorizations.append(authorization)
            scopes = (self.tokens.get(authorization[7:]) or {}).get("scopes")
            try:
                for fault in self.faults:
                    if fault["times"] > 0 and fault["method"] == method and fault["path"].search(path):
                        fault["times"] -= 1
                        if not fault["drop"]:
                            raise Refused(fault["status"], fault["message"], fault["errors"], fault["headers"])
                        drop = True
                        break
                status, result, headers = 200, self.route(method, path, query, body, handler.headers), {}
                if isinstance(result, tuple):
                    status, result = result
            except Refused as refusal:
                status, headers = refusal.status, refusal.headers
                result = {"message": refusal.message}
                if refusal.errors:
                    result["errors"] = refusal.errors
        if drop:
            handler.close_connection = True
            handler.connection.close()
            return
        data = b"" if result is None else json.dumps(result).encode()
        handler.send_response(status)
        handler.send_header("Content-Type", "application/json")
        handler.send_header("Content-Length", str(len(data)))
        if scopes is not None:
            handler.send_header("X-OAuth-Scopes", ", ".join(scopes))
        for key, value in headers.items():
            handler.send_header(key, str(value))
        handler.end_headers()
        handler.wfile.write(data)

    def route(self, method, path, query, body, headers):
        authorization = headers.get("Authorization") or ""
        token = self.tokens.get(authorization[7:]) if authorization.startswith("Bearer ") else None
        if token is None:
            raise Refused(401, "Bad credentials")
        if (method, path) == ("GET", "/user"):
            return {"login": token["login"], "id": token["id"], "name": token["name"], "email": None}
        found = re.fullmatch(r"/repos/([^/]+/[^/]+)(/.*)?", path)
        if not found:
            raise Refused(404, "Not Found")
        name, rest = unquote(found[1]).casefold(), found[2] or ""
        if name in self.moved:
            raise Refused(301, "Moved Permanently", headers={"Location": f"/repos/{self.moved[name]}{rest}"})
        repo = self.repos.get(name)
        if repo is None or (token["repos"] is not None and name not in token["repos"]):
            raise Refused(404, "Not Found")
        if rest == "" and method == "GET":
            return {"full_name": repo.full_name, "private": repo.private, "has_issues": repo.has_issues,
                    "html_url": f"{self.url}/{repo.full_name}"}
        # A fine-grained token reads and writes only what it was given: True, "read" or False for each area.
        area = "contents" if rest.startswith(("/git/", "/contents/")) else "issues"
        if not token[area] or (token[area] == "read" and method != "GET"):
            raise Refused(403, "Resource not accessible by personal access token")
        for verb, pattern, function in self.ROUTES:
            match = re.fullmatch(pattern, rest)
            if verb == method and match:
                arguments = [unquote(value) for value in match.groups()]
                return function(self, repo, token, query, body, *arguments)
        raise Refused(404, "Not Found")

    # labels

    def _label(self, repo, name):
        label = repo.labels.get(name.casefold())
        if label is None:
            label = repo.labels[name.casefold()] = dict(name=name, color="ededed", description=None)
        return label

    def label_create(self, repo, token, query, body):
        if body["name"].casefold() in repo.labels:
            raise Refused(422, "Validation Failed", [dict(resource="Label", code="already_exists", field="name")])
        label = self._label(repo, body["name"])
        label.update(color=body.get("color", "ededed"), description=body.get("description"))
        return 201, dict(label)

    def label_update(self, repo, token, query, body, name):
        label = repo.labels.get(name.casefold())
        if label is None:
            raise Refused(404, "Not Found")
        new = body.get("new_name", label["name"])
        if new.casefold() != name.casefold():
            if new.casefold() in repo.labels:
                raise Refused(422, "Validation Failed", [dict(resource="Label", code="already_exists", field="name")])
            del repo.labels[name.casefold()]
            repo.labels[new.casefold()] = label
            for issue in repo.issues.values():
                issue["labels"] = [new.casefold() if key == name.casefold() else key for key in issue["labels"]]
        label.update(name=new, color=body.get("color", label["color"]),
                     description=body.get("description", label["description"]))
        return dict(label)

    def label_list(self, repo, token, query, body):
        return self._page([dict(label) for label in repo.labels.values()], query)

    # issues

    @staticmethod
    def _page(items, query):
        size, page = int(query.get("per_page", 30)), int(query.get("page", 1))
        return items[(page - 1) * size: page * size]

    def _issue(self, repo, number):
        if not repo.has_issues:
            raise Refused(410, "Issues are disabled for this repo")
        issue = repo.issues.get(int(number))
        if issue is None:
            raise Refused(404, "Not Found")
        if issue.get("deleted"):
            raise Refused(410, "This issue was deleted")
        return issue

    def _shown(self, repo, issue):
        base = f"{self.url}/repos/{repo.full_name}/issues/{issue['number']}"
        shown = {key: issue[key] for key in ("id", "number", "title", "body", "state", "state_reason",
                                             "created_at", "updated_at")}
        shown.update(url=base, html_url=f"{self.url}/{repo.full_name}/issues/{issue['number']}",
                     labels=[dict(repo.labels[key]) for key in issue["labels"]],
                     assignees=[dict(login=login) for login in issue["assignees"]],
                     user=dict(login=issue["author"]), author_association=issue.get("association", "OWNER"),
                     comments=len(repo.bodies(issue["number"])))
        if issue.get("pull_request"):
            shown["pull_request"] = {"url": base.replace("/issues/", "/pulls/")}
        return shown

    def _set(self, repo, issue, body):
        for field in ("title", "body"):
            if field in body:
                issue[field] = body[field]
        if "labels" in body:
            keys = []
            for name in body["labels"]:
                self._label(repo, name)  # GitHub creates a label that an issue names
                if name.casefold() not in keys:
                    keys.append(name.casefold())
            issue["labels"] = keys
        if "assignees" in body:
            for login in body["assignees"]:
                if login.casefold() not in repo.assignable:
                    raise Refused(422, "Validation Failed",
                                  [dict(value=login, resource="Issue", field="assignees", code="invalid")])
            issue["assignees"] = list(body["assignees"])
        if "state" in body:
            issue["state"] = body["state"]
            issue["state_reason"] = body.get("state_reason") or ("completed" if body["state"] == "closed" else None)
            if issue["state"] == "open":
                issue["state_reason"] = None if body.get("state_reason") != "reopened" else "reopened"
        issue["updated_at"] = _now()

    def issue_create(self, repo, token, query, body):
        if not repo.has_issues:
            raise Refused(410, "Issues are disabled for this repo")
        self.ids += 1
        number = max(repo.issues, default=0) + 1
        issue = dict(id=self.ids, number=number, title="", body=None, state="open", state_reason=None, labels=[],
                     assignees=[], author=token["login"], created_at=_now(), updated_at=_now())
        self._set(repo, issue, body)
        repo.issues[number] = issue
        return 201, self._shown(repo, issue)

    def issue_get(self, repo, token, query, body, number):
        return self._shown(repo, self._issue(repo, number))

    def issue_update(self, repo, token, query, body, number):
        issue = self._issue(repo, number)
        self._set(repo, issue, body)
        return self._shown(repo, issue)

    def issue_list(self, repo, token, query, body):
        wanted = [name.casefold() for name in query.get("labels", "").split(",") if name]
        state, since = query.get("state", "open"), query.get("since")
        found = [issue for issue in repo.issues.values() if not issue.get("deleted")
                 and state in ("all", issue["state"]) and all(key in issue["labels"] for key in wanted)
                 and (not since or issue["updated_at"] >= since)]
        # GitHub lists the newest issue first unless it is asked otherwise.
        found.sort(key=lambda issue: issue["number"], reverse=query.get("direction", "desc") != "asc")
        return self._page([self._shown(repo, issue) for issue in found], query)

    # comments

    def _comment(self, repo, number, login, text, association):
        self.ids += 1
        comment = dict(id=self.ids, issue=int(number), body=text, login=login, association=association,
                       created_at=_now(), updated_at=_now())
        repo.comments[comment["id"]] = comment
        repo.issues[int(number)]["updated_at"] = _now()
        return self._shown_comment(repo, comment)

    def _shown_comment(self, repo, comment):
        return dict(id=comment["id"], body=comment["body"], user=dict(login=comment["login"]),
                    author_association=comment["association"], created_at=comment["created_at"],
                    updated_at=comment["updated_at"],
                    issue_url=f"{self.url}/repos/{repo.full_name}/issues/{comment['issue']}",
                    html_url=f"{self.url}/{repo.full_name}/issues/{comment['issue']}#issuecomment-{comment['id']}")

    def comment_create(self, repo, token, query, body, number):
        self._issue(repo, number)
        return 201, self._comment(repo, number, token["login"], body["body"], "OWNER")

    def comment_list(self, repo, token, query, body, number=None):
        if number is not None:
            self._issue(repo, number)
        since = query.get("since")
        found = [comment for comment in repo.comments.values()
                 if (number is None or comment["issue"] == int(number))
                 and (not since or comment["updated_at"] >= since)]
        return self._page([self._shown_comment(repo, comment) for comment in found], query)

    # dependencies

    def blocked_add(self, repo, token, query, body, number):
        issue = self._issue(repo, number)
        if not repo.dependencies:
            raise Refused(404, "Not Found")
        blocking = [other for other in repo.issues.values() if other["id"] == body["issue_id"]]
        if not blocking:
            raise Refused(404, "Not Found")
        linked = repo.blocked_by.setdefault(issue["number"], [])
        if body["issue_id"] in linked:
            raise Refused(422, "Validation Failed", [dict(resource="IssueDependency", code="already_exists")])
        linked.append(body["issue_id"])
        return 201, self._shown(repo, blocking[0])

    def blocked_remove(self, repo, token, query, body, number, issue_id):
        issue = self._issue(repo, number)
        linked = repo.blocked_by.get(issue["number"], [])
        if not repo.dependencies or int(issue_id) not in linked:
            raise Refused(404, "Not Found")
        linked.remove(int(issue_id))
        return self._shown(repo, issue)

    # Git objects

    def _object(self, repo, sha, kind):
        found = repo.objects.get(sha)
        if found is None or found[0] != kind:
            raise Refused(404, "Not Found")
        return found[1]

    def ref_get(self, repo, token, query, body, ref):
        if not repo.objects:
            raise Refused(409, "Git Repository is empty.")
        if ref not in repo.refs:
            raise Refused(404, "Not Found")
        return {"ref": "refs/" + ref, "object": {"type": "commit", "sha": repo.refs[ref]}}

    def ref_create(self, repo, token, query, body):
        if not repo.objects:
            raise Refused(409, "Git Repository is empty.")
        ref = body["ref"].removeprefix("refs/")
        if ref in repo.refs:
            raise Refused(422, "Reference already exists")
        self._object(repo, body["sha"], "commit")
        repo.refs[ref] = body["sha"]
        return 201, {"ref": body["ref"], "object": {"sha": body["sha"]}}

    def ref_update(self, repo, token, query, body, ref):
        if ref not in repo.refs:
            raise Refused(422, "Reference does not exist")
        commit = self._object(repo, body["sha"], "commit")
        if repo.refs[ref] not in commit["parents"] and not body.get("force"):
            raise Refused(422, "Update is not a fast forward")
        repo.refs[ref] = body["sha"]
        return {"ref": "refs/" + ref, "object": {"sha": body["sha"]}}

    def commit_get(self, repo, token, query, body, sha):
        commit = self._object(repo, sha, "commit")
        return {"sha": sha, "tree": {"sha": commit["tree"]}, "message": commit["message"],
                "parents": [{"sha": parent} for parent in commit["parents"]]}

    def tree_get(self, repo, token, query, body, sha):
        files = self._object(repo, sha, "tree")
        return {"sha": sha, "truncated": False,
                "tree": [dict(path=path, mode="100644", type="blob", sha=blob) for path, blob in files.items()]}

    def blob_create(self, repo, token, query, body):
        if not repo.objects:
            raise Refused(409, "Git Repository is empty.")
        content = base64.b64decode(body["content"]) if body.get("encoding") == "base64" else body["content"].encode()
        return 201, {"sha": repo.blob(content)}

    def tree_create(self, repo, token, query, body):
        files = dict(self._object(repo, body["base_tree"], "tree")) if body.get("base_tree") else {}
        for entry in body["tree"]:
            self._object(repo, entry["sha"], "blob")
            files[entry["path"]] = entry["sha"]
        return 201, {"sha": repo.tree(files)}

    @staticmethod
    def _signature(token, named=None):
        """Who a commit is by. A request that names nobody gets the account with its own e-mail address,
        which is what GitHub does for an account that does not keep its address private."""
        return named or {"name": token.get("name") or token["login"], "email": token["login"] + "@mail.example"}

    def commit_create(self, repo, token, query, body):
        self._object(repo, body["tree"], "tree")
        for parent in body.get("parents", []):
            self._object(repo, parent, "commit")
        commit = dict(tree=body["tree"], parents=list(body.get("parents", [])), message=body["message"],
                      author=self._signature(token, body.get("author")))
        sha = _sha("commit", json.dumps(commit, sort_keys=True).encode() + str(time.time()).encode())
        repo.objects[sha] = ("commit", commit)
        return 201, {"sha": sha}

    def contents_put(self, repo, token, query, body, path):
        parent = repo.refs.get("heads/main")
        files = dict(repo.files("main")) if parent else {}
        files[path] = base64.b64decode(body["content"])
        sha = repo.commit("heads/main", files, body["message"], parent,
                          self._signature(token, body.get("author") or body.get("committer")))
        return 201, {"commit": {"sha": sha}}

    ROUTES = (
        ("GET", r"/labels", label_list),
        ("POST", r"/labels", label_create),
        ("PATCH", r"/labels/(.+)", label_update),
        ("GET", r"/issues", issue_list),
        ("POST", r"/issues", issue_create),
        ("GET", r"/issues/comments", comment_list),
        ("GET", r"/issues/(\d+)", issue_get),
        ("PATCH", r"/issues/(\d+)", issue_update),
        ("GET", r"/issues/(\d+)/comments", comment_list),
        ("POST", r"/issues/(\d+)/comments", comment_create),
        ("POST", r"/issues/(\d+)/dependencies/blocked_by", blocked_add),
        ("DELETE", r"/issues/(\d+)/dependencies/blocked_by/(\d+)", blocked_remove),
        ("GET", r"/git/ref/(.+)", ref_get),
        ("POST", r"/git/refs", ref_create),
        ("PATCH", r"/git/refs/(.+)", ref_update),
        ("GET", r"/git/commits/([0-9a-f]+)", commit_get),
        ("GET", r"/git/trees/([0-9a-f]+)", tree_get),
        ("POST", r"/git/blobs", blob_create),
        ("POST", r"/git/trees", tree_create),
        ("POST", r"/git/commits", commit_create),
        ("PUT", r"/contents/(.+)", contents_put),
    )


if __name__ == "__main__":
    github = FakeGitHub()
    github.add_repo("anna/projekt")
    github.repo("anna/projekt").assignable.add("anna")
    github.add_token("token-anna", "anna")
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 8799
    github.server = ThreadingHTTPServer(("127.0.0.1", port), type("Handler", (BaseHTTPRequestHandler,), dict(
        protocol_version="HTTP/1.1", log_message=lambda self, fmt, *args: print(fmt % args, flush=True),
        **{"do_" + verb: lambda self: github.answer(self) for verb in ("GET", "POST", "PATCH", "PUT", "DELETE")})))
    github.url = f"http://127.0.0.1:{port}"
    print(f"Fake GitHub: {github.url} · repository anna/projekt · token token-anna", flush=True)
    github.server.serve_forever()
