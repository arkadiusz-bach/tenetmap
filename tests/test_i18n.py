"""Translations: the mechanism of i18n.py and the completeness of locales/pl.json.

The catalog has to translate exactly the texts that the code marks with _(), _n() and N_() in Python and with
t() and tn() in the interface, keep their {placeholders} and give every plural text all Polish forms.
"""

import ast
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import tempfile
import threading
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import ProxyHandler, Request, build_opener

import github_sync
import i18n
import mcp_transport
import server
import store

ROOT = Path(__file__).resolve().parents[1]
CATALOG = ROOT / "locales" / "pl.json"
PYTHON = sorted([*ROOT.glob("*.py"), *(ROOT / "scripts").glob("*.py")])
INTERFACE = ROOT / "src"  # absent in the image, which carries only the built interface
# Polish letters, and frequent Polish words that have none.
POLISH = re.compile(r"[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ]|\b(nie|jest|albo|oraz|przez|dla|tylko|brak|gotowe|dalej|projekt\w*|"
                    r"zadani\w*|szkic\w*|mapy|wersj\w*|plik\w*|serwer\w*)\b", re.IGNORECASE)
# Python files whose texts are English and marked for translation. A file joins once it is translated;
# the values are the Polish strings it may still hold, e.g. letters it transliterates.
TRANSLATED = {
    "i18n.py": set(),
    "agent_hooks.py": set(),
    "agent_review.py": set(),
    "team.py": {"ł", "Ł"},  # IDs from names transliterate the Polish ł
    "transfer.py": set(),
    "scripts/tenetmap.py": set(),
    "agent_panel.py": {"płatn"},  # the local demo also understands a Polish request for its payment retry
    "agent_access.py": set(),
    "agent_usage.py": set(),
    "server.py": set(),
    "seed.py": set(),
    # The Polish names of the assumption collection, and Polish stop words for matching rules to a change.
    "store.py": {*store.ASSUMPTION_COLLECTION_NAMES[3:], store.CHECK_STOPWORDS_TEXT},
    # The tool description that names the assumption collection in both languages.
    "mcp_transport.py": {tool["description"] for tool in mcp_transport.TOOLS if "Założenia" in tool["description"]},
    # The mirror writes on GitHub in the language of its settings, so it keeps its own Polish texts.
    "github_sync.py": {text for text in github_sync.TEXTS["pl"].values() if POLISH.search(text)},
    "scripts/mcp_headers.py": set(),
    # Developer tools: English only, not translated.
    "scripts/mcp_client.py": set(),
    "scripts/large_map.py": set(),
}
JS_CALL = re.compile(r"(?<![\w$.])(tn|t)\(\s*")
JS_STRING = re.compile(r"""(['"])((?:\\.|(?!\1)[^\\\n])*)\1\s*""")


def js_string(quote, body):
    """The value of the body of a JavaScript string literal that uses only JSON's escapes and \\'."""
    body = re.sub(r"\\(.)|\"", lambda match: '\\"' if match[0] == '"' else "'" if match[1] == "'" else match[0], body)
    return json.loads(f'"{body}"')


def python_texts():
    """{text: plural?} for every marked text in the Python code, and the calls whose text is not a literal."""
    texts, problems = {}, []
    for path in PYTHON:
        name = path.relative_to(ROOT).as_posix()
        for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"), name)):
            if not (isinstance(node, ast.Call) and isinstance(node.func, ast.Name)
                    and node.func.id in {"_", "_n", "N_"}):
                continue
            count = 2 if node.func.id == "_n" else 1
            args = node.args[:count]
            if len(args) == count and all(isinstance(a, ast.Constant) and isinstance(a.value, str) for a in args):
                texts[args[0].value] = node.func.id == "_n"
            elif not (node.func.id == "_" and args and isinstance(args[0], ast.Name)):  # _(CONSTANT) from N_()
                problems.append(f"{name}:{node.lineno} {node.func.id}() needs a string literal")
    return texts, problems


