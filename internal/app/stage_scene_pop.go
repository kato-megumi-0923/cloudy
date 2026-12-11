package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// splitLine is the dividing line through a point in the shot's words.
func (g *sceneG) splitLine(s *sceneShot) sim {
	if s.bridge || len(s.words) == 0 {
		return sim{x: g.W * 0.5, y: g.H * 0.5, r: 0.12, s: 1}
	}
	L := g.layout(s, setSplit)
	r := rnd(s.seed, 59)
	a := (r - 0.5) * 0.3
	switch s.idx % 3 {
	case 1:
		a = -0.6
		if r > 0.5 {
			a = 0.6
		}
	case 2:
		a = math.Pi/2 + (r-0.5)*0.2
	}
	a += math.Sin(g.t*0.35+rnd(s.seed, 58)*6) * 0.06 * g.drift()
	x := mix(L.x0, L.x1, 0.42+rnd(s.seed, 60)*0.16)
	return L.frame().of(sim{x: x, y: L.bcy(), r: a, s: 1})
}

// drawSplit is 双色劈屏: both shots share a moving line between two colors.
func (g *sceneG) drawSplit(si int) {
	W, H := g.W, g.H
	a, b := g.pal.bg, g.pal.ink
	g.fillBg(a)
	g.grain(0.05)
	cur, _, prev := g.shotState(si)
	ln := g.splitLine(cur)
	if prev != nil {
		old := g.splitLine(prev)
		q := eio((g.t - cur.at) / prev.hd)
		d := ln.r - old.r
		ln = sim{x: mix(old.x, ln.x, q), y: mix(old.y, ln.y, q), r: old.r + math.Atan2(math.Sin(d), math.Cos(d))*q, s: 1}
	}
	d := math.Hypot(W, H) * 1.3
	sweep := 0.0
	if si == 0 && !g.still {
		sweep = (1 - eio((g.t-g.plan.secs[si].start)/0.5)) * d
	}
	plane := pan(ln, sweep, -d, d*2, d*2, 0)
	g.fillPan(plane, b)
	g.in(ln, func() { g.rect(sweep-1.5, -d, 3, d*2, g.pal.slab) })
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, _ [2]float64) []scenePan {
		if e := g.stag(s, 0, 0.4); e > 0 {
			g.in(g.fl(s, 1, xf), func() {
				for i := range 12 {
					r := func(o float64) float64 { return rnd(s.seed*4+float64(i), o) }
					c := a
					if i%2 != 0 {
						c = b
					}
					g.circle(W*r(1), H*r(2), mix(2, 6, r(3)), c.Alpha(f32(0.5*e)))
				}
			})
		}
		if L == nil {
			return nil
		}
		// The plane stays on the stage as each shot moves underneath it.
		p := plane
		p.f = g.shotFrame(s, xf).inv().of(plane.f)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c := b
		if inverse {
			c = a
		}
		g.drawLine(s, L, setSplit, c, c, g.pal.slab, par)
	}, b)
}

type sceneRay struct {
	outerX0, outerY0, outerX1, outerY1 float64
	innerX, innerY, reach              float64
}

type sceneRays struct {
	rays         [64]sceneRay
	path         ui.Path
	base, rim, e float64
}

