package agents

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The test binary is also the stand-in for the claude and codex programs: started with TENETMAP_FAKECLI=NAME, it
// follows the rules in $FAKE_CLI_DIR/NAME.json, a list of {"match": [argument prefix], "lines": [[delay, text]...],
// "stderr", "code", "sleep", "write_o"}; the first rule whose match starts the arguments applies. It saves the
// arguments and the input of each call in NAME.calls.json.
func TestMain(m *testing.M) {
	if name := os.Getenv("TENETMAP_FAKECLI"); name != "" {
		os.Exit(fakeCLI(name, os.Args[1:]))
	}
	os.Exit(m.Run())
}

type fakeRule struct {
	Match  []string `json:"match"`
	Lines  [][2]any `json:"lines"`
	Stderr string   `json:"stderr"`
	Code   int      `json:"code"`
	Sleep  float64  `json:"sleep"`
	WriteO *string  `json:"write_o"`
}

func terminal(f *os.File) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

func seconds(v any) time.Duration {
	f, _ := v.(float64)
	return time.Duration(f * float64(time.Second))
}

func fakeCLI(name string, args []string) int {
	folder := os.Getenv("FAKE_CLI_DIR")
	var rules []fakeRule
	if data, err := os.ReadFile(filepath.Join(folder, name+".json")); err == nil {
		if err := json.Unmarshal(data, &rules); err != nil {
			fmt.Fprintln(os.Stderr, "fakecli:", err)
			return 2
		}
	}
	var rule *fakeRule
	for i := range rules {
		if len(rules[i].Match) <= len(args) && slices.Equal(args[:len(rules[i].Match)], rules[i].Match) {
			rule = &rules[i]
			break
		}
	}
	stdin := ""
	if !terminal(os.Stdin) {
		data, _ := io.ReadAll(os.Stdin)
		stdin = string(data)
	}
	callsFile := filepath.Join(folder, name+".calls.json")
	calls := []any{}
	if data, err := os.ReadFile(callsFile); err == nil {
		if v, err := ojson.Loads(data); err == nil {
			calls, _ = v.([]any)
		}
	}
	cwd, _ := os.Getwd()
	optional := func(key string) any {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return nil
	}
	calls = append(calls, ojson.NewObject().Set("args", jsonval.Strings(args)).Set("stdin", stdin).Set("cwd", cwd).
		Set("token", optional("TENETMAP_PANEL_TOKEN")).Set("no_color", optional("NO_COLOR")))
	_ = os.WriteFile(callsFile, []byte(ojson.Dumps(calls, -1)), 0o644)
	if rule == nil {
		fmt.Fprint(os.Stderr, "fakecli: no rule\n")
		return 2
	}
	if rule.WriteO != nil {
		if i := slices.Index(args, "-o"); i >= 0 && i+1 < len(args) {
			_ = os.WriteFile(args[i+1], []byte(*rule.WriteO), 0o644)
		}
	}
	for _, line := range rule.Lines {
		time.Sleep(seconds(line[0]))
		text, _ := line[1].(string)
		os.Stdout.WriteString(text)
	}
	if rule.Stderr != "" {
		os.Stderr.WriteString(rule.Stderr)
	}
	time.Sleep(time.Duration(rule.Sleep * float64(time.Second)))
	return rule.Code
}
