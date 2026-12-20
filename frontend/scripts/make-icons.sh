#!/bin/sh
# Regenerates the committed PWA icons in frontend/public/icons from the same
# drawing as public/favicon.svg (four strata bands on the app's ground colour).
# Needs rsvg-convert (librsvg). Run from anywhere: sh frontend/scripts/make-icons.sh
#
# The PNGs are committed, so neither the build nor the Docker image needs
# this tool. Run it only when the icon changes.
set -eu

out="$(cd "$(dirname "$0")/.." && pwd)/public/icons"
mkdir -p "$out"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# icon <file> <pixels> <corner radius, 0-16 of a 32 unit box> <scale of the bands>
#
# The bands are drawn in a 32x32 box and scaled about its centre. A maskable
# icon is cropped to a circle or squircle by the launcher, so its bands stay
# inside the middle 80%; iOS rounds the apple-touch icon itself and shows
# black behind any transparency, so that one is a full opaque square.
icon() {
  cat > "$tmp/icon.svg" <<EOF
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
  <rect width="32" height="32" rx="$3" fill="#14171c"/>
  <g transform="translate(16 16) scale($4) translate(-16 -16)">
    <rect x="6" y="7" width="20" height="4" fill="#f4b942"/>
    <rect x="6" y="12.5" width="20" height="2.5" fill="#c48f2c"/>
    <rect x="6" y="16.5" width="20" height="5" fill="#8a6524"/>
    <rect x="6" y="23" width="20" height="2" fill="#5a4520"/>
  </g>
</svg>
EOF
  rsvg-convert --width "$2" --height "$2" "$tmp/icon.svg" --output "$out/$1"
}

icon icon-192.png          192 6 1
icon icon-512.png          512 6 1
icon icon-maskable-512.png 512 0 0.72
icon apple-touch-icon.png  180 0 0.9

ls -l "$out"
