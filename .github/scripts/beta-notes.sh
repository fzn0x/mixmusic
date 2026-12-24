#!/usr/bin/env bash
# Writes the notes of a beta (beta.yml) or of the nightly (nightly.yml) to
# standard output, given the ref it was built from, its commit, the tag of
# the latest release, the directory of its files and SHA256SUMS, and the
# version they carry: a warning, the ref, commit and version, the
# commits since the latest release (each names its pull request), the issues
# their messages name, and the checksums. site/static/beta.js reads the
# "Ref:" and "Commit:" lines, the list under "What it holds" and the
# checksums by their format, nightly.yml the commit of the "Commit:" line,
# and test-version.sh the version of the "Version:" line, as it is, so
# keep them.
#
#   bash .github/scripts/beta-notes.sh <ref> <commit> <latest tag> <dir> [<version>]
set -euo pipefail

ref="$1" commit="$2" latest="$3" dir="$4" version="${5:-}"
repo="${GITHUB_REPOSITORY:-fzn0x/mixmusic}"
# The version its files carry, which MixMusic's settings show until the next
# release: a tester's report names it.
version_line=""
if [ -n "$version" ]; then
	version_line="Version: $version"$'\n'
fi

cat <<TEXT
**A test build, not a release.** It may break, and it isn't updated by MixMusic's own updater. It installs over MixMusic and keeps your data, but a Flatpak's, which stay apart. It carries the next release's version, and that release installs over it. To go back to the latest release, back up your library in MixMusic's settings first. On Android, uninstall the app, then install the release: the uninstall removes the app's data. On a computer, install the release over it, or uninstall this one first where your system refuses an older version. On an iPhone or an iPad, install it with the tool that installed MixMusic; AltStore Classic may then offer the latest release as an update, though it's older: leave it until the next release.

Ref: \`$ref\`
Commit: [\`${commit:0:7}\`](https://github.com/$repo/commit/$commit)
Since: $latest
${version_line}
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
(cd "$dir" && sha256sum -- mixmusic-* | sed 's/^/    /')
