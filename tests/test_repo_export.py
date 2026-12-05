"""The export for a repository (docs/export): Markdown and project.json, the routes, the Export button's save into
a local checkout, and tenetmap export --md / tenetmap import DIR."""

import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import tempfile
import threading
import unittest
import zipfile
from http.server import ThreadingHTTPServer
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import Request

import project_settings
import repo_export
import server
import store
import team
import transfer
from test_transfer import OPENER, TransferCase, cli, rows

TOKEN_FIELDS = ("token_hash", "headers/", "Bearer ey")


def fake_checkout(path, url):
    """A directory that looks like a git checkout with the given origin."""
    (path / ".git").mkdir(parents=True)
    (path / ".git" / "config").write_text(f'[remote "origin"]\n\turl = {url}\n\tfetch = +refs/heads/*\n')
    return path


class FilesTest(TransferCase):
    def setUp(self):
        super().setUp()
        with self.at(self.source):
            task = store.map_data("orders")["tasks"][0]["id"]
            team.add_comment("orders", task, "Ola", "**Found** the cause | in the retry", "finding", 15)
            first = store.map_data("orders")["history"][-1]
            team.add_comment("orders", task, "Agent", "Fixed, see abc123", "progress", reply_to=first["comment_id"])
            self.task = task
            self.member, self.token = team.add_member("agent", "Codex · export test", project_id="orders")
            project_settings.save("orders", {"repos": [{"repo": "acme/shop", "purpose": "secret-purpose-text"}]})

    def files(self, path=None):
        with self.at(path or self.source):
            return repo_export.files("orders")

    def test_same_project_gives_the_same_bytes(self):
        first, second = self.files(), self.files()
        self.assertEqual(first, second)
        self.assertNotIn("exported_at", json.loads(first["project.json"]))
        self.assertEqual(repo_export.zip_bytes(first), repo_export.zip_bytes(second))
        expected = {"README.md", "assumptions.md", "map.md", "tasks.md", "history.md", "project.json"}
        self.assertLessEqual(expected, first.keys())
        with self.at(self.source):
            tasks = store.map_data("orders")["tasks"]
        self.assertEqual({name for name in first if name.startswith("tasks/")},
                         {f"tasks/{task['id']}.md" for task in tasks})

    def test_markdown_holds_tasks_comments_and_assumptions(self):
        files = self.files()
        with self.at(self.source):
            data = store.map_data("orders")
        log = files[f"tasks/{self.task}.md"]
        self.assertIn("> **Found** the cause | in the retry", log)
        self.assertIn("finding, 15 min", log)
        self.assertIn("progress, reply to c-", log)
        task = next(item for item in data["tasks"] if item["id"] == self.task)
        self.assertIn(f"# {task['label']}", log)
        if task.get("criteria"):
            self.assertIn(task["criteria"].strip(), log)
        for node in data["nodes"]:
            if node["type"] == "assumption":
                self.assertIn(f"### {node['label']}", files["assumptions.md"])
            self.assertIn(f"`{node['id']}`", files["map.md"])
        for task in data["tasks"]:
            self.assertIn(f"`{task['id']}`", files["tasks.md"])
        self.assertIn("## Drafts", files["history.md"])
        readme = files["README.md"]
        for rule in ("**Tenetmap first.**", "**This export when Tenetmap is out of reach.**",
                     "**The copy can be out of date.**", "**Changes go back to Tenetmap.**"):
            self.assertIn(rule, readme)
        with self.at(self.source):
            last = max(event["time"] for event in store.map_data("orders")["history"])
        self.assertIn(f"with the last recorded change from {repo_export._date(last)}", readme)
        self.assertIn("keep `docs/export/` in `.gitignore`", readme)

    def test_assumptions_show_status_rationale_and_successor(self):
        with self.at(self.source):
            data = repo_export.document("orders")
        data["project"]["nodes"] += [
            dict(id="z-old", label="Retry twice", type="assumption", x=0, y=0, description="Two retries.",
                 assumptions=[], parent=None, owner=None, status="superseded", superseded_by="z-new"),
            dict(id="z-new", label="Retry once", type="assumption", x=0, y=0, description="One retry.",
                 assumptions=[], parent=None, owner=None, rationale="Fewer double charges.", decided="2026-12-01"),
        ]
        text = repo_export.render(data)["assumptions.md"]
        self.assertIn("1 of 2 assumptions bind the work", text)
        self.assertIn("`z-old` · status: **superseded**", text)
        self.assertIn("Superseded by [Retry once](#z-new).", text)
        self.assertIn("`z-new` · status: **accepted** · decided 2026-12-01", text)
        self.assertIn("**Rationale:** Fewer double charges.", text)

    def test_import_into_an_empty_database_restores_the_same_project(self):
        files = self.files()
        with self.at(self.target), store._transaction(True) as db:
            db.execute("DELETE FROM projects WHERE id='orders'")  # a fresh installation has the demo "orders"
        with self.at(self.target):
            summary = transfer.import_project(json.loads(files["project.json"]))
        self.assertTrue(summary["imported"])
        self.assertEqual(rows(self.target, "orders"), rows(self.source, "orders"))
        # The colleague's export of the imported project is the same, file for file.
        self.assertEqual(self.files(self.target), files)

    def test_no_tokens_connections_or_settings(self):
        text = "\n".join(self.files().values())
        secrets = [self.token, hashlib.sha256(self.token.encode()).hexdigest(), "fixture-agent-token", "Codex · export test",
                   hashlib.sha256(b"fixture-agent-token").hexdigest(), "Claude · shop", "acme/shop",
                   "secret-purpose-text", *TOKEN_FIELDS]
        for secret in secrets:
            self.assertNotIn(secret, text)

    def test_write_replaces_an_earlier_export_only(self):
        root = self.root / "repo" / "docs" / "export"
        files = self.files()
        self.assertEqual(repo_export.write(root, files), sorted(files))
        self.assertEqual(repo_export.write(root, files), [])
        (root / "tasks" / "gone.md").write_text("an old task")
        changed = dict(files, **{"README.md": files["README.md"] + "more\n"})
        self.assertEqual(repo_export.write(root, changed), ["README.md", "tasks/gone.md"])
        self.assertFalse((root / "tasks" / "gone.md").exists())
        own = self.root / "own"
        own.mkdir()
        (own / "notes.md").write_text("mine")
        with self.assertRaisesRegex(store.Conflict, "already holds other files"):
            repo_export.write(own, files)
        self.assertEqual(os.listdir(own), ["notes.md"])
        with zipfile.ZipFile(io.BytesIO(repo_export.zip_bytes(files))) as archive:
            self.assertEqual(sorted(archive.namelist()), sorted(f"docs/export/{name}" for name in files))
            self.assertEqual(archive.read("docs/export/project.json").decode(), files["project.json"])

    def test_save_finds_the_checkout_of_the_project_repository(self):
        repos = self.root / "code"
        fake_checkout(repos / "other", "https://github.com/acme/other.git")
        shop = fake_checkout(repos / "shop-local", "git@github.com:acme/shop.git")
        with self.at(self.source), patch.dict(os.environ, {"TENETMAP_REPOS": str(repos)}):
            result = repo_export.save_to_repository("orders", self.root / "server")
            self.assertEqual((result["saved"], result["directory"]), (True, str(shop / "docs" / "export")))
            self.assertEqual((shop / "docs" / "export" / "project.json").read_text(), self.files()["project.json"])
            project_settings.save("orders", {"repos": [{"repo": "acme/elsewhere"}]})
            self.assertFalse(repo_export.save_to_repository("orders", self.root / "server")["saved"])
        with self.at(self.source), patch.dict(os.environ, {}, clear=False):
            os.environ.pop("TENETMAP_REPOS", None)
            # In a container the server has no checkout of its own, so it looks nowhere.
            self.assertEqual(repo_export.search_roots(self.root / "server"), [])


class RoutesTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        env = patch.dict(os.environ, {"MAP_DB": str(self.root / "map.sqlite3"), "no_proxy": "127.0.0.1",
                                      "LANGUAGE": "", "LC_ALL": "", "LC_MESSAGES": "", "LANG": "C.UTF-8",
                                      "TENETMAP_REPOS": str(self.root / "code")})
        env.start()
        self.addCleanup(env.stop)
        settings = patch.object(server, "STATE", self.root / "state")
        settings.start()
        self.addCleanup(settings.stop)
        server.init()
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(self.httpd.server_close)
        self.url = f"http://127.0.0.1:{self.httpd.server_port}"
        self.httpd.origin = self.url
        thread = threading.Thread(target=self.httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)

    def request(self, path, body=None, headers=None):
        data = None if body is None else json.dumps(body).encode()
        request = Request(self.url + path, data, method="GET" if body is None else "POST")
        for key, value in {"Content-Type": "application/json", **(headers or {})}.items():
            request.add_header(key, value)
        try:
            with OPENER.open(request, timeout=30) as response:
                raw = response.read()
                return response.status, response.headers, raw
        except HTTPError as error:
            return error.code, error.headers, error.read()

    def command(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cli.main([*args, "--server", self.url])
        return code, out.getvalue(), err.getvalue()

    def test_routes_are_for_the_owner(self):
        status, _, raw = self.request("/api/project/export/files?project=orders")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(raw)["files"], repo_export.files("orders"))
        status, headers, raw = self.request("/api/project/export/zip?project=orders")
        self.assertEqual((status, headers["Content-Type"]), (200, "application/zip"))
        self.assertEqual(raw, repo_export.zip_bytes(repo_export.files("orders")))
        agent = {"Authorization": "Bearer " + server.secret("agent")}
        for path in ("files", "zip"):
            status, _, _ = self.request(f"/api/project/export/{path}?project=orders", headers=agent)
            self.assertEqual(status, 403)
        self.assertEqual(self.request("/api/project/export/files?project=missing")[0], 404)

    def test_export_button_saves_into_the_checkout_or_answers_with_a_download(self):
        body = {"project_id": "orders"}
        status, _, _ = self.request("/api/project/export/repository", body)
        self.assertEqual(status, 403)  # not from the local interface
        status, _, raw = self.request("/api/project/export/repository", body, {"Origin": self.url})
        self.assertEqual((status, json.loads(raw)["saved"]), (200, False))
        shop = fake_checkout(self.root / "code" / "shop", "https://github.com/acme/shop")
        project_settings.save("orders", {"repos": [{"repo": "acme/shop"}]})
        status, _, raw = self.request("/api/project/export/repository", body, {"Origin": self.url})
        answer = json.loads(raw)
        self.assertEqual((status, answer["saved"], answer["files"]), (200, True, len(repo_export.files("orders"))))
        self.assertTrue((shop / "docs" / "export" / "README.md").is_file())

    def test_cli_exports_markdown_and_imports_the_directory(self):
        directory = self.root / "repo" / "docs" / "export"
        code, out, err = self.command("export", "--project", "orders", "--md", str(directory))
        self.assertEqual(code, 0, err)
        self.assertIn("Exported", out)
        before = {path: path.read_bytes() for path in directory.rglob("*") if path.is_file()}
        code, out, err = self.command("export", "--project", "orders", "--md", str(directory))
        self.assertEqual(code, 0, err)
        self.assertIn("changed: 0", out)
        self.assertEqual({path: path.read_bytes() for path in directory.rglob("*") if path.is_file()}, before)
        code, out, err = self.command("import", str(directory), "--as", "orders-copy")
        self.assertEqual(code, 0, err)
        self.assertEqual(store.map_data("orders-copy")["nodes"], store.map_data("orders")["nodes"])
        archive = self.root / "tenetmap-export.zip"
        archive.write_bytes(self.request("/api/project/export/zip?project=orders")[2])
        code, out, err = self.command("import", str(archive), "--as", "orders-zip")
        self.assertEqual(code, 0, err)
        self.assertEqual(store.map_data("orders-zip")["tasks"], store.map_data("orders")["tasks"])
        empty = self.root / "empty.zip"
        with zipfile.ZipFile(empty, "w") as handle:
            handle.writestr("docs/export/README.md", "no data")
        code, _, err = self.command("import", str(empty))
        self.assertEqual(code, 2)
        self.assertIn("holds no project.json", err)
        own = self.root / "own"
        own.mkdir()
        (own / "notes.md").write_text("mine")
        code, _, err = self.command("export", "--project", "orders", "--md", str(own))
        self.assertEqual(code, 2)
        self.assertIn("already holds other files", err)


if __name__ == "__main__":
    unittest.main()
