// Command tenetmap connects a repository to a project map, checks it, and exports and imports projects.
//
//	tenetmap connect --project ID   Adds the session hooks and the MCP server for Claude Code and Codex
//	                                to this repository and creates their agent connections. Shows every
//	                                change first and writes only after you agree.
//	tenetmap doctor [--project ID]  Checks the server, the connections, the hooks and whether agents got
//	                                the binding rules at the start of their sessions.
//	tenetmap export --project ID    Saves the project with its drafts and history to a JSON file;
//	              [--md DIR]        with --md, readable Markdown and project.json for a repository.
//	tenetmap import FILE [--as ID]  Adds a project from such a file or directory, or a copy under another ID.
//	tenetmap logic [--task ID]      Generates the logic of the scenarios from the @logic annotations in the
//	              [--repo R --ref X] project's GitHub repositories (on the server) and sends it as a draft.
//	tenetmap task list|show|create|comment|update
//	                                Works with the project's tasks as the agent of this repository, with the token
//	                                of its connection, through the same MCP tools (task.go).
//
// Tokens never go into the repository. Each connection's header file lives in
// ${XDG_CONFIG_HOME:-~/.config}/tenetmap/headers/ with mode 0600, and the clients read it with a
// small command. The hooks only call the server, so the repository does not depend on where
// Tenetmap is installed.
//
// It replaced scripts/tenetmap.py and gives the same output, files and exit codes (testdata/expected.json).
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const description = "Tenetmap command line: connect a repository to a project, check the connection, export and import projects."

