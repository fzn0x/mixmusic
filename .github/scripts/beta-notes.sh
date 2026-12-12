#!/usr/bin/env bash
# Writes the notes of a beta (beta.yml) to standard output, given the ref it
# was built from, its commit, the tag of the latest release and the
# directory of its APKs and SHA256SUMS: a warning, the ref and commit, the
# commits since the latest release (each names its pull request), the issues
# their messages name, and the checksums. site/static/beta.js reads the
# "Ref:" and "Commit:" lines, the list under "What it holds" and the
# checksums by their format, so keep them.
#
#   bash .github/scripts/beta-notes.sh <ref> <commit> <latest tag> <dir>
set -euo pipefail

ref="$1" commit="$2" latest="$3" dir="$4"
repo="${GITHUB_REPOSITORY:-fzn0x/mixmusic}"

cat <<TEXT
**A test build, not a release.** It may break, and it isn't updated by MixMusic's own updater. It is signed with the release key, so it installs over MixMusic on your phone and keeps your data. To go back, install the latest release's APK over it.

Ref: \`$ref\`
Commit: [\`${commit:0:7}\`](https://github.com/$repo/commit/$commit)
Since: $latest

### What it holds

TEXT

if git rev-parse -q --verify "refs/tags/$latest^{commit}" >/dev/null; then
	range="$latest..$commit"
else
	range="$commit"
fi
git log --no-merges --max-count=60 --format='- %s' "$range"
count="$(git rev-list --no-merges --count "$range")"
if [ "$count" -gt 60 ]; then
	echo "- and $((count - 60)) more commits"
fi

# Issues the messages name apart from their pull requests' numbers, which
# the subjects carry.
issues="$(git log --no-merges --format='%B' "$range" | grep -oE '#[0-9]+' | sort -u -t'#' -k2 -n | tr '\n' ' ' || true)"
if [ -n "${issues// /}" ]; then
	printf '\nPull requests and issues named: %s\n' "$issues"
fi

printf '\n### Checksums\n\nSHA-256:\n\n'
(cd "$dir" && sha256sum -- *.apk | sed 's/^/    /')
