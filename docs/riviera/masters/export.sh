#!/usr/bin/env bash
set -euo pipefail

caller_dir="$(pwd)"
script_dir="$(cd "$(dirname "$0")" && pwd)"
cd "$script_dir"

if command -v magick >/dev/null 2>&1; then
  IM=magick
elif command -v convert >/dev/null 2>&1; then
  IM=convert
else
  echo "error: ImageMagick (magick or convert) is required" >&2
  exit 1
fi
if ! command -v ffmpeg >/dev/null 2>&1; then
  echo "error: ffmpeg with libaom-av1 is required" >&2
  exit 1
fi

if [ $# -ge 1 ]; then
  case "$1" in
    /*) out="$1" ;;
    *) out="$caller_dir/$1" ;;
  esac
else
  out="$(mktemp -d ./export-XXXXXXXX)"
fi
mkdir -p "$out"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
echo "$out"

encode_pair() {
  local src="$1"
  local dest_base="$2"
  local avif_crf="$3"
  local webp_q="$4"

  # Preserve sRGB full-range colorimetry via BT.709 nclx tags so browsers match the PNG master.
  ffmpeg -y -loglevel error -i "$src" \
    -vf "scale=in_range=full:out_range=full:out_color_matrix=bt709,format=yuv444p,setparams=range=pc:colorspace=bt709:color_primaries=bt709:color_trc=iec61966-2-1" \
    -c:v libaom-av1 -still-picture 1 -cpu-used 4 -crf "$avif_crf" \
    -color_range pc -colorspace bt709 -color_primaries bt709 -color_trc iec61966-2-1 \
    "${dest_base}.avif"

  "$IM" "$src" -strip -quality "$webp_q" -define webp:method=6 -define webp:use-sharp-yuv=true "${dest_base}.webp"
}

for n in lobby matching settlement defeat waiting table; do
  case "$n" in
    lobby|waiting) src=lobby-matching.png; y=1 ;;
    matching) src=lobby-matching.png; y=446 ;;
    settlement) src=victory-defeat.png; y=1 ;;
    defeat) src=victory-defeat.png; y=446 ;;
  esac
  if [ "$n" != table ]; then
    "$IM" "$src" -crop "1774x439+0+$y" +repage "$work/strip.png"
    avif_crf=26
    webp_q=75
  else
    avif_crf=22
    webp_q=78
  fi

  for v in 1600 960 portrait-900; do
    base="$work/base.png"
    dest_base="$out/scene-$n-$v"

    if [ "$n" = table ]; then
      case "$v" in
        1600) cp table.png "$base" ;;
        960) "$IM" table.png -filter Lanczos -resize 960x540! "$base" ;;
        portrait-900) cp table-portrait.png "$base" ;;
      esac
    elif [ "$n" = waiting ] && [ "$v" = portrait-900 ]; then
      cp waiting-portrait.png "$base"
    elif [ "$v" = portrait-900 ]; then
      if [ "$n" = matching ]; then
        "$IM" "$work/strip.png" -crop 960x439+175+0 +repage "$base"
      else
        "$IM" "$work/strip.png" -crop 816x439+0+0 +repage "$base"
      fi
    elif [ "$n" = matching ]; then
      case "$v" in
        1600) "$IM" "$work/strip.png" -crop 1400x439+30+0 +repage "$base" ;;
        960) "$IM" "$work/strip.png" -crop 1400x439+30+0 +repage -filter Lanczos -resize 960x301! "$base" ;;
      esac
    elif [ "$n" = waiting ]; then
      case "$v" in
        1600) "$IM" "$work/strip.png" -flop "$base" ;;
        960) "$IM" "$work/strip.png" -flop -filter Lanczos -resize 960x238! "$base" ;;
      esac
    else
      case "$v" in
        1600) "$IM" "$work/strip.png" -crop 1520x439+0+0 +repage "$base" ;;
        960) "$IM" "$work/strip.png" -crop 1520x439+0+0 +repage -filter Lanczos -resize 960x277! "$base" ;;
      esac
    fi

    encode_pair "$base" "$dest_base" "$avif_crf" "$webp_q"
  done
done
