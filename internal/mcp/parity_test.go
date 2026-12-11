package mcp

// The parity test runs one script of MCP requests with this package and compares the answers with testdata/expected.txt, which mcp_transport.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	switch fn {
	case "mcp_transport.handle_http":
		headers := http.Header{}
		if h, ok := arg("headers").(jsonval.Dict); ok {
			for _, k := range h.Keys() {
				headers[k] = []string{jsonval.Str(h.Value(k))}
			}
		}
		scope, _ := arg("scope").(string)
		status, body, err := HandleHTTP(ctx, arg("message"), headers, jsonval.Str(arg("actor")), jsonval.Str(arg("base_url")), scope)
		if err != nil {
			return nil, err
		}
		var b any
		if body != nil {
			b = body
		}
		return []any{int64(status), b}, nil
	case "team.set_owner":
		return team.SetOwner(ctx, arg("name"))
	case "team.add_member":
		member, token, err := team.AddMember(ctx, arg("kind"), arg("name"), arg("guardian"), arg("environment"),
			arg("project_id"))
		var t any
		if token != "" {
			t = token
		}
		return []any{member, t}, err
	case "store.map_data":
		return store.MapData(ctx, jsonval.Str(arg("project_id")))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestMCPParity(t *testing.T) {
	defer store.Close()
	t.Setenv("TENETMAP_GITHUB_API", "http://127.0.0.1:9") // nothing reads GitHub here; a look only marks it due
	paritytest.Run(t, "testdata/steps.json", call)
}
