"""Project export and import: store functions, HTTP routes and the tenetmap export / tenetmap import commands."""

import contextlib
import copy
import hashlib
import io
import json
import os
from pathlib import Path
import sqlite3
import sys
import tempfile
import threading
import unittest
from http.server import ThreadingHTTPServer
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import ProxyHandler, Request, build_opener

import server
import store
import transfer

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "scripts"))
import tenetmap as cli  # noqa: E402

FIXTURES = Path(__file__).parent / "fixtures"
OPENER = build_opener(ProxyHandler({}))


def newest_dump():
    return max(FIXTURES.glob("schema-*.sql"), key=lambda path: int(path.stem.removeprefix("schema-")))


def rows(path, project_id):
    """Everything a database stores for one project, with JSON bodies parsed."""
    db = sqlite3.connect(path)
    try:
        body = json.loads(db.execute("SELECT body FROM projects WHERE id=?", (project_id,)).fetchone()[0])
        drafts = [row[0] for row in db.execute("SELECT id FROM proposals WHERE project_id=? ORDER BY rowid", (project_id,))]
        marks = ",".join("?" * len(drafts))
        return dict(
            body=body,
            proposals=db.execute(f"SELECT * FROM proposals WHERE id IN ({marks}) ORDER BY rowid", drafts).fetchall(),
            versions=[(key, number, json.loads(text)) for key, number, text in db.execute(
                f"SELECT * FROM versions WHERE proposal_id IN ({marks}) ORDER BY proposal_id,number", drafts)],
            decisions=db.execute(f"SELECT * FROM decisions WHERE proposal_id IN ({marks}) ORDER BY rowid",
                                 drafts).fetchall(),
            results=db.execute("SELECT actor,request_id,task_id,result FROM results WHERE project_id=?",
                               (project_id,)).fetchall(),
        )
    finally:
        db.close()


class TransferCase(unittest.TestCase):
    """A source database with real activity (the newest schema dump) and an empty target database."""

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.source, self.target = self.root / "source.sqlite3", self.root / "target.sqlite3"
        db = sqlite3.connect(self.source)
        db.executescript(newest_dump().read_text(encoding="utf-8"))
        db.close()
        with self.at(self.source):
            store.projects()  # up to the current schema
        with self.at(self.target):
            store.projects()  # a new installation: only the demo map "orders"

    def at(self, path):
        return patch.dict(os.environ, {"MAP_DB": str(path)})

    def export(self, project_id="orders"):
        with self.at(self.source):
            return json.loads(json.dumps(transfer.export_project(project_id)))  # as written to a file


