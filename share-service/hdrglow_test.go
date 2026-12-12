package main

import (
	"context"
	"image/color"
	"os/exec"
	"testing"
)

func TestPQYCbCr(t *testing.T) {
	y, cb, cr := pqYCbCr(color.RGBA{255, 255, 255, 255})
	if y != 723 || cb != 512 || cr != 512 { // 1000 nits is PQ 0.7518, as the white glow
		t.Errorf("white is %d, %d, %d", y, cb, cr)
	}
	if y, cb, cr := pqYCbCr(color.RGBA{0x03, 0xf8, 0x07, 0xff}); cb >= 512 || cr >= 512 || y <= 400 {
		t.Errorf("green is %d, %d, %d", y, cb, cr)
	}
}

func TestMakeGlow(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	video, err := makeGlow(context.Background(), color.RGBA{0x03, 0xf8, 0x07, 0xff})
	if err != nil || len(video) < 100 {
		t.Fatalf("makeGlow: %d bytes, %v", len(video), err)
	}
}
