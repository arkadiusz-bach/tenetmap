"""Write ../spec.json, the tool schemas and prompts of mcp_transport.py: python3 gen_spec.py > ../spec.json.

Run it from the repository root's internal/mcp/testdata after a change of the tools in Python; the parity test
fails while the two differ.
"""
import json
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", ".."))
import mcp_transport  # noqa: E402

print(json.dumps({"tools": mcp_transport.TOOLS, "prompts": mcp_transport.PROMPTS}, ensure_ascii=False, indent=1))