func defaultServer() string {
	if v := os.Getenv("TENETMAP_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:8765"
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	language = shellLanguage()
	loadCatalog(language)
	projectHelp := tr("the project's ID (in the app's address: ?project=ID)")
	serverHelp := tr("the Tenetmap address (default: %(default)s)")
	server := func() *option {
		return &option{name: "--server", dest: "server", def: defaultServer(), help: serverHelp}
	}
	commands := []*command{
		{name: "connect", help: tr("connect a repository to a project"), options: []*option{
			{name: "--project", dest: "project", required: true, help: projectHelp},
			server(),
			{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
			{name: "--clients", dest: "clients", def: "claude,codex", help: tr("claude, codex or both (the default)")},
			{name: "--yes", dest: "yes", flag: true, help: tr("save without asking")},
			{name: "--dry-run", dest: "dry_run", flag: true, help: tr("show the changes and save nothing")},
		}},
		{name: "doctor", help: tr("check the connection of a repository"), options: []*option{
			{name: "--project", dest: "project", help: projectHelp},
			server(),
			{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
		}},
		{name: "rules", help: tr("print the project's assumptions, as agents get them (read only)"), options: []*option{
			{name: "--project", dest: "project", help: projectHelp},
			server(),
			{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
			{name: "--ids", dest: "ids", metavar: "ID,ID", help: tr("the whole text of these assumptions or groups")},
			{name: "--query", short: "-q", dest: "q", help: tr("search in the names and texts of the assumptions")},
			{name: "--since", dest: "since", metavar: "REVISION", help: tr("only what changed after this revision of the project")},
			{name: "--full", dest: "full", flag: true, help: tr("the whole text of everything chosen")},
		}, positional: &option{dest: "ID", many: true, help: tr("the whole text of these assumptions or groups (as --ids)")}},
		{name: "export", help: tr("save a project with its drafts and history to a JSON file"), options: []*option{
			{name: "--project", dest: "project", required: true, help: projectHelp},
			server(),
			{name: "--output", short: "-o", dest: "output", help: tr("the output file (default: ID-rREVISION.json; '-' prints it)")},
			{name: "--force", dest: "force", flag: true, help: tr("overwrite an existing file")},
			{name: "--md", dest: "md", metavar: "DIR", help: tr("write readable Markdown and project.json to a directory, e.g. " +
				"docs/export (keep it out of git), instead of one JSON file")},
		}},
		{name: "import", help: tr("add a project from a file saved by tenetmap export"), options: []*option{
			{name: "--as", dest: "as_id", metavar: "ID", help: tr("import a copy under another project ID")},
			{name: "--name", dest: "name", help: tr("a new name for the imported project")},
			server(),
			{name: "--dry-run", dest: "dry_run", flag: true, help: tr("check the file and save nothing")},
		}, positional: &option{dest: "file", help: tr("a JSON file from tenetmap export, or a directory or zip from tenetmap export " +
			"--md or the Export button")}},
		{name: "logic", help: tr("generate the logic of the scenarios from the @logic annotations in the project's repositories"),
			options: []*option{
				{name: "--project", dest: "project", help: projectHelp},
				server(),
				{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
				{name: "--task", dest: "task_id", metavar: "ID", help: tr("the task whose branch is read (main elsewhere)")},
				{name: "--repo", dest: "repo", metavar: "OWNER/NAME", help: tr("without --task: the repository read at --ref")},
				{name: "--ref", dest: "ref", metavar: "REF", help: tr("the branch, tag or commit of --repo (default: main)")},
				{name: "--include", dest: "include", metavar: "DIR,DIR", help: tr("the folders of the repositories to read")},
				{name: "--check", dest: "check", flag: true, help: tr("only check the annotations; no draft")},
				{name: "--dry-run", dest: "dry_run", flag: true, help: tr("generate and compare, save nothing")},
				{name: "--json", dest: "json", flag: true, help: tr("print the whole answer as JSON")},
			}},
		{name: "register", help: tr("register an agent with an API key or registration token"), options: []*option{
			{name: "--project", dest: "project", required: true, help: projectHelp},
			server(),
			{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
			{name: "--clients", dest: "clients", def: "claude,codex", help: tr("claude, codex or both (the default)")},
			{name: "--token", dest: "token", help: tr("agent registration token issued by an administrator")},
			{name: "--api-key", dest: "api_key", help: tr("existing agent API key (or set TENETMAP_API_KEY)")},
			{name: "--name", dest: "name", help: tr("name for the registered agent")},
			{name: "--yes", dest: "yes", flag: true, help: tr("save without asking")},
		}},
	}
	commands = append(commands, &command{name: "task", help: tr("work with the project's tasks as this repository's agent: list, show, create, comment, update")})
	commands = append(commands, taskCommands(projectHelp, server)...)
	// tenetmap task list is the command "task list" of the parser.
	if len(argv) > 0 && argv[0] == "task" {
		if len(argv) == 1 || strings.HasPrefix(argv[1], "-") {
			usage := "usage: tenetmap task {list,show,create,comment,update} ..."
			if len(argv) > 1 && (argv[1] == "-h" || argv[1] == "--help") {
				fmt.Println(usage)
				fmt.Println()
				for _, c := range commands {
					if c.hidden {
						fmt.Printf("    %-10s %s\n", strings.TrimPrefix(c.name, "task "), c.help)
					}
				}
				return 0
			}
			fmt.Fprintln(os.Stderr, usage)
			return 2
		}
		argv = append([]string{"task " + argv[1]}, argv[2:]...)
	}
	a := parseArgs(commands, argv, description)
	actions := map[string]func(*args) (int, error){
		"connect": connect, "doctor": doctor, "rules": rules, "export": export, "import": importFile, "register": registerAgent,
		"logic": logic, "task list": taskList, "task show": taskShow, "task create": taskCreate,
		"task comment": taskComment, "task update": taskUpdate,
	}
	code, err := actions[a.command](a)
	if err != nil {
		var failure *Failure
		var conn *connError
		switch {
		case errors.As(err, &failure):
			fmt.Fprintf(os.Stderr, "tenetmap %s: %s\n", a.command, failure.msg)
		case errors.As(err, &conn):
			fmt.Fprintln(os.Stderr, tr("tenetmap {command}: the connection to {server} failed: {error}",
				P{"command": a.command, "server": a.get("server"), "error": conn.err}))
		default:
			fmt.Fprintf(os.Stderr, "tenetmap %s: %s\n", a.command, err)
		}
		return 2
	}
	return code
}

// taskCommands are tenetmap task list, show, create, comment and update: the agent's work with tasks without MCP.
// None of them accepts a result, closes, cancels or deletes a task; those stay a person's (z-zadanie-odbior).
func taskCommands(projectHelp string, server func() *option) []*command {
	common := func(extra []*option) []*option {
		return append([]*option{
			{name: "--project", dest: "project", help: projectHelp},
			server(),
			{name: "--dir", dest: "dir", def: ".", help: tr("the repository directory (default: the current one)")},
			{name: "--client", dest: "client", metavar: "CLIENT", help: tr("whose connection token: claude or codex (default: the first one saved)")},
			{name: "--json", dest: "json", flag: true, help: tr("print the answer of the server as JSON, as MCP gives it")},
		}, extra...)
	}
	taskID := &option{dest: "ID", help: tr("the task's ID")}
	textHelp := tr("'-' reads it from the standard input")
	code := []*option{
		{name: "--repo", dest: "repo", metavar: "OWNER/NAME", help: tr("the repository of the task's branch")},
		{name: "--branch", dest: "branch", help: tr("the task's branch")},
		{name: "--no-code", dest: "no_code", flag: true, help: tr("the task changes no code")},
	}
	return []*command{
		{name: "task list", hidden: true, help: tr("list the project's tasks"), options: common([]*option{
			{name: "--status", dest: "status", help: tr("only tasks with this status, e.g. todo or in_progress")},
			{name: "--owner", dest: "owner", help: tr("only tasks of this assignee")},
			{name: "--mine", dest: "mine", flag: true, help: tr("only the tasks of this agent")},
		})},
		{name: "task show", hidden: true, help: tr("show a task with its description and comments"), options: common(nil), positional: taskID},
		{name: "task create", hidden: true, help: tr("create a task (pinned to elements of the project)"), options: common(append([]*option{
			{name: "--label", dest: "label", required: true, help: tr("the task's name")},
			{name: "--anchors", dest: "anchors", metavar: "ID,ID", help: tr("the elements of the project it is pinned to, e.g. unit:f-cli-connect")},
			{name: "--parent", dest: "parent", metavar: "ID", help: tr("the parent task (a subtask without anchors takes its anchors)")},
			{name: "--description", dest: "description", help: tr("Goal, Scope and Acceptance criterion; ") + textHelp},
			{name: "--criteria", dest: "criteria", help: tr("the acceptance criterion; ") + textHelp},
			{name: "--priority", dest: "priority", help: tr("urgent, high, medium or low")},
			{name: "--labels", dest: "labels", metavar: "A,B", help: tr("the task's labels")},
			{name: "--depends", dest: "depends", metavar: "ID,ID", help: tr("the tasks it waits for")},
			{name: "--status", dest: "status", help: tr("the starting status, if the project allows it")},
			{name: "--id", dest: "id", help: tr("the task's ID (default: given by the server)")},
		}, code...))},
		{name: "task comment", hidden: true, help: tr("add a comment to a task: progress, a decision or a result"), options: common([]*option{
			{name: "--text", dest: "text", help: tr("the comment, instead of TEXT; ") + textHelp},
			{name: "--kind", dest: "kind", help: tr("progress (the default), finding, decision or summary")},
			{name: "--reply-to", dest: "reply_to", metavar: "COMMENT", help: tr("the ID of the comment it answers")},
			{name: "--minutes", dest: "minutes", help: tr("the minutes of work it took")},
		}), positional: taskID, second: &option{dest: "TEXT", help: tr("the comment; ") + textHelp}},
		{name: "task update", hidden: true, help: tr("claim a task, change its status or note, or submit its result for review"),
			options: common(append([]*option{
				{name: "--claim", dest: "claim", flag: true, help: tr("take the task on (as claim_task)")},
				{name: "--status", dest: "status", help: tr("todo, in_progress or blocked; a person accepts, closes and cancels")},
				{name: "--note", dest: "note", help: tr("the current state of the work, shown at the task; ") + textHelp},
				{name: "--result", dest: "result", help: tr("submit this result for review (as record_result); ") + textHelp},
				{name: "--commits", dest: "commits", metavar: "\"SHA SUBJECT;...\"", help: tr("with --result: the commits, separated by ;")},
				{name: "--pull-request", dest: "pull_request", metavar: "URL", help: tr("with --result: the pull request")},
				{name: "--summary", dest: "summary", help: tr("with --result: what the diff does and how the tests ended")},
				{name: "--rules-revision", dest: "rules_revision", metavar: "REVISION", help: tr("with --result: the revision of the assumptions checked")},
			}, code...)), positional: taskID},
	}
}