def interface_texts():
    """{text: plural?} for every t() and tn() in the interface, and the calls whose text is not a literal."""
    texts, problems = {}, []
    if not INTERFACE.is_dir():
        return texts, problems
    for path in sorted(INTERFACE.rglob("*")):
        if path.suffix not in {".js", ".mjs", ".jsx"} or path.name == "i18n.mjs":
            continue
        source = path.read_text(encoding="utf-8")
        for call in JS_CALL.finditer(source):
            plural, position, values = call[1] == "tn", call.end(), []
            for _index in range(2 if plural else 1):
                literal = JS_STRING.match(source, position)
                if not literal:
                    break
                values.append(js_string(*literal.groups()))
                position = literal.end()
                if source.startswith(",", position):
                    position = re.compile(r",\s*").match(source, position).end()
            if len(values) == (2 if plural else 1):
                texts[values[0]] = plural
            else:
                line = source.count("\n", 0, call.start()) + 1
                problems.append(f"{path.relative_to(ROOT).as_posix()}:{line} {call[1]}() needs a string literal")
    return texts, problems


def placeholders(text):
    return set(i18n.PLACEHOLDER.findall(text))


class MechanismTest(unittest.TestCase):
    def setUp(self):
        catalog = {
            "Project {project} already exists.": "Projekt {project} już istnieje.",
            "{count} draft waits.": {"one": "{count} szkic czeka.", "few": "{count} szkice czekają.",
                                     "many": "{count} szkiców czeka."},
        }
        patcher = patch.dict(i18n.CATALOGS, {"pl": catalog})
        patcher.start()
        self.addCleanup(patcher.stop)
        self.addCleanup(i18n.use, i18n.DEFAULT)

    def test_english_is_the_default_and_fills_placeholders(self):
        self.assertEqual(i18n.current(), "en")
        self.assertEqual(i18n._("Project {project} already exists.", project="orders"),
                         "Project orders already exists.")
        self.assertEqual(i18n._n("{count} draft waits.", "{count} drafts wait.", 1), "1 draft waits.")
        self.assertEqual(i18n._n("{count} draft waits.", "{count} drafts wait.", 2), "2 drafts wait.")
        self.assertEqual(i18n._("Keeps {unknown} and {project}.", project="x"), "Keeps {unknown} and x.")
        # The helpers' own parameters are positional, so a placeholder may share their names.
        self.assertEqual(i18n._("Rationale: {text}", text="x"), "Rationale: x")
        self.assertEqual(i18n._n("{one} of {count}", "{one} of {count}", 2, one="a"), "a of 2")

    def test_polish_uses_the_catalog_and_its_plural_forms(self):
        i18n.use("pl")
        self.assertEqual(i18n._("Project {project} already exists.", project="orders"), "Projekt orders już istnieje.")
        forms = [i18n._n("{count} draft waits.", "{count} drafts wait.", count) for count in (1, 3, 5, 22, 112)]
        self.assertEqual(forms, ["1 szkic czeka.", "3 szkice czekają.", "5 szkiców czeka.", "22 szkice czekają.",
                                 "112 szkiców czeka."])
        self.assertEqual(i18n._("Not in the catalog."), "Not in the catalog.")
        i18n.use("xx")
        self.assertEqual(i18n.current(), "en")

    def test_plural_categories_follow_cldr(self):
        # The same table as tests/i18n.test.mjs.
        polish = {0: "many", 1: "one", 2: "few", 4: "few", 5: "many", 11: "many", 12: "many", 14: "many",
                  21: "many", 22: "few", 104: "few", 112: "many", 1000: "many"}
        self.assertEqual({count: i18n.plural_form("pl", count) for count in polish}, polish)
        self.assertEqual([i18n.plural_form("en", count) for count in (0, 1, 2)], ["other", "one", "other"])

    def test_request_language(self):
        self.assertEqual(i18n.negotiate("pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7"), "pl")
        self.assertEqual(i18n.negotiate("de-DE, en;q=0.5, pl;q=0.8"), "pl")
        self.assertEqual(i18n.negotiate("pl;q=0, EN"), "en")
        self.assertEqual(i18n.negotiate("pl;q=abc"), None)
        self.assertIsNone(i18n.negotiate("*"))
        self.assertIsNone(i18n.negotiate(None))
        self.assertEqual(i18n.language_of({"Accept-Language": "pl-PL"}), "pl")
        self.assertEqual(i18n.language_of({"Accept-Language": "pl", "Cookie": f"a=b; {i18n.COOKIE}=en"}), "en")
        self.assertEqual(i18n.language_of({"Accept-Language": "pl", "Cookie": f"{i18n.COOKIE}=xx"}), "pl")
        self.assertEqual(i18n.language_of({}), "en")


