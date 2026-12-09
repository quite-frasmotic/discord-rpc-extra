package main

// Link previews. When a song page or listen along link is posted in Discord (or another app that
// shows previews), the app's bot gets the page with Open Graph tags that describe it, including a
// picture of the song's cosmos: the visualiser's sky, worked out the way the page's script does it
// (newSky and cosmos in pages.go), so a song looks the same in the preview as on the page.
//
//	/id/<track>/cosmos.png?exp=&sig=           the song page's picture
//	/listen/<user>/cosmos.png?exp=&sig=&id=    the listen along page's, for the song with that ID,
//	                                           with "care to listen with me?" below the sky

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// botRE matches the User-Agents of the bots that fetch link previews (the list fxdrome uses).
var botRE = regexp.MustCompile(`(?i)discordbot|twitterbot|slackbot|slack-imgproxy|telegrambot|whatsapp|facebookexternalhit|facebot|mastodon|misskey|pleroma|akkoma|bluesky|cardyb|linkedinbot|embedly|iframely|revolt|guilded|skypeuripreview|redditbot|vkshare|synapse|matrix`)

// isBot reports whether the request comes from a bot making a link preview. Only bots get the
// preview tags, so pages open without waiting for Navidrome.
func isBot(r *http.Request) bool {
	return botRE.MatchString(r.UserAgent())
}

type metaTag struct{ attr, name, content string }

// headTags writes meta tags for a page's head, leaving out empty ones.
func headTags(tags []metaTag) string {
	var b strings.Builder
	for _, t := range tags {
		if t.content != "" {
			fmt.Fprintf(&b, "<meta %s=\"%s\" content=\"%s\">\n", t.attr, t.name, html.EscapeString(t.content))
		}
	}
	return b.String()
}

// pictureTags show a cosmos picture (large, with the "summary_large_image" card), with the accent
// colour down the side.
func pictureTags(src string, caption bool, alt, card string) []metaTag {
	w, h := previewSize(caption)
	return []metaTag{
		{"name", "twitter:card", card},
		{"property", "og:image", src},
		{"property", "og:image:type", "image/png"},
		{"property", "og:image:width", strconv.Itoa(w)},
		{"property", "og:image:height", strconv.Itoa(h)},
		{"property", "og:image:alt", alt},
		{"name", "theme-color", "#03f807"},
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// songTags describe a song page: the song, its cosmos and its audio, in one of fxdrome's modes
// (EMBED_MODE):
//
//	video        an MP4 of the cosmos picture with the song's audio (video.go), which Discord plays
//	audio-video  the audio file as og:audio and as og:video, with the picture as its first frame
//	audio        the audio file as og:audio (Discord does not play it)
func (s *Server) songTags(r *http.Request, id, exp, sig string) string {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second) // bots give up after 10
	defer cancel()
	info, err := s.lookupSong(ctx, id)
	if err != nil {
		log.Printf("[%s] preview: %v", id, err)
	}
	page := s.selfURL(r) + "/id/" + id
	query := "?exp=" + url.QueryEscape(exp) + "&sig=" + url.QueryEscape(sig)
	song := joinNonEmpty(" - ", info.Artist, info.Title)
	shared := s.sharedLine(ctx, id, exp, sig)
	audio, audioType := page+"/audio"+query, info.ContentType
	if audioType == "" {
		audioType = "audio/mpeg"
	}

	var media []metaTag
	switch s.cfg.EmbedMode {
	case "video":
		if s.videos.ready(id, videoWait) {
			media = videoTags(page+"/video.mp4"+query, "video/mp4")
		}
	case "audio-video":
		media = append(audioTags(audio, audioType), videoTags(audio, audioType)...)
	default:
		media = audioTags(audio, audioType)
	}
	kind, card, oEmbed := "music.song", "summary_large_image", ""
	if (s.cfg.EmbedMode == "video" || s.cfg.EmbedMode == "audio-video") && media != nil {
		kind, card = "video.other", "player"
		if shared != "" {
			// Discord leaves out a video's description, so it comes as oEmbed's author line instead.
			oEmbed = fmt.Sprintf("<link rel=\"alternate\" type=\"application/json+oembed\" href=\"%s\">\n",
				html.EscapeString(page+"/oembed.json"+query))
		}
	}
	// The length and file go in the small line at the top, where a site's name would.
	tags := []metaTag{
		{"property", "og:type", kind},
		{"property", "og:site_name", songDescription(info)},
		{"property", "og:title", song},
		{"property", "og:description", shared},
	}
	tags = append(tags, pictureTags(page+"/cosmos.png"+query, false, joinNonEmpty(" ", "The visualiser's cosmos for", song), card)...)
	return headTags(append(tags, media...)) + oEmbed
}

// sharedLine says who shared a song link, when one of the users playing did: "kira has shared a
// song with you (preview below)", or "".
func (s *Server) sharedLine(ctx context.Context, id, exp, sig string) string {
	if by := songSharer(s.cfg.Secret, id, exp, sig, s.playingUsers(ctx)); by != "" {
		return by + " has shared a song with you (preview below)"
	}
	return ""
}

// songDescription is the line at the top of a song preview: "3:00 - flac/96khz/800kbps file".
func songDescription(info songInfo) string {
	length := ""
	if info.Duration > 0 {
		length = fmt.Sprintf("%d:%02d", info.Duration/60, info.Duration%60)
	}
	file := audioSpec(info)
	if file != "" {
		file += " file"
	}
	return joinNonEmpty(" - ", length, file)
}

// serveOEmbed gives a video preview its description, who shared it, as the oEmbed author line
// Discord shows above the title.
func (s *Server) serveOEmbed(w http.ResponseWriter, r *http.Request, id, exp, sig string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "application/json")
	answer := map[string]string{"version": "1.0", "type": "link"}
	if shared := s.sharedLine(ctx, id, exp, sig); shared != "" {
		answer["author_name"] = shared
	}
	json.NewEncoder(w).Encode(answer)
}

