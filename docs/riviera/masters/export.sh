#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out=$(mktemp -d ./export-XXXXXXXX)
echo "$out"
for n in lobby matching settlement defeat waiting table; do
  case "$n" in
    lobby|waiting) src=lobby-matching.png; y=1;;
    matching) src=lobby-matching.png; y=446;;
    settlement) src=victory-defeat.png; y=1;;
    defeat) src=victory-defeat.png; y=446;;
  esac
  if [ "$n" != table ]; then
    convert "$src" -crop 1774x439+0+$y +repage "$out/strip.png"
  fi
  for v in 1600 960 portrait-900; do
    dest="$out/scene-$n-$v.webp"
    case "$v" in
      1600) size=1600x900; budget=73728; quality=56;;
      960) size=960x540; budget=40960; quality=68;;
      portrait-900) size=900x1600; budget=61440; quality=66;;
    esac
    if [ "$n" = table ]; then
      src=table.png
      if [ "$v" = portrait-900 ]; then src=table-portrait.png; fi
      convert "$src" -resize "$size!" -depth 8 png:- | convert - -strip -quality "$quality" -define webp:method=6 "$dest"
      continue
    fi
    if [ "$v" = portrait-900 ] && [ "$n" = waiting ]; then
      convert waiting-portrait.png -resize '900x1600^' -gravity center -extent "$size" "$out/base.png"
    else
      if [ "$v" = portrait-900 ]; then
        args=(-crop 816x439+0+0 +repage -resize 900x)
        if [ "$n" = matching ]; then args=(-crop 960x439+175+0 +repage -resize 900x); fi
      elif [ "$n" = matching ]; then args=(-crop 1400x439+30+0 +repage -resize "${v}x")
      elif [ "$n" = waiting ]; then args=(-flop -resize "${v}x")
      else args=(-crop 1520x439+0+0 +repage -resize "${v}x")
      fi
      convert "$out/strip.png" "${args[@]}" -gravity north -background '#052449' -extent "$size" "$out/base.png"
    fi
    convert "$out/base.png" -strip -quality 82 -define webp:target-size=$((budget-2048)) -define webp:method=6 -define webp:pass=5 "$dest"
  done
done
rm "$out/strip.png" "$out/base.png"
