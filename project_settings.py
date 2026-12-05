"""Settings of a project that are not part of the map: for now the GitHub repositories the project works in.

A project can span several repositories (the service, its front end, the infrastructure). The list says which
ones belong to the project and what each one is for, so the owner and agents find the code of the project.
The connection that mirrors tasks and the map on GitHub (github_sync.py) is separate and keeps one repository
of its own; the settings view only marks which repository of the list it uses."""
import re

from i18n import _
import store

REPO = re.compile(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}")
REF = re.compile(r"[A-Za-z0-9][A-Za-z0-9._/-]{0,99}")
MAX_REPOS = 20
MAX_PURPOSE = 200

SCHEMA = """CREATE TABLE IF NOT EXISTS project_repos(
    project_id TEXT NOT NULL, position INTEGER NOT NULL, repo TEXT NOT NULL,
    purpose TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(project_id, repo))"""


def repo_name(value):
    """owner/name from a name or from the address in the browser."""
    text = str(value or "").strip()
    text = re.sub(r"^(https?://)?(www\.)?github\.com/", "", text)
    text = re.sub(r"(\.git)?/*$", "", text)
    return text


def _clean(entry):
    if not isinstance(entry, dict):
        raise ValueError(_("Each repository is an object with repo, purpose and branch."))
    repo = repo_name(entry.get("repo"))
    if not REPO.fullmatch(repo):
        raise ValueError(_("“{repo}” is not a GitHub repository. Give owner/name or the address from the browser.",
                           repo=str(entry.get("repo") or "")[:120]))
    purpose = " ".join(str(entry.get("purpose") or "").split())
    if len(purpose) > MAX_PURPOSE:
        raise ValueError(_("The purpose of {repo} is longer than {limit} characters.", repo=repo, limit=MAX_PURPOSE))
    branch = str(entry.get("branch") or "").strip()
    if branch and (not REF.fullmatch(branch) or ".." in branch or branch.endswith(("/", "."))):
        raise ValueError(_("“{branch}” is not a branch name.", branch=branch[:120]))
    return dict(repo=repo, purpose=purpose, branch=branch)


def _rows(db, project_id):
    db.execute(SCHEMA)
    return [dict(repo=row["repo"], purpose=row["purpose"], branch=row["branch"])
            for row in db.execute("SELECT repo,purpose,branch FROM project_repos WHERE project_id=? ORDER BY position",
                                  (project_id,))]


def view(project_id):
    """The settings of a project as the settings page shows them."""
    store._id(project_id)
    store.map_data(project_id)  # NotFound for a project that does not exist
    with store._transaction() as db:
        return dict(project_id=project_id, repos=_rows(db, project_id))


def repos(project_id):
    """The repositories of a project, in the owner's order; empty for an unknown project."""
    with store._transaction() as db:
        return _rows(db, project_id)


def save(project_id, data):
    """Replace the list of repositories of a project. The order of the list is the order on the page."""
    store._id(project_id)
    store.map_data(project_id)
    entries = data.get("repos")
    if not isinstance(entries, list):
        raise ValueError(_("Expected a list of repositories."))
    if len(entries) > MAX_REPOS:
        raise ValueError(_("A project can list at most {limit} repositories.", limit=MAX_REPOS))
    cleaned, seen = [], set()
    for entry in entries:
        entry = _clean(entry)
        key = entry["repo"].casefold()
        if key in seen:
            raise ValueError(_("{repo} is on the list twice.", repo=entry["repo"]))
        seen.add(key)
        cleaned.append(entry)
    with store._transaction(write=True) as db:
        db.execute(SCHEMA)
        db.execute("DELETE FROM project_repos WHERE project_id=?", (project_id,))
        db.executemany("INSERT INTO project_repos(project_id,position,repo,purpose,branch) VALUES(?,?,?,?,?)",
                       [(project_id, i, e["repo"], e["purpose"], e["branch"]) for i, e in enumerate(cleaned)])
        return dict(project_id=project_id, repos=_rows(db, project_id))


def forget(project_id):
    """The settings go with a deleted project."""
    with store._transaction(write=True) as db:
        db.execute(SCHEMA)
        db.execute("DELETE FROM project_repos WHERE project_id=?", (project_id,))