class StoreTest(TransferCase):
    def test_round_trip_keeps_map_drafts_history_and_results(self):
        document = self.export()
        with self.at(self.target), store._transaction(True) as db:
            db.execute("DELETE FROM projects WHERE id='orders'")  # make room for the same id
        with self.at(self.target):
            summary = transfer.import_project(document)
        self.assertEqual(summary, dict(project_id="orders", name="Order system", revision=2, nodes=11, edges=9,
                                       tasks=5, history=summary["history"], drafts=4, pending=2, results=1,
                                       imported=True, new_draft_ids=False))
        self.assertGreaterEqual(summary["history"], 3)
        self.assertEqual(rows(self.target, "orders"), rows(self.source, "orders"))
        with self.at(self.target):
            waiting = [item for item in store.proposals("orders") if item["status"] == "pending"]
            approved = store.decide(waiting[0]["id"], waiting[0]["version"], "approve", "Ola")
            self.assertEqual(approved["review"]["revision"], 3)

    def test_copy_under_another_id_gets_its_own_drafts(self):
        document = self.export()
        with self.at(self.source):
            summary = transfer.import_project(document, "orders-copy", "A copy of the orders")
            self.assertEqual((summary["project_id"], summary["name"], summary["new_draft_ids"]),
                             ("orders-copy", "A copy of the orders", True))
            original = {item["id"] for item in store.proposals("orders")}
            copies = {item["id"]: item for item in store.proposals("orders-copy")}
            self.assertEqual(len(copies), len(original))
            self.assertFalse(original & copies.keys())
            for key, item in copies.items():
                self.assertEqual((item["project_id"], store.proposal(key, 1)["id"]), ("orders-copy", key))
            data = store.map_data("orders-copy")
            linked = {event["proposal_id"] for event in data["history"] if "proposal_id" in event}
            self.assertTrue(linked and linked <= copies.keys())
            self.assertIn(data["questions"][0]["draft_id"], copies)

            # Work on the copy leaves the original alone.
            waiting = next(item for item in copies.values() if item["reason"] == "A refund after a refusal, with a description")
            store.decide(waiting["id"], 2, "approve", "Ola")
            self.assertEqual((store.map_data("orders-copy")["revision"], store.map_data("orders")["revision"]), (3, 2))
        self.assertEqual(rows(self.source, "orders")["body"], document["project"])

    def test_never_replaces_a_project_or_takes_over_drafts(self):
        document = self.export()
        with self.at(self.source):
            with self.assertRaisesRegex(store.Conflict, "Project orders already exists"):
                transfer.import_project(document)
            with store._transaction(True) as db:
                db.execute("DELETE FROM projects WHERE id='orders'")  # the drafts stay behind
            with self.assertRaisesRegex(store.Conflict, "4 drafts from this file already belong to another project"):
                transfer.import_project(document)

    def test_dry_run_writes_nothing(self):
        document = self.export()
        before = self.target.read_bytes()
        with self.at(self.target):
            summary = transfer.import_project(document, "copy", dry_run=True)
            self.assertEqual((summary["imported"], summary["drafts"]), (False, 4))
            self.assertEqual([project["id"] for project in store.projects()], ["orders"])
        self.assertEqual(self.target.read_bytes(), before)

    def test_broken_documents_are_refused_whole(self):
        document = self.export()

        def changed(change):
            broken = copy.deepcopy(document)
            change(broken)
            return broken

        def draft(broken):
            return broken["drafts"][0]

        cases = [
            ([], "not a Tenetmap project export"),
            (dict(document, format="other"), "not a Tenetmap project export"),
            (dict(document, format_version=2), "newer Tenetmap"),
            (dict(document, format_version="1"), "no valid format version"),
            (changed(lambda d: d["project"].pop("nodes")), "lacks the field 'nodes'"),
            (changed(lambda d: d["project"]["nodes"][0].update(type="wizard")), "Unknown node type"),
            (changed(lambda d: d["project"]["edges"][0].update(target="nowhere")), "which does not exist"),
            (changed(lambda d: d["project"]["nodes"].append(d["project"]["nodes"][0])), "appears twice"),
            (changed(lambda d: d["project"]["tasks"][0].update(status="lost")), "has an unknown status"),
            (changed(lambda d: d["project"].update(id="../etc")), "An ID needs"),
            (changed(lambda d: draft(d)["versions"][0]["body"].update(project_id="other")),
             "does not match the draft or the project"),
            (changed(lambda d: draft(d)["versions"].clear()), "lacks some of its versions"),
            (changed(lambda d: draft(d).update(status="merged")), "has an unknown status"),
            (changed(lambda d: draft(d)["decisions"].append(dict(number=9, action="approve", reviewer="X",
                                                                 feedback="", at="", revision=None))),
             "does not match its versions"),
            (changed(lambda d: d["drafts"].append(d["drafts"][0])), "repeats draft IDs"),
            (changed(lambda d: d["results"].append(dict(actor="", request_id="r", task_id="t", result="x"))),
             "has empty fields"),
            (changed(lambda d: d.update(drafts={})), "list of objects"),
        ]
        before = self.target.read_bytes()
        with self.at(self.target):
            for broken, message in cases:
                with self.subTest(message=message), self.assertRaisesRegex(ValueError, message):
                    transfer.import_project(broken, "copy")
        self.assertEqual(self.target.read_bytes(), before)

    def test_export_holds_no_tokens_or_connections(self):
        text = json.dumps(self.export(), ensure_ascii=False)
        token = "fixture-agent-token"  # a connection's token in the source database
        for secret in (token, hashlib.sha256(token.encode()).hexdigest(), "token_hash", "Claude · shop"):
            self.assertNotIn(secret, text)
        self.assertEqual(set(json.loads(text)), {"format", "format_version", "exported_at", "schema", "project",
                                                 "drafts", "results"})


