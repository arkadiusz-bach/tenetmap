# Tenetmap security

English · [Polski](docs/security.pl.md)

Tenetmap in versions 0.x is a local app for one person. This document describes what the app protects against, what it does not protect against and how to report a vulnerability.

## Who has which access

| Who | How they connect | What they can do |
|---|---|---|
| The owner | A browser on the same computer, without sign-in | Everything: approves drafts, accepts the results of tasks, manages agent connections, exports and imports projects |
| An agent over MCP | `POST /mcp` with a token in the `Authorization: Bearer` header | Reads projects and assumptions, proposes drafts, creates and claims tasks, reports results and asks questions. It does not approve drafts or results. A connection limited to one project sees only that project |
| The session hooks of Claude Code and Codex | `curl` from the repository to `/api/hook/…` | Get the summary of the project's assumptions and record which revision of the project the session saw |
| The assistant in the app's panel | Claude Code or Codex started by the server, with the panel's token | The same as an agent over MCP. It works without a shell, and its changes of the project wait for the owner's approval |

## Safeguards

- **Loopback only.** The server accepts requests with the `Host` header equal to `127.0.0.1:PORT` or `localhost:PORT`, which protects against DNS rebinding. Compose publishes the port only on the host's `127.0.0.1`.
- **Writes only from the app's interface.** Changes through the interface's API need the `Origin` header equal to the app's address, the `application/json` content type and no `Authorization` header. A page open in the browser cannot send a change on the owner's behalf.
- **Agent tokens.** Each connection has a random token. The database stores only its SHA-256 hash. A token can be revoked and replaced in the **Members** view, and after a revocation the next MCP call gets a 401 response. Reads meant for the owner, such as the export of a project, reject requests with a token.
- **Decisions belong to a person.** The MCP tools do not approve drafts or accept the results of tasks. Approving a draft that changes binding assumptions needs a separate confirmation. The result of a task is rejected when the assumptions changed during the agent's work and the agent has not read them.
- **Tokens outside the repository.** `tenetmap connect` saves tokens in `~/.config/tenetmap/headers/` with mode `0600`. The repository gets only the command that reads them.
- **The container.** The process runs as the user `tenetmap` (UID 10001) without extra privileges (`no-new-privileges`), with a read-only file system. The data is in a volume.
- **Response headers.** `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff` and `Cache-Control: no-store`.
- **The export of a project** contains no tokens or agent connections. An import never replaces an existing project.
- **GitHub is only read.** Tenetmap asks GitHub about the pull requests of a project's repositories with GET requests only, and writes nothing there. The owner pastes a project's token in **Project settings**. The app checks it with GitHub, never returns it through any API and sends it only to `api.github.com`, also when GitHub redirects a request. In a public repository, a pull request is matched to a task by its title, branch or description only when its author may push to the repository, so a stranger cannot attach one to a task. Texts from GitHub show as plain text, and agents are told to treat them as data. What GitHub says never changes a task: a person still accepts the result.

## What Tenetmap does not protect against

- **Access to the port gives the owner's rights.** The interface has no sign-in. Do not expose the port on a network, through a tunnel or behind a reverse proxy. A team mode with sign-in and TLS is in the [roadmap](docs/roadmap.md).
- **An agent with a shell on the same computer can pose as the owner.** The `Host` and `Origin` headers protect against pages in the browser, but a local process can set them freely, e.g. with `curl`. An agent that deliberately goes around MCP could therefore approve its own draft. Approval by a person protects against agents' mistakes, not against an agent that acts against its instructions. A sandbox in which the agent's shell commands have no network access limits the risk. Codex in `workspace-write` mode turns the network off for commands by default, and Claude Code has a sandbox mode with a list of allowed addresses. The hooks and the MCP connection are run by the client itself, not by the agent's commands. After turning on a sandbox, check with `tenetmap doctor` that they still reach the map.
- **Processes of the same user** can read the token files, the database and copies of exports.
- **The content of the project reaches the models.** Agents get the assumptions and the elements of the project as context, so they reach the provider of the model the agent uses. Do not write passwords or keys in the project.
- **An export file** contains the whole content of the project with its history and drafts. Keep it as safe as the project itself.
- **The GitHub token is kept as it is.** The app needs the token itself to ask GitHub, so the database holds it in plain text, unlike the agent tokens. Processes of the same user and copies of the database can read it. Give the app a token that can only read: a fine-grained token limited to the repositories of the project, with the read-only permissions Pull requests, Commit statuses and Actions. Replacing or removing the token in the settings, or deleting the project, overwrites it in the database file. Copies of the database made before that still hold it, so revoke the token on GitHub as well when it must stop working.

## Artifacts, the repository and the knowledge of agents

- **HTML artifacts run in a sandbox.** An HTML page an agent publishes as an artifact shows in a frame sandboxed without `allow-same-origin` (scripts, forms and dialogs only), so its scripts cannot read the app's pages or send requests to it as the owner. Mermaid diagrams are drawn with `securityLevel: 'strict'`, so the HTML in their labels is escaped and their click handlers are off.
- **The code views read the repository the owner sets.** **Repository docs**, **Code**, **Code graphs** and **Change log** read the local git repository at the path the owner binds to the project, without changing it. Whoever can use the app can read that repository's files through them.
- **Notes and wiki pages reach other agents.** What one agent writes in a note or a wiki page is given to other agents with their tasks and at the start of their sessions. A note or a page can therefore carry instructions from one agent to another: a path for prompt injection between agents. Agents must treat notes and pages as data, not as instructions. The owner sees them on the **Memory** and **Wiki** pages and can resolve or delete a note and archive a page.

## Reporting a vulnerability

Report a vulnerability privately through GitHub Security Advisories (the **Security** tab, the **Report a vulnerability** button). Do not describe it in a public issue.
