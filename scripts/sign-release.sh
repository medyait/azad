#!/usr/bin/env bash
# Azad — MedyaIT · designed by Saeed
# Sign releases with a key that stays on YOUR computer. Needs openssl 3 (Linux, macOS with Homebrew openssl,
# Git Bash or WSL on Windows), curl and git. Run it from the repository folder.
#
#   scripts/sign-release.sh keygen          once: makes the key and writes the public half into the repository
#   scripts/sign-release.sh sign v2.9.0     after the release workflow finished for that tag
set -euo pipefail
cd "$(dirname "$0")/.."

KEY=${AZAD_SIGN_KEY:-$HOME/azad-release.key}
PUB=internal/release/release.pub
OPENSSL=${OPENSSL:-openssl}

die() { echo "ERROR: $*" >&2; exit 1; }
help=$("$OPENSSL" pkeyutl -help 2>&1 || true)
[[ "$help" == *-rawin* ]] || die "this openssl cannot sign Ed25519 files; use OpenSSL 3 (set OPENSSL=/path/to/openssl)"

pubkeys() { grep -v '^[[:space:]]*#' "$PUB" | tr -d '\r' | grep -v '^[[:space:]]*$' || true; }

case "${1:-}" in
  keygen)
    [ ! -e "$KEY" ] || die "$KEY already exists; it is not overwritten"
    echo "Choose a passphrase for the key (asked twice, then once more)."
    (umask 077; "$OPENSSL" genpkey -algorithm ed25519 -aes-256-cbc -out "$KEY") || die "no key was made"
    line=$("$OPENSSL" pkey -in "$KEY" -pubout | grep -v -- '-----' | tr -d '\r\n')
    [ -n "$line" ] || die "could not read the public key"
    echo "$line" >> "$PUB"
    all=$(pubkeys | tr '\n' ' ' | sed 's/ *$//')
    sed "s|^RELEASE_KEYS=.*|RELEASE_KEYS=\"$all\"|" install.sh > install.sh.tmp && cat install.sh.tmp > install.sh && rm install.sh.tmp
    echo
    echo "Private key: $KEY"
    echo "  Copy it to a second safe place (a USB stick). Never put it in the repository, GitHub, Telegram or the server."
    echo "  If it is lost, installed servers cannot take further updates without being reinstalled."
    echo "Now commit $PUB and install.sh, then tag the release as usual."
    ;;
  sign)
    tag=${2:-}
    [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "usage: scripts/sign-release.sh sign vX.Y.Z"
    [ -f "$KEY" ] || die "no key at $KEY (set AZAD_SIGN_KEY, or run keygen)"
    [ -n "$(pubkeys)" ] || die "$PUB has no key; run keygen first"
    # Sign only what you tagged yourself: the tag on GitHub must be the commit of your own tag.
    mine=$(git rev-parse -q --verify "refs/tags/$tag^{commit}") || die "you have no local tag $tag"
    theirs=$(git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}" | tail -n 1 | cut -f1)
    [ "$mine" = "$theirs" ] || die "tag $tag on GitHub is not the commit you tagged; do not sign, check your account"
    slug=${AZAD_REPO:-$(git remote get-url origin | sed -E 's#(git@github.com:|https://github.com/)##; s#\.git$##')}
    tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
    base=${AZAD_RELEASE_BASE:-https://github.com/$slug/releases/download}
    curl -fsSL "$base/$tag/checksums.txt" -o "$tmp/sums" || die "no checksums.txt yet; wait for the release workflow"
    echo "Checksums of $tag:"; cat "$tmp/sums"
    { printf 'azad-release %s\n' "$tag"; cat "$tmp/sums"; } > "$tmp/msg"
    "$OPENSSL" pkeyutl -sign -rawin -inkey "$KEY" -in "$tmp/msg" -out "$tmp/checksums.txt.sig" || die "not signed"
    ok=0
    while read -r line; do
      printf -- '-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----\n' "$line" > "$tmp/pub.pem"
      "$OPENSSL" pkeyutl -verify -rawin -pubin -inkey "$tmp/pub.pem" -in "$tmp/msg" -sigfile "$tmp/checksums.txt.sig" >/dev/null 2>&1 && ok=1
    done < <(pubkeys)
    [ "$ok" = 1 ] || die "this key is not one of the keys in $PUB"
    # gh does the upload when it is installed and logged in; otherwise (or if it fails) the file is left here.
    if command -v gh >/dev/null 2>&1 &&
       gh release upload "$tag" "$tmp/checksums.txt.sig" --repo "$slug" --clobber &&
       gh release edit "$tag" --repo "$slug" --prerelease=false --latest; then
      echo "Signed, uploaded and marked as the latest release."
    else
      cp "$tmp/checksums.txt.sig" ./checksums.txt.sig
      echo "Signed: ./checksums.txt.sig"
      echo "Now on https://github.com/$slug/releases/tag/$tag press Edit, drop that file in, untick"
      echo "\"Set as a pre-release\", tick \"Set as the latest release\" and save."
    fi
    ;;
  *) die "usage: scripts/sign-release.sh keygen | sign vX.Y.Z";;
esac
