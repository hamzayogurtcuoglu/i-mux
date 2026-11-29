#!/bin/sh
# Install imux: https://github.com/hamzayogurtcuoglu/i-mux
#
#   curl -fsSL https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.sh | sh
#
# Works on macOS, Linux and Windows through WSL. Options (after `sh -s --`
# when piping, e.g. `curl ... | sh -s -- --no-font`):
#   --prefix DIR       install directory (default ~/.local/bin; env IMUX_INSTALL_DIR)
#   --version vX.Y.Z   install this release instead of the latest (env IMUX_VERSION)
#   --yes              accepted for older scripts (nothing asks any more)
#   --no-modify-path   do not add the install directory to your shell profile
#   --no-font          do not install the Nerd Font (env IMUX_NO_FONT=1)
#
# Downloads the release for this OS and architecture, verifies its sha256
# against checksums.txt, installs imux and the i-mux-core engine (both or
# neither), and puts the install directory on PATH in your shell profile; no
# other multiplexer is needed, i-mux runs on imux-core (D87). Then it installs the Nerd Font the
# sidebar's icons need (D90) (imux font install: for your user only; on WSL in
# Windows, where the terminal runs, with Windows Terminal and VS Code set).
set -eu

REPO="hamzayogurtcuoglu/i-mux"
PREFIX="${IMUX_INSTALL_DIR:-${HOME}/.local/bin}"
VERSION="${IMUX_VERSION:-}"
MODIFY_PATH=1
FONT=1
[ "${IMUX_NO_FONT:-}" = 1 ] && FONT=0
BASE_URL="${IMUX_INSTALL_BASE_URL:-https://github.com/${REPO}/releases/download}"

say() { printf '%s\n' "$*"; }
die() {
	printf 'imux install: %s\n' "$*" >&2
	exit 1
}

while [ $# -gt 0 ]; do
	case "$1" in
	--prefix)
		[ $# -ge 2 ] || die "--prefix needs a directory"
		PREFIX="$2"
		shift 2
		;;
	--prefix=*)
		PREFIX="${1#--prefix=}"
		shift
		;;
	--version)
		[ $# -ge 2 ] || die "--version needs a tag like v0.1.0"
		VERSION="$2"
		shift 2
		;;
	--version=*)
		VERSION="${1#--version=}"
		shift
		;;
	-y | --yes)
		shift # accepted for older scripts: nothing asks any more
		;;
	--no-modify-path)
		MODIFY_PATH=0
		shift
		;;
	--no-font)
		FONT=0
		shift
		;;
	-h | --help)
		sed -n '2,20p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*) die "unknown option: $1" ;;
	esac
done

have() { command -v "$1" >/dev/null 2>&1; }

fetch() { # fetch URL FILE
	if have curl; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif have wget; then
		wget -q -O "$2" "$1"
	else
		die "neither curl nor wget is installed"
	fi
}

sha256() {
	if have sha256sum; then
		sha256sum "$1" | cut -d' ' -f1
	elif have shasum; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		die "neither sha256sum nor shasum is installed"
	fi
}

# latest_tag prints the newest release tag. It follows the redirect of
# /releases/latest, which has no rate limit, and falls back to the API.
latest_tag() {
	url="https://github.com/${REPO}/releases/latest"
	final=""
	if have curl; then
		final=$(curl -fsSLI --retry 3 -o /dev/null -w '%{url_effective}' "$url" 2>/dev/null) || final=""
	elif have wget; then
		final=$(wget -q -S --spider "$url" 2>&1 | awk 'tolower($1) == "location:" { loc = $2 } END { print loc }' | tr -d '\r') || final=""
	fi
	case "$final" in
	*/releases/tag/*)
		printf '%s\n' "${final##*/}"
		return 0
		;;
	esac
	tmpv=$(mktemp)
	if fetch "https://api.github.com/repos/${REPO}/releases/latest" "$tmpv" 2>/dev/null; then
		sed -n 's/.*"tag_name"[^"]*"\([^"]*\)".*/\1/p' "$tmpv" | head -n 1
	fi
	rm -f "$tmpv"
}

os=$(uname -s)
case "$os" in
Darwin) os=darwin ;;
Linux) os=linux ;;
MINGW* | MSYS* | CYGWIN*) die "Windows is supported through WSL: open a WSL terminal and run this again" ;;
*) die "unsupported OS: $os (imux runs on macOS and Linux; on Windows use WSL)" ;;
esac
arch=$(uname -m)
case "$arch" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) die "unsupported architecture: $arch" ;;
esac
platform="${os}/${arch}"
if [ "$os" = linux ] && grep -qi microsoft /proc/version 2>/dev/null; then
	platform="${platform} (WSL)"
fi

if [ -z "$VERSION" ]; then
	VERSION=$(latest_tag)
	[ -n "$VERSION" ] || die "could not find the latest release of ${REPO}"
fi
case "$VERSION" in
v*) ;;
*) VERSION="v${VERSION}" ;;
esac
num="${VERSION#v}"
archive="imux_${num}_${os}_${arch}.tar.gz"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
say "Downloading imux ${VERSION} for ${platform}..."
fetch "${BASE_URL}/${VERSION}/${archive}" "$tmp/$archive" || die "download failed: ${BASE_URL}/${VERSION}/${archive}"
fetch "${BASE_URL}/${VERSION}/checksums.txt" "$tmp/checksums.txt" || die "download failed: checksums.txt"
want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || die "$archive is not listed in checksums.txt"
got=$(sha256 "$tmp/$archive")
[ "$want" = "$got" ] || die "checksum mismatch for $archive (expected $want, got $got)"
say "Checksum verified."

