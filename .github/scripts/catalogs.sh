#!/usr/bin/env bash
# Checks the catalogs of the interface's words, locales/*.json, with MyGo's
# own checks (a message that doesn't parse, an argument a translation has
# and English doesn't), and that locales/catalog_gen.go is what MyGo writes
# of them: a catalog changed without `mygo generate` fails. The tests of
# locales check the rest (sorted keys, unused messages, missing
# translations, plural cases).
#
# It runs MyGo's CLI by Go, at the version go.mod names, and on a copy of
# the catalogs beside a mygo.json of only them: mygo.config.ts would need Bun,
# and its bindings would build and start the app.
#
# MyGo reads the catalogs at the root of locales/ alone. Those of
# locales/more, which the app adds as it starts, get MyGo's check too, each
# beside en.json as if it were at the root.
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R locales "$work/"
rm "$work/locales/catalog_gen.go"
echo '{"name": "MixMusic", "i18n": {"dir": "locales", "source": "en"}}' >"$work/mygo.json"
# A module of its own: since MyGo 0.11.0, generate lists the app's packages
# for native modules first, which takes a go.mod (none here).
printf 'module mixmusic/catalogs\n\ngo %s\n' "$(go list -m -f '{{.GoVersion}}')" >"$work/go.mod"

# The CLI at the version go.mod names, with the modules of its own: those
# MixMusic doesn't import aren't in go.sum (MyGo 0.11.0's rpm writer).
mygo="github.com/egoist/mygo/cmd/mygo@$(go list -m -f '{{.Version}}' github.com/egoist/mygo)"

go run "$mygo" i18n check "$work"
go run "$mygo" generate "$work"
if ! diff -u locales/catalog_gen.go "$work/locales/catalog_gen.go" >"$work/diff"; then
  head -40 "$work/diff"
  echo "locales/catalog_gen.go is stale: run \`bunx mygo generate\` and commit it." >&2
  exit 1
fi

more="$work/more"
mkdir -p "$more/locales"
cp locales/en.json "$more/locales/"
for f in locales/more/*.json; do
  [ -e "$f" ] || continue
  if [ -e "locales/$(basename "$f")" ]; then
    echo "$f: locales/$(basename "$f") is that language already: keep one of them." >&2
    exit 1
  fi
  cp "$f" "$more/locales/"
done
cp "$work/mygo.json" "$more/"
go run "$mygo" i18n check "$more"
echo "The catalogs check, locales/more's too, and locales/catalog_gen.go is up to date."
