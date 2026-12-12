#!/bin/sh
# Makes the HDR light the page borrows (see hdr.go): solid grey at PQ code value 0.75, about
# 1000 nits, as an AVIF image and as AV1 and HEVC videos. Needs ffmpeg (with libsvtav1 and
# libx265) and avifenc.
set -e
cd "$(dirname "$0")"
grey=0xbfbfbf
tags="-color_primaries bt2020 -color_trc smpte2084 -colorspace bt2020nc"
ffmpeg -y -loglevel error -f lavfi -i "color=c=$grey:s=16x16" -frames:v 1 glow.png
avifenc --depth 10 --yuv 444 --cicp 9/16/9 --ignore-icc -q 90 glow.png glow.avif > /dev/null
rm glow.png
ffmpeg -y -loglevel error -f lavfi -i "color=c=$grey:s=128x128:r=10:d=2" -pix_fmt yuv420p10le $tags \
  -c:v libsvtav1 -svtav1-params "color-primaries=9:transfer-characteristics=16:matrix-coefficients=9" glow-av1.mp4 2> /dev/null
ffmpeg -y -loglevel error -f lavfi -i "color=c=$grey:s=128x128:r=10:d=2" -pix_fmt yuv420p10le $tags \
  -c:v libx265 -tag:v hvc1 -x265-params "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:hdr10=1" glow-hevc.mp4