class ServerTest(unittest.TestCase):
    """The routes behind tenetmap export and tenetmap import, and the commands themselves."""

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        # tenetmap speaks the shell's language; the tests read its English messages.
        env = patch.dict(os.environ, {"MAP_DB": str(self.root / "map.sqlite3"), "no_proxy": "127.0.0.1",
                                      "LANGUAGE": "", "LC_ALL": "", "LC_MESSAGES": "", "LANG": "C.UTF-8"})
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
        """(status, headers, body) of one request; JSON bodies parsed."""
        data = None if body is None else json.dumps(body).encode()
        request = Request(self.url + path, data, method="GET" if body is None else "POST")
        for key, value in (headers or {}).items():
            request.add_header(key, value)
        try:
            with OPENER.open(request, timeout=30) as response:
                return response.status, response.headers, json.loads(response.read())
        except HTTPError as error:
            return error.code, error.headers, json.loads(error.read())

    def command(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cli.main([*args, "--server", self.url])
        return code, out.getvalue(), err.getvalue()

    def test_export_route_is_for_the_owner(self):
        status, headers, document = self.request("/api/project/export?project=orders")
        self.assertEqual((status, document["format"]), (200, "tenetmap-project"))
        self.assertEqual(headers["Content-Disposition"], 'attachment; filename="orders-r1.json"')
        status, _, body = self.request("/api/project/export?project=orders",
                                       headers={"Authorization": "Bearer " + server.secret("agent")})
        self.assertEqual(status, 403, body)
        status, _, body = self.request("/api/project/export?project=missing")
        self.assertEqual(status, 404, body)

    def test_import_route_takes_large_documents_from_the_local_ui_only(self):
        _, _, document = self.request("/api/project/export?project=orders")
        # More than the 4 MB the other routes accept: 300 steps with long descriptions.
        document["project"]["nodes"] += [dict(id=f"n{i}", label=f"Step {i}", type="action", x=i, y=0,
                                              description="text " * 3000) for i in range(300)]
        sent = {"Content-Type": "application/json"}
        status, _, body = self.request("/api/project/import?as=big", document, sent)
        self.assertEqual(status, 403, body)
        status, _, body = self.request("/api/project/import?as=big&name=" + quote("A big map"), document,
                                       {**sent, "Origin": self.url})
        self.assertEqual((status, body["project_id"], body["name"], body["nodes"]), (200, "big", "A big map", 311))
        status, _, body = self.request("/api/project/import?as=big", document, {**sent, "Origin": self.url})
        self.assertEqual(status, 409, body)

    def test_cli_speaks_the_language_of_a_polish_shell(self):
        file = self.root / "orders.json"
        with patch.dict(os.environ, {"LANG": "pl_PL.UTF-8"}):
            code, out, _ = self.command("export", "--project", "orders", "--output", str(file))
            self.assertEqual(code, 0)
            self.assertIn("projekt „Order system” (orders), rewizja 1: węzły 11", out)
            # Run from /tenetmap.py the script has no checkout next to it and takes the catalog from the server,
            # which also answers in Polish.
            with patch.object(cli, "__file__", str(self.root / "elsewhere" / "tenetmap.py")):
                code, _, err = self.command("import", str(file))
        self.assertEqual(code, 2)
        self.assertIn("Serwer odrzucił /api/project/import (409): Projekt orders już istnieje.", err)

    def test_cli_export_and_import(self):
        os.chdir(self.root)
        self.addCleanup(os.chdir, Path(__file__).resolve().parent.parent)
        code, out, err = self.command("export", "--project", "orders")
        self.assertEqual(code, 0, err)
        self.assertIn("Saved orders-r1.json: project “Order system” (orders), revision 1", out)
        saved = self.root / "orders-r1.json"
        self.assertEqual(json.loads(saved.read_text())["project"]["id"], "orders")
        code, _, err = self.command("export", "--project", "orders")
        self.assertEqual(code, 2)
        self.assertIn("already exists", err)

        code, out, err = self.command("import", str(saved), "--as", "orders-2", "--dry-run")
        self.assertEqual(code, 0, err)
        self.assertIn("Nothing was saved", out)
        self.assertEqual([project["id"] for project in store.projects()], ["orders"])
        code, out, err = self.command("import", str(saved), "--as", "orders-2", "--name", "Kopia")
        self.assertEqual(code, 0, err)
        self.assertIn("Imported project “Kopia” (orders-2)", out)
        self.assertIn(f"{self.url}/?project=orders-2", out)
        self.assertEqual(store.map_data("orders-2")["nodes"], store.map_data("orders")["nodes"])
        code, _, err = self.command("import", str(saved))
        self.assertEqual(code, 2)
        self.assertIn("Project orders already exists", err)
        code, _, err = self.command("import", str(self.root / "missing.json"))
        self.assertEqual(code, 2)
        self.assertIn("Cannot read the file", err)


if __name__ == "__main__":
    unittest.main()