// audioSpec describes a song's file, as "flac/96khz/800kbps", from what Navidrome knows.
func audioSpec(info songInfo) string {
	rate := ""
	if info.SamplingRate > 0 {
		rate = strconv.FormatFloat(float64(info.SamplingRate)/1000, 'f', -1, 64) + "khz"
	}
	bitRate := ""
	if info.BitRate > 0 {
		bitRate = strconv.Itoa(info.BitRate) + "kbps"
	}
	return joinNonEmpty("/", strings.ToLower(info.Suffix), rate, bitRate)
}

func audioTags(src, mime string) []metaTag {
	return []metaTag{
		{"property", "og:audio", src},
		{"property", "og:audio:secure_url", src},
		{"property", "og:audio:type", mime},
	}
}

// videoTags declare the player's size, the picture's, as Discord drops a video it cannot measure.
func videoTags(src, mime string) []metaTag {
	w, h := videoSize()
	return []metaTag{
		{"property", "og:video", src},
		{"property", "og:video:url", src},
		{"property", "og:video:secure_url", src},
		{"property", "og:video:type", mime},
		{"property", "og:video:width", strconv.Itoa(w)},
		{"property", "og:video:height", strconv.Itoa(h)},
		{"name", "twitter:player:stream", src},
		{"name", "twitter:player:stream:content_type", mime},
	}
}

// listenTags describe a listen along page: what the user is playing, and its cosmos with an
// invitation below. The picture's link names the song, so a later preview gets a new picture.
func (s *Server) listenTags(r *http.Request, user, exp string) string {
	e, err := s.current(r.Context(), user)
	if err != nil {
		log.Printf("[listen %s] preview: %v", user, err)
	}
	id, song := "", ""
	if e != nil {
		id, song = e.ID, joinNonEmpty(" - ", e.Artist, e.Title)
	}
	picture := s.selfURL(r) + "/listen/" + url.PathEscape(user) + "/cosmos.png?exp=" + url.QueryEscape(exp) +
		"&sig=" + listenSignature(s.cfg.Secret, user, exp) + "&id=" + url.QueryEscape(id)
	tags := []metaTag{
		{"property", "og:title", user + " has invited you to listen along with them"},
		{"property", "og:description", song},
	}
	alt := joinNonEmpty(" ", "The visualiser's cosmos for", song) + `, and "care to listen with me?"`
	return headTags(append(tags, pictureTags(picture, true, alt, "summary_large_image")...))
}

// servePreview sends the cosmos picture of a song (the empty ID gives the sky the page starts with).
func servePreview(w http.ResponseWriter, id string, caption bool) {
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, drawPreview(id, caption)); err != nil {
		text(w, http.StatusInternalServerError, "Could not draw the picture")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Header().Set("Cache-Control", "public, max-age=86400") // the same link always gets the same picture
	w.Write(buf.Bytes())
}

// The picture. Each point of the sky is a glyph of the visualiser's font (fonts/preview-glyphs.py
// draws them), in a cell 0.6em wide and 1.1em high as on the page: at 30px for pictures, and 20px
// for videos, which apps show smaller and which take less work at that size.
const (
	cosmosCols, cosmosRows = 45, 13
	cosmosPoints           = " .:+*oO@"
	glyphPad               = 4  // room around each glyph in the glyph images
	captionGap             = 24 // between the sky and the caption
	captionOpacity         = 140
	skyGlyphs              = ".:+*oO@-|\\/" // in the glyph image: the points, then the big bang's rays
)

