package main

// The cosmos's star, as the page has it (pulsar and sparkle in pages.go): the pulsar, put away for
// now, or the sparkle star in its place, with the debris it throws out to the music.

import (
	"math"
	"strings"
)

// showPulsar is the page's PULSAR.
const showPulsar = false

// pulsarLight gives the light the pulsar shines on a point (X, Y), in em, as the page's pulsar does.
func pulsarLight(s sky, p pose) func(X, Y float64) float64 {
	P, high, sweep, orbit := &s.pulsar, p.l[5], p.sweep, p.orbit
	ci, ct, st := math.Sqrt(1-P.flat*P.flat), math.Cos(P.tilt), math.Sin(P.tilt)
	along := math.Cos(P.cone)*ci - math.Sin(P.cone)*math.Sin(sweep)*P.flat
	across := math.Sin(P.cone) * math.Cos(sweep)
	seen := math.Hypot(along, across)
	bx, by := (along*st+across*ct)/seen, (across*st-along*ct)/seen
	reach, shine := P.beam*(0.5+0.8*high)*seen, 0.35+0.95*high
	flash := math.Pow(math.Max(0, math.Sin(sweep)), 8) * (0.3 + 0.7*high)
	return func(X, Y float64) float64 {
		px, py := X-P.x, Y-P.y
		d := math.Hypot(px, py)
		light := 1.4*math.Exp(-6*d*d) + 0.25*math.Exp(-0.8*d*d)*(0.5+0.5*high+flash)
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
		return light
	}
}

// sparkleSize is how big the sparkle star is: its core's and its points' scale.
func sparkleSize(s sky, p pose) float64 {
	return (0.55 + 0.75*p.l[5]) * (1 + 0.06*math.Sin(p.clock*2.3+s.sparkle.seed))
}

// ray is one of the sparkle star's points, length em long, at a point along and across it.
func ray(along, across, length, width float64) float64 {
	if along >= length {
		return 0
	}
	return math.Exp(-math.Pow(across/width, 2)) * math.Pow(1-along/length, 1.3)
}

// sparkleLight gives the light the sparkle star shines on a point (X, Y), in em, as the page's
// sparkle does.
func sparkleLight(s sky, p pose) func(X, Y float64) float64 {
	S, k := &s.sparkle, sparkleSize(s, p)
	reach, shine := S.reach*k, 0.6+0.6*p.l[5]
	c, sn, half := math.Cos(S.tilt), math.Sin(S.tilt), math.Sqrt(0.5)
	return func(X, Y float64) float64 {
		px, py := X-S.x, Y-S.y
		d := math.Hypot(px, py)
		u, v := math.Abs(px*c+py*sn), math.Abs(py*c-px*sn)
		pd, qd := math.Abs((px*c+py*sn+py*c-px*sn)*half), math.Abs((py*c-px*sn-px*c-py*sn)*half)
		core := 1.5*math.Exp(-math.Pow(d/(0.25*k), 2)) + 0.25*math.Exp(-math.Pow(d/(0.9*k), 2))
		points := ray(u, v, reach, 0.4) + ray(v, u, reach, 0.3) + 0.6*(ray(pd, qd, reach*0.4, 0.22)+ray(qd, pd, reach*0.4, 0.22))
		return core + points*shine
	}
}

// The debris, as the page's: kicks rising past flareKick throw out a filament, and past ringKick a
// handful of sparks; the treble leaves dust. Each piece's random numbers come from how many came
// before it.
const (
	flareKick, ringKick = 0.18, 0.22
	maxMotes            = 80
)

type debris struct {
	motes     []mote
	filaments []filament
	born      float64
	dust      float64
	was       [2]float64 // the last reading's kicks for filaments and sparks
}

type mote struct {
	x, y, vx, vy, age, life, phase float64
	dust                           bool
}

type filament struct{ angle, spread, height, curl, age, life float64 }

func (d *debris) chance(s sky, i int) float64 { return grain(d.born+0.5, s.sparkle.seed+float64(i)) }

// throw throws out what a reading's kicks call for, as the page's throwDebris does.
func (d *debris) throw(s sky, kicks, l [8]float64) {
	flare, ring := kicks[2], math.Max(kicks[6], kicks[7])
	if flare > flareKick && d.was[0] <= flareKick && len(d.filaments) < 4 {
		d.filaments = append(d.filaments, d.filament(s))
	}
	if ring > ringKick && d.was[1] <= ringKick {
		for n := 3 + int(math.Floor(4*d.chance(s, 9))); n > 0; n-- {
			d.motes = append(d.motes, d.mote(s, false))
		}
	}
	for d.dust += 0.3 * l[7]; d.dust >= 1; d.dust-- {
		d.motes = append(d.motes, d.mote(s, true))
	}
	if len(d.motes) > maxMotes {
		d.motes = d.motes[len(d.motes)-maxMotes:]
	}
	d.was = [2]float64{flare, ring}
}

