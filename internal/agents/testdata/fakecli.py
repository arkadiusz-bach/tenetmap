"""A stand-in for the claude and codex programs: fakecli.py NAME ARGS...

It follows the rules in $FAKE_CLI_DIR/NAME.json: a list of {"match": [argument prefix], "lines": [[delay, text]...],
"stderr", "code", "sleep", "write_o"}; the first rule whose match starts the arguments applies. It saves the
arguments and the input of each call in NAME.calls.json.
"""
import json
import os
import sys
import time

name, args = sys.argv[1], sys.argv[2:]
folder = os.environ["FAKE_CLI_DIR"]
rules_file = os.path.join(folder, name + ".json")
rules = json.load(open(rules_file)) if os.path.exists(rules_file) else []
rule = next((r for r in rules if args[:len(r["match"])] == r["match"]), None)
stdin = "" if sys.stdin is None or sys.stdin.isatty() else sys.stdin.read()
calls_file = os.path.join(folder, name + ".calls.json")
calls = json.load(open(calls_file)) if os.path.exists(calls_file) else []
calls.append({"args": args, "stdin": stdin, "cwd": os.getcwd(), "token": os.environ.get("TENETMAP_PANEL_TOKEN"),
              "no_color": os.environ.get("NO_COLOR")})
with open(calls_file, "w") as f:
    json.dump(calls, f)
if rule is None:
    sys.stderr.write("fakecli: no rule\n")
    sys.exit(2)
if rule.get("write_o") is not None:
    with open(args[args.index("-o") + 1], "w") as f:
        f.write(rule["write_o"])
for delay, text in rule.get("lines", []):
    time.sleep(delay)
    sys.stdout.write(text)
    sys.stdout.flush()
if rule.get("stderr"):
    sys.stderr.write(rule["stderr"])
time.sleep(rule.get("sleep", 0))
sys.exit(rule.get("code", 0))
