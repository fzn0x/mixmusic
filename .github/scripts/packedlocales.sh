# Sourced by the release's build scripts (build.sh, android-build.sh):
# packs the catalogs of locales/more/ into locales/more.zip, and adds the
# tag packedlocales to GOFLAGS, whose builds embed that in their place,
# 9 MB of JSON as under 2 MB of every binary (#1078). mygo build takes
# the tags of GOFLAGS among its own.
go run ./tools/packlocales || return 1
case " ${GOFLAGS:-} " in
*" -tags="* | *" --tags="*)
	GOFLAGS="$(printf '%s' "$GOFLAGS" | sed -E 's/(^| )(-{1,2}tags=)([^ ]+)/\1\2\3,packedlocales/')"
	;;
*) GOFLAGS="${GOFLAGS:+$GOFLAGS }-tags=packedlocales" ;;
esac
export GOFLAGS
