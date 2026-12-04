# Tenetmap security

English · [Polski](docs/security.pl.md)

Tenetmap in versions 0.x is a local app for one person. This document describes what the app protects against, what it does not protect against and how to report a vulnerability.

## Who has which access

| Who | How they connect | What they can do |
|---|---|---|
| The owner | A browser on the same computer, without sign-in | Everything: approves drafts, accepts the results of tasks, manages agent connections, exports and imports projects |
| An agent over MCP | `POST /mcp` with a token in the `Authorization: Bearer` header | Reads maps and assumptions, proposes drafts, creates and claims tasks, reports results and asks questions. It does not approve drafts or results. A connection limited to one project sees only that project |
| The session hooks of Claude Code and Codex | `curl` from the repository to `/api/hook/…` | Get the summary of the project's assumptions and record which revision of the map the session saw |
| The assistant in the app's panel | Claude Code or Codex started by the server, with the panel's token | The same as an agent over MCP. It works without a shell, and its changes of the map wait for the owner's approval |
| People with access to the GitHub repository, when the project is connected to it | A comment in the issue of a task | Their comments go to the history of the task, which agents read. They do not change the map, the assumptions or the state of tasks |

## Safeguards

- **Loopback only.** The server accepts requests with the `Host` header equal to `127.0.0.1:PORT` or `localhost:PORT`, which protects against DNS rebinding. Compose publishes the port only on the host's `127.0.0.1`.
- **Writes only from the app's interface.** Changes through the interface's API need the `Origin` header equal to the app's address, the `application/json` content type and no `Authorization` header. A page open in the browser cannot send a change on the owner's behalf.
- **Agent tokens.** Each connection has a random token. The database stores only its SHA-256 hash. A token can be revoked and replaced in the **Members** view, and after a revocation the next MCP call gets a 401 response. Reads meant for the owner, such as the export of a project, reject requests with a token.
- **Decisions belong to a person.** The MCP tools do not approve drafts or accept the results of tasks. Approving a draft that changes binding assumptions needs a separate confirmation. The result of a task is rejected when the assumptions changed during the agent's work and the agent has not read them.
- **Tokens outside the repository.** `tenetmap connect` saves tokens in `~/.config/tenetmap/headers/` with mode `0600`. The repository gets only the command that reads them.
- **The container.** The process runs as the user `tenetmap` (UID 10001) without extra privileges (`no-new-privileges`), with a read-only file system. The data is in a volume.
- **Response headers.** `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff` and `Cache-Control: no-store`.
- **The export of a project** contains no tokens or agent connections. An import never replaces an existing project.
- **The GitHub integration** is off until the owner gives a repository and a token. Only the owner's interface sets it up. The token never comes back in an API response and does not reach the server log, agents or the export of a project, and disconnecting the integration removes it from the database. The server sends the token only to the GitHub API address and does not follow redirects. A public repository needs a separate consent. The commits of the map's copy carry the account's GitHub noreply address, never its e-mail. Only the comments of the repository's owner, members of the organization and collaborators reach the history of tasks. `@login` mentions in the text sent to GitHub are defused, so that the sync notifies nobody.

## What Tenetmap does not protect against

- **Access to the port gives the owner's rights.** The interface has no sign-in. Do not expose the port on a network, through a tunnel or behind a reverse proxy. A team mode with sign-in and TLS is in the [roadmap](docs/roadmap.md).
- **An agent with a shell on the same computer can pose as the owner.** The `Host` and `Origin` headers protect against pages in the browser, but a local process can set them freely, e.g. with `curl`. An agent that deliberately goes around MCP could therefore approve its own draft. Approval by a person protects against agents' mistakes, not against an agent that acts against its instructions. A sandbox in which the agent's shell commands have no network access limits the risk. Codex in `workspace-write` mode turns the network off for commands by default, and Claude Code has a sandbox mode with a list of allowed addresses. The hooks and the MCP connection are run by the client itself, not by the agent's commands. After turning on a sandbox, check with `tenetmap doctor` that they still reach the map.
- **Processes of the same user** can read the token files, the database and copies of exports.
- **The content of the map reaches the models.** Agents get the assumptions and the elements of the map as context, so they reach the provider of the model the agent uses. Do not write passwords or keys on the map.
- **An export file** contains the whole content of the project with its history and drafts. Keep it as safe as the map itself.
- **The GitHub token is stored in the database as plain text.** Anyone with access to the data volume, the database file or a copy of it can read it. Use a fine-grained token limited to one repository, with the Issues and Contents permissions, and revoke it on GitHub when the database may have reached the wrong hands.
- **The content of the project reaches GitHub.** After connecting, the tasks, the work log, the map, the assumptions and a full export of the project are in the repository, and anyone with access to it can see them. Disconnecting the integration removes nothing from there.
- **Comments from GitHub are text from other people.** Anyone with write access to the connected repository can write a comment that an agent will read in the history of a task. Give access to the repository only to people you trust as much as yourself when working with agents.

## Reporting a vulnerability

Report a vulnerability privately through GitHub Security Advisories (the **Security** tab, the **Report a vulnerability** button). Do not describe it in a public issue.
