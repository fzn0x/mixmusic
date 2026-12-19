#!/usr/bin/env bash
# The release's page, .github/releases/<tag>.md (.github/releases/README.md
# tells how it's written), checked and made ready to publish.
#
#   release-page.sh check <tag>            checks the page, says why it can't go
#   release-page.sh render <tag> <commit>  prints it with its images at <commit>
#
# A page names no issue or pull request, links only to whole addresses or
# anchors, and names its images by their files in .github/releases, which
# render points at the tag's own commit on raw.githubusercontent.com. What
# check lets through, render can publish: the two read the same shapes.
set -euo pipefail
cmd=$1
tag=$2
dir=.github/releases
page="$dir/$tag.md"
repo="${GITHUB_REPOSITORY:-fzn0x/mixmusic}"
# An image as render rewrites it: a file of the folder named alone.
image='[A-Za-z0-9._-]+\.(webp|png|jpe?g|gif)'

refuse() {
	echo "::error::$page: $1" >&2
	bad=1
}

if [ ! -f "$page" ]; then
	echo "::error::The release has no page: write $page, as $dir/README.md tells" >&2
	exit 1
fi

bad=0
# Issues and pull requests, in every form GitHub links on a release page:
# #123 (but not an address's anchor, as #51-surround, nor &#8217;),
# owner/repo#123 (but not an address's last part, as README.md#2-install),
# GH-123, and their addresses.
if grep -n -E '(^|[^[:alnum:]&/])#[0-9]+|(^|[^[:alnum:]_./:-])[[:alnum:]_.-]+/[[:alnum:]_.-]+#[0-9]+|(^|[^[:alnum:]])GH-[0-9]+|/(pull|issues)/[0-9]+' "$page" >&2; then
	refuse "it names issues or pull requests, which a release page doesn't (CHANGELOG.md does)"
fi
# Links and images are inline, with the address alone: no reference
# definitions, no reference-style links, no titles, no HTML.
if grep -n -E '^ {0,3}\[[^]]+\]:[[:space:]]|\]\[[^]]*\]' "$page" >&2; then
	refuse "it has reference-style links: write each address in place, [text](https://…)"
fi
if grep -n -E '\]\([^)]*[[:space:]][^)]*\)|\]\([[:space:]]*$' "$page" >&2; then
	refuse "a link or image has a title or a space in its address: give the address alone"
fi
if grep -n -i -E '<img|<a ' "$page" >&2; then
	refuse "it has HTML images or links: use Markdown, which the checks read"
fi
# Every target is a whole address, an anchor, or an image of this folder.
while IFS= read -r target; do
	case "$target" in
	http://* | https://* | mailto:* | '#'*) ;;
	*)
		if [[ "$target" =~ ^$image$ ]]; then
			[ -f "$dir/$target" ] || refuse "it shows $target, which $dir doesn't have"
		elif [[ "$target" =~ \.(webp|png|jpe?g|gif)$ ]]; then
			refuse "it shows $target: name an image of $dir by its file alone, of letters, digits, dots, dashes and underscores"
		else
			refuse "it links to $target, which a release page can't reach: give the whole address"
		fi
		;;
	esac
done < <(grep -o -E '\]\([^)[:space:]]+' "$page" | sed 's/^](//')
[ "$bad" = 0 ] || exit 1

case "$cmd" in
check) ;;
render)
	commit=$3
	sed -E "s#\]\(($image)\)#](https://raw.githubusercontent.com/$repo/$commit/$dir/\1)#g" "$page"
	;;
*)
	echo "usage: release-page.sh check|render <tag> [<commit>]" >&2
	exit 2
	;;
esac
