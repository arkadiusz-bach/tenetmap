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
)

const description = "Tenetmap command line: connect a repository to a project map, check it, export and import projects."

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
	a := parseArgs(commands, argv, description)
	actions := map[string]func(*args) (int, error){
		"connect": connect, "doctor": doctor, "rules": rules, "export": export, "import": importFile, "register": registerAgent,
		"logic": logic,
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
