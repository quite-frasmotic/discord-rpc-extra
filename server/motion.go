package main

// The cosmos in motion, for preview videos (video.go): the page's visualiser played through a song.
// An analyser hears the song as the page's Web Audio AnalyserNode does, the sky moves with each
// frame's levels as the page's cosmos style does (cosmos in pages.go), and the big bang begins and
// ends it as the page's universe does.

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/cmplx"
	"math/rand/v2"
)

const (
	videoFPS     = 20    // the page draws every 50 ms
	analyserRate = 48000 // samples a second, as most browsers' audio runs
	fftSize      = 2048  // the page's analyser.fftSize
)

// analyser works out what getByteFrequencyData gives, with the page's AnalyserNode (smoothing 0.8,
// from -100 to -10 dB), following the Web Audio spec: a Blackman window, the FFT's magnitudes
// over fftSize, smoothed over time, in decibels, scaled to bytes.
type analyser struct {
	window [fftSize]float64
	smooth [fftSize / 2]float64
	bins   [fftSize / 2]uint8
	fft    [fftSize]complex128
}

func newAnalyser() *analyser {
	a := &analyser{}
	for n := range a.window {
		x := 2 * math.Pi * float64(n) / fftSize
		a.window[n] = 0.42 - 0.5*math.Cos(x) + 0.08*math.Cos(2*x)
	}
	return a
}

// hear analyses the last fftSize samples, which end now.
func (a *analyser) hear(samples *[fftSize]float32) {
	for n, s := range samples {
		a.fft[n] = complex(float64(s)*a.window[n], 0)
	}
	fft(a.fft[:])
	for k := range a.smooth {
		a.smooth[k] = 0.8*a.smooth[k] + 0.2*cmplx.Abs(a.fft[k])/fftSize
		db := 20 * math.Log10(a.smooth[k]) // -Inf for silence, which clamps to 0
		a.bins[k] = uint8(math.Min(255, math.Max(0, math.Floor(255/90.0*(db+100)))))
	}
}

// fft transforms x in place; its length is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j |= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Rect(1, -2*math.Pi/float64(size))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*w
				x[start+k], x[start+k+size/2] = a+b, a-b
				w *= step
			}
		}
	}
}

// bands are the page's bands: levels in n bands, spaced logarithmically from bin 2, where 1 is
// -30 dB and loud bass goes on to 9/7.
func bands(bins []uint8, n int) []float64 {
	levels := make([]float64, n)
	low, high := 2.0, float64(len(bins))*0.75
	from := 2
	for b := range n {
		to := max(from+1, int(math.Round(low*math.Pow(high/low, float64(b+1)/float64(n)))))
		peak := uint8(0)
		for i := from; i < to; i++ {
			peak = max(peak, bins[i])
		}
		levels[b] = float64(peak) / 255 * 9 / 7
		from = to
	}
	return levels
}

// punch stretches the part of the range where music moves, as the page does.
func punch(level float64) float64 {
	return math.Min(1, math.Max(0, (level-0.3)/0.6))
}

// deep is the deepest band's own range, as the page has it.
func deep(level float64) float64 {
	return math.Min(1, math.Max(0, (level-0.7)/0.45))
}

// motion is how far a sky has moved, and each band's recent average, as the page keeps them.
type motion struct {
	calm                             [8]float64
	spin, churn, sweep, orbit, clock float64
	debris                           debris
}

// pose is one moment of a sky: its bands' levels, how far its motion has got, and the sparkle
// star's debris.
type pose struct {
	l                                [8]float64
	spin, churn, sweep, orbit, clock float64
	debris                           debris
}

// sky draws the moment, as the page's cosmos does.
func (p pose) sky(s sky) [cosmosRows][cosmosCols]byte {
	return cosmos(s, p)
}

// step moves the sky on by dt seconds with the analyser's bins, and draws it, as the page's
// draw and cosmos do while music plays.
func (m *motion) step(s sky, bins []uint8, dt float64) [cosmosRows][cosmosCols]byte {
	return m.advance(s, bins, dt).sky(s)
}

