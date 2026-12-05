"""The stand-in for GitHub of tests/github_fake.py, steered by the parity test: python3 fake_server.py ROOT.

It prints its address. GET /_control?q={"op": ..., "args": {...}} changes it or reports on it; those requests are
not recorded among the requests of the app.
"""
import json
import sys
import threading
from urllib.parse import parse_qs, urlsplit

sys.path.insert(0, sys.argv[1])
from tests.github_fake import FakeGitHub  # noqa: E402


class Steered(FakeGitHub):
    def handle(self, method, target, headers):
        uri = urlsplit(target)
        if uri.path != "/_control":
            return super().handle(method, target, headers)
        query = json.loads(parse_qs(uri.query)["q"][0])
        with self.lock:
            return 200, {}, {"ok": self.control(query["op"], **query.get("args", {}))}

    def control(self, op, repo=None, number=None, **args):
        if op == "repo":
            self.repo(repo, **args)
            return None
        if op == "token":
            self.token(**args)
            return None
        if op == "rename":
            self.rename(repo, **args)
            return None
        if op == "set":
            setattr(self, args["field"], args["value"])
            return None
        if op == "requests":
            return [list(item) for item in self.requests[args.get("start", 0):]]
        if op == "count":
            return len(self.requests)
        target = self.repos[repo.lower()]
        if op == "head":
            return target.pulls[number]["head"]["sha"]
        if op == "request_review":
            return target.request_review(number, *args["logins"])
        if op in ("check", "status"):
            getattr(target, op)(**args)
            return None
        method = getattr(target, op)
        return method(number, **args) if number is not None else method(**args)


fake = Steered().start()
print(fake.url, flush=True)
threading.Event().wait()
