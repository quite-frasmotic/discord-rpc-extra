#!/bin/sh
# Makes the HDR light the page borrows (see hdr.go): solid white at the brightest PQ codes, so
# screens show it as bright as they can, as AV1 and HEVC videos. Needs ffmpeg with libsvtav1 and
# libx265.
set -e
cd "$(dirname "$0")"
tags="-color_primaries bt2020 -color_trc smpte2084 -colorspace bt2020nc"
source="color=c=0xffffff:s=128x128:r=10:d=2"
ffmpeg -y -loglevel error -f lavfi -i "$source" -pix_fmt yuv420p10le $tags \
  -c:v libsvtav1 -svtav1-params "color-primaries=9:transfer-characteristics=16:matrix-coefficients=9" glow-av1.mp4 2> /dev/null
ffmpeg -y -loglevel error -f lavfi -i "$source" -pix_fmt yuv420p10le $tags \
  -c:v libx265 -tag:v hvc1 -x265-params "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:hdr10=1" glow-hevc.mp4