// levels are each band's level with a kick when it jumps above its recent average, and the kicks,
// as the page's hearBeats has them, from one 50 ms frame's bins.
func (m *motion) levels(bins []uint8) (l, kicks [8]float64) {
	for b, level := range bands(bins, 8) {
		kicks[b] = math.Max(0, level-m.calm[b]) * 2.5
		m.calm[b] += (level - m.calm[b]) * 0.15
		stretch := punch
		if b == 0 {
			stretch = deep
		}
		l[b] = math.Min(1, stretch(level)+kicks[b])
	}
	return l, kicks
}

// advance moves the sky on by dt seconds with the analyser's bins: step without the drawing, which
// each moment can do on its own.
func (m *motion) advance(s sky, bins []uint8, dt float64) pose {
	l, kicks := m.levels(bins)
	m.debris.throw(s, kicks, l)
	bass, mid, high := l[0], (l[3]+l[4])/2, l[5]
	m.clock += dt
	m.spin += dt * (0.3 + 1.5*bass)
	m.churn += dt * (0.4 + 1.2*mid)
	m.sweep += dt * s.pulsar.speed * (0.6 + 0.8*high)
	m.orbit += dt * (0.25 + 0.35*high)
	m.debris.drift(dt)
	return pose{l, m.spin, m.churn, m.sweep, m.orbit, m.clock, m.debris.snapshot()}
}

// The big bang, as the page has it: when the music starts, a flash with rays bursts from the middle
// and falls back into itself, then a wave sweeps out to the edges and leaves the sky behind it.
// When the music stops, the wave runs back in, without the flash, and only a speck is left.
const (
	bangFlash, bangSweep = 0.55, 1.1 // seconds
	bangBorn             = bangFlash + bangSweep
)

type bigBang struct {
	rays []bangRay
	seed float64
}

type bangRay struct{ angle, length float64 }

// newBang lays out a song's big bang. The page's is new each time; a video's comes from the ID.
func newBang(id string) bigBang {
	h := fnv.New64a()
	h.Write([]byte(id))
	random := rand.New(rand.NewPCG(h.Sum64(), 0)).Float64
	n := 14 + int(random()*6)
	b := bigBang{rays: make([]bangRay, n)}
	for i := range b.rays {
		b.rays[i] = bangRay{(float64(i) + 0.2 + 0.6*random()) / float64(n) * 2 * math.Pi, 6 + 8*random()}
	}
	b.seed = random() * 100
	return b
}

// grow moves birth, how many seconds into the big bang the sky is (0 before it, bangBorn once it is
// over), on by dt, with the music on or not, as the page's grow does.
func grow(birth float64, on bool, dt float64) float64 {
	switch {
	case on:
		return math.Min(bangBorn, birth+dt)
	case birth > 0 && birth < bangFlash: // a flash already going falls back in, but no wave follows
		if birth += dt; birth >= bangFlash {
			return 0
		}
	case birth > 0:
		if birth -= dt; birth <= bangFlash {
			return 0
		}
	}
	return birth
}

// rayGlyph is the character for a ray going out at angle a (in em, y down).
func rayGlyph(a float64) byte {
	slope := math.Abs(math.Atan(math.Tan(a)))
	switch {
	case slope < 0.4:
		return '-'
	case slope > 1.2:
		return '|'
	case math.Tan(a) > 0:
		return '\\'
	}
	return '/'
}

