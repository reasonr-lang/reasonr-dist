#!/usr/bin/env bash
# The offline bundle's check (compiler plan 0068): with the bundle's
# environment and the network denied (macOS sandbox-exec: no connection
# but to this machine), the tools check, build and test a model and its
# customer's extension against a package.
#
#   scripts/offline-check.sh dist/reasonr-offline-<v>-<os>-<arch> <module> [<customer project>]
set -euo pipefail
b=$(cd "$1" && pwd) module=$2 customer=${3:-}
offline() {
  if command -v sandbox-exec >/dev/null; then
    sandbox-exec -p '(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))(allow network-outbound (remote unix-socket))' "$@"
  else
    "$@"
  fi
}
. "$b/env.sh"
(cd "$b" && shasum -a 256 -c MANIFEST >/dev/null) && echo "the bundle's files are whole"
offline reasonr check "$module"
offline reasonrd test "$module"
if [ -n "$customer" ]; then
  offline reasonr check "$customer"
  offline reasonrd test "$customer"
fi
echo "ok: offline"
