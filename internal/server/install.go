package server

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

// The command line for machines without this repository: /install.sh puts tenetmap and mcp-headers for the machine
// into ~/.local/bin, from /download/<program>-<os>-<arch>. The image builds them into dist/ next to web/.
var download = regexp.MustCompile(`^/download/((tenetmap|mcp-headers)-(linux|darwin)-(amd64|arm64))$`)

const installScript = `#!/bin/sh
# Installs the Tenetmap command line (tenetmap) and the MCP header helper (mcp-headers) from this server.
#   curl -fsS {origin}/install.sh | sh
# TENETMAP_BIN names another folder than ~/.local/bin.
set -eu
case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "tenetmap: no build for $(uname -s); build it from the sources with Go" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "tenetmap: no build for $(uname -m); build it from the sources with Go" >&2; exit 1 ;;
esac
bin=${TENETMAP_BIN:-$HOME/.local/bin}
mkdir -p "$bin"
for program in tenetmap mcp-headers; do
  curl -fsS -o "$bin/$program.download" "{origin}/download/$program-$os-$arch"
  chmod 755 "$bin/$program.download"
  mv "$bin/$program.download" "$bin/$program"
done
echo "Installed $bin/tenetmap and $bin/mcp-headers."
case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "Add $bin to PATH, e.g. export PATH=\"$bin:\$PATH\"." ;;
esac
`

func (s *Server) install() *answer {
	return raw(200, []byte(strings.ReplaceAll(installScript, "{origin}", s.Origin)), "text/x-shellscript; charset=utf-8")
}

func (s *Server) program(ctx context.Context, name string) (*answer, error) {
	body, err := os.ReadFile(filepath.Join(s.Root, "dist", name))
	if errors.Is(err, fs.ErrNotExist) {
		return failure(404, i18n.T(ctx, "This server has no build of {name}.", i18n.P{"name": name})), nil
	}
	if err != nil {
		return nil, err
	}
	return raw(200, body, "application/octet-stream",
		[2]string{"Content-Disposition", `attachment; filename="` + name + `"`}), nil
}
