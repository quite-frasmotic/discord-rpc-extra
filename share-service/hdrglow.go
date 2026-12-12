package main

// The accent colour's HDR light, for cover mode's glints (hdr.go): a short video of nothing but the
// accent colour, as bright as PQ codes, as the white glow is (hdr/make-glow.sh), so screens show it
// as bright as they can. It is in BT.2020 with PQ. The colour is
// set when the service starts, so ffmpeg makes the video the first time it is asked for.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image/color"
	"log"
	"math"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	glowSize   = 128     // pixels each way
	glowFrames = 20      // at 10 fps
	peakNits   = 10000.0 // the brightest PQ codes
)

// glowMaker makes the accent's video once, and keeps it, or why it could not.
type glowMaker struct {
	once  sync.Once
	video []byte
	err   error
}

// serveAccentGlow serves the accent colour's video, made on the first request.
func (s *Server) serveAccentGlow(w http.ResponseWriter, r *http.Request) {
	s.accentGlow.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		s.accentGlow.video, s.accentGlow.err = makeGlow(ctx, s.cfg.Theme.Accent)
	})
	if s.accentGlow.err != nil {
		log.Printf("[hdr] accent glow: %v", s.accentGlow.err)
		text(w, http.StatusNotFound, "Not found")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, "accent.mp4", time.Time{}, bytes.NewReader(s.accentGlow.video))
}

// makeGlow encodes a video of the colour c, with the first encoder that ffmpeg has.
func makeGlow(ctx context.Context, c color.RGBA) ([]byte, error) {
	frame := glowFrame(c)
	var err error
	for _, encoder := range [][]string{{"-c:v", "libsvtav1"}, {"-c:v", "libaom-av1", "-cpu-used", "8"}, {"-c:v", "libx265", "-tag:v", "hvc1"}} {
		var video []byte
		if video, err = encodeGlow(ctx, frame, encoder); err == nil {
			return video, nil
		}
	}
	return nil, err
}

func encodeGlow(ctx context.Context, frame []byte, encoder []string) ([]byte, error) {
	out, err := os.CreateTemp("", "glow-*.mp4")
	if err != nil {
		return nil, err
	}
	out.Close()
	defer os.Remove(out.Name())
	colour := []string{"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc", "-color_range", "tv"}
	args := append([]string{"-y", "-f", "rawvideo", "-pix_fmt", "yuv420p10le", "-s", fmt.Sprintf("%dx%d", glowSize, glowSize), "-r", "10"}, colour...)
	args = append(append(append(args, "-i", "-"), encoder...), colour...)
	args = append(args, "-pix_fmt", "yuv420p10le", "-movflags", "+faststart", "-f", "mp4", out.Name())
	cmd := ffmpeg(ctx, args...)
	cmd.Stdin = bytes.NewReader(bytes.Repeat(frame, glowFrames))
	if err := ffmpegError(cmd, cmd.Run()); err != nil {
		return nil, err
	}
	return os.ReadFile(out.Name())
}

// glowFrame is one frame of the colour c, as 10-bit 4:2:0 YCbCr in BT.2020 with PQ, limited range.
func glowFrame(c color.RGBA) []byte {
	y, cb, cr := pqYCbCr(c)
	luma, chroma := glowSize*glowSize, glowSize*glowSize/4
	frame := make([]byte, 0, 2*(luma+2*chroma))
	for i, n := range []int{luma, chroma, chroma} {
		value := []uint16{y, cb, cr}[i]
		for range n {
			frame = binary.LittleEndian.AppendUint16(frame, value)
		}
	}
	return frame
}

// pqYCbCr turns an sRGB colour into BT.2020 light, brightened until its strongest part is at the
// peak, and that into PQ-coded YCbCr code values.
func pqYCbCr(c color.RGBA) (y, cb, cr uint16) {
	linear := [3]float64{srgbToLinear(c.R), srgbToLinear(c.G), srgbToLinear(c.B)}
	toBT2020 := [3][3]float64{{0.6274, 0.3293, 0.0433}, {0.0691, 0.9195, 0.0114}, {0.0164, 0.0880, 0.8956}}
	var light [3]float64
	for i, row := range toBT2020 {
		light[i] = row[0]*linear[0] + row[1]*linear[1] + row[2]*linear[2]
	}
	strongest := math.Max(light[0], math.Max(light[1], light[2]))
	var coded [3]float64
	for i := range light {
		coded[i] = pq(light[i] / math.Max(strongest, 1e-6) * peakNits)
	}
	const kr, kb = 0.2627, 0.0593
	luma := kr*coded[0] + (1-kr-kb)*coded[1] + kb*coded[2]
	code := func(v, scale, offset float64) uint16 { return uint16(math.Round(offset + scale*v)) }
	return code(luma, 876, 64), code((coded[2]-luma)/(2*(1-kb)), 896, 512), code((coded[0]-luma)/(2*(1-kr)), 896, 512)
}

func srgbToLinear(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// pq codes light in nits as SMPTE ST 2084 does, 0 to 1.
func pq(nits float64) float64 {
	const m1, m2, c1, c2, c3 = 0.1593017578125, 78.84375, 0.8359375, 18.8515625, 18.6875
	l := math.Pow(math.Max(0, nits)/10000, m1)
	return math.Pow((c1+c2*l)/(1+c3*l), m2)
}
