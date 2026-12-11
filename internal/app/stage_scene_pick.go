package app

import (
	"math"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/scene"
)

// scenePick is the group of sets 换景 chose for the song playing, from
// what is known of it: its wiki's styles, tags and tempo, how loud it is,
// its cover and how dense its lyrics are.
type scenePick struct {
	key    scenePickKey
	chosen int // what the song's features say
	shown  int // the group shown, which follows chosen at a section's start
	sec    int // the section shown last
	track  int64
	asked  int64 // the song whose loudness curve was asked for
}

// scenePickKey is what the choice was made of.
type scenePickKey struct {
	track            int64
	wiki, curve, art bool
	lines            int
}

// sceneGroup is the group song tr is set in at t seconds: the listener's
// own choice for it or its artist, or else what its features suit. What
// the features suit can change as they come in (its wiki, its loudness);
// the change shows at the next section, not in the middle of one.
func (a *app) sceneGroup(tr *netease.Track, lines []lyrics.Line, art *artwork, plan *scenePlan, t float64) int {
	if tr == nil {
		return 0
	}
	pk := &a.scene.pick
	if pk.asked != tr.ID {
		pk.asked = tr.ID
		a.pl.EnsureCurve()
	}
	ws := a.wikiFor(tr)
	curve, measured := a.pl.LoudnessCurve()
	hasArt := art != nil && !art.failed && art.bmp != nil
	key := scenePickKey{track: tr.ID, wiki: ws.wiki != nil, curve: measured, art: hasArt, lines: len(lines)}
	if key != pk.key {
		f := scene.Features{Energy: math.NaN(), Seed: tr.ID, Density: scene.Density(lines), Instrumental: len(lines) == 0}
		if ws.wiki != nil {
			facts := map[string][]string{}
			for _, fact := range ws.wiki.Facts {
				facts[fact.Label] = fact.Values
			}
			f.Styles, f.Moods, f.BPM = scene.Wiki(facts)
			f.Instrumental = f.Instrumental || scene.Instrumental(facts)
		}
		if e, ok := scene.Energy(curve); measured && ok {
			f.Energy = e
		}
		if hasArt {
			f.Cover, f.HasCover = art.scene, true
		}
		pk.chosen = int(scene.Choose(f).Group)
		if pk.key.track != tr.ID {
			pk.shown = pk.chosen
		}
		pk.key = key
	}
	si := 0
	for i := range plan.secs {
		if plan.secs[i].start <= t {
			si = i
		}
	}
	if si != pk.sec || t < 1 {
		pk.shown = pk.chosen
	}
	pk.sec = si
	// The listener's own choice comes first; what the features suit is
	// still worked out, for the menu to name it.
	if g, ok := a.sceneOwnGroup(tr); ok {
		return g
	}
	return pk.shown
}

// sceneOwnGroup is the group the listener chose for song tr, or for its
// first artist.
func (a *app) sceneOwnGroup(tr *netease.Track) (int, bool) {
	if g, ok := a.settings.SceneSong[tr.ID]; ok {
		return g, true
	}
	if len(tr.Artists) > 0 {
		if g, ok := a.settings.SceneArtist[tr.Artists[0].ID]; ok {
			return g, true
		}
	}
	return 0, false
}

// sceneMenu is 换景's part of the style menu: which group the song is set
// in, and its artist's songs.
func (a *app) sceneMenu() []menuAction {
	tr := a.pl.Current()
	if tr == nil {
		return nil
	}
	s := &a.settings
	auto := sceneGroupNames[a.scene.pick.chosen]
	set := func(m *map[int64]int, id int64, g int) func() {
		return func() {
			if g < 0 {
				delete(*m, id)
			} else {
				if *m == nil {
					*m = map[int64]int{}
				}
				(*m)[id] = g
			}
			s.save()
		}
	}
	own, ok := s.SceneSong[tr.ID]
	song := []menuAction{{label: "自动（" + auto + "）", checked: !ok, do: set(&s.SceneSong, tr.ID, -1)}}
	note := "自动"
	for g, name := range sceneGroupNames {
		song = append(song, menuAction{label: name, checked: ok && own == g, do: set(&s.SceneSong, tr.ID, g)})
		if ok && own == g {
			note = name
		}
	}
	out := []menuAction{{label: "这首用", note: note, sub: [][]menuAction{song}}}
	if len(tr.Artists) > 0 && tr.Artists[0].ID > 0 {
		id := tr.Artists[0].ID
		own, ok := s.SceneArtist[id]
		artist := []menuAction{{label: "不指定", checked: !ok, do: set(&s.SceneArtist, id, -1)}}
		note := "不指定"
		for g, name := range sceneGroupNames {
			artist = append(artist, menuAction{label: name, checked: ok && own == g, do: set(&s.SceneArtist, id, g)})
			if ok && own == g {
				note = name
			}
		}
		out = append(out, menuAction{label: tr.Artists[0].Name + "的歌都用", note: note, sub: [][]menuAction{artist}})
	}
	return out
}
