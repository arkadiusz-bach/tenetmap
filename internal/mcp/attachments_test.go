package mcp

// An agent reads and adds attachments over MCP (TEN-132): a picture comes back as an image it can look at, a file it
// adds answers the Markdown for its comment, and a connection never reaches the files of another project.

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

var screenshot = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR-test-picture")

func TestAnAgentAddsAScreenshotAndLooksAtIt(t *testing.T) {
	ctx := openDemo(t)
	t.Setenv("MAP_ATTACHMENTS_DIR", filepath.Join(t.TempDir(), "files"))
	attachments.Configure(t.TempDir())
	added := answer(t, ctx, "Codex", "add_attachment", "task_id", "t-retry", "name", "after.png",
		"data", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(screenshot))
	id := jsonval.Str(added.Value("id"))
	markdown := jsonval.Str(added.Value("markdown"))
	if added.Value("author") != "Codex" || markdown != "![after.png](/api/attachments/"+id+")" {
		t.Fatalf("add_attachment: %v", added)
	}
	answer(t, ctx, "Codex", "comment_task", "task_id", "t-retry", "comment", "The board after the fix:\n\n"+markdown)
	listed := answer(t, ctx, "Codex", "list_attachments", "task_id", "t-retry")
	if items := listed.Value("items").([]any); len(items) != 1 || items[0].(jsonval.Dict).Value("id") != id {
		t.Fatalf("list_attachments: %v", listed)
	}
	if got := answer(t, ctx, "Codex", "get_task", "task_id", "t-retry").Value("attachments").([]any); len(got) != 1 {
		t.Fatalf("get_task lists %d attachments", len(got))
	}
	_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
		"params", jsonval.NewDict("name", "get_attachment", "arguments",
			jsonval.NewDict("project_id", "orders", "attachment_id", "/api/attachments/"+id))), "Codex", "http://x", "")
	if err != nil {
		t.Fatal(err)
	}
	content := body.Value("result").(jsonval.Dict).Value("content").([]any)
	if len(content) != 2 {
		t.Fatalf("get_attachment answers %d blocks", len(content))
	}
	image := content[1].(jsonval.Dict)
	if image.Value("type") != "image" || image.Value("mimeType") != "image/png" ||
		image.Value("data") != base64.StdEncoding.EncodeToString(screenshot) {
		t.Fatalf("the picture is not an image block: %v", image)
	}
}

func TestAnAgentReadsATextFileAsText(t *testing.T) {
	ctx := openDemo(t)
	attachments.Configure(t.TempDir())
	added := answer(t, ctx, "Codex", "add_attachment", "task_id", "t-retry", "name", "server.log",
		"data", base64.StdEncoding.EncodeToString([]byte("panic: boom\n")))
	text, failed := toolBlocks(t, ctx, "get_attachment", "attachment_id", added.Value("id"))
	if failed || len(text) != 2 || text[1] != "panic: boom\n" {
		t.Fatalf("a text file: %v %v", text, failed)
	}
}

func TestAConnectionNeverReadsTheAttachmentsOfAnotherProject(t *testing.T) {
	ctx := openDemo(t)
	attachments.Configure(t.TempDir())
	added, err := attachments.Add(ctx, attachments.New{ProjectID: "secret", TaskID: "t-1", Name: "a.png", Content: screenshot})
	if err != nil {
		t.Fatal(err)
	}
	text, failed := tool(t, ctx, "Codex", "get_attachment", "attachment_id", added.Value("id"))
	if !failed || !strings.Contains(text, "not found") {
		t.Fatalf("an attachment of another project was read through orders: %s", text)
	}
	if _, err := CallTool(ctx, "get_attachment", jsonval.NewDict("project_id", "secret", "attachment_id",
		added.Value("id")), "Codex", "http://x", "orders"); err == nil {
		t.Fatal("a connection of orders read an attachment of the project secret")
	}
}

func TestARefusedAttachmentSaysWhy(t *testing.T) {
	ctx := openDemo(t)
	attachments.Configure(t.TempDir())
	cases := map[string][]any{
		"not valid base64":                     {"task_id", "t-retry", "name", "a.png", "data", "%%%"},
		"This type of file cannot be attached": {"task_id", "t-retry", "name", "a.svg", "data", base64.StdEncoding.EncodeToString([]byte("<svg/>"))},
		"Task t-nope not found":                {"task_id", "t-nope", "name", "a.png", "data", base64.StdEncoding.EncodeToString(screenshot)},
	}
	for want, args := range cases {
		text, failed := tool(t, ctx, "Codex", "add_attachment", args...)
		if !failed || !strings.Contains(text, want) {
			t.Errorf("%s: %s", want, text)
		}
	}
}

// toolBlocks calls a tool and answers the texts of all its blocks.
func toolBlocks(t *testing.T, ctx context.Context, name string, pairs ...any) ([]string, bool) {
	t.Helper()
	arguments := jsonval.NewDict("project_id", "orders")
	for i := 0; i < len(pairs); i += 2 {
		arguments.Set(pairs[i].(string), pairs[i+1])
	}
	_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
		"params", jsonval.NewDict("name", name, "arguments", arguments)), "Codex", "http://x", "")
	if err != nil {
		t.Fatal(err)
	}
	result := body.Value("result").(jsonval.Dict)
	out := []string{}
	for _, b := range result.Value("content").([]any) {
		out = append(out, jsonval.Str(b.(jsonval.Dict).Value("text")))
	}
	return out, jsonval.Truthy(result.Value("isError"))
}

// TEN-156: a screenshot of the problem of a new task goes into its description at once (create_task), and screenshots
// of progress and results go into comments at any time (comment_task, record_result, AGENTS.md).
func TestAgentsAreToldToAttachScreenshots(t *testing.T) {
	for name, want := range map[string][]string{
		"create_task":   {"add_attachment", "description"},
		"comment_task":  {"add_attachment", "progress and results"},
		"record_result": {"add_attachment"},
	} {
		for _, w := range want {
			if !strings.Contains(jsonval.Str(byName[name].Value("description")), w) {
				t.Errorf("the description of %s does not say %q about screenshots", name, w)
			}
		}
	}
	for file, want := range map[string][]string{
		"AGENTS.md":    {"add_attachment", "belongs to its description", "progress and results go into comments"},
		"AGENTS.pl.md": {"add_attachment", "należy do jego opisu", "postępu i wyników dodawaj w komentarzach"},
	} {
		text, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(text), w) {
				t.Errorf("%s does not say %q about screenshots", file, w)
			}
		}
	}
}