// universe covers a sky with the big bang, as far as it has got, as the page's universe does.
func (b bigBang) universe(grid [cosmosRows][cosmosCols]byte, birth float64) [cosmosRows][cosmosCols]byte {
	if birth >= bangBorn {
		return grid
	}
	var out [cosmosRows][cosmosCols]byte
	for y := range out {
		for x := range out[y] {
			out[y][x] = ' '
		}
	}
	cx, cy := (cosmosCols-1)/2, (cosmosRows-1)/2
	if birth <= 0 {
		out[cy][cx] = '.'
		return out
	}
	point := func(level float64) byte {
		return cosmosPoints[int(math.Min(float64(len(cosmosPoints)-1), math.Floor(level*float64(len(cosmosPoints)-1)+0.5)))]
	}
	flashing, e := birth < bangFlash, birth/bangFlash
	// The flash bursts out over its first third, then falls back in, faster and faster.
	size := 0.0
	if flashing && e < 0.3 {
		size = 1 - math.Pow(1-e/0.3, 3)
	} else if flashing {
		size = 1 - math.Pow((e-0.3)/0.7, 2)
	}
	s := 0.0
	if !flashing {
		s = (birth - bangFlash) / bangSweep
	}
	front := (math.Hypot(float64(cx)*0.6, float64(cy)*1.1) + 1) * (1 - math.Pow(1-s, 2))
	for y := range out {
		for x := range out[y] {
			X, Y := float64(x-cx)*0.6, float64(y-cy)*1.1
			d := math.Hypot(X, Y)
			if flashing {
				core := 1.6 * math.Exp(-math.Pow(d/(0.35+2.4*size), 2)) * (0.6 + 0.4*size)
				ray := 0.0
				for _, r := range b.rays {
					reach, toward := r.length*size, X*math.Cos(r.angle)+Y*math.Sin(r.angle)
					if toward <= 0 || d >= reach {
						continue
					}
					off := math.Abs(Y*math.Cos(r.angle) - X*math.Sin(r.angle))
					ray = math.Max(ray, math.Exp(-math.Pow(off/(0.24+0.03*d), 2))*math.Pow(1-d/reach, 0.5))
				}
				if ray > 0.35 && ray > core {
					out[y][x] = rayGlyph(math.Atan2(Y, X))
				} else {
					out[y][x] = point(math.Max(core, ray*0.6))
				}
				continue
			}
			// The wave: a band of stars and dust, fading as it spreads out, with the sky behind it.
			wave := math.Exp(-math.Pow((d-front)/0.7, 2)) * (1 - 0.6*s) * (0.25 + 0.85*grain(float64(x)+b.seed, float64(y)-b.seed))
			if wave > 0.2 {
				out[y][x] = point(wave)
			} else if d < front {
				out[y][x] = grid[y][x]
			}
		}
	}
	return out
}

// frameWriter turns skies into raw yuv420p frames of videoSize, for ffmpeg. Every colour lies on
// the palette's line between the background and the text, so a table gives each step's Y, U and V.
// Each goroutine drawing frames needs its own.
type frameWriter struct {
	img     *image.Paletted // the picture, padded to the video's size with background
	w, h    int
	y, u, v [256]byte
}

// frameBytes is the size of a frame.
func frameBytes() int {
	w, h := videoSize()
	return w * h * 3 / 2
}

func newFrameWriter(palette color.Palette) *frameWriter {
	w, h := videoSize()
	f := &frameWriter{img: image.NewPaletted(image.Rect(0, 0, w, h), palette), w: w, h: h}
	for i, c := range palette {
		r, g, b, _ := c.RGBA()
		R, G, B := float64(r>>8), float64(g>>8), float64(b>>8)
		// BT.601 in TV range, as ffmpeg makes yuv420p from RGB.
		f.y[i] = uint8(math.Round(16 + 0.257*R + 0.504*G + 0.098*B))
		f.u[i] = uint8(math.Round(128 - 0.148*R - 0.291*G + 0.439*B))
		f.v[i] = uint8(math.Round(128 + 0.439*R - 0.368*G - 0.071*B))
	}
	return f
}

// draw makes the frame of a sky in frame, which is frameBytes long.
func (f *frameWriter) draw(frame []byte, grid [cosmosRows][cosmosCols]byte) {
	pix := f.img.Pix // f.w wide, as Stride
	clear(pix)
	drawSky(f.img, videoFont, grid)
	ys, us, vs := frame[:f.w*f.h], frame[f.w*f.h:f.w*f.h*5/4], frame[f.w*f.h*5/4:]
	for i, step := range pix {
		ys[i] = f.y[step]
	}
	for y := 0; y < f.h; y += 2 {
		top, bottom := pix[y*f.w:][:f.w], pix[(y+1)*f.w:][:f.w]
		u, v := us[y/2*(f.w/2):][:f.w/2], vs[y/2*(f.w/2):][:f.w/2]
		for x := range u {
			step := (int(top[2*x]) + int(top[2*x+1]) + int(bottom[2*x]) + int(bottom[2*x+1]) + 2) / 4
			u[x], v[x] = f.u[step], f.v[step]
		}
	}
}
