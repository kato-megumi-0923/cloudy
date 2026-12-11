package app

import (
	"math"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// sceneG draws a frame of 换景: the stage W by H, at t seconds into the
// song.
type sceneG struct {
	p     *ui.Painter
	W, H  float64
	t     float64
	a     float64 // the opacity of what is drawn, multiplied in
	still bool    // reduced motion: words fade in where they stand, the sets still
	off   bool    // no motion: words and sets cut in
	plan  *scenePlan
	group int
	from  int // the group the section before was shown in
	// lyricA is how much the words show: little, under a hot comment.
	lyricA float64
	pal    scenePal
	art    *artwork
	sp     *sceneSprites
	beat   float64 // how strongly the beat shows, 0 to 1
}

// A sim is a move, turn and uniform scale: a point goes to (x, y) plus
// it turned by r radians and scaled by s.
type sim struct{ x, y, r, s float64 }

func simT(x, y float64) sim { return sim{x: x, y: y, s: 1} }

// of is a after b: b applies first.
func (a sim) of(b sim) sim {
	c, sn := math.Cos(a.r), math.Sin(a.r)
	return sim{x: a.x + a.s*(c*b.x-sn*b.y), y: a.y + a.s*(sn*b.x+c*b.y), r: a.r + b.r, s: a.s * b.s}
}

func (a sim) inv() sim {
	s := 1 / a.s
	c, sn := math.Cos(-a.r), math.Sin(-a.r)
	return sim{x: -s * (c*a.x - sn*a.y), y: -s * (sn*a.x + c*a.y), r: -a.r, s: s}
}

func (a sim) apply(x, y float64) (float64, float64) {
	c, sn := math.Cos(a.r), math.Sin(a.r)
	return a.x + a.s*(c*x-sn*y), a.y + a.s*(sn*x+c*y)
}

func (a sim) transform() ui.Transform {
	return ui.Scaling(f32(a.s), f32(a.s)).Then(ui.Rotation(f32(a.r * 180 / math.Pi))).Then(ui.Translation(f32(a.x), f32(a.y)))
}

func f32(v float64) float32 { return float32(v) }

// in draws fn moved by f.
func (g *sceneG) in(f sim, fn func()) {
	if f.s <= 0 {
		return
	}
	g.p.Transform(f.transform(), 0, 0, fn)
}

// clipIn clips what fn draws, where it is, to the rounded rect r in the
// frame f.
func (g *sceneG) clipIn(f sim, r ui.Rect, radius float64, fn func()) {
	if f.s <= 0 {
		return
	}
	g.in(f, func() { g.p.Clip(r, f32(radius), func() { g.in(f.inv(), fn) }) })
}

// withAlpha draws fn k as opaque.
func (g *sceneG) withAlpha(k float64, fn func()) {
	saved := g.a
	g.a *= clamp(k, 0, 1)
	if g.a > 0.002 {
		fn()
	}
	g.a = saved
}

func (g *sceneG) col(c ui.Color) ui.Color { return c.Alpha(f32(g.a)) }

func (g *sceneG) rect(x, y, w, h float64, c ui.Color) {
	g.p.Fill(ui.Rect{X: f32(x), Y: f32(y), W: f32(w), H: f32(h)}, g.col(c), 0)
}

func (g *sceneG) rrect(x, y, w, h, r float64, c ui.Color) {
	g.p.Fill(ui.Rect{X: f32(x), Y: f32(y), W: f32(w), H: f32(h)}, g.col(c), f32(r))
}

func (g *sceneG) circle(x, y, r float64, c ui.Color) {
	g.p.Fill(ui.Rect{X: f32(x - r), Y: f32(y - r), W: f32(2 * r), H: f32(2 * r)}, g.col(c), f32(r))
}

func (g *sceneG) ring(x, y, r, width float64, c ui.Color) {
	g.p.Stroke(ui.Rect{X: f32(x - r), Y: f32(y - r), W: f32(2 * r), H: f32(2 * r)}, g.col(c), f32(r), f32(width))
}

func (g *sceneG) line(x0, y0, x1, y1, width float64, c ui.Color) {
	g.p.Line(f32(x0), f32(y0), f32(x1), f32(y1), f32(width), g.col(c))
}

// fillBg fills the stage and a margin around it, for the camera's moves
// not to show its edges.
func (g *sceneG) fillBg(c ui.Color) { g.rect(-g.W*0.15, -g.H*0.15, g.W*1.3, g.H*1.3, c) }

// A scenePan is a panel a composition puts under the words: the words
// over it are drawn again in the panel's colors.
type scenePan struct {
	f      sim
	r      ui.Rect
	radius float64
}

func pan(f sim, x, y, w, h, radius float64) scenePan {
	return scenePan{f: f, r: ui.Rect{X: f32(x), Y: f32(y), W: f32(max(w, 0)), H: f32(max(h, 0))}, radius: radius}
}

func (g *sceneG) fillPan(p scenePan, c ui.Color) {
	g.in(p.f, func() { g.p.Fill(p.r, g.col(c), f32(p.radius)) })
}

// The words are shaped once, at sceneRef, in the lyrics' font, and
// scaled as they are drawn.
const (
	sceneRef    = 100
	sceneWeight = 800
)

// A sceneText is some text shaped at sceneRef: w wide, its baseline base
// under its top.
type sceneText struct {
	lay     *ui.TextLayout
	w, base float64
}

// size makes the plan's layouts for a stage w by h in family, again if
// it changed.
func (p *scenePlan) size(w, h float64, family string) {
	if p.w == w && p.h == h && p.family == family {
		return
	}
	if p.family != family {
		p.texts, p.flashes = nil, nil
	}
	p.w, p.h, p.family = w, h, family
	for si := range p.secs {
		for _, s := range p.secs[si].shots {
			s.lays = [sceneSets]*sceneLayout{}
		}
	}
}

func (p *scenePlan) text(s string) *sceneText {
	if t, ok := p.texts[s]; ok {
		return t
	}
	if p.texts == nil {
		p.texts = map[string]*sceneText{}
	}
	t := p.shape(s)
	p.texts[s] = t
	return t
}

// flash is text shown only for a moment, a scramble's passing letters:
// a few are kept, apart from the song's words.
func (p *scenePlan) flash(s string) *sceneText {
	if t, ok := p.texts[s]; ok {
		return t
	}
	if t, ok := p.flashes[s]; ok {
		return t
	}
	if p.flashes == nil || len(p.flashes) >= 64 {
		p.flashes = map[string]*sceneText{}
	}
	t := p.shape(s)
	p.flashes[s] = t
	return t
}

func (p *scenePlan) shape(s string) *sceneText {
	font := ui.Font{Family: p.family, Size: sceneRef, Weight: sceneWeight}
	lay := ui.ShapeText(s, font, 0)
	w, h := lay.Size()
	m := font.Metrics()
	return &sceneText{lay: lay, w: float64(w), base: float64((h-m.Ascent-m.Descent)/2 + m.Ascent)}
}

// word draws t size big, its middle at (x, y), turned by rot and scaled
// by k more.
func (g *sceneG) word(t *sceneText, size, x, y, rot, k float64, c ui.Color) {
	g.wordXY(t, size, x, y, rot, k, k, c)
}

func (g *sceneG) wordXY(t *sceneText, size, x, y, rot, kx, ky float64, c ui.Color) {
	s := size / sceneRef
	tf := ui.Scaling(f32(s*kx), f32(s*ky)).Then(ui.Rotation(f32(rot * 180 / math.Pi))).Then(ui.Translation(f32(x), f32(y)))
	g.p.Transform(tf, 0, 0, func() { g.p.TextLayout(t.lay, f32(-t.w/2), f32(35-t.base), g.col(c)) })
}

// A sceneItem is a word, or in a column a character, as a shot lays it
// out: its middle, size and width, about the middle of the shot.
type sceneItem struct {
	t            *sceneText
	wi           int
	cx, cy, size float64
	w            float64
	hero         bool
}

type sceneLayout struct {
	items          []sceneItem
	rot, f         float64
	cx, cy         float64 // where its middle is on the stage
	column         bool
	x0, y0, x1, y1 float64 // its bounds about its middle
}

func (l *sceneLayout) bw() float64  { return l.x1 - l.x0 }
func (l *sceneLayout) bh() float64  { return l.y1 - l.y0 }
func (l *sceneLayout) bcx() float64 { return (l.x0 + l.x1) / 2 }
func (l *sceneLayout) bcy() float64 { return (l.y0 + l.y1) / 2 }

// frame is the layout's own frame, f moved along a shot's flow first.
func (l *sceneLayout) frame() sim { return sim{x: l.cx, y: l.cy, r: l.rot, s: 1} }

// layout lays shot s out on set k.
func (g *sceneG) layout(s *sceneShot, k int) *sceneLayout {
	if l := s.lays[k]; l != nil {
		return l
	}
	W, H := g.W, g.H
	mode := sceneModes[k][s.idx%3]
	if !s.cjk && mode == modeColumn {
		mode = modeTilt
	}
	heroK := 1.8
	if k == setStrands {
		heroK = 1.6
	}
	f0 := min(W*0.068, H*0.15)
	if s.cjk {
		f0 = min(W*0.08, H*0.15)
	}
	rel := func(i int) float64 {
		switch {
		case i == s.hero:
			return heroK
		case s.words[i].part:
			return 0.7
		}
		return 1
	}
	L := &sceneLayout{f: f0}
	if mode == modeColumn {
		type ch struct {
			t  *sceneText
			wi int
			r  float64
		}
		var chars []ch
		for i, w := range s.words {
			for _, r := range w.text {
				if !unicode.IsSpace(r) {
					chars = append(chars, ch{g.plan.text(string(r)), i, rel(i)})
				}
			}
		}
		cols := 1
		if len(chars) > 6 {
			cols = 2
		}
		per := (len(chars) + cols - 1) / cols
		colH := func(a []ch) float64 {
			h := 0.0
			for _, c := range a {
				h += c.r * f0 * 1.04
			}
			return h
		}
		var cs [][]ch
		tallest := 0.0
		for c := range cols {
			a := chars[min(c*per, len(chars)):min((c+1)*per, len(chars))]
			cs = append(cs, a)
			tallest = max(tallest, colH(a))
		}
		sc := min(1, H*0.74/max(tallest, 1))
		f := f0 * sc
		L.f = f
		for c, a := range cs {
			x := 0.0
			if cols > 1 {
				x = f * 1.05
				if c == 1 {
					x = -f * 1.05
				}
			}
			y := -colH(a) * sc / 2
			if c == 1 {
				y += f * 0.9
			}
			if cols == 2 {
				y -= f * 0.45
			}
			for _, ch := range a {
				sz := ch.r * f
				L.items = append(L.items, sceneItem{t: ch.t, wi: ch.wi, cx: x, cy: y + sz*0.52, size: sz, w: sz, hero: ch.wi == s.hero})
				y += sz * 1.04
			}
		}
		L.column = true
	} else {
		type wd struct {
			t        *sceneText
			wi       int
			size, tw float64
			adv      float64
		}
		ws := make([]wd, len(s.words))
		for i, w := range s.words {
			t := g.plan.text(w.text)
			size := rel(i) * f0
			tw := t.w * size / sceneRef
			adv := tw
			if w.space {
				adv += size * 0.3
			}
			ws[i] = wd{t, i, size, tw, adv}
		}
		rows := [][]wd{ws}
		if mode == modeStack && len(ws) > 1 {
			total, acc, cut := 0, 0, 1
			for _, w := range s.words {
				total += len([]rune(w.text))
			}
			for i, w := range s.words {
				acc += len([]rune(w.text))
				if acc*2 >= total {
					cut = i + 1
					break
				}
			}
			cut = min(max(cut, 1), len(ws)-1)
			rows = [][]wd{ws[:cut], ws[cut:]}
		}
		rowW := func(r []wd) float64 {
			w := 0.0
			for _, x := range r {
				w += x.adv
			}
			return w
		}
		maxW := W * 0.84
		switch {
		case k == setProgress:
			maxW = W * 0.56
		case mode == modeTilt:
			maxW = W * 0.78
		}
		widest := 0.0
		for _, r := range rows {
			widest = max(widest, rowW(r))
		}
		sc := min(1, maxW/max(widest, 1))
		L.f = f0 * sc
		rowH := make([]float64, len(rows))
		totH := 0.0
		for ri, r := range rows {
			for _, x := range r {
				rowH[ri] = max(rowH[ri], x.size*sc*1.02)
			}
			totH += rowH[ri]
		}
		top := -totH / 2
		for ri, r := range rows {
			shift := 0.0
			if len(rows) > 1 {
				shift = W * 0.05
				if ri == 0 {
					shift = -W * 0.05
				}
			}
			x := -rowW(r)*sc/2 + shift
			base := top + rowH[ri]*0.86
			for _, w := range r {
				size, tw := w.size*sc, w.tw*sc
				L.items = append(L.items, sceneItem{t: w.t, wi: w.wi, cx: x + tw/2, cy: base - size*0.35, size: size, w: tw, hero: w.wi == s.hero})
				x += w.adv * sc
			}
			top += rowH[ri]
		}
		if mode == modeTilt {
			L.rot = -0.19
			if k == setStrands {
				L.rot = 0.13
			}
		}
	}
	ox, oy := rnd(s.seed, 3)-0.5, rnd(s.seed, 4)-0.5
	L.cx = W/2 + ox*W*0.08
	switch k {
	case setProgress:
		L.cx = W * 0.6
	case setStrands:
		side := 1.0
		if s.idx%2 == 1 {
			side = -1
		}
		k := 0.3
		if L.column {
			k = 1
		}
		L.cx = W/2 + side*W*0.12*k
	}
	L.cy = H * 0.5
	switch k {
	case setFull:
		L.cy = H * 0.47
	case setWindow, setGrid:
		L.cy = H * 0.4
	case setSky:
		L.cy = H * 0.45
	}
	L.cy += oy * H * 0.06
	L.x0, L.y0, L.x1, L.y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, it := range L.items {
		x0, y0, x1, y1 := it.cx-it.w/2, it.cy-it.size*0.51, it.cx+it.w/2, it.cy+it.size*0.49
		if L.column {
			x0, y0, x1, y1 = it.cx-it.size/2, it.cy-it.size/2, it.cx+it.size/2, it.cy+it.size/2
		}
		L.x0, L.y0, L.x1, L.y1 = min(L.x0, x0), min(L.y0, y0), max(L.x1, x1), max(L.y1, y1)
	}
	if len(L.items) == 0 {
		L.x0, L.y0, L.x1, L.y1 = 0, 0, 0, 0
	}
	s.lays[k] = L
	return L
}

// heroBox is where the main word is in L's frame.
func (l *sceneLayout) heroBox() (x, y, w, h float64, ok bool) {
	x0, x1, size, cy := math.Inf(1), math.Inf(-1), 0.0, 0.0
	for _, it := range l.items {
		if !it.hero {
			continue
		}
		if l.column {
			return it.cx - it.size*0.56, it.cy - it.size*0.56, it.size * 1.12, it.size * 1.12, true
		}
		x0, x1, size, cy = min(x0, it.cx-it.w/2), max(x1, it.cx+it.w/2), it.size, it.cy
		ok = true
	}
	return x0 - size*0.08, cy - size*0.51, x1 - x0 + size*0.16, size * 1.04, ok
}

// The curves of the shots' moves.
func eoc(t float64) float64 { return 1 - math.Pow(1-clamp(t, 0, 1), 3) }

func eio(t float64) float64 {
	t = clamp(t, 0, 1)
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

func backOut(t float64) float64 {
	t = clamp(t, 0, 1) - 1
	return 1 + 2.4*t*t*t + 1.4*t*t
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// rnd is a number from 0 to 1 that seed and o pick, the same each time.
func rnd(seed, o float64) float64 {
	v := math.Sin(seed*12.9898+o*78.233) * 43758.5453
	return v - math.Floor(v)
}

// heroPop is the main word landing: big, held a moment, then a little
// bounce.
func heroPop(u float64) float64 {
	switch {
	case u < 0:
		return 1
	case u < 0.07:
		return mix(1.35, 1, eoc(u/0.07))
	case u < 0.13:
		return 1
	}
	return 1 + 0.09*math.Exp(-(u-0.13)*9)*math.Sin((u-0.13)*22)
}

// spread is how far the words sung have drawn apart, up to 5.5 % by the
// end of the shot.
func (g *sceneG) spread(w *sceneWord, s *sceneShot) float64 {
	if g.still {
		return 0
	}
	rs := max(w.end, w.start+0.3)
	return 0.055 * eio((g.t-rs)/max(s.next-rs, 0.3))
}

// sceneGlyphs are the characters words scramble through.
const sceneGlyphs = "夜光风灯心纸星路网信天回望寄写缠话放走群慢满落色"

func scrambled(text string, seed, t float64) string {
	n := math.Floor(t * 9)
	glyphs := []rune(sceneGlyphs)
	var b strings.Builder
	for i, c := range text {
		r := rnd(n+seed*3, float64(i))
		switch {
		case unicode.Is(unicode.Han, c):
			b.WriteRune(glyphs[int(r*float64(len(glyphs)))%len(glyphs)])
		case c >= 'a' && c <= 'z':
			b.WriteRune('a' + rune(r*26))
		case c >= 'A' && c <= 'Z':
			b.WriteRune('A' + rune(r*26))
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// drawLine draws the words of shot s laid out as L on set k: col before
// they are sung, heroCol for the main word sung, acc the accents of the
// entries. par is how far the shot has moved, for the near words to move
// more.
func (g *sceneG) drawLine(s *sceneShot, L *sceneLayout, k int, col, heroCol, acc ui.Color, par [2]float64) {
	t := g.t
	entry := sceneEntries[k][s.idx%3]
	g.in(L.frame(), func() {
		c, sn := math.Cos(-L.rot), math.Sin(-L.rot)
		px, py := par[0]*c-par[1]*sn, par[0]*sn+par[1]*c
		lim := min(g.W, g.H) * 0.07
		last := -1
		for i := range L.items {
			it := &L.items[i]
			w := &s.words[it.wi]
			u := t - w.start
			sung := u >= 0
			if sung {
				last = i
			}
			cc := col
			if it.hero && sung {
				cc = heroCol
			}
			sd := s.seed*13 + float64(i)
			lead := -0.2
			if it.hero {
				lead = 0.35
			}
			sp := g.spread(w, s)
			x := it.cx*(1+sp) + clamp(px*lead, -lim, lim)
			y := it.cy*(1+sp) + clamp(py*lead, -lim, lim)
			hp := 1.0
			if it.hero {
				hp = heroPop(u)
			}
			put := func(txt *sceneText, k, ox, oy, r float64, c ui.Color, a float64) {
				g.withAlpha(a, func() { g.word(txt, it.size, x+ox, y+oy, r, k, c) })
			}
			box := func(fn func()) { g.in(simT(x, y), fn) }
			// The main word of a dark set lands in red and cyan, coming
			// together.
			rgb := func(k, a float64, flip float64) {
				if !(it.hero && s.main && sung && u < 0.35 && sceneDark(sceneSetOf(g, s)) && !g.still && g.beat > 0) {
					return
				}
				o := it.size * 0.07 * math.Exp(-u*9) * g.beat
				for j, cc := range []ui.Color{ui.Hex("#ff2d55"), ui.Hex("#19d3ff")} {
					d := o * float64(j*2-1)
					g.withAlpha(0.85*a, func() { g.wordXY(it.t, it.size, x+d, y, 0, k*flip, k, cc) })
				}
			}
			if g.still {
				p := clamp((t-max(w.start-0.12, s.at))/0.25, 0, 1)
				if p > 0 {
					put(it.t, 1, 0, 0, 0, cc, p)
				}
				continue
			}
			if entry != enFlip {
				rgb(hp, 1, 1)
			}
			switch entry {
			case enType:
				if sung {
					put(it.t, hp*mix(1.12, 1, eoc(u/0.05)), 0, 0, 0, cc, 1)
				}
			case enScramble:
				if !sung {
					if t < s.at-0.05 {
						continue
					}
					gt := g.plan.flash(scrambled(s.words[it.wi].text, sd, t))
					if L.column {
						gt = g.plan.flash(scrambled(string([]rune(s.words[it.wi].text)[0]), sd, t))
					}
					kx := 1.0
					if gt.w > 0 && !L.column {
						kx = min(1, it.w/(gt.w*it.size/sceneRef))
					}
					g.withAlpha(0.32, func() { g.wordXY(gt, it.size, x, y, 0, kx, 1, col) })
					continue
				}
				put(it.t, hp*mix(1.12, 1, eoc(u/0.12)), 0, 0, 0, cc, 1)
			case enBoxed:
				bu := u + 0.12
				if bu < 0 {
					continue
				}
				bw, bh := it.w+it.size*0.14, it.size*1.08
				bin, bout := eoc(bu/0.12), clamp((u-0.15)/0.25, 0, 1)
				if bout < 1 {
					sc := bin * (1 - bout*0.25)
					box(func() {
						g.withAlpha(1-bout, func() {
							g.p.Stroke(ui.Rect{X: f32(-bw * sc / 2), Y: f32(-bh * sc / 2), W: f32(bw * sc), H: f32(bh * sc)}, g.col(acc), 0, 1.5)
						})
					})
				}
				if sung {
					put(it.t, hp*mix(0.6, 1, eoc(u/0.12)), 0, 0, 0, cc, 1)
				}
			case enMask:
				if u < -0.1 {
					continue
				}
				hm := 1.0
				if it.hero {
					hm = 1.12
				}
				bw, bh := (it.w+it.size*0.08)*hm, it.size*1.02*hm
				if sung {
					put(it.t, hp, 0, 0, 0, cc, 1)
				}
				for j, m := range [2]struct {
					d  float64
					c  ui.Color
					hh float64
				}{{0, acc, 1}, {0.05, col, 0.3}} {
					_ = j
					mm, rr := (u+0.1-m.d)/0.1, (u-m.d)/0.14
					if mm <= 0 || rr >= 1 {
						continue
					}
					x0 := 0.0
					if rr > 0 {
						x0 = eio(rr)
					}
					x1 := eoc(mm)
					if x1 <= x0 {
						continue
					}
					box(func() { g.rect(-bw/2+bw*x0, -bh/2+(1-m.hh)*bh/2, bw*(x1-x0), bh*m.hh, m.c) })
				}
			case enSplit:
				if !sung {
					continue
				}
				e := eoc(u / 0.24)
				if e >= 1 {
					put(it.t, hp, 0, 0, 0, cc, 1)
					continue
				}
				off := (1 - e) * it.size * 0.6
				for _, side := range [2]float64{-1, 1} {
					top := 0.0
					if side < 0 {
						top = -it.size * 1.5
					}
					g.clipIn(simT(x, y), ui.Rect{X: f32(-it.w*2 - off), Y: f32(top), W: f32(it.w*4 + off*2), H: f32(it.size * 1.5)}, 0, func() {
						put(it.t, hp, side*off, 0, 0, cc, clamp(e*3, 0, 1))
					})
				}
			case enScatter:
				p := (t - max(w.start-0.18, s.at-0.02)) / 0.4
				if p < 0 {
					continue
				}
				e := backOut(p)
				fx, fy, fr := (rnd(sd, 4)-0.5)*g.W*0.55, (rnd(sd, 5)-0.5)*g.H*0.55, (rnd(sd, 6)-0.5)*3
				c := col
				if sung {
					c = cc
				}
				put(it.t, hp, fx*(1-e), fy*(1-e), fr*(1-e), c, clamp(p*3, 0, 1))
			case enInk:
				// Faint before it is sung, inked as it is.
				if !sung {
					put(it.t, 1, 0, 0, 0, col, 0.22*clamp((t-s.at)/0.08, 0, 1))
					continue
				}
				e := eoc(u / 0.18)
				if e < 1 {
					put(it.t, 1, 0, 0, 0, col, 0.22*(1-e))
				}
				put(it.t, hp, 0, 0, 0, cc, e)
			case enEcho:
				if !sung {
					continue
				}
				e := eoc(u / 0.35)
				if e < 1 {
					for j := 5.0; j >= 1; j-- {
						put(it.t, hp, j*it.size*0.22*(1-e), -j*it.size*0.14*(1-e), 0, cc, (1-e)*(0.5-j*0.08))
					}
				}
				put(it.t, hp, 0, 0, 0, cc, 1)
			case enArc:
				p := (t - max(w.start-0.15, s.at-0.02)) / 0.4
				if p < 0 {
					continue
				}
				e := eoc(p)
				an, rr := (1-e)*1.5, mix(1.5, 1, e)
				ca, sa := math.Cos(an), math.Sin(an)
				c := col
				if sung {
					c = cc
				}
				put(it.t, hp, (x*ca-y*sa)*rr-x, (x*sa+y*ca)*rr-y, an, c, clamp(p*3, 0, 1))
			case enFlip:
				if !sung {
					continue
				}
				e := eoc(u / 0.28)
				sx := max(0.02, math.Sin(e*math.Pi/2))
				fa := clamp(e*4, 0, 1)
				rgb(hp, fa, sx)
				g.withAlpha(fa, func() { g.wordXY(it.t, it.size, x, y, 0, sx*hp, hp, cc) })
			default: // enSlam
				if !sung {
					continue
				}
				e := eoc(u / 0.18)
				sc := 1 + (1-e)*0.6
				if e < 1 {
					put(it.t, sc*1.25, 0, 0, 0, cc, (1-e)*0.25)
				}
				put(it.t, sc*hp, 0, 0, 0, cc, clamp(e*3, 0, 1))
			}
		}
		// The typewriter's caret.
		if entry == enType && !g.still && t >= s.at-0.05 && len(L.items) > 0 {
			before := last < 0
			it := &L.items[max(last, 0)]
			typing := !before && t < s.words[len(s.words)-1].end
			rate := 2.5
			if before {
				rate = 3
			}
			if typing || int(math.Floor(t*rate))%2 == 0 {
				sp := 0.0
				if !before {
					sp = g.spread(&s.words[it.wi], s)
				}
				if L.column {
					y := it.cy*(1+sp) + it.size*0.58
					if before {
						y = it.cy*(1+sp) - it.size*0.62
					}
					g.rect(it.cx*(1+sp)-it.size*0.4, y, it.size*0.8, it.size*0.09, acc)
				} else {
					left := it.cx - it.w/2 + it.cx*sp
					x := left + it.w + it.size*0.06
					if before {
						x = left - it.size*0.12
					}
					g.rect(x, it.cy*(1+sp)-it.size*0.47, max(3, it.size*0.1), it.size*0.95, acc)
				}
			}
		}
	})
}

// sceneSetOf is the set shot s is drawn on.
func sceneSetOf(g *sceneG, s *sceneShot) int { return g.setOf(s.sec) }

// heroFrame frames shot s's main word as it lands: a box, or corner
// brackets.
func (g *sceneG) heroFrame(k int, s *sceneShot, brackets bool, c ui.Color, par [2]float64) {
	if s == nil || len(s.words) == 0 {
		return
	}
	hw := &s.words[s.hero]
	if g.t < hw.start {
		return
	}
	L := g.layout(s, k)
	bx, by, bw, bh, ok := L.heroBox()
	if !ok {
		return
	}
	x, y := L.frame().apply(bx+bw/2, by+bh/2)
	sp := g.spread(hw, s)
	lim := min(g.W, g.H) * 0.07
	arrive := g.t - hw.start
	e := eoc(arrive / 0.3)
	rx := L.cx + (x-L.cx)*(1+sp) + clamp(par[0]*0.35, -lim, lim)
	ry := L.cy + (y-L.cy)*(1+sp) + clamp(par[1]*0.35, -lim, lim)
	w, h := bw*mix(1.3, 1, e), bh*mix(1.3, 1, e)
	pad := 4 + 7*(1-math.Exp(-arrive/0.03))*math.Exp(-arrive*12)
	x0, y0, ww, hh := -w/2-pad, -h/2-pad, w+pad*2, h+pad*2
	g.in(sim{x: rx, y: ry, r: L.rot, s: 1}, func() {
		g.withAlpha(e, func() {
			if !brackets {
				g.p.Stroke(ui.Rect{X: f32(x0), Y: f32(y0), W: f32(ww), H: f32(hh)}, g.col(c), 0, 1.5)
				g.rect(x0-3, y0-3, 6, 6, c)
				g.rect(x0+ww-3, y0+hh-3, 6, 6, c)
				return
			}
			l := min(ww, hh) * 0.28
			for _, k := range [4][4]float64{{x0, y0, 1, 1}, {x0 + ww, y0, -1, 1}, {x0, y0 + hh, 1, -1}, {x0 + ww, y0 + hh, -1, -1}} {
				g.line(k[0], k[1]+k[3]*l, k[0], k[1], 3, c)
				g.line(k[0], k[1], k[0]+k[2]*l, k[1], 3, c)
			}
		})
	})
}

// shotState is the shot of section si now, and the one before it while
// it is still leaving.
func (g *sceneG) shotState(si int) (cur, last, prev *sceneShot) {
	shots := g.plan.secs[si].shots
	ci := 0
	for i, s := range shots {
		if s.at <= g.t {
			ci = i
		}
	}
	cur = shots[ci]
	if ci > 0 {
		last = shots[ci-1]
		if g.t < cur.at+last.hd {
			prev = last
		}
	}
	return cur, last, prev
}

// A shotXf is where a shot is as it comes in and leaves along its flow.
type shotXf struct{ x, y, sc, a, creep float64 }

func (g *sceneG) shotXf(s *sceneShot) shotXf {
	t := g.t
	ex := 0.0
	if s.hasNext {
		ex = eio((t - s.next) / s.hd)
	}
	if g.off {
		if s.hasNext && t >= s.next {
			return shotXf{sc: 1}
		}
		return shotXf{sc: 1, a: 1}
	}
	if g.still {
		in := 1.0
		if !s.bridge {
			in = eio((t - s.at) / 0.4)
		}
		return shotXf{sc: 1, a: (1 - ex) * in}
	}
	span := math.Abs(math.Cos(s.flow))*g.W + math.Abs(math.Sin(s.flow))*g.H
	pr := clamp((t-s.at)/max(s.next-s.at, 0.2), 0, 1)
	en := 1.0
	if !s.bridge {
		en = eoc((t - s.at) / (s.hd * 0.8))
	}
	tr := ex*span*0.55 - (1-en)*span*0.32
	return shotXf{x: math.Cos(s.flow) * tr, y: math.Sin(s.flow) * tr, sc: 1 - ex*0.08, a: 1 - ex, creep: eio(pr) * span * 0.035}
}

// pace is how long shot s's words take.
func pace(s *sceneShot) float64 {
	end := s.next
	if n := len(s.words); n > 0 {
		end = s.words[n-1].end
	}
	return max(0.5, end-s.t0)
}

// stag is how far a part of shot s's composition has come in: one that
// starts df and takes sf of the shot's pace, done as its words are.
func (g *sceneG) stag(s *sceneShot, df, sf float64) float64 {
	if g.still {
		return 1
	}
	p := pace(s)
	d, sp := clamp(p*df, 0, 1.4), clamp(p*sf, 0.7, 2.6)
	k := min(1, p/(d+sp))
	return eoc((g.t - s.t0 - d*k) / (sp * k))
}

// fl is the move of a part of shot s's composition e of the way in: from
// upstream, then creeping downstream under the words.
func (g *sceneG) fl(s *sceneShot, e float64, xf shotXf) sim {
	b := (1-e)*max(g.W, g.H)*0.09 - xf.creep
	return simT(-math.Cos(s.flow)*b, -math.Sin(s.flow)*b)
}

// A sceneCam is a shot's camera: a slow push along its flow, a breath of
// handheld once its words are in, and a punch as the main word lands.
func (g *sceneG) camera(s *sceneShot) sim {
	t, W, H := g.t, g.W, g.H
	am := 0.0
	if !g.still {
		pr := (t - s.at) / max(s.next-s.at, 0.2)
		cc := clamp(pr, 0, 1)
		am = cc*0.5 + eio(cc)*0.5 + max(0, pr-1)*0.35
	}
	tv := max(W, H) * 0.02
	fx, fy := math.Cos(s.flow), math.Sin(s.flow)
	z0 := 1 + rnd(s.seed, 14)*0.02
	push := 0.015
	if s.idx%2 == 1 {
		push = 0.035
	}
	z, r := mix(z0, z0+push, am), (rnd(s.seed, 11)-0.5)*0.014
	x, y := fx*mix(-tv/2, tv/2, am), fy*mix(-tv/2, tv/2, am)
	if !g.still {
		done := s.t0
		if n := len(s.words); n > 0 {
			done = s.words[n-1].start + 0.35
		}
		if bw := eio((t - done) / 1.2); bw > 0 {
			T, ph := t*math.Pi*2, rnd(s.seed, 15)*6.28
			x += W * 0.006 * (math.Sin(T*0.13+ph)*0.65 + math.Sin(T*0.31+ph*1.7)*0.35) * bw
			y += H * 0.006 * (math.Cos(T*0.11+ph*2.3)*0.65 + math.Sin(T*0.29+ph*0.9)*0.35) * bw
			z += 0.002 * math.Sin(T*0.09+ph*1.3) * bw
			r += 0.0015 * math.Sin(T*0.07+ph*2.9) * bw
		}
		if s.main {
			if u := t - s.words[s.hero].start; u > 0.13 {
				z += 0.025 * (1 - math.Exp(-(u-0.13)/0.03)) * math.Exp(-(u-0.13)*7) * g.beat
			}
		}
		sec := &g.plan.secs[s.sec]
		if sec.role == 2 && s == sec.first {
			if v := t - s.at; v > 0 {
				z += 0.07 * (1 - math.Exp(-v/0.04)) * math.Exp(-v*5) * g.beat
			}
		}
	}
	return simT(W/2+x, H/2+y).of(sim{r: r, s: z}).of(simT(-W/2, -H/2))
}

// A sceneComp draws a shot's composition and returns its panels.
type sceneComp func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan

// A sceneLine draws a shot's words, inv in the colors of its panels.
type sceneLine func(s *sceneShot, L *sceneLayout, inv bool, par [2]float64)

// shotFrame puts a shot's camera and its move on the stage together.
func (g *sceneG) shotFrame(s *sceneShot, xf shotXf) sim {
	x, y := g.W/2, g.H/2
	return simT(x+xf.x, y+xf.y).of(sim{s: xf.sc}).of(simT(-x, -y)).of(g.camera(s))
}

// drawShots draws the shots of section si in view: each one's
// composition, its words, and the words over its panels again in their
// colors.
func (g *sceneG) drawShots(si int, comp sceneComp, words sceneLine, ink ui.Color) {
	cur, _, prev := g.shotState(si)
	k := g.setOf(si)
	for _, s := range []*sceneShot{prev, cur} {
		if s == nil {
			continue
		}
		xf := g.shotXf(s)
		if xf.a <= 0 {
			continue
		}
		g.withAlpha(xf.a, func() {
			f := g.shotFrame(s, xf)
			g.in(f, func() {
				var L *sceneLayout
				if len(s.words) > 0 {
					L = g.layout(s, k)
				}
				par := [2]float64{xf.x, xf.y}
				pans := comp(s, L, xf, par)
				if L == nil {
					return
				}
				g.withAlpha(g.lyricA, func() {
					words(s, L, false, par)
					for _, p := range pans {
						g.clipIn(p.f, p.r, p.radius, func() { words(s, L, true, par) })
					}
				})
			})
		})
	}
	if cur.bridge && ink.A > 0 {
		g.countdown(si, ink)
	}
}

// countdown counts 3, 2, 1 into a loud section after a quieter one.
func (g *sceneG) countdown(si int, ink ui.Color) {
	sec := &g.plan.secs[si]
	if sec.role != 2 || si == 0 || g.plan.secs[si-1].role == 2 || sec.first == nil || g.still {
		return
	}
	beat := 0.625
	tr := 0.3
	if g.setOf(si) != g.setOf(si-1) {
		tr = trLength[sceneTransitions[g.group][(si-1)%4]]
	}
	cb := min(beat, (sec.first.at-sec.start-tr-0.1)/3)
	if cb < 0.25 {
		return
	}
	for n := 3; n >= 1; n-- {
		u := g.t - (sec.first.at - float64(n)*cb)
		if u < 0 || u >= cb {
			continue
		}
		s := mix(1.6, 1, eoc(u/0.15))
		a := clamp((cb-u)/0.12, 0, 1) * clamp(u/0.05, 0, 1)
		g.in(sim{x: g.W / 2, y: g.H / 2, s: s}, func() {
			g.withAlpha(a, func() {
				size := g.H * 0.2
				g.word(g.plan.text(string(rune('0'+n))), size, 0, g.H*0.012, 0, 1, ink)
				g.ring(0, 0, g.H*0.16, 3, ink)
			})
		})
	}
}

// wmark draws shot s's watermark: another line's main word, huge and
// faint, drifting.
func (g *sceneG) wmark(s *sceneShot, xf shotXf, c ui.Color, alpha float64) {
	if s.wm == "" {
		return
	}
	e := g.stag(s, 0.1, 0.6)
	if e <= 0 {
		return
	}
	g.in(g.fl(s, e, xf), func() {
		g.withAlpha(alpha*e, func() {
			g.word(g.plan.text(s.wm), min(g.H*0.62, g.W*0.4), g.W*(0.3+rnd(s.seed, 21)*0.4)+(g.t-s.t0)*8*g.drift(), g.H*0.5, 0, 1, c)
		})
	})
}
