#!/usr/bin/env bash
# Builds MixMusic for Android with `mygo build`, given its arguments, and
# tries again when Gradle couldn't download what the build needs: Maven
# Central, Google's repository and Gradle's refuse a busy runner for a
# while ("429 Too Many Requests"). It tries for about 45 minutes, as
# retry.sh does; a build that fails otherwise fails at once.
#
#   bash .github/scripts/android-build.sh -platform android/arm64
set -uo pipefail

. "$(dirname "$0")/packedlocales.sh" || exit 1
# MixMusic's Discord application, where DISCORD_APP_ID names it.
. "$(dirname "$0")/discordapp.sh" || exit 1

for wait in 0 60 120 240 300 300 300 300 300 300 300; do
	sleep "$wait"
	bun run build -- "$@" 2>&1 | tee build.log && exit 0
	grep -q -e 'Could not resolve' -e 'Could not GET' -e 'Could not HEAD' -e 'Could not download' \
		-e 'Server returned HTTP response code' build.log || exit 1
	echo "::warning::Gradle couldn't download what the build needs: it tries again."
done
exit 1