var (
	previewBackground = color.RGBA{0x0b, 0x0e, 0x13, 0xff} // the page's colours
	previewText       = color.RGBA{0xe6, 0xed, 0xf3, 0xff}
)

//go:embed fonts/preview-points.png fonts/video-points.png fonts/preview-caption.png
var glyphFiles embed.FS

// skyFont is a size of the sky's glyphs: their image, their cells and the margin around the sky.
type skyFont struct {
	glyphs               *image.Gray
	cellW, cellH, margin int
}

var (
	pictureFont   = skyFont{loadGlyphs("fonts/preview-points.png"), 18, 33, 60}
	videoFont     = skyFont{loadGlyphs("fonts/video-points.png"), 12, 22, 40}
	captionGlyphs = loadGlyphs("fonts/preview-caption.png")
)

// size is the size of the sky in this font, with its margin.
func (f skyFont) size() (int, int) {
	return cosmosCols*f.cellW + 2*f.margin, cosmosRows*f.cellH + 2*f.margin
}

// loadGlyphs reads a glyph image: each pixel says how much of it the glyphs cover.
func loadGlyphs(name string) *image.Gray {
	data, err := glyphFiles.ReadFile(name)
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(name + ": " + err.Error())
	}
	gray := image.NewGray(img.Bounds())
	draw.Draw(gray, gray.Bounds(), img, img.Bounds().Min, draw.Src)
	return gray
}

// previewSize is the size of a cosmos picture in pixels, with or without the caption.
func previewSize(caption bool) (int, int) {
	w, h := pictureFont.size()
	if caption {
		h += captionGap + captionGlyphs.Rect.Dy() - 2*glyphPad
	}
	return w, h
}

// How loud each band is in a picture: the music in full swing.
var previewLevels = [8]float64{0.85, 0.85, 0.7, 0.75, 0.75, 0.85, 0.7, 0.7}

// previewSky is the moment of a song's sky that a picture shows. The galaxy and the nebula are as
// they start; the pulsar's beams are turned to where they show best, which depends on how they
// cross the columns. It is the half turn that points them away from us, so the star does not flash.
func previewSky(s sky) [cosmosRows][cosmosCols]byte {
	var best [cosmosRows][cosmosCols]byte
	most := -1
	for step := 0; step <= 8; step++ {
		grid := cosmos(s, previewLevels, 0, 0, math.Pi*(1+float64(step)/8), 0, 0)
		ink := 0
		for _, row := range grid {
			for _, point := range row {
				ink += strings.IndexByte(cosmosPoints, point)
			}
		}
		if ink > most {
			best, most = grid, ink
		}
	}
	return best
}

// drawPreview draws the cosmos of a song. Every pixel lies between the background and the text
// colour, so the picture has a palette of the 256 steps between them.
func drawPreview(id string, caption bool) *image.Paletted {
	w, h := previewSize(caption)
	img := image.NewPaletted(image.Rect(0, 0, w, h), previewPalette)
	drawSky(img, pictureFont, previewSky(newSky(id)))
	if caption {
		top := pictureFont.margin + cosmosRows*pictureFont.cellH + captionGap - glyphPad
		ink(img, captionGlyphs, captionGlyphs.Rect, (w-captionGlyphs.Rect.Dx())/2, top, captionOpacity)
	}
	return img
}

// drawSky inks the characters of a sky onto img, which is blank, in font f.
func drawSky(img *image.Paletted, f skyFont, grid [cosmosRows][cosmosCols]byte) {
	tileW, tileH := f.cellW+2*glyphPad, f.cellH+2*glyphPad
	for y, row := range grid {
		for x, point := range row {
			if k := strings.IndexByte(skyGlyphs, point); k >= 0 {
				tile := image.Rect(k*tileW, 0, (k+1)*tileW, tileH)
				ink(img, f.glyphs, tile, f.margin+x*f.cellW-glyphPad, f.margin+y*f.cellH-glyphPad, 255)
			}
		}
	}
}

var previewPalette = func() color.Palette {
	palette := make(color.Palette, 256)
	for i := range palette {
		mix := func(from, to uint8) uint8 { return uint8((int(from)*(255-i) + int(to)*i + 127) / 255) }
		b, t := previewBackground, previewText
		palette[i] = color.RGBA{mix(b.R, t.R), mix(b.G, t.G), mix(b.B, t.B), 0xff}
	}
	return palette
}()

