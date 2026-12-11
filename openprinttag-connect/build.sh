#!/bin/sh
# Builds the release directory Prusa Connect installs from: release/
#   module.yaml, ui/index.js, ui/locales/*, one binary per platform in module.yaml.
# Needs Go >= 1.26.11, Node >= 22.12 and a Prusa Connect checkout (tag v0.1.0-beta.3)
# at .core/ with packages/svelte and packages/typescript built (see README.md).
set -e
cd "$(dirname "$0")"
NAME=$(sed -n 's/^name:[[:space:]]*//p' module.yaml | head -1)
PLATFORMS=$(awk '/^platforms:/{i=1;next} i&&/^[^ \t#]/{i=0} i&&/^[ \t]*-[ \t]/{sub(/^[ \t]*-[ \t]*/,"");sub(/[ \t]*(#.*)?$/,"");print}' module.yaml)
(cd ui && CI=true npx -y pnpm@11.3.0 install && npx -y pnpm@11.3.0 run build)
rm -rf release && cp -R ui/dist release && cp LICENSE README.md release/
for p in $PLATFORMS; do
  os=${p%%_*}; arch=${p#*_}; bin=${NAME}_$p; [ "$os" = windows ] && bin=$bin.exe
  echo "building $bin"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "release/$bin" .
done
echo "release/ is ready"
