#!/bin/sh
# An example pre-commit hook: checks the @logic annotations of the files staged for the commit, each alone (the
# grammar, the nesting, the branches no annotation stands for), as git's index holds them. Nothing installs it; to
# use it in a repository:
#
#   cp scripts/pre-commit-logic.sh .git/hooks/pre-commit && chmod +x .git/hooks/pre-commit
#
# It needs tenetmap-logic on the PATH (go install ./cmd/tenetmap-logic) or TENETMAP_LOGIC set to the command.
# TENETMAP_LOGIC_STRICT=1 fails on warnings too. The language: docs/logic-annotation-spec.md.
set -eu
logic=${TENETMAP_LOGIC:-tenetmap-logic}
if ! command -v "$logic" >/dev/null 2>&1; then
	echo "pre-commit: $logic not found, @logic annotations not checked" >&2
	exit 0
fi
strict=
[ "${TENETMAP_LOGIC_STRICT:-}" = 1 ] && strict=--strict
root=$(git rev-parse --show-toplevel)
if ! "$logic" check --root "$root" --staged $strict; then
	echo "pre-commit: fix the @logic annotations above (file:line:column), or commit with --no-verify" >&2
	exit 1
fi