func (g *sceneG) popRays(seed, base, rim, e float64) *ui.Path {
	c := g.setCache()
	if c.rays == nil {
		c.rays = make(map[float64]*sceneRays)
	}
	a := c.rays[seed]
	if a == nil {
		a = new(sceneRays)
		for i := range a.rays {
			j := float64(i)
			angle := j/64*math.Pi*2 + rnd(seed, j)*0.04
			w := 0.004 + rnd(seed, j+70)*0.012
			y0, x0 := math.Sincos(angle - w)
			y1, x1 := math.Sincos(angle + w)
			y, x := math.Sincos(angle)
			a.rays[i] = sceneRay{x0, y0, x1, y1, x, y, 1 + rnd(seed, j+140)*0.5}
		}
		c.rays[seed] = a
	}
	if a.base != base || a.rim != rim || a.e != e {
		a.base, a.rim, a.e = base, rim, e
		a.path.Reset()
		for _, r := range a.rays {
			inner := base*r.reach + (1-e)*rim*0.4
			a.path.MoveTo(f32(r.outerX0*rim), f32(r.outerY0*rim)).
				LineTo(f32(r.innerX*inner), f32(r.innerY*inner)).
				LineTo(f32(r.outerX1*rim), f32(r.outerY1*rim)).Close()
		}
	}
	return &a.path
}

// comicPanel puts a white border behind the black panel's edge.
func (g *sceneG) comicPanel(p scenePan, ink ui.Color) {
	g.in(p.f, func() {
		r := p.r
		g.boxStroke(float64(r.X), float64(r.Y), float64(r.W), float64(r.H), 10, white)
	})
	g.fillPan(p, ink)
}

// drawPop is 波普放射线: pulsing halftone dots, rotating rays and comic panels.
func (g *sceneG) drawPop(si int) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	ink, bg := ui.Hex("#111111"), g.pal.bg
	g.fillBg(bg)
	step, pulse := max(14, min(W, H)*0.03), 1+g.pulse()*0.5
	dots := ink.Alpha(0.12)
	for row := 0; float64(row)*step < H+step; row++ {
		y := float64(row) * step
		r := step * 0.16 * pulse * (0.5 + y/H*0.7)
		for x := float64(row%2) * step / 2; x < W+step; x += step {
			g.circle(x, y, r, dots)
		}
	}
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, _ [2]float64) []scenePan {
		x, y, base := W/2, H/2, min(W, H)*0.2
		if L != nil {
			x, y, base = L.cx, L.cy, max(L.bw(), L.bh())*0.62
		}
		flow := g.fl(s, 1, xf)
		if e := g.stag(s, 0, 0.3); e > 0 {
			f := flow.of(sim{x: x, y: y, r: t*0.12*dr + rnd(s.seed, 61)*6, s: 1})
			p := g.popRays(s.seed, base, math.Hypot(W, H), e)
			g.in(f, func() { g.p.FillPath(p, g.col(ink.Alpha(0.55))) })
		}
		e := g.stag(s, 0.02, 0.35)
		if L == nil || e <= 0 {
			return nil
		}
		f, ph := flow.of(L.frame()), rnd(s.seed, 62)*6
		var p scenePan
		switch s.idx % 3 {
		case 0:
			x := L.bcx() + math.Sin(t*0.6+ph)*L.f*0.2*dr
			f = f.of(sim{x: x, y: L.bcy(), r: 0.32, s: 1})
			p = pan(f, 0, -H, W*1.4*e, H*2, 0)
		case 1:
			r := max(L.bw()*0.36, L.bh()*0.95) * e
			f = f.of(sim{x: L.x1 - L.bw()*0.18, y: L.bcy() - L.bh()*0.15, r: t*0.2*dr + ph, s: 1})
			const n = 28
			var star ui.Path
			star.MoveTo(f32(r*(1+rnd(s.seed, 0)*0.18)), 0)
			for i := 1; i < n; i++ {
				a, reach := float64(i)/n*math.Pi*2, r*0.62
				if i%2 == 0 {
					reach = r * (1 + rnd(s.seed, float64(i))*0.18)
				}
				star.LineTo(f32(math.Cos(a)*reach), f32(math.Sin(a)*reach))
			}
			star.Close().Join(ui.MiterJoin).MiterLimit(10)
			g.in(f, func() {
				g.p.StrokePath(&star, 10, g.col(white))
				g.p.FillPath(&star, g.col(ink))
			})
			core := r * 0.62
			return []scenePan{pan(f, -core, -core, core*2, core*2, core)}
		default:
			y := mix(L.y0, L.y1, 0.55) + math.Sin(t*0.7+ph)*L.bh()*0.08*dr
			p = pan(f, -W*1.2, y, W*2.4, H*e, 0)
		}
		g.comicPanel(p, ink)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c, hero, accent := ink, g.pal.b.Mix(black, 0.55), g.pal.b
		if inverse {
			c, hero, accent = white, bg, bg
		}
		g.drawLine(s, L, setPop, c, hero, accent, par)
	}, ink)
}

