#!/usr/bin/env python3
"""Send over MCP a draft of a three-level map with 1000 nodes and 899 arrows."""
import argparse
import os
from pathlib import Path
import sys
from uuid import uuid4

if __package__:
    from .mcp_client import Client
else:
    from mcp_client import Client


def operations():
    """Node positions are relative to their group. The IDs stay the same between runs."""
    ops = []

    def node(key, label, kind, x, y, parent=None):
        values = dict(label=label, type=kind, x=x, y=y, parent=parent)
        ops.append(dict(op="add", kind="node", id=key, values=values))

    previous = None
    for area in range(10):
        area_id = f"area-{area + 1:02}"
        node(area_id, f"Area {area + 1:02}", "group", area % 5 * 4200, area // 5 * 1900)
        for flow in range(9):
            flow_id = f"{area_id}-flow-{flow + 1:02}"
            node(flow_id, f"Process {area + 1:02}.{flow + 1:02}", "group",
                 32 + flow % 3 * 1370, 60 + flow // 3 * 570, area_id)
            for step in range(10):
                number = area * 90 + flow * 10 + step + 1
                item_id = f"step-{number:03}"
                column = step if step < 5 else 9 - step
                kind = "start" if number == 1 else "end" if number == 900 else "action"
                node(item_id, f"Step {number:03}", kind, 26 + column * 250, 50 + step // 5 * 145, flow_id)
                if previous:
                    values = dict(source=previous, target=item_id, label="")
                    ops.append(dict(op="add", kind="edge", id=f"next-{number:03}", values=values))
                previous = item_id
    return ops


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=os.environ.get("MAP_URL", "http://127.0.0.1:8765/mcp"))
    default_dir = Path(__file__).resolve().parents[1] / ".local"
    default_token = Path(os.environ.get("MAP_STATE_DIR", default_dir)) / "agent.token"
    parser.add_argument("--token-file", type=Path, help=f"agent token file (default: {default_token})")
    args = parser.parse_args()
    token = None if args.token_file else os.environ.get("MAP_AGENT_TOKEN")
    client = Client(args.url, token or (args.token_file or default_token).read_text().strip())
    client.initialize()
    suffix = uuid4().hex[:8]
    proposal = client.call("propose_map_change", {
        "project_id": "large-map-" + suffix, "project_name": f"Map of 1000 nodes · {suffix}",
        "base_revision": 0, "reason": "Test collapsing, search and deep links on a map of 1000 nodes.",
        "operations": operations(),
    })
    print(f"Draft of the test map · {proposal['project_id']} · version {proposal['version']}")
    print(proposal["review_url"])


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError) as error:
        sys.exit(f"Generator error: {error}")
