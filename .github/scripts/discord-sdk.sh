#!/usr/bin/env bash
# Fetches Discord's Social SDK (#1151) for a build of the phones' apps,
# android or ios, and hands its folder to the steps after it as
# MIXMUSIC_DISCORD_SDK.
#
# Discord gives the SDK only to a developer signed in to its portal, so the
# maintainer keeps the parts each system needs in the private repository
# fzn0x/mixmusic-discord-sdk, whose read-only deploy key is the secret
# DISCORD_SDK_DEPLOY_KEY (#1473), here as SDK_KEY. The key reads that
# repository and nothing else, and its file is gone once the clone is. Each
# pack is checked by its SHA-256. The SDK stays in the job that fetches it:
# never in an artifact or a cache, which anyone could download from a public
# repository.
#
#   SDK_KEY=… bash .github/scripts/discord-sdk.sh android
set -euo pipefail

version=1.11.25943
case "${1:-}" in
android) sum=2bfeae42cda8b1afe69d5c0b4b1848aee2c98bac983010f959c0382c3f07b2e9 ;;
ios) sum=77045221af08a94865ab25ff89a2f9245d89f22d448da0b2e483e876862cefc2 ;;
*)
	echo "usage: discord-sdk.sh android|ios" >&2
	exit 2
	;;
esac
repo=fzn0x/mixmusic-discord-sdk
zip="discord-sdk-$1-$version.zip"

if [ -z "${SDK_KEY:-}" ]; then
	echo "::error::No DISCORD_SDK_DEPLOY_KEY secret: an app without Discord's SDK shows no Discord status"
	exit 1
fi
d="$RUNNER_TEMP/discord-sdk"
key="$RUNNER_TEMP/discord-sdk-key"
hosts="$RUNNER_TEMP/discord-sdk-hosts"
trap 'rm -f "$key"' EXIT
(umask 077 && printf '%s\n' "$SDK_KEY" >"$key")
# GitHub's SSH host keys, as https://api.github.com/meta lists them.
cat >"$hosts" <<'KEYS'
github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl
github.com ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=
github.com ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQCj7ndNxQowgcQnjshcLrqPEiiphnt+VTTvDP6mHBL9j1aNUkY4Ue1gvwnGLVlOhGeYrnZaMgRK6+PKCUXaDbC7qtbW8gIkhL7aGCsOr/C56SJMy/BCZfxd1nWzAOxSDPgVsmerOBYfNqltV9/hWCqBywINIR+5dIg6JTJ72pcEpEjcYgXkE2YEFXV1JHnsKgbLWNlhScqb2UmyRkQyytRLtL+38TGxkxCflmO+5Z8CSSNY7GidjMIZ7Q4zMjA2n1nGrlTDkzwDCsw+wqFPGQA179cnfGWOWRVruj16z6XyvxvjJwbz0wQZ75XK5tKSb7FNyeIEs4TT4jk+S4dhPeAUC5y+bDYirYgM4GC7uEnztnZyaVWQ7B381AK4Qdrwt51ZqExKbQpTUNn+EjqoTwvqNj4kqx5QUCI0ThS/YkOxJCXmPUWZbhjpCg56i+2aB6CmK2JGhn57K5mj0MNdBXA4/WnwH6XoPWJzK5Nyu2zB3nAZp+S5hpQs+p1vN1/wsjk=
KEYS
# Those keys alone: not the runner image's own list too.
ssh="ssh -i $key -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$hosts -o GlobalKnownHostsFile=/dev/null"
if ! GIT_SSH_COMMAND="$ssh" git clone -q --depth 1 "git@github.com:$repo.git" "$d"; then
	echo "::error::Can't clone $repo with DISCORD_SDK_DEPLOY_KEY: is the deploy key still there? (CONTRIBUTING, Signing and Homebrew, step 7)"
	exit 1
fi
rm -f "$key"
if ! echo "$sum  $d/$zip" | shasum -a 256 -c -; then
	echo "::error::$repo has no $zip of the SHA-256 discord-sdk.sh names (CONTRIBUTING, Signing and Homebrew, step 7)"
	exit 1
fi
unzip -q "$d/$zip" -d "$d"
echo "MIXMUSIC_DISCORD_SDK=$d/discord_social_sdk" >>"$GITHUB_ENV"
