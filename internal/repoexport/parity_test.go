package repoexport

// The parity test runs one script with this package in a new directory for the files it writes and compares the
// answers with testdata/expected.txt, which repo_export.py recorded (see paritytest).

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

var testDirs []string

func testPath(name string) string { return filepath.Join(os.Getenv("EXPORT_TEST_DIR"), name) }

func listing(name string) []any {
	root := testPath(name)
	var files []string
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	// os.walk lists the files of a folder before its subfolders, folders sorted by path.
	sort.SliceStable(files, func(i, j int) bool {
		a, b := filepath.Dir(files[i]), filepath.Dir(files[j])
		if a != b {
			return a < b
		}
		return files[i] < files[j]
	})
	out := []any{}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		rel, _ := filepath.Rel(root, f)
		out = append(out, []any{rel, string(data)})
	}
	return out
}

func zipListing(contents *ojson.Object, prefix string) ([]any, error) {
	data, err := ZipBytes(contents, prefix)
	if err != nil {
		return nil, err
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		m := f.Modified
		date := []any{int64(m.Year()), int64(m.Month()), int64(m.Day()), int64(m.Hour()), int64(m.Minute()), int64(m.Second())}
		out = append(out, []any{f.Name, date, int64(f.Method), int64(f.ExternalAttrs >> 16), string(body)})
	}
	return out, nil
}

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	switch fn {
	case "repo_export.files":
		return Files(ctx, project)
	case "repo_export.document":
		return Document(ctx, project)
	case "repo_export.write":
		return Write(ctx, jsonval.Str(arg("directory")), arg("contents").(jsonval.Dict))
	case "repo_export.save_to_repository":
		return SaveToRepository(ctx, arg("project_id"), jsonval.Str(arg("own_checkout")))
	case "repo_export.preview_and_save":
		// The preview gives the fingerprint the save must bring back; a stale one stands for a map changed in between.
		preview, err := PreviewRepository(ctx, arg("project_id"), jsonval.Str(arg("own_checkout")))
		if err != nil {
			return nil, err
		}
		fingerprint := jsonval.Str(preview.Value("fingerprint"))
		if jsonval.Truthy(arg("stale")) {
			fingerprint = "0000000000000000"
		}
		return SaveToRepositoryAsPreviewed(ctx, arg("project_id"), jsonval.Str(arg("own_checkout")), fingerprint)
	case "fsctl.path":
		return testPath(jsonval.Str(arg("name"))), nil
	case "fsctl.put":
		target := testPath(jsonval.Str(arg("name")))
		os.MkdirAll(filepath.Dir(target), 0o777)
		return nil, os.WriteFile(target, []byte(jsonval.Str(arg("text"))), 0o666)
	case "fsctl.listing":
		return listing(jsonval.Str(arg("name"))), nil
	case "fsctl.zip_listing":
		prefix, _ := arg("prefix").(string)
		return zipListing(arg("contents").(jsonval.Dict), prefix)
	case "project_settings.save":
		data, _ := arg("data").(jsonval.Dict)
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
	case "team.add_task":
		values := ojson.NewObject()
		for _, k := range a.Keys() {
			switch k {
			case "project_id", "actor", "label", "anchors", "before":
			default:
				values.Set(k, a.Value(k))
			}
		}
		return team.AddTask(ctx, project, arg("actor"), arg("label"), arg("anchors"), arg("before"), values)
	case "team.add_comment":
		kind := arg("kind")
		if kind == nil {
			kind = "progress"
		}
		return team.AddComment(ctx, project, arg("task_id"), arg("actor"), arg("comment"), kind, arg("minutes"), arg("reply_to"))
	case "team.delete_comment":
		return team.DeleteComment(ctx, project, arg("task_id"), arg("comment_id"), arg("actor"))
	case "team.review_task":
		return team.ReviewTask(ctx, project, arg("task_id"), arg("actor"), arg("decision"), arg("feedback"), nil)
	case "team.move_task":
		return team.MoveTask(ctx, project, arg("task_id"), arg("actor"), arg("status"), nil, "", nil, nil)
	case "team.delete_task":
		return team.DeleteTask(ctx, project, arg("task_id"), arg("actor"), nil)
	case "team.ask_owner":
		return team.AskOwner(ctx, project, arg("actor"), arg("question"), arg("request_id"), team.Question{
			ElementID: arg("element_id"), TaskID: arg("task_id"), Options: arg("options"), Context: arg("context")})
	case "store.claim_task":
		return store.ClaimTask(ctx, project, arg("task_id"), arg("actor"))
	case "store.record_result":
		return store.RecordResult(ctx, project, arg("task_id"), arg("actor"), arg("result"), arg("request_id"),
			arg("rules_revision"), arg("code"))
	case "store.map_data":
		return store.MapData(ctx, project)
	case "store.propose":
		return store.Propose(ctx, arg("project_id"), arg("base_revision"), arg("operations"), arg("author"), arg("reason"),
			store.ProposeArgs{})
	case "store.propose_units":
		return store.ProposeUnits(ctx, jsonval.Str(arg("project_id")), arg("units"), arg("actor"), arg("reason"), nil, true)
	case "store.decide":
		return store.Decide(ctx, arg("id"), arg("version"), arg("action"), arg("reviewer"), arg("feedback"), true)
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

var clock = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d`)

func TestRepoExportParity(t *testing.T) {
	defer store.Close()
	paritytest.RunWith(t, "testdata/steps.json", call, paritytest.Options{
		Setup: func(t *testing.T) []string {
			dir := t.TempDir()
			testDirs = append(testDirs, dir)
			return []string{"EXPORT_TEST_DIR=" + dir, "TENETMAP_REPOS=" + filepath.Join(dir, "repos")}
		},
		Normalize: func(s string) string {
			for _, d := range testDirs {
				s = strings.ReplaceAll(s, d, "TMP")
			}
			return clock.ReplaceAllString(s, "DAY HH:MM") // the minute of the change, which moves between runs
		},
	})
}

func TestHeadingLevelsMoveUnderTheTitleAndKeepCode(t *testing.T) {
	in := "Lead.\n\n### Co obowiązuje\n\n#### Detail\n\n```sh\n### not a heading\n```\n#hashtag"
	want := "Lead.\n\n## Co obowiązuje\n\n### Detail\n\n```sh\n### not a heading\n```\n#hashtag"
	if got := headingLevels(in, 2); got != want {
		t.Fatalf("got %q", got)
	}
}
