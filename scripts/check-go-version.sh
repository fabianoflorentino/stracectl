#!/usr/bin/env bash
# Verify that the Go toolchain version is consistent across every place it is
# declared. The canonical source of truth is the `go` directive in go.mod.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

fail() {
  echo "❌ Go toolchain version drift: $1" >&2
  exit 1
}

mod_ver="$(awk '/^go[[:space:]]+[0-9]+\./ { print $2; exit }' go.mod)"
if [ -z "$mod_ver" ]; then
  fail "could not parse the 'go' directive from go.mod"
fi
echo "go.mod:       ${mod_ver}"

tool_ver="$(awk '/^golang[[:space:]]+/ { print $2; exit }' .tool-versions)"
if [ -z "$tool_ver" ]; then
  fail "could not parse the 'golang' entry from .tool-versions"
fi
echo ".tool-versions: ${tool_ver}"

if [ "$tool_ver" != "$mod_ver" ]; then
  fail ".tool-versions declares ${tool_ver} but go.mod requires ${mod_ver}"
fi

readme_ver="$(grep -oE 'go [0-9]+\.[0-9]+(\.[0-9]+)?' README.md | head -n1 | awk '{print $2}')"
if [ -z "$readme_ver" ]; then
  fail "could not parse the Go version from README.md"
fi
echo "README.md:     ${readme_ver}"

if [ "$readme_ver" != "$mod_ver" ]; then
  fail "README.md declares ${readme_ver} but go.mod requires ${mod_ver}"
fi

echo "✅ Go toolchain version is consistent (${mod_ver})"
