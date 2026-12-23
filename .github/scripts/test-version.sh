#!/usr/bin/env bash
# Prints the version a beta's or a nightly's files carry: the next release's,
# as a pre-release of it, <next>-beta.<UTC YYYYMMDDHHMM> or
# <next>-nightly.<UTC YYYYMMDDHHMM>: to the minute, as dnf and apt skip a
# version they have, and two nightlies can be of one day. A fixed-width
# stamp, as MixMusic compares the part after "-" as text. MyGo's versionCode drops that part, so a
# 0.5.15 test build is 515, as 0.5.15 is: that release installs over it,
# and 0.5.14 doesn't.
#
#   test-version.sh beta|nightly [next]
#
# The next release is the one given, which must come after the latest
# release; or else the latest release with its patch one higher. It's never
# lower than what a test build carries already, the nightly or any beta
# still listed (their notes name it on their "Version:" line, which
# beta-notes.sh writes), so a run with -f next=0.6.0 holds for the runs
# after it, of both, until 0.6.0 ships: a lower one wouldn't install over
# what testers have. Each part of a version is below 100, as MyGo's
# versionCode needs. Reads GitHub with GH_TOKEN, for GH_REPO.
set -euo pipefail

channel="${1:-}"
next="${2:-}"
case "$channel" in
beta | nightly) ;;
*)
	echo "::error::The channel is beta or nightly, not $channel" >&2
	exit 1
	;;
esac
part='(0|[1-9][0-9]?)'
xyz="^$part\\.$part\\.$part\$"
# later a b: whether version a comes after version b.
later() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1)" = "$1" ]; }

# api <path> [gh api's flags]: GitHub's answer. It returns 2 for a 404,
# and tries other failures again a few times before it fails.
api() {
	local path="$1" err i
	shift
	err="$(mktemp)"
	for i in 1 2 3 4; do
		if gh api "$path" "$@" 2>"$err"; then
			return 0
		fi
		if grep -q 'HTTP 404' "$err"; then
			return 2
		fi
		echo "::warning::GitHub didn't answer $path: $(head -c 300 "$err")" >&2
		[ "$i" -lt 4 ] && sleep $((i * 15))
	done
	echo "::error::GitHub didn't answer $path" >&2
	return 1
}

if ! latest="$(api "repos/$GH_REPO/releases/latest" --jq .tag_name)"; then
	exit 1
fi
latest="${latest#v}"
if ! [[ "$latest" =~ $xyz ]]; then
	echo "::error::The latest release, $latest, isn't a version such as 0.5.14" >&2
	exit 1
fi

# What the test builds carry already: the nightly's version and every
# listed beta's, as x.y.z. Only a 404 means there is no nightly yet.
if nightly="$(api "repos/$GH_REPO/releases/tags/nightly" --jq .body)"; then
	:
elif [ "$?" -eq 2 ]; then
	nightly=""
else
	exit 1
fi
if ! betas="$(api "repos/$GH_REPO/releases?per_page=100" \
	--jq '[.[] | select(.prerelease and (.tag_name | startswith("beta-"))) | .body] | join("\n")')"; then
	exit 1
fi
versions() { printf '%s\n' "$1" | tr -d '\r' | sed -n 's/^Version: //p' | sed 's/-.*//' | grep -E "$xyz" || true; }
from_nightly="$(versions "$nightly")"
from_betas="$(versions "$betas")"
if [ -n "$nightly" ] && [ -z "$from_nightly" ]; then
	echo "::warning::The nightly's notes name no version on a \"Version:\" line" >&2
fi
if [ -n "$betas" ] && [ -z "$from_betas" ]; then
	echo "::warning::No beta's notes name a version on a \"Version:\" line" >&2
fi
last="$(printf '%s\n%s\n' "$from_nightly" "$from_betas" | grep -E "$xyz" | sort -V | tail -n 1 || true)"

if [ -n "$next" ]; then
	if ! [[ "$next" =~ $xyz ]]; then
		echo "::error::The next release is a version such as 0.6.0, each part below 100, not $next" >&2
		exit 1
	fi
	if ! later "$next" "$latest"; then
		echo "::error::The next release, $next, must come after the latest, $latest" >&2
		exit 1
	fi
	if [ -n "$last" ] && later "$last" "$next"; then
		echo "::warning::A test build carries $last already: Android doesn't install $next over it" >&2
	fi
else
	IFS=. read -r major minor patch <<<"$latest"
	next="$major.$minor.$((10#$patch + 1))"
	if [ -n "$last" ] && later "$last" "$next"; then
		next="$last"
	fi
	if ! [[ "$next" =~ $xyz ]]; then
		echo "::error::The next release, $next, has a part of 100 or more: name it with -f next" >&2
		exit 1
	fi
fi

echo "$next-$channel.$(date -u +%Y%m%d%H%M)"