class CatalogTest(unittest.TestCase):
    def test_catalog_translates_exactly_the_marked_texts(self):
        catalog = json.loads(CATALOG.read_text(encoding="utf-8"))
        python, problems = python_texts()
        interface, interface_problems = interface_texts()
        self.assertEqual(problems + interface_problems, [])
        used = {**python, **interface}
        for text in python.keys() & interface.keys():
            self.assertEqual(python[text], interface[text], f"{text!r} is plural in one place only")
        self.assertEqual(sorted(used.keys() - catalog.keys()), [], "texts without a Polish translation")
        if INTERFACE.is_dir():
            self.assertEqual(sorted(catalog.keys() - used.keys()), [], "translations nobody uses")
        for text, plural in used.items():
            translation = catalog.get(text)
            with self.subTest(text=text):
                if plural:
                    self.assertIsInstance(translation, dict)
                    self.assertEqual(set(translation), set(i18n.PLURAL_FORMS["pl"]))
                    for form, value in translation.items():
                        expected = placeholders(text) - ({"count"} if form == "one" else set())
                        self.assertLessEqual(expected, placeholders(value), form)
                        self.assertLessEqual(placeholders(value), placeholders(text) | {"count"}, form)
                else:
                    self.assertIsInstance(translation, str)
                    self.assertEqual(placeholders(translation), placeholders(text))
                    self.assertTrue(translation.strip())

    def test_catalog_file_is_sorted(self):
        # One layout for everybody who adds texts, so parallel changes merge line by line.
        text = CATALOG.read_text(encoding="utf-8")
        expected = json.dumps(json.loads(text), ensure_ascii=False, indent=2, sort_keys=True) + "\n"
        self.assertTrue(text == expected, "format locales/pl.json with: python3 -c \"import json,pathlib; "
                        "p=pathlib.Path('locales/pl.json'); p.write_text(json.dumps(json.loads(p.read_text()), "
                        "ensure_ascii=False, indent=2, sort_keys=True) + chr(10))\"")

    def test_translated_files_hold_only_english_text(self):
        for name, allowed in TRANSLATED.items():
            tree = ast.parse((ROOT / name).read_text(encoding="utf-8"), name)
            polish = {node.value for node in ast.walk(tree)
                      if isinstance(node, ast.Constant) and isinstance(node.value, str) and POLISH.search(node.value)}
            self.assertEqual(polish, allowed, name)
            # A module with _() must not use _ as a throwaway name, which would hide the function.
            if not any(isinstance(node, ast.ImportFrom) and node.module == "i18n"
                       and any(alias.name == "_" for alias in node.names) for node in ast.walk(tree)):
                continue
            hidden = [node.lineno for node in ast.walk(tree)
                      if isinstance(node, ast.Name) and node.id == "_" and isinstance(node.ctx, ast.Store)]
            self.assertEqual(hidden, [], name)

    def test_styles_hold_no_texts(self):
        # A text in a CSS content property escapes the catalog, as the badge of a superseded assumption once did.
        # The interface passes its translated text in an attribute instead: content: attr(data-rule-label).
        if not INTERFACE.is_dir():
            self.skipTest("the image carries only the built interface")
        texts = []
        for path in sorted([*INTERFACE.rglob("*.css"), *(ROOT / "web").glob("*.css")]):
            for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                for value in re.findall(r"(?<![\w-])content:\s*([^;}]*)", line):
                    strings = [a or b for a, b in re.findall(r"'([^']*)'|\"([^\"]*)\"", value)]
                    # A CSS escape such as '\25B8' is a symbol, not a text.
                    if any(re.search(r"[^\W\d_]", re.sub(r"\\[0-9a-fA-F]{1,6} ?", "", text)) for text in strings):
                        texts.append(f"{path.relative_to(ROOT).as_posix()}:{number} {value.strip()}")
        self.assertEqual(texts, [])

    def test_extraction_reads_both_languages_of_calls(self):
        source = "t('It\\'s {name}'); tn(\n  \"{count} \\\"x\\\"\", '{count} xs', n); t(label); split('a');"
        with patch.object(Path, "is_dir", return_value=True), \
                patch.object(Path, "rglob", return_value=[Path("src/x.jsx")]), \
                patch.object(Path, "read_text", return_value=source), \
                patch.object(Path, "relative_to", return_value=Path("src/x.jsx")):
            texts, problems = interface_texts()
        self.assertEqual(texts, {"It's {name}": False, '{count} "x"': True})
        self.assertEqual(problems, ["src/x.jsx:2 t() needs a string literal"])


class ServerTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        for patcher in (patch.dict(os.environ, {"MAP_DB": str(root / "map.sqlite3")}),
                        patch.object(server, "STATE", root / "state")):
            patcher.start()
            self.addCleanup(patcher.stop)
        server.init()
        httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(httpd.server_close)
        self.url = httpd.origin = f"http://127.0.0.1:{httpd.server_port}"
        thread = threading.Thread(target=httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(httpd.shutdown)

    def get(self, path):
        try:
            with build_opener(ProxyHandler({})).open(Request(self.url + path), timeout=30) as response:
                return response.status, json.loads(response.read())
        except HTTPError as error:
            return error.code, json.loads(error.read())

    def post(self, path, body, headers=None):
        request = Request(self.url + path, json.dumps(body).encode(), method="POST")
        for key, value in {"Origin": self.url, "Content-Type": "application/json", **(headers or {})}.items():
            request.add_header(key, value)
        try:
            with build_opener(ProxyHandler({})).open(request, timeout=30) as response:
                return response.status, json.loads(response.read())
        except HTTPError as error:
            return error.code, json.loads(error.read())

    def test_errors_come_in_the_language_of_the_request(self):
        body = {"action": "add", "kind": "human", "name": " "}
        english, polish = "A member name needs 1 to 60 characters.", "Nazwa uczestnika wymaga od 1 do 60 znaków."
        self.assertEqual(self.post("/api/members", body), (400, {"error": english}))
        self.assertEqual(self.post("/api/members", body, {"Accept-Language": "pl-PL,pl;q=0.9"}),
                         (400, {"error": polish}))
        # The language switch of the interface wins over the browser's languages.
        self.assertEqual(self.post("/api/members", body, {"Accept-Language": "pl", "Cookie": f"{i18n.COOKIE}=en"}),
                         (400, {"error": english}))
        self.assertEqual(self.post("/api/members", body, {"Cookie": f"{i18n.COOKIE}=pl"}), (400, {"error": polish}))
        self.assertEqual(self.post("/api/members", body), (400, {"error": english}))

    def test_catalog_for_the_cli(self):
        self.assertEqual(self.get("/locales/pl.json"), (200, i18n.CATALOGS["pl"]))
        self.assertEqual(self.get("/locales/xx.json")[0], 404)


if __name__ == "__main__":
    unittest.main()
