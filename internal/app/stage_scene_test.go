package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// A song is cut into sections end to end, each opening on a shot of no
// words, and every word of its lines is in one shot, the shots of a
// section in the order they come.
func TestSceneShots(t *testing.T) {
	a, _, _ := playingApp()
	lines, _ := a.pl.Lyrics()
	p := planScene(lines, 200*time.Second)
	if len(p.secs) < 3 {
		t.Fatalf("%d sections, want the song cut into several", len(p.secs))
	}
	words := 0
	for si, s := range p.secs {
		if si > 0 && s.start != p.secs[si-1].end {
			t.Errorf("section %d starts at %v, the one before ends at %v", si, s.start, p.secs[si-1].end)
		}
		if !s.shots[0].bridge {
			t.Errorf("section %d opens on a shot of words", si)
		}
		for i, sh := range s.shots {
			words += len(sh.words)
			if i > 0 && sh.at <= s.shots[i-1].at {
				t.Errorf("section %d: shot %d comes in at %v, before the one before it", si, i, sh.at)
			}
			if sh.hd <= 0 || sh.next < sh.at {
				t.Errorf("section %d: shot %d from %v to %v gives way in %v", si, i, sh.at, sh.next, sh.hd)
			}
		}
	}
	want := 0
	for i := range lines {
		want += len(sceneWords(&lines[i]))
	}
	if words != want {
		t.Errorf("the shots hold %d words, the lines %d", words, want)
	}
	if p.secs[len(p.secs)-1].end != 200 {
		t.Errorf("the last section ends at %v, the song at 200", p.secs[len(p.secs)-1].end)
	}
}

// A line is cut at its words into one shot if short, two or three if
// long, and a shot doesn't start on a particle.
func TestSceneCuts(t *testing.T) {
	cases := []struct {
		text  string
		shots int
	}{
		{"晚风", 1},
		{"晚风把路灯一盏一盏点亮", 2},
		{"我在人群里慢慢走向你却不敢开口说出那一句话", 3},
		{"Every little light is calling out your name", 2},
		{"Makin' it right, oh", 2},
	}
	for _, c := range cases {
		l := lyrics.Line{At: 0, End: 5 * time.Second, Text: c.text}
		l.Words = lyrics.SpreadWords(c.text, l.At, l.End)
		ws := sceneWords(&l)
		cuts := shotCuts(ws)
		if len(cuts) != c.shots {
			t.Errorf("%q: %d shots, want %d", c.text, len(cuts), c.shots)
		}
		for _, w := range ws {
			if !hasLetter(w.text) {
				t.Errorf("%q: %q is a word of its own", c.text, w.text)
			}
		}
		for _, at := range cuts[:len(cuts)-1] {
			if ws[at].part {
				t.Errorf("%q: a shot starts on %q", c.text, ws[at].text)
			}
		}
	}
}

// The stage is a function of where the song is: the same position draws
// the same frame, whatever was drawn before it, in each group, its
// transitions too, in full motion and still.
func TestSceneSameFrame(t *testing.T) {
	a, _, _ := playingApp()
	lines, _ := a.pl.Lyrics()
	plan := planScene(lines, 200*time.Second)
	var sp sceneSprites
	at, group, still := 0.0, 0, false
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Draw(func(p *ui.Painter, r ui.Rect) {
			plan.size(float64(r.W), float64(r.H), "")
			g := &sceneG{p: p, W: float64(r.W), H: float64(r.H), a: 1, t: at, still: still,
				plan: plan, group: group, pal: scenePalette(ui.RGB(90, 140, 220)), art: &artwork{}, sp: &sp, beat: 1}
			g.frame()
		})
	}, 480, 320)
	frame := func(t float64) []byte {
		at = t
		tt.Frame()
		return bytes.Clone(tt.Image().Pix)
	}
	for _, still = range []bool{false, true} {
		for group = range sceneGroupNames {
			var times []float64
			for _, s := range plan.secs {
				times = append(times, s.start+0.3, s.start+3)
			}
			first := make([][]byte, len(times))
			for i, x := range times {
				first[i] = frame(x)
			}
			if bytes.Equal(first[0], first[1]) {
				t.Errorf("group %d, still %v: the stage stood still across a section", group, still)
			}
			for i := len(times) - 1; i >= 0; i-- {
				if !bytes.Equal(first[i], frame(times[i])) {
					t.Errorf("group %d, still %v: %.1f s drew another frame the second time", group, still, times[i])
				}
			}
		}
	}
}

// The style menu sets the song's group and its artist's, and takes them
// back.
func TestSceneMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = "scene"
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("律动效果"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := chooseItem(tt, "这首用", "复古纸感"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Texts())
	}
	if g, ok := a.settings.SceneSong[7]; !ok || g != 1 {
		t.Errorf("chose 复古纸感 for the song: %v", a.settings.SceneSong)
	}
	tr := a.pl.Current()
	if g, ok := a.sceneOwnGroup(tr); !ok || g != 1 {
		t.Errorf("the song's own group is %d, %v", g, ok)
	}
	tt.Frame()
	if err := tt.Click("律动效果"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	auto := "自动（" + sceneGroupNames[a.scene.pick.chosen] + "）"
	if err := chooseItem(tt, "这首用", auto); err != nil {
		t.Fatalf("%v; no 自动 in %q", err, tt.Texts())
	}
	if _, ok := a.settings.SceneSong[7]; ok {
		t.Errorf("chose 自动: the song keeps %v", a.settings.SceneSong)
	}
}

// BenchmarkSceneFrame is a frame of 换景 in a line, on each group's sets.
func BenchmarkSceneFrame(b *testing.B) {
	for _, style := range []string{"", "scene"} {
		b.Run("style="+style, func(b *testing.B) {
			a, tt, _ := playingApp()
			a.nowPlaying, a.npPane = true, paneStage
			a.settings.StageStyle = style
			a.pl.Seek(12 * time.Second)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			b.ResetTimer()
			for i := range b.N {
				a.pl.Seek(12*time.Second + time.Duration(i%60)*50*time.Millisecond)
				tt.Frame()
			}
		})
	}
}
