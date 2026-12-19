#!/usr/bin/env bash
# The release's page, .github/releases/<tag>.md (.github/releases/README.md
# tells how it's written), checked and made ready to publish.
#
#   release-page.sh check <tag>            checks the page, says why it can't go
#   release-page.sh render <tag> <commit>  prints it with its images at <commit>
#
# A page names no issue or pull request, links only to whole addresses or
# anchors, and names its images by their files in .github/releases, which
# render points at the tag's own commit on raw.githubusercontent.com.
set -euo pipefail
cmd=$1
tag=$2
dir=.github/releases
page="$dir/$tag.md"
repo="${GITHUB_REPOSITORY:-fzn0x/mixmusic}"

if [ ! -f "$page" ]; then
	echo "The release has no page: write $page, as $dir/README.md tells" >&2
	exit 1
fi

bad=0
# Issues and pull requests, in every form GitHub links on a release page:
# #123 (but not an address's #51-surround anchor or &#8217;), owner/repo#123,
# GH-123, and their addresses.
if grep -n -E '(^|[^[:alnum:]&/])#[0-9]+|[[:alnum:]_.-]+/[[:alnum:]_.-]+#[0-9]+|(^|[^[:alnum:]])GH-[0-9]+|/(pull|issues)/[0-9]+' "$page" >&2; then
	echo "$page names issues or pull requests: a release page doesn't (CHANGELOG.md does)" >&2
	bad=1
fi
# Every link and image goes to a whole address, an anchor, or an image of
# this folder named by its file alone.
while IFS= read -r target; do
	case "$target" in
	http://* | https://* | mailto:* | '#'*) ;;
	*.webp | *.png | *.jpg | *.jpeg | *.gif)
		if [[ "$target" == */* ]] || [ ! -f "$dir/$target" ]; then
			echo "$page shows $target, which isn't a file of $dir named alone" >&2
			bad=1
		fi
		;;
	*)
		echo "$page links to $target, which a release page can't reach: give the whole address" >&2
		bad=1
		;;
	esac
done < <(grep -o -E '\]\([^)[:space:]]+' "$page" | sed 's/^](//')
if grep -n -i -E '<img|<a ' "$page" >&2; then
	echo "$page has HTML images or links: use Markdown, which the checks read" >&2
	bad=1
fi
[ "$bad" = 0 ] || exit 1

case "$cmd" in
check) ;;
render)
	commit=$3
	sed -E "s#\]\(([A-Za-z0-9._-]+\.(webp|png|jpe?g|gif))\)#](https://raw.githubusercontent.com/$repo/$commit/$dir/\1)#g" "$page"
	;;
*)
	echo "usage: release-page.sh check|render <tag> [<commit>]" >&2
	exit 2
	;;
esac