// slabScheme inverts the colors for the section's second line.
func slabScheme(s *sceneShot) bool {
	return s != nil && !s.bridge && s.lidx == 1
}

// slabShape draws a growing slab with a slanted tip and returns the
// rectangular body through which the words can be redrawn.
func (g *sceneG) slabShape(f sim, h, e, tip float64, c ui.Color) scenePan {
	length := math.Hypot(g.W, g.H) * 1.3
	x0, x1 := -length/2, mix(-length/2, length/2, e)
	if e > 0 {
		var path ui.Path
		path.MoveTo(f32(x0), f32(-h/2)).LineTo(f32(x1+tip), f32(-h/2)).
			LineTo(f32(x1), f32(h/2)).LineTo(f32(x0), f32(h/2)).Close()
		g.in(f, func() { g.p.FillPath(&path, g.col(c)) })
	}
	return pan(f, x0, -h/2, x1-x0, h, 0)
}

func (g *sceneG) slabInterlude(si int, ink ui.Color) {
	W, H := g.W, g.H
	v := g.t - g.plan.secs[si].start
	text := "AGAIN"
	if si == 2 {
		text = "CHORUS"
	}
	g.word(g.plan.text(text), min(H*0.42, W*0.2), W*(0.56-v*0.025*g.drift()), H*0.5, 0, 1, ink.Alpha(0.23))
	e := 1.0
	if !g.still {
		e = eoc((v - 0.3) / 0.6)
	}
	g.slabShape(sim{x: W / 2, y: H * 0.5, r: -0.32, s: 1}, H*0.12, e, H*0.06, g.pal.slab)
}

// drawFull is 满屏: bands cross the words, and an angled wipe changes the
// colors between lines.
func (g *sceneG) drawFull(si int) {
	cur, last, _ := g.shotState(si)
	newScheme, oldScheme := slabScheme(cur), slabScheme(last)
	u := g.t - cur.at
	if last == nil || newScheme == oldScheme || u >= 0.45 || g.still {
		g.renderFull(si, cur, newScheme)
		return
	}
	W, H := g.W, g.H
	g.renderFull(si, cur, oldScheme)
	const sl = 0.45
	x := mix(-H*sl/2, W+H*sl/2+14, eio(u/0.45))
	w := W*3 + H
	f := sim{x: x, y: H / 2, r: -math.Atan(sl), s: 1}
	g.clipIn(f, ui.Rect{X: f32(-w), Y: f32(-H * 2), W: f32(w), H: f32(H * 4)}, 0, func() {
		g.renderFull(si, cur, newScheme)
	})
	c := g.pal.bg
	if !newScheme {
		c = g.pal.ink
	}
	g.in(f, func() { g.rect(-12/math.Hypot(1, sl), -H*2, 12/math.Hypot(1, sl), H*4, c) })
}

