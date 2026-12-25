#!/bin/sh
set -eu
script=$(dirname "$0")/static-assets.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sprite=tdesign-icons/0.4.1/fonts/index.js
mkdir -p "$tmp/tdesign-icons/0.4.1/fonts"
printf '<script src="./%s"></script>\n' "$sprite" > "$tmp/index.html"
for file in "$sprite" config.js favicon.ico weknora-widget.js api-contract.html; do
  echo fixture > "$tmp/$file"
done

expect_failure() {
  if error=$(sh "$script" check "$tmp" 2>&1); then
    echo "Expected rejection of $1" >&2
    exit 1
  fi
  printf '%s\n' "$error" | grep -F "$1"
}
chmod 0770 "$tmp/$sprite"
expect_failure "$sprite"
sh "$script" normalize "$tmp"
sh "$script" check "$tmp"
chmod 0700 "$tmp/tdesign-icons"
expect_failure tdesign-icons
sh "$script" normalize "$tmp"
rm "$tmp/$sprite"
expect_failure "$sprite"