func (d *debris) filament(s sky) filament {
	f := filament{angle: 2 * math.Pi * d.chance(s, 0), spread: 0.35 + 0.35*d.chance(s, 1), height: 1.6 + 1.8*d.chance(s, 2),
		curl: 2*d.chance(s, 3) - 1, life: 1.8 + 1.2*d.chance(s, 4)}
	d.born++
	return f
}

func (d *debris) mote(s sky, dust bool) mote {
	a := 2 * math.Pi * d.chance(s, 0)
	speed, life := 2.5+4*d.chance(s, 1), 0.9+0.9*d.chance(s, 2)
	if dust {
		speed, life = 0.4+0.8*d.chance(s, 1), 2.5+1.5*d.chance(s, 2)
	}
	m := mote{x: 0.4 * math.Cos(a), y: 0.4 * math.Sin(a), vx: speed * math.Cos(a), vy: speed * math.Sin(a),
		life: life, phase: 6.3 * d.chance(s, 3), dust: dust}
	d.born++
	return m
}

// drift moves the debris on by dt seconds, as the page's driftDebris does.
func (d *debris) drift(dt float64) {
	if dt == 0 {
		return
	}
	motes := d.motes[:0:0]
	for _, m := range d.motes {
		rate := 1.5
		if m.dust {
			rate = 0.3
		}
		drag := math.Exp(-rate * dt)
		m.age += dt
		m.x += m.vx * dt
		m.y += m.vy * dt
		m.vx *= drag
		m.vy *= drag
		if m.age < m.life {
			motes = append(motes, m)
		}
	}
	filaments := d.filaments[:0:0]
	for _, f := range d.filaments {
		if f.age += dt; f.age < f.life {
			filaments = append(filaments, f)
		}
	}
	d.motes, d.filaments = motes, filaments
}

// plotDebris draws the debris over the grid where it outshines what is there, as the page's does.
func plotDebris(grid *[cosmosRows][cosmosCols]byte, s sky, p pose) {
	S := &s.sparkle
	plot := func(x, y, light float64) {
		col := int(math.Floor((S.x+x)/0.6 + float64(cosmosCols-1)/2 + 0.5))
		row := int(math.Floor((S.y+y)/1.1 + float64(cosmosRows-1)/2 + 0.5))
		if row < 0 || row >= cosmosRows || col < 0 || col >= cosmosCols {
			return
		}
		k := int(math.Min(float64(len(cosmosPoints)-1), math.Max(0, math.Floor(light*float64(len(cosmosPoints)-1)+0.5))))
		if k > strings.IndexByte(cosmosPoints, grid[row][col]) {
			grid[row][col] = cosmosPoints[k]
		}
	}
	base := 0.45 * sparkleSize(s, p)
	for _, f := range p.debris.filaments {
		t := f.age / f.life
		up, away := 1-math.Pow(1-math.Min(1, t/0.35), 2), 3*math.Max(0, t-0.35)
		fade := 1.0
		if t >= 0.35 {
			fade = 1 - (t-0.35)/0.65
		}
		for i := 0; i <= 36; i++ {
			at := float64(i) / 36
			arch := math.Sin(math.Pi * at)
			a := f.angle + f.spread*(2*at-1) + 0.35*f.curl*arch*up
			r := base + f.height*arch*up + away
			plot(r*math.Cos(a), r*math.Sin(a), 0.58*fade*(0.7+0.3*math.Sin(9*at+7*f.age)))
		}
	}
	for _, m := range p.debris.motes {
		fade := 1 - m.age/m.life
		light := 0.62 * fade * (0.55 + 0.45*math.Sin(18*m.age+m.phase))
		if m.dust {
			light = 0.3 * fade * (0.7 + 0.3*math.Sin(5*m.age+m.phase))
		}
		plot(m.x, m.y, light)
	}
}

// snapshot copies the debris, so a pose keeps it as it was.
func (d debris) snapshot() debris {
	d.motes = append([]mote(nil), d.motes...)
	d.filaments = append([]filament(nil), d.filaments...)
	return d
}
