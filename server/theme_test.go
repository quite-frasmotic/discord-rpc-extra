package main

import (
	"image/color"
	"strings"
	"testing"
)

func TestParseTheme(t *testing.T) {
	env := map[string]string{"ACCENT_COLOUR": "#ff8800", "BACKGROUND_COLOUR": "123"}
	got, err := parseTheme(func(k string) string { return env[k] })
	want := defaultTheme
	want.Accent, want.Background = color.RGBA{0xff, 0x88, 0x00, 0xff}, color.RGBA{0x11, 0x22, 0x33, 0xff}
	if err != nil || got != want {
		t.Errorf("got %v, %v", got, err)
	}
	for _, bad := range []string{"red", "#12345", "#1234567", "#ggg", "#0x1234"} {
		env["TEXT_COLOUR"] = bad
		if _, err := parseTheme(func(k string) string { return env[k] }); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The pages, previews and videos use the colours set.
func TestThemeUsed(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	colours := defaultTheme
	colours.Accent, colours.Background = color.RGBA{0xff, 0x88, 0x00, 0xff}, color.RGBA{0x11, 0x22, 0x33, 0xff}
	themed := newServer(config{Theme: colours}, srv.navidrome)
	for _, page := range []string{themed.listenHTML, themed.songHTML} {
		if !strings.Contains(page, "--bg: #112233; --fg: #e6edf3; --accent: #ff8800; --accent-rgb: 255, 136, 0;") || strings.Contains(page, themeMark) {
			t.Error("page colours not set")
		}
	}
	if !strings.Contains(srv.songHTML, "--accent: #03f807;") {
		t.Error("default colours not set")
	}
	if c := drawPreview("x", false, themed.palette).At(0, 0); c != colours.Background {
		t.Errorf("preview background %v", c)
	}
	if themed.videos.name("x") == srv.videos.name("x") {
		t.Error("videos in other colours share a name")
	}
	if tags := themed.pictureTags("", false, "", ""); tags[len(tags)-1].content != "#ff8800" {
		t.Errorf("theme-color %v", tags[len(tags)-1])
	}
}
