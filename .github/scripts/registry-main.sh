#!/usr/bin/env bash
# Lists the Registry workflow's add-ons on main. MixMusic reads the
# marketplace's list from main's community/registry-2.json, which the step
# before this wrote of the run's commit with go run ./tools/registry. When
# that lists the add-ons otherwise than main does, as after a pull request
# that added a theme without writing it, one sent from the website's Make a
# theme page or GitHub's web editor (#1936), this commits it to main, once
# the add-ons' files are on the registry branch.
#
# It pushes with the secret REGISTRY_DEPLOY_KEY, here as DEPLOY_KEY: a deploy
# key that may write, which main's ruleset lets by without its checks
# (CONTRIBUTING, Signing and Homebrew, step 8). GITHUB_TOKEN's pushes are
# refused there, and start no workflow, where the key's push starts CI, and
# this workflow again, which then finds main's list as it writes it.
#
# When a commit on main after the run's changes a path the workflow runs
# for, the add-ons of which are among them, its own run lists them instead
# (newest.sh's laterChanges). When main moved on without one, the list goes
# on top of main's newest commit, whose add-ons are the run's. A push that
# loses a race to another is tried again, up to 5 times.
#
#   DEPLOY_KEY=… bash .github/scripts/registry-main.sh
#
# PUSH_URL, a repository a test pushes to instead, takes no key.
set -euo pipefail

list=community/registry-2.json
if git diff --quiet -- "$list"; then
	echo "main's registry-2.json lists these add-ons already."
	exit 0
fi
# shellcheck source=newest.sh
. .github/scripts/newest.sh

url="${PUSH_URL:-}"
if [ -z "$url" ]; then
	if [ -z "${DEPLOY_KEY:-}" ]; then
		echo "::error::main's registry-2.json doesn't list the add-ons as they are, and there is no REGISTRY_DEPLOY_KEY secret to push it with (CONTRIBUTING, Signing and Homebrew, step 8). Until there is, a pull request commits what go run ./tools/registry writes."
		exit 1
	fi
	url="git@github.com:$GITHUB_REPOSITORY.git"
	key="$RUNNER_TEMP/registry-key"
	hosts="$RUNNER_TEMP/registry-hosts"
	trap 'rm -f "$key"' EXIT
	(umask 077 && printf '%s\n' "$DEPLOY_KEY" >"$key")
	# GitHub's SSH host keys, as https://api.github.com/meta lists them.
	cat >"$hosts" <<'KEYS'
github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl
github.com ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=
github.com ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQCj7ndNxQowgcQnjshcLrqPEiiphnt+VTTvDP6mHBL9j1aNUkY4Ue1gvwnGLVlOhGeYrnZaMgRK6+PKCUXaDbC7qtbW8gIkhL7aGCsOr/C56SJMy/BCZfxd1nWzAOxSDPgVsmerOBYfNqltV9/hWCqBywINIR+5dIg6JTJ72pcEpEjcYgXkE2YEFXV1JHnsKgbLWNlhScqb2UmyRkQyytRLtL+38TGxkxCflmO+5Z8CSSNY7GidjMIZ7Q4zMjA2n1nGrlTDkzwDCsw+wqFPGQA179cnfGWOWRVruj16z6XyvxvjJwbz0wQZ75XK5tKSb7FNyeIEs4TT4jk+S4dhPeAUC5y+bDYirYgM4GC7uEnztnZyaVWQ7B381AK4Qdrwt51ZqExKbQpTUNn+EjqoTwvqNj4kqx5QUCI0ThS/YkOxJCXmPUWZbhjpCg56i+2aB6CmK2JGhn57K5mj0MNdBXA4/WnwH6XoPWJzK5Nyu2zB3nAZp+S5hpQs+p1vN1/wsjk=
KEYS
	# Those keys alone: not the runner image's own list too.
	export GIT_SSH_COMMAND="ssh -i $key -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$hosts -o GlobalKnownHostsFile=/dev/null"
fi

tree="$RUNNER_TEMP/registry-main"
for try in 1 2 3 4 5; do
	[ "$try" -gt 1 ] && sleep 5
	if [ -d "$tree" ]; then
		git worktree remove --force "$tree"
	fi
	if ! git fetch --quiet --no-tags --depth=1 origin refs/heads/main; then
		continue
	fi
	head="$(git rev-parse FETCH_HEAD)"
	if [ "$head" != "$GITHUB_SHA" ] && laterChanges "$head"; then
		echo "::notice::main moved on to ${head:0:8}, whose run lists the add-ons instead."
		exit 0
	fi
	git worktree add --quiet --detach "$tree" "$head"
	cp "$list" "$tree/$list"
	if git -C "$tree" diff --quiet -- "$list"; then
		echo "main's registry-2.json lists these add-ons already."
		exit 0
	fi
	git -C "$tree" -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
		commit -q -m "chore(community): registry-2.json lists the add-ons of ${GITHUB_SHA::7}" -- "$list"
	if git -C "$tree" push --quiet "$url" HEAD:refs/heads/main; then
		git -C "$tree" show --stat --format="%h %s" HEAD
		exit 0
	fi
done
echo "::error::Couldn't push registry-2.json to main, 5 times: is REGISTRY_DEPLOY_KEY a deploy key that may write, with deploy keys in the bypass list of main's ruleset? (CONTRIBUTING, Signing and Homebrew, step 8)"
exit 1
