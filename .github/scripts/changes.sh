#!/usr/bin/env bash
# Tells ci.yml's jobs what a pull request changes, as the step outputs of
# its "What changed" job, so that one that changes only the website, the
# docs, the changelog's fragments, the store listing or translations runs
# the checks of those, and one that changes only files nothing reads, as
# CONTRIBUTORS.md, runs none:
#
#   go        full: every Go check, as before. some: on Linux, the tests of
#             `packages` alone, and the changelog's check. none: nothing.
#   packages  the Go packages whose tests read what changed, for `some`.
#   catalogs  true: translations changed, for `some`: the catalogs' check,
#             and the tests of the packages that read the catalogs
#             (.github/scripts/catalog-readers.sh lists them).
#   site      true: the website builds (the Website job).
#
# Pushes to main and merge queues test everything, and so does a pull
# request this can't read the files of, or that changes any other file: a
# change to Go code, the plugins, the builds or CI itself.
#
#   - id: changes
#     run: bash .github/scripts/changes.sh
#     env:
#       GH_TOKEN: ${{ github.token }}
#       PR: ${{ github.event.pull_request.number }}
set -uo pipefail

out() {
	echo "$1=$2" >>"${GITHUB_OUTPUT:-/dev/null}"
	echo "$1=$2"
}

# all tests everything: why, then the outputs.
all() {
	echo "Everything runs: $1."
	out go full
	out packages ""
	out catalogs false
	out site true
	exit 0
}

[ "${GITHUB_EVENT_NAME:-}" = pull_request ] || all "a ${GITHUB_EVENT_NAME:-run} that isn't a pull request's"
[ -n "${PR:-}" ] || all "no pull request number"

# The files changed, by their new name and, renamed, their old one.
files="$(gh api --paginate "repos/$GITHUB_REPOSITORY/pulls/$PR/files" \
	-q '.[] | .filename, (.previous_filename // empty)')" || all "the pull request's files couldn't be read"
[ -n "$files" ] || all "the pull request lists no file"
# GitHub lists 3000 files of a pull request at most.
[ "$(wc -l <<<"$files")" -lt 3000 ] || all "the pull request changes 3000 files or more"

site=false docs=false changelog=false catalogs=false listing=false
while IFS= read -r f; do
	case "$f" in
	# English is the source, which the code says, and catalog_gen.go is
	# generated of it: everything runs.
	locales/en.json) all "$f changed" ;;
	# A translation, which the app reads as it starts: in locales/ or in
	# locales/more/ (a case's * takes slashes too).
	locales/*.json) catalogs=true ;;
	# tools/sitefinish's tests read site/i18n; tools/sitethemes makes the
	# themes' pages.
	site/* | tools/sitefinish/* | tools/sitethemes/*) site=true ;;
	# The builds for Windows embed the ASIO logo (docs/trademarks/trademarks.go): a
	# logo renamed, replaced or taken out is the build's change.
	docs/trademarks/*) all "$f changed" ;;
	# tools/sitedocs makes the docs' pages of these; internal/colorfile's
	# tests read docs/themes.md.
	docs/* | tools/sitedocs/* | README*.md | CONTRIBUTING.md | CODE_OF_CONDUCT.md | SECURITY.md)
		site=true
		docs=true
		# The store has a listing for each language of the READMEs.
		listing=true
		;;
	changelog.d/*) changelog=true ;;
	# The store listing: its texts and pictures, and the icon phoneicons
	# draws.
	fastlane/*) listing=true ;;
	# Nothing builds, tests or publishes these.
	CONTRIBUTORS.md | LICENSE* | .github/ISSUE_TEMPLATE/*) ;;
	*) all "$f changed" ;;
	esac
done <<<"$files"

packages=""
$site && packages+=" ./tools/sitefinish ./tools/sitedocs ./tools/sitethemes ./tools/obtainium ./tools/fdroid"
$docs && packages+=" ./internal/colorfile"
$listing && packages+=" ./tools/storelisting ./tools/phoneicons"
$changelog && packages+=" ./tools/changelog"
packages="${packages# }"
if [ -n "$packages" ] || $catalogs; then
	what="$packages"
	$catalogs && what="${what:+$what, }the catalogs' check and their readers' tests"
	echo "Only the tests of what changed run: $what."
	out go some
else
	echo "Nothing that CI checks changed."
	out go none
fi
out packages "$packages"
out catalogs "$catalogs"
out site "$site"
