#!/usr/bin/env python3
"""End-to-end check of a running Tenetmap, for CI and for a release check by hand.

It needs a fresh server. Steps:
  mcp       the MCP client scenario (scripts/mcp_client.py demo and demo-work) in one protocol version
  transfer  tenetmap export, then tenetmap import of a copy, then the copy's map equals the original
  browser   an agent's draft approved by the owner in Chromium (needs: pip install playwright,
            python -m playwright install chromium)

Locally, against an image built from this repository:
  docker run -d --name tenetmap-check -p 127.0.0.1:8798:8798 IMAGE python server.py --host 0.0.0.0 --port 8798
  python3 tests/e2e_scenario.py --url http://127.0.0.1:8798 --token "$(docker exec tenetmap-check cat /data/agent.token)"
The server answers only requests addressed to its own port, so publish it under the same port number.
"""

import argparse
import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
from urllib.request import ProxyHandler, build_opener

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
import mcp_client  # noqa: E402
import tenetmap as cli  # noqa: E402

OPENER = build_opener(ProxyHandler({}))
CONDITION = "The operator gave the reason for the refusal."  # what mcp_client.demo adds to the arrow e-declined


def state(url, project):
    with OPENER.open(f"{url}/api/state?project={project}", timeout=30) as response:
        return json.load(response)


def check(condition, message):
    if not condition:
        raise SystemExit(f"Failed: {message}")


def run_mcp(url, token, protocol):
    client = mcp_client.Client(url + "/mcp", token, protocol)
    client.connect()
    with contextlib.redirect_stdout(io.StringIO()) as out:
        mcp_client.demo(client)
    check("Connected over MCP" in out.getvalue(), out.getvalue())
    work = mcp_client.demo_work(client, "orders", "t-retry")
    check(work["result"]["status"] == "review" and work["context_count"] > 0, f"demo-work: {work}")
    print(f"mcp {protocol}: a draft of a new map, a draft change of the map orders and the result of t-retry in review")


def run_transfer(url):
    with tempfile.TemporaryDirectory() as temp:
        file = Path(temp) / "orders.json"
        for argv in (["export", "--project", "orders", "--output", str(file)],
                     ["import", str(file), "--as", "orders-e2e"]):
            with contextlib.redirect_stdout(io.StringIO()):
                check(cli.main([*argv, "--server", url]) == 0, f"tenetmap {argv[0]}")
    original, copy = state(url, "orders")["project"], state(url, "orders-e2e")["project"]
    check((copy["nodes"], copy["edges"], copy["tasks"]) == (original["nodes"], original["edges"], original["tasks"]),
          "the imported copy differs from the map orders")
    print("transfer: tenetmap export and tenetmap import --as gave the same map")


def run_browser(url):
    from playwright.sync_api import sync_playwright

    before = state(url, "orders")
    draft = next((item for item in before["proposals"] if item["project_id"] == "orders" and item["status"] == "pending"
                  and item["author"] != before["me"]), None)
    check(draft is not None, "no agent draft to review (run the mcp step first)")
    label = f"Approve version {draft['version']}"
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            page = browser.new_page(viewport={"width": 1440, "height": 900}, locale="en-US")
            page.goto(f"{url}/?project=orders&proposal={draft['id']}")
            approve = page.get_by_role("button", name=label)
            approve.click(timeout=20_000)
            approve.wait_for(state="detached", timeout=20_000)
        finally:
            browser.close()
    after = state(url, "orders")
    edge = next(edge for edge in after["project"]["edges"] if edge["id"] == "e-declined")
    check(after["project"]["revision"] == before["project"]["revision"] + 1, "approving did not raise the revision")
    check(CONDITION in edge.get("condition", ""), "the approved change did not reach the map")
    revision = after["project"]["revision"]
    print(f"browser: the owner approved the agent's draft; the map orders is at revision {revision}")


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--url", required=True, help="server address, e.g. http://127.0.0.1:8765")
    parser.add_argument("--token", required=True, help="agent token (the file /data/agent.token in the container)")
    parser.add_argument("--protocol", default=mcp_client.MODERN, choices=[mcp_client.MODERN, mcp_client.LEGACY])
    parser.add_argument("--steps", default="mcp,transfer", help="mcp, transfer, browser (default: %(default)s)")
    args = parser.parse_args()
    url = args.url.rstrip("/")
    steps = args.steps.split(",")
    if "mcp" in steps:
        run_mcp(url, args.token.strip(), args.protocol)
    if "transfer" in steps:
        run_transfer(url)
    if "browser" in steps:
        run_browser(url)


if __name__ == "__main__":
    main()