func (g *sceneG) renderFull(si int, cur *sceneShot, inverse bool) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	bg, ink := g.pal.bg, g.pal.ink
	if inverse {
		bg, ink = ink, bg
	}
	shake := 0.0
	if cur.main && !g.still && g.beat > 0 {
		u := t - cur.words[cur.hero].start
		if u >= 0 && u < 0.05 {
			bg, ink = ink, bg
		} else if u >= 0.05 && u < 0.25 {
			d := u - 0.05
			shake = math.Sin(d*70) * 7 * math.Exp(-d*16) * g.beat
		}
	}
	g.fillBg(bg)
	g.grain(0.06)
	breath := 1 + g.pulse()*0.04
	for i := range 3 {
		r := func(o float64) float64 { return rnd(77+float64(i), o) }
		g.circle(r(1)*W+math.Sin(t*0.4+float64(i))*20*dr, r(2)*H, min(W, H)*(0.18+r(3)*0.14)*breath, ink.Alpha(0.07))
	}
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan {
		if L == nil {
			g.slabInterlude(si, ink)
			return nil
		}
		h, a, side := max(L.f*1.25, H*0.18), L.rot, 1.0
		if s.idx%2 != 0 {
			side = -1
		}
		if a == 0 {
			a = -0.32
			if side < 0 {
				a = 0.3
			}
		}
		e, small := 1.0, 1.0
		if !g.still {
			e, small = eoc((t-s.at)/0.4), eoc((t-s.at-0.08)/0.45)
		}
		f := g.fl(s, 1, xf).of(sim{x: L.cx, y: L.cy, r: a, s: 1})
		g.slabShape(f.of(simT(0, -side*h*0.66)), h*0.16, small, h*0.08, g.pal.slab)
		off := side*h*0.3 + math.Sin(t*0.8+rnd(s.seed, 29)*6)*h*0.12*dr + shake
		p := g.slabShape(f.of(simT(0, off)), h, e, h*0.5*e, ink)
		g.slabBurst(s, L)
		g.heroFrame(setFull, s, true, g.pal.b, par)
		if e <= 0 {
			return nil
		}
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inside bool, par [2]float64) {
		c, accent := ink, g.pal.b
		if inside {
			c = bg
		}
		if sceneEntries[setFull][s.idx%3] == enMask {
			accent = white
			if inverse {
				accent = g.pal.slab
			}
		}
		g.drawLine(s, L, setFull, c, c, accent, par)
	}, ink)
	g.fullViewfinder(cur, ink)
}

func (g *sceneG) slabBurst(s *sceneShot, L *sceneLayout) {
	q := (g.t - s.words[s.hero].start - 0.13) / 0.5
	x, y, w, h, ok := L.heroBox()
	if g.still || !ok || q <= 0 || q >= 1 {
		return
	}
	g.in(L.frame(), func() {
		x, y := x+w/2, y+h/2
		r := max(w, h) * 0.62
		r0 := r * (1 + eoc(q)*0.25)
		r1 := r0 + r*0.22
		c := g.pal.b.Alpha(f32(1 - q))
		for i := range 16 {
			sn, cs := math.Sincos(float64(i) / 16 * math.Pi * 2)
			g.segment(x+cs*r0, y+sn*r0, x+cs*r1, y+sn*r1, 3, c)
		}
	})
}

func (g *sceneG) fullViewfinder(cur *sceneShot, ink ui.Color) {
	W, H := g.W, g.H
	m, b := min(W, H)*0.06, min(W, H)*0.07
	for _, sx := range [2]float64{1, -1} {
		for _, sy := range [2]float64{1, -1} {
			x, y := m, m
			if sx < 0 {
				x = W - m
			}
			if sy < 0 {
				y = H - m
			}
			g.line(x, y+sy*b, x, y, 2, ink)
			g.line(x, y, x+sx*b, y, 2, ink)
		}
	}
	fs := max(11, W*0.011)
	if !cur.bridge && (g.still || int(math.Floor(g.t*1.6))%2 == 0) {
		g.circle(m+b*0.5, m+b*0.55, fs*0.35, ui.Hex("#e8322b"))
	}
	x, y := W-m-b*0.5-fs*2.6, m+b*0.55-fs*0.45
	g.boxStroke(x, y, fs*2.2, fs*0.9, 2, ink)
	g.rect(x+3, y+3, fs*1.4, fs*0.9-6, ink)
}
