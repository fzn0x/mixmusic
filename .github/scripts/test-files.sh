#!/usr/bin/env bash
# Takes the downloads for Windows, macOS and Linux that desktop-apps.yml
# built for a test build, and moves those that testers get to another
# directory, for the beta (beta.yml) and the nightly (nightly.yml), which
# names them for itself, as mixmusic-nightly-windows-amd64-setup.exe:
#
#   test-files.sh <directory> <version> <to> [<name in place of the version>]
#
# install.sh stays behind: it installs the latest release's update files,
# which a test build has none of. It stops when a download is missing, when
# the build made update files, which would mean that a test build was signed
# with the updater's key, or when the .deb or the .rpm doesn't carry its
# version with a "~", as 0.5.15~beta.202612221530: dpkg and rpm put that
# before 0.5.15, and 0.5.15-beta.202612221530 after it, over which 0.5.15
# wouldn't install.
set -euo pipefail

from="${1:?usage: test-files.sh <directory> <version> <to> [<name>]}"
version="${2:?usage: test-files.sh <directory> <version> <to> [<name>]}"
to="${3:?usage: test-files.sh <directory> <version> <to> [<name>]}"
name="${4:-$version}"
tilde='~'
ordered="${version/-/$tilde}"

shopt -s nullglob
updates=("$from"/update-*.json "$from"/*.delta)
if [ ${#updates[@]} -ne 0 ]; then
	echo "::error::A test build has update files, which only a release has: ${updates[*]##*/}" >&2
	exit 1
fi
for file in \
	windows-{amd64,arm64}-{setup.exe,portable.zip} \
	macos13-universal.dmg \
	linux-gtk4-{amd64,arm64}.{deb,rpm,AppImage,tar.gz}; do
	if [ ! -s "$from/mixmusic-$version-$file" ]; then
		echo "::error::The build made no mixmusic-$version-$file" >&2
		exit 1
	fi
	case "$file" in
	*.deb) packed="$(dpkg-deb -f "$from/mixmusic-$version-$file" Version)" ;;
	*.rpm) packed="$(rpm -qp --nosignature --qf '%{VERSION}' "$from/mixmusic-$version-$file")" ;;
	*) packed="$ordered" ;;
	esac
	if [ "$packed" != "$ordered" ]; then
		echo "::error::mixmusic-$version-$file carries version $packed, not $ordered" >&2
		exit 1
	fi
	mv "$from/mixmusic-$version-$file" "$to/mixmusic-$name-$file"
done
