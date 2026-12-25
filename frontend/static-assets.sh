#!/bin/sh
set -eu

cd "${2:?expected static resource directory}"
case "$1" in
  normalize)
    # Vite can preserve restrictive modes from the build host's public/ tree.
    find . -type d -exec chmod 0755 {} +
    find . -type f -exec chmod 0644 {} +
    ;;
  check)
    # Run as nginx in the final stage. Also reject links outside the checked tree.
    invalid=$(find . ! \( -type d -perm 0755 -o -type f -perm 0644 \))
    if [ -n "$invalid" ]; then
      printf 'Unexpected static asset permissions or file type:\n%s\n' "$invalid" >&2
      exit 1
    fi
    sprite=$(sed -n 's|.*src="[^"]*\(tdesign-icons/[^"]*/fonts/index\.js\)".*|\1|p' index.html)
    if [ -z "$sprite" ]; then
      echo "Missing offline TDesign script reference in index.html" >&2
      exit 1
    fi
    for asset in "$sprite" config.js favicon.ico weknora-widget.js api-contract.html; do
      if [ ! -r "$asset" ] || [ ! -s "$asset" ]; then
        echo "Missing, empty or unreadable static asset: $asset" >&2
        exit 1
      fi
    done
    ;;
  *) exit 2 ;;
esac