tar -xzf "$tmp/$archive" -C "$tmp" || die "could not unpack $archive"
[ -f "$tmp/imux" ] || die "$archive has no imux"
# A release with the i-mux-core engine ships it beside imux (D83).
bins=imux
[ -f "$tmp/imux-core" ] && bins="imux-core imux"
mkdir -p "$PREFIX" || die "cannot create $PREFIX"

# The binaries are replaced as one step: each is copied next to its place
# first, then they take their places by rename (a running imux or engine
# server keeps the file it started with); if one cannot, those already
# replaced are put back, so neither changes.
new() { printf '%s/.%s.new.%s' "$PREFIX" "$1" "$$"; }
old() { printf '%s/.%s.old.%s' "$PREFIX" "$1" "$$"; }
undo() { # undo DONE: put back the binaries in DONE and drop the copies
	for b in $1; do
		if [ -e "$(old "$b")" ]; then
			mv -f "$(old "$b")" "$PREFIX/$b" || true
		else
			rm -f "$PREFIX/$b" || true
		fi
	done
	for b in $bins; do rm -f "$(new "$b")" "$(old "$b")" || true; done
}
for b in $bins; do
	if [ -d "$PREFIX/$b" ]; then
		undo ""
		die "$PREFIX/$b is a directory: nothing was installed"
	fi
	if ! { cp "$tmp/$b" "$(new "$b")" && chmod 755 "$(new "$b")"; }; then
		undo ""
		die "cannot install to $PREFIX (use --prefix)"
	fi
	if [ -e "$PREFIX/$b" ] && ! cp "$PREFIX/$b" "$(old "$b")"; then
		undo ""
		die "cannot install to $PREFIX (use --prefix)"
	fi
done
done_bins=""
for b in $bins; do
	if ! mv -f "$(new "$b")" "$PREFIX/$b"; then
		undo "$done_bins"
		die "cannot replace $PREFIX/$b: nothing was installed"
	fi
	done_bins="$done_bins $b"
done
for b in $bins; do rm -f "$(old "$b")"; done
for b in $bins; do say "Installed $PREFIX/$b"; done

# The Nerd Font that ships with i-mux (D94), where imux font install takes it
# from without a download: PREFIX/../share/imux/fonts (~/.local/share/...).
if [ -d "$tmp/fonts" ]; then
	fonts="$(dirname "$PREFIX")/share/imux/fonts"
	if mkdir -p "$fonts" 2>/dev/null && cp "$tmp"/fonts/* "$fonts/" 2>/dev/null; then
		chmod 644 "$fonts"/* 2>/dev/null || true
	else
		say "Could not copy the font to $fonts; imux font install will download it."
	fi
fi

# Put PREFIX on PATH for new terminals by adding one line to the profile of
# the user's login shell. A piped script cannot change the PATH of the shell
# that started it, so the closing message says how to use imux right away.
on_path=0
case ":${PATH}:" in
*":${PREFIX}:"*) on_path=1 ;;
esac
path_note=""
if [ "$on_path" -eq 0 ]; then
	shell_name=$(basename "${SHELL:-sh}")
	case "$shell_name" in
	zsh) profile="${ZDOTDIR:-$HOME}/.zshrc" ;;
	bash)
		if [ "$os" = darwin ]; then
			profile="$HOME/.bash_profile"
		else
			profile="$HOME/.bashrc"
		fi
		;;
	fish) profile="${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/imux.fish" ;;
	*) profile="$HOME/.profile" ;;
	esac
	if [ "$shell_name" = fish ]; then
		line="fish_add_path \"$PREFIX\""
	else
		line="export PATH=\"$PREFIX:\$PATH\""
	fi
	if [ "$MODIFY_PATH" -eq 1 ]; then
		if [ -f "$profile" ] && grep -F "$line" "$profile" >/dev/null 2>&1; then
			say "$PREFIX is already on PATH in $profile"
		elif mkdir -p "$(dirname "$profile")" && printf '\n# Added by the imux installer\n%s\n' "$line" >>"$profile"; then
			say "Added $PREFIX to PATH in $profile"
		else
			say "Could not write $profile. Add this line to your shell profile:"
			say "  $line"
		fi
		path_note="$PREFIX/imux"
	else
		say ""
		say "$PREFIX is not on your PATH. Add this to your shell profile:"
		say "  $line"
	fi
fi

# i-mux runs on its own engine, imux-core, installed beside it (D87). Projects
# an earlier i-mux still runs on the multiplexer it used before move to the
# engine the next time imux starts (T92.3); that program is left as it is.
old=tmux # the multiplexer an earlier i-mux ran on (internal/oldnames)
if have "$old" && "$old" -L imux has-session >/dev/null 2>&1; then
	say ""
	say "i-mux now runs on its own engine: the next imux moves your open projects to it."
fi

# The sidebar's icons need a Nerd Font where the terminal draws text (D34);
# it comes with i-mux, with no question (D90).
if [ "$FONT" -eq 1 ] && ! "$PREFIX/imux" font --check >/dev/null 2>&1; then
	say ""
	say "Installing JetBrainsMono Nerd Font (7 MB, for you only) for the sidebar's icons..."
	"$PREFIX/imux" font install --yes || say "The font was not installed. Try again later with: imux font install"
fi

say ""
if [ -n "$path_note" ]; then
	say "Done. Open a new terminal, then run 'imux' in a project directory."
	say "(In this terminal you can run it now as: $path_note)"
else
	say "Done. Run 'imux' in a project directory ('imux doctor' checks the setup)."
fi
