package toml

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Documents must parse, or fail, as with Python's tomllib, and give the same strings for the keys the
// command line reads.
func TestMatchesTomllib(t *testing.T) {
	docs := []string{
		"", "# only a comment\n", "a = 1\nb = 'x'\n", "a = = 1\n", "[mcp_servers.tenetmap]\nurl = \"http://x/mcp\"\n",
		"[mcp_servers.\"tenetmap\"]\nurl = 'lit\\x'\nhttp_headers_helper = \"sh -c 'cat \\\"${XDG}\\\"'\"\n",
		"[a]\n[a]\n", "[a]\nb.c = 1\n[a.b]\n", "a.b = 1\n[a]\nc = 2\n", "[[x]]\ny = 1\n[[x]]\ny = 2\n[x.z]\nq = 1\n",
		"a = [1, 2,\n  3, # c\n]\n", "t = {x = 1, y = \"2\"}\n", "t = {x = 1}\n[t]\n", "d = 1979-05-27T07:32:00Z\n",
		"d = 1979-05-27 07:32:00.5+01:00\nl = 07:32:00\ndd = 1979-05-27\n", "f = 1.5e3\ng = -0.0\nh = inf\ni = nan\n",
		"x = 0x1F\no = 0o17\nb = 0b101\nu = 1_000\n", "bad = 01\n", "bad = 1__0\n", "bad = .5\n", "bad = 5.\n",
		"s = \"\"\"\nmulti\\\n   line\"\"\"\"\n", "s = '''\nraw\\n'''\n", "s = '''two'''''\n", "s = \"\\u00e9\\U0001F600\"\n",
		"s = \"bad\\q\"\n", "s = \"unterminated\n", "key with space = 1\n", "\"quoted key\" = 1\n", "a = 1 b = 2\n",
		"[x]\r\nurl = \"y\"\r\n", "a = true\nb = false\nc = truex\n", "arr = [ [1], ['a'], {x=1} ]\n", "[tbl]\n[tbl.sub]\n[tbl]\n",
		"model = \"o3\"\n\n[profiles.x]\nmodel = 'gpt' # comment\narr = [1, 2,\n  3]\n\n# Tenetmap: x\n[mcp_servers.tenetmap]\nurl = \"u\"\n",
	}
	input, _ := json.Marshal(docs)
	script := `
import json, sys, tomllib
out = []
for d in json.load(sys.stdin):
    try:
        v = tomllib.loads(d)
        e = (v.get("mcp_servers") or {}).get("tenetmap") if isinstance(v.get("mcp_servers"), dict) else None
        out.append({"ok": True, "url": (e or {}).get("url"), "helper": (e or {}).get("http_headers_helper"), "s": v.get("s")})
    except tomllib.TOMLDecodeError:
        out.append({"ok": False})
json.dump(out, sys.stdout)
`
	raw := recorded(t, "testdata/python.json", script, input)
	var want []struct {
		OK     bool    `json:"ok"`
		URL    *string `json:"url"`
		Helper *string `json:"helper"`
		S      any     `json:"s"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for i, d := range docs {
		doc, err := Parse(d)
		if (err == nil) != want[i].OK {
			t.Errorf("%q: parsed=%v (%v), tomllib parsed=%v", d, err == nil, err, want[i].OK)
			continue
		}
		if err != nil {
			continue
		}
		servers, _ := doc["mcp_servers"].(Table)
		entry, _ := servers["tenetmap"].(Table)
		str := func(v any) *string {
			if s, ok := v.(string); ok {
				return &s
			}
			return nil
		}
		eq := func(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
		if !eq(str(entry["url"]), want[i].URL) || !eq(str(entry["http_headers_helper"]), want[i].Helper) {
			t.Errorf("%q: entry %v", d, entry)
		}
		if ws, ok := want[i].S.(string); ok && doc["s"] != ws {
			t.Errorf("%q: s = %q, want %q", d, doc["s"], ws)
		}
	}
}

// recorded is what Python answered for the script, from file; PARITY_RECORD=1 runs python3 and saves it there.
func recorded(t *testing.T, file, script string, input []byte) []byte {
	t.Helper()
	if os.Getenv("PARITY_RECORD") == "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	cmd := exec.Command("python3", "-c", script)
	cmd.Stdin = strings.NewReader(string(input))
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}
