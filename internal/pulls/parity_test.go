package pulls

// The parity test runs one script with github_pulls.py and with this package, each against its own new stand-in for
// GitHub (testdata/fake_server.py, built on tests/github_fake.py), and compares the answers, the stored copy and
// every request sent to GitHub (see paritytest).

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

var fakeURL string

func control(op string, args py.Dict) (any, error) {
	q := ojson.NewObject().Set("op", op).Set("args", args)
	resp, err := http.Get(fakeURL + "/_control?q=" + url.QueryEscape(ojson.DumpsCompact(q)))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	v, err := ojson.LoadsPy(raw)
	if err != nil {
		return nil, err
	}
	return v.(py.Dict).Value("ok"), nil
}

// steady is the stored copy without the times this machine's clock wrote.
func steady(v any) any {
	switch x := v.(type) {
	case py.Dict:
		out := ojson.NewObject()
		for _, k := range x.Keys() {
			switch k {
			case "next_at", "checked_at", "since", "at":
			default:
				out.Set(k, steady(x.Value(k)))
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = steady(y)
		}
		return out
	}
	return v
}

func storedCopy(ctx context.Context, projectID string) (any, error) {
	var states *ojson.Object
	var cached *cache
	err := store.Quiet(ctx, false, func(tx *store.Tx) error {
		var err error
		if states, err = readStates(tx, projectID); err != nil {
			return err
		}
		cached, err = readCache(tx, projectID, "")
		return err
	})
	if err != nil {
		return nil, err
	}
	pulls := []any{}
	for _, k := range cached.keys {
		pulls = append(pulls, []any{k.repo, k.number, steady(cached.m[k])})
	}
	return py.NewDict("states", steady(states), "pulls", pulls), nil
}

func call(ctx context.Context, fn string, a py.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	switch fn {
	case "fakectl.control":
		args := ojson.NewObject()
		for _, k := range a.Keys() {
			if k != "op" {
				args.Set(k, a.Value(k))
			}
		}
		return control(py.Str(arg("op")), args)
	case "fakectl.summary":
		data, err := store.MapData(ctx, project)
		if err != nil {
			return nil, err
		}
		return Summary(ctx, project, store.List(data, "tasks"))
	case "fakectl.task_pulls":
		data, err := store.MapData(ctx, project)
		if err != nil {
			return nil, err
		}
		task, err := store.Task(ctx, data, arg("task_id"))
		if err != nil {
			return nil, err
		}
		return TaskPulls(ctx, project, task)
	case "fakectl.copy":
		return storedCopy(ctx, project)
	case "github_pulls.sync_project":
		n, err := SyncProject(ctx, project, py.Truthy(arg("force")))
		return int64(n), err
	case "github_pulls.view":
		return View(ctx, project)
	case "github_pulls.set_token":
		return SetToken(ctx, project, arg("token"))
	case "github_pulls.look":
		return nil, Look(ctx, project, py.Truthy(arg("retry_denied")))
	case "github_pulls.refresh":
		return Refresh(ctx, project)
	case "github_pulls.configure":
		data, _ := arg("data").(py.Dict)
		return Configure(ctx, project, data)
	case "github_pulls.forget":
		return nil, Forget(ctx, project)
	case "project_settings.save":
		data, _ := arg("data").(py.Dict)
		return settings.Save(ctx, arg("project_id"), data)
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
	case "team.link_pull":
		return team.LinkPull(ctx, project, arg("task_id"), arg("actor"), arg("pull_request"))
	case "store.claim_task":
		return store.ClaimTask(ctx, project, arg("task_id"), arg("actor"))
	case "store.record_result":
		return store.RecordResult(ctx, project, arg("task_id"), arg("actor"), arg("result"), arg("request_id"),
			arg("rules_revision"), arg("code"))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

// startFake starts a new stand-in for GitHub for one side of the test.
func startFake(t *testing.T) []string {
	root := paritytest.Root(t)
	cmd := exec.Command(paritytest.Python(t), "testdata/fake_server.py", root)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	fakeURL = line[:len(line)-1]
	return []string{"TENETMAP_GITHUB_API=" + fakeURL, "no_proxy=127.0.0.1", "NO_PROXY=127.0.0.1"}
}

// now are the times of this machine's clock in what people see: when a look ran, a token was saved, a pause ends.
var nowTimes = regexp.MustCompile(`"(synced_at|saved_at|paused_until)": "\d{4}-[^"]*"`)

func TestPullsParity(t *testing.T) {
	defer store.Close()
	paritytest.RunWith(t, "testdata/run_pulls.py", "testdata/steps.json", call, paritytest.Options{
		Setup:     startFake,
		Normalize: func(s string) string { return nowTimes.ReplaceAllString(s, `"$1": "NOW"`) },
	})
}
