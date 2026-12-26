#!/usr/bin/env bash
# The offline bundle (compiler plan 0068): everything a team needs to
# develop, test, build and run models with no network — on premises, a
# closed contour — for one version, in one archive:
#
#   bin/        reasonr and reasonrd built from this module's requirements
#   modcache/   the model modules the projects require (REASONR_MODCACHE)
#   playwright/ the web driver's Node driver and browsers (--browsers)
#   npm/        the npm cache of the UI builds' packages (--npm project)
#   images/     the images (--images: docker save)
#   docs/       the documentation for agents and people (reasonr docs --all,
#               --docs a built site)
#   env.sh      the environment that points every tool at the bundle and
#               keeps them offline
#   LICENSE*, MANIFEST (sha256 of every file)
#
# ReasonR has no license server: its Apache-2.0 license is in the bundle,
# and nothing calls home. Build the bundle online, use it offline:
#
#   scripts/offline.sh -o dist --version 0.8.2 --project ../my-model \
#     --browsers --npm ../my-model/ui --images reasonrd:0.8.2,postgres:19
#   tar -xzf dist/reasonr-offline-0.8.2-darwin-arm64.tar.gz && . reasonr-offline-*/env.sh
set -euo pipefail

out=dist version=dev browsers="" npm_projects=() projects=() images="" docs=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    --version) version=$2; shift 2 ;;
    --project) projects+=("$2"); shift 2 ;;
    --browsers) browsers=download; shift ;;
    --browsers-from) browsers=$2; shift 2 ;;
    --npm) npm_projects+=("$2"); shift 2 ;;
    --images) images=$2; shift 2 ;;
    --docs) docs=$2; shift 2 ;;
    *) echo "unknown argument $1" >&2; exit 2 ;;
  esac
done

os=$(go env GOOS) arch=$(go env GOARCH)
name=reasonr-offline-$version-$os-$arch
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$out"
b=$(cd "$out" && pwd)/$name
rm -rf "$b" && mkdir -p "$b/bin" "$b/modcache" "$b/docs"

echo "bin: reasonr, reasonrd"
(cd "$root" && CGO_ENABLED=1 go build -trimpath -o "$b/bin/reasonrd" ./cmd/reasonrd)
(cd "$root" && go build -trimpath -o "$b/bin/reasonr" github.com/reasonr-lang/reasonr-compiler/cmd/reasonr)

for p in ${projects[@]+"${projects[@]}"}; do
  echo "modcache: the modules of $p"
  (cd "$p" && REASONR_MODCACHE="$b/modcache" "$b/bin/reasonr" mod download)
done

case "$browsers" in
  "") ;;
  download)
    echo "playwright: the driver and the browsers"
    PLAYWRIGHT_BROWSERS_PATH="$b/playwright/browsers" PLAYWRIGHT_DRIVER_PATH="$b/playwright/driver" "$b/bin/reasonrd" web install ;;
  *)
    echo "playwright: copied from $browsers"
    mkdir -p "$b/playwright"
    cp -R "$browsers/ms-playwright" "$b/playwright/browsers"
    # The driver of the version the web driver links: its own directory.
    cp -R "$browsers/ms-playwright-go/$(ls "$browsers/ms-playwright-go" | sort -V | tail -1)" "$b/playwright/driver" ;;
esac

for p in ${npm_projects[@]+"${npm_projects[@]}"}; do
  echo "npm: the packages of $p"
  t=$(mktemp -d)
  cp "$p/package.json" "$t/"
  [ -f "$p/package-lock.json" ] && cp "$p/package-lock.json" "$t/"
  (cd "$t" && npm install --no-audit --no-fund --ignore-scripts --cache "$b/npm" >/dev/null)
  rm -rf "$t"
done

if [ -n "$images" ]; then
  echo "images: $images"
  mkdir -p "$b/images"
  IFS=, read -ra list <<<"$images"
  docker save -o "$b/images/images.tar" "${list[@]}"
fi

echo "docs"
"$b/bin/reasonr" docs --all >"$b/docs/agents.md"
[ -n "$docs" ] && cp -R "$docs" "$b/docs/site"

cat >"$b/env.sh" <<'ENV'
# . env.sh: the tools of the bundle, offline.
b=$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)
export PATH="$b/bin:$PATH"
export REASONR_MODCACHE="$b/modcache"
[ -d "$b/playwright" ] && export PLAYWRIGHT_BROWSERS_PATH="$b/playwright/browsers" PLAYWRIGHT_DRIVER_PATH="$b/playwright/driver"
[ -d "$b/npm" ] && export npm_config_cache="$b/npm" npm_config_offline=true
export npm_config_audit=false npm_config_fund=false npm_config_update_notifier=false
export GOPROXY=off GOFLAGS=-mod=mod GONOSUMDB=* GOTOOLCHAIN=local
# docker load -i "$b/images/images.tar" loads the images.
ENV

cp "$root/LICENSE" "$b/LICENSE"
{
  echo "ReasonR $version offline bundle, $os/$arch"
  echo "No license server, no calls home: the tools run with no network."
} >"$b/README"
(cd "$b" && find . -type f ! -name MANIFEST -print0 | LC_ALL=C sort -z | xargs -0 shasum -a 256 >MANIFEST)
tar -czf "$out/$name.tar.gz" -C "$out" "$name"
echo "$out/$name.tar.gz: $(du -sh "$b" | cut -f1)"