// ink lays the part from of glyphs over img with its top left corner at (x, y), at opacity (of 255).
// Videos draw thousands of pictures, so it works on rows of pixels.
func ink(img *image.Paletted, glyphs *image.Gray, from image.Rectangle, x, y, opacity int) {
	// The part of from that lands on img.
	to := from.Sub(from.Min).Add(image.Pt(x, y)).Intersect(img.Rect)
	from = to.Sub(image.Pt(x, y)).Add(from.Min)
	for row := range to.Dy() {
		src := glyphs.Pix[glyphs.PixOffset(from.Min.X, from.Min.Y+row):][:to.Dx()]
		dst := img.Pix[img.PixOffset(to.Min.X, to.Min.Y+row):][:to.Dx()]
		for i, g := range src {
			if cover := int(g) * opacity / 255; cover != 0 {
				dst[i] += uint8((255 - int(dst[i])) * cover / 255)
			}
		}
	}
}

// The sky, as newSky in pages.go lays it out: positions in em from the middle of the visualiser.
type sky struct {
	galaxy struct {
		x, y, size, flat, wind, turn, cos, sin float64
		arms                                   int
	}
	nebula struct {
		x, y, size, stretch, phase, cos, sin float64
		f                                    [3]float64
	}
	pulsar struct {
		x, y, disk, flat, tilt, turn, cone, speed, beam, width float64
		clumps                                                 int
	}
	stars []skyStar
}

type skyStar struct {
	x, y        int
	size, phase float64
	band        int
}

// newSky lays out a song's sky from its ID with the page's random numbers, drawn in the same order.
func newSky(key string) sky {
	seed := uint32(2166136261)
	for _, unit := range utf16.Encode([]rune(key)) {
		seed = (seed ^ uint32(unit)) * 16777619
	}
	state := int64(seed%2147483646 + 1)
	random := func() float64 {
		state = state * 16807 % 2147483647
		return float64(state) / 2147483647
	}
	between := func(lo, hi float64) float64 { return lo + (hi-lo)*random() }
	way := func() float64 {
		if random() < 0.5 {
			return -1
		}
		return 1
	}

	spots := []float64{-7.6, 0, 7.6}
	for i := len(spots) - 1; i > 0; i-- {
		j := int(random() * float64(i+1))
		spots[i], spots[j] = spots[j], spots[i]
	}
	var s sky
	g := &s.galaxy
	g.x = spots[0] + between(-1.5, 1.5)
	g.y = between(-1.5, 1.5)
	g.size = between(3.4, 4.8)
	g.flat = between(0.45, 0.9)
	g.arms = []int{1, 2, 2, 3}[int(random()*4)]
	g.wind = between(1.6, 3)
	g.turn = way()
	angle := between(-0.7, 0.7)
	g.cos, g.sin = math.Cos(angle), math.Sin(angle)

	n := &s.nebula
	n.x = spots[1] + between(-1.5, 1.5)
	n.y = between(-2.5, 2.5)
	n.size = between(3, 4.6)
	n.stretch = between(0.45, 0.85)
	for i := range n.f {
		n.f[i] = between(0.7, 1.4)
	}
	n.phase = between(0, 6.3)
	angle = between(-1.2, 1.2)
	n.cos, n.sin = math.Cos(angle), math.Sin(angle)

	p := &s.pulsar
	p.x = spots[2] + between(-1, 1)
	p.y = between(-0.6, 0.6)
	p.disk = between(2.9, 3.6)
	p.flat = between(0.38, 0.55)
	p.tilt = between(-0.4, 0.4)
	p.clumps = 2 + int(random()*3)
	p.turn = way()
	p.cone = between(0.2, 0.42)
	p.speed = between(2.2, 3.6)
	p.beam = between(5, 6.2)
	p.width = between(0.18, 0.26)

	s.stars = make([]skyStar, 28+int(random()*16))
	for i := range s.stars {
		st := &s.stars[i]
		st.x = int(random() * cosmosCols)
		st.y = int(random() * cosmosRows)
		st.size = between(0.3, 1)
		st.band = 5 + i%3
		st.phase = random() * 7
	}
	return s
}

