# Sourced by the release's build scripts (build.sh, android-build.sh):
# links the Discord application of DISCORD_APP_ID, the repository's secret
# of that name, into the build as MixMusic's own, the one Discord names
# beside what plays (internal/settings' DefaultDiscordAppID). Discord's
# Developer Terms, 2(d), keep an application's ID out of open-source code,
# so the source has none: a build without the variable, as CI's, Flathub's,
# Nix's and a contributor's, shows what plays only as an application whose
# ID the user pastes in Settings › Desktop. A value that is no ID, a
# number of 15 to 22 digits, stops the build rather than leave it out.
if [ -n "${DISCORD_APP_ID:-}" ]; then
	discord_app="$(printf '%s' "$DISCORD_APP_ID" | tr -d '[:space:]')"
	if ! printf '%s' "$discord_app" | grep -Eq '^[0-9]{15,22}$'; then
		echo "DISCORD_APP_ID is no Discord application ID, a number of 15 to 22 digits." >&2
		return 1
	fi
	MYGO_LDFLAGS="${MYGO_LDFLAGS:+$MYGO_LDFLAGS }-X github.com/fzn0x/mixmusic/internal/settings.DefaultDiscordAppID=$discord_app"
	export MYGO_LDFLAGS
	unset discord_app
fi
