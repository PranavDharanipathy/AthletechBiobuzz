#!/bin/sh
# runs go/.bb's bb, which rebuilds itself when its sources changed (go/internal/cycle/build)
case $0 in
*/*) d=${0%/*} ;;
*) d=. ;;
esac
[ -L "$0" ] && d=$(cd "$(dirname "$(readlink "$0")")" && pwd)
unset BB_ROOT BB_SAME #this folder's bb is about this folder, whatever started it
# a shell that an app started, not a terminal, has a short PATH: the usual places of Go (and brew's ffmpeg), as in build/golang.go
case "$PATH:" in
*/Go/bin:* | */usr/local/go/bin:* | */opt/homebrew/bin:*) ;;
*)
	for p in "$HOME/sdk/go/bin" /usr/local/go/bin /opt/homebrew/bin /usr/local/bin /usr/lib/go/bin /snap/bin "/c/Program Files/Go/bin"; do
		if [ -x "$p/go" ] || [ -x "$p/go.exe" ]; then PATH="$PATH:$p"; fi
	done
	export PATH
	;;
esac
x=
[ -r "$d/go/.bb/bb.current" ] && read -r x <"$d/go/.bb/bb.current"
[ -n "$x" ] && [ -x "$d/go/.bb/$x" ] && exec "$d/go/.bb/$x" "$@"
command -v go >/dev/null || { echo "bb needs Go 1.27 or newer: https://go.dev/dl" >&2; exit 2; }
BB_CWD=$(pwd -W 2>/dev/null || pwd)
BB_BOOT=$(cd "$d/go" && { pwd -W 2>/dev/null || pwd; }) || exit 2
export BB_CWD BB_BOOT
f=-buildvcs=false
[ "$(go env GOARCH)" = amd64 ] || f="$f -gcflags=all=-d=fmahash=qn" # as every later build, or all of Go is compiled twice
export GOENV=off GOFLAGS="$f" CGO_ENABLED=0 GOOS= GOARCH= GOWORK=off
exec go run -C "$BB_BOOT" ./cmd/bb "$@"