// cosmos draws one moment of a sky, as cosmos in pages.go does: l holds the eight bands' levels
// (after its beat kicks), and spin, churn, sweep, orbit and clock how far the motion has got.
func cosmos(s sky, l [8]float64, spin, churn, sweep, orbit, clock float64) [cosmosRows][cosmosCols]byte {
	bass, low, mid, high := math.Max(l[0], l[1]), l[2], (l[3]+l[4])/2, l[5]
	G, N, P := &s.galaxy, &s.nebula, &s.pulsar
	radius, wind := G.size*(0.65+0.7*bass), G.wind+3.5*low
	cloud := N.size * (0.6 + 0.8*mid)
	ci, ct, st := math.Sqrt(1-P.flat*P.flat), math.Cos(P.tilt), math.Sin(P.tilt)
	along := math.Cos(P.cone)*ci - math.Sin(P.cone)*math.Sin(sweep)*P.flat
	across := math.Sin(P.cone) * math.Cos(sweep)
	seen := math.Hypot(along, across)
	bx, by := (along*st+across*ct)/seen, (across*st-along*ct)/seen
	reach, shine := P.beam*(0.5+0.8*high)*seen, 0.35+0.95*high
	flash := math.Pow(math.Max(0, math.Sin(sweep)), 8) * (0.3 + 0.7*high)

	var grid [cosmosRows][cosmosCols]byte
	for y := range grid {
		for x := range grid[y] {
			X, Y := float64(x-(cosmosCols-1)/2)*0.6, float64(y-(cosmosRows-1)/2)*1.1
			gx, gy := X-G.x, Y-G.y
			u, v := gx*G.cos+gy*G.sin, (gy*G.cos-gx*G.sin)/G.flat
			r := math.Hypot(u, v) / radius
			arm := math.Pow(0.5+0.5*math.Cos(float64(G.arms)*math.Atan2(v, u)-G.turn*(wind*math.Log(r+0.1)+spin)), 2)
			light := (1.3*math.Exp(-r*r*12) + 1.5*math.Exp(-2.4*r)*arm) * (0.4 + 0.8*bass)

			dx, dy := X-N.x, Y-N.y
			nx, ny := (dx*N.cos+dy*N.sin)/cloud, (dy*N.cos-dx*N.sin)/(cloud*N.stretch)
			swirl := math.Sin(nx*2.6*N.f[0]+ny*1.3+churn+N.phase)*math.Cos(ny*3.1*N.f[1]-nx*0.9-0.6*churn) +
				0.6*math.Sin((nx-ny)*4.2*N.f[2]+1.4*churn)
			light += math.Exp(-0.8*(nx*nx+ny*ny)) * math.Max(0, 0.2+0.45*swirl) * (0.35 + 0.9*mid)

			px, py := X-P.x, Y-P.y
			d := math.Hypot(px, py)
			light += 1.4*math.Exp(-6*d*d) + 0.25*math.Exp(-0.8*d*d)*(0.5+0.5*high+flash)
			du, dv := px*ct+py*st, (py*ct-px*st)/P.flat
			if rho := math.Hypot(du, dv) / P.disk; rho > 0.25 && rho < 1 {
				around := math.Atan2(dv, du)
				band := 1.3 * math.Min(1, (rho-0.25)/0.15) * math.Pow(1-rho, 0.6)
				clumps := 1 + 0.5*math.Cos(float64(P.clumps)*around-P.turn*(float64(P.clumps)*orbit-2.5*math.Log(rho)))
				light += band * clumps * (1 + 0.3*P.turn*math.Cos(around)) * (0.45 + 0.3*high)
			}
			out, off := math.Abs(px*bx+py*by), math.Abs(px*by-py*bx)
			if out < reach {
				width := P.width * (1 + 0.2*out)
				light += math.Exp(-math.Pow(off/width, 2)) * math.Pow(1-out/reach, 0.6) * shine * (1 + flash)
			}
			light += (grain(float64(x), float64(y)) - 0.5) * 0.1
			k := math.Floor(light*float64(len(cosmosPoints)-1) + 0.5) // Math.round
			grid[y][x] = cosmosPoints[int(math.Min(float64(len(cosmosPoints)-1), math.Max(0, k)))]
		}
	}
	for _, star := range s.stars {
		if grid[star.y][star.x] != ' ' {
			continue
		}
		glow := star.size * (0.25 + 1.4*l[star.band]) * (0.85 + 0.15*math.Sin(clock*2+star.phase))
		switch {
		case glow > 0.75:
			grid[star.y][star.x] = '*'
		case glow > 0.45:
			grid[star.y][star.x] = '+'
		default:
			grid[star.y][star.x] = '.'
		}
	}
	return grid
}

// grain is the page's fixed noise for a cell, between 0 and 1.
func grain(x, y float64) float64 {
	s := math.Sin(x*12.9898+y*78.233) * 43758.5453
	return s - math.Floor(s)
}
