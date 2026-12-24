package app

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/mpv"
)

type fakeMPV struct {
	status       mpv.Status
	loaded       []miruro.PlayableStream
	loadedStart  []float64
	seeksAbs     []float64
	seeksRel     []float64
	pausedCalls  []bool
	togglePauses int
	toggleMutes  int
	toggleSubs   int
	volumes      []float64
}

func (f *fakeMPV) Init() error                       { f.status.Ready = true; return nil }
func (f *fakeMPV) Shutdown()                         {}
func (f *fakeMPV) SetOnFrame(func())                 {}
func (f *fakeMPV) Stop()                             {}
func (f *fakeMPV) TogglePause()                      { f.togglePauses++ }
func (f *fakeMPV) SetPause(p bool)                   { f.pausedCalls = append(f.pausedCalls, p) }
func (f *fakeMPV) SeekAbs(sec float64)               { f.seeksAbs = append(f.seeksAbs, sec) }
func (f *fakeMPV) SeekRel(delta float64)             { f.seeksRel = append(f.seeksRel, delta) }
func (f *fakeMPV) SetVolume(v float64)               { f.volumes = append(f.volumes, v) }
func (f *fakeMPV) ToggleMute()                       { f.toggleMutes++ }
func (f *fakeMPV) ToggleSub()                        { f.toggleSubs++ }
func (f *fakeMPV) PollStatus() mpv.Status            { return f.status }
func (f *fakeMPV) RenderFrame([]byte, int, int) bool { return false }
func (f *fakeMPV) LoadStream(st miruro.PlayableStream, s float64) error {
	f.loaded = append(f.loaded, st)
	f.loadedStart = append(f.loadedStart, s)
	return nil
}

func noopFetch(context.Context, string, string, string) ([]byte, int, error) {
	return nil, 200, nil
}

func TestFormatTime(t *testing.T) {
	cases := map[float64]string{
		0:    "00:00",
		65:   "01:05",
		1445: "24:05",
		3661: "1:01:01",
	}
	for in, want := range cases {
		if got := FormatTime(in); got != want {
			t.Fatalf("FormatTime(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestHeadlessSearchSelectionAndEpisodeRecordsHistory(t *testing.T) {
	fm := &fakeMPV{}
	var saved [][]history.Entry
	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry { return nil },
			SaveHistory: func(e []history.Entry) error {
				saved = append(saved, e)
				return nil
			},
		},
	})
	a.results.Set([]miruro.AnimeItem{{
		ID:      "show1",
		Title:   "Frieren: Beyond Journey's End",
		Year:    2023,
		Score:   91,
		EpCount: 28,
	}})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Click brand-new show from search results -> opens Episodes tab, does NOT auto-play.
	if err := tester.Click("Frieren: Beyond Journey's End"); err != nil {
		t.Fatalf("click anime: %v", err)
	}
	if a.tab.Peek() != TabEpisodes {
		t.Fatalf("tab = %v, want TabEpisodes", a.tab.Peek())
	}
	if !a.loadingEpisodes.Peek() {
		t.Fatalf("expected loadingEpisodes to be true")
	}
	if a.pendingResumeEp != "" || a.selectedEp.Peek() != -1 {
		t.Fatalf("new show should not auto-play: pendingResumeEp=%q selectedEp=%d", a.pendingResumeEp, a.selectedEp.Peek())
	}

	// Simulate episodes arriving, then click Episode 2.
	a.loadingEpisodes.Set(false)
	a.episodes.Set([]string{"1", "2", "3"})
	tester.Frame()

	if err := tester.Click("Episode 2"); err != nil {
		t.Fatalf("click episode 2: %v", err)
	}
	if a.selectedEp.Peek() != 1 {
		t.Fatalf("selectedEp = %d, want 1", a.selectedEp.Peek())
	}
	if !a.loadingStream.Peek() {
		t.Fatalf("expected loadingStream to be true")
	}
	hist := a.historyEntries.Peek()
	if len(hist) != 1 || hist[0].ID != "show1" || hist[0].Episode != "2" {
		t.Fatalf("unexpected history: %+v", hist)
	}
	if len(saved) == 0 {
		t.Fatalf("expected SaveHistory to be called")
	}
	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if ow := tester.OwnedWrites(); len(ow) != 0 {
		t.Fatalf("unexpected owned writes: %v", ow)
	}
}

func TestHeadlessPreviouslyWatchedSearchResultResumes(t *testing.T) {
	fm := &fakeMPV{}
	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry {
				return []history.Entry{{
					ID:          "show1",
					Title:       "Frieren: Beyond Journey's End",
					Episode:     "8",
					PositionSec: 315.0,
					DurationSec: 1450.0,
					Mode:        "sub",
				}}
			},
			SaveHistory: func([]history.Entry) error { return nil },
		},
	})
	a.results.Set([]miruro.AnimeItem{{
		ID:      "show1",
		Title:   "Frieren: Beyond Journey's End",
		Year:    2023,
		Score:   91,
		EpCount: 28,
	}})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	if !tester.HasText("Resume Ep 8") {
		t.Fatalf("expected Resume Ep 8 tag on previously watched search result")
	}
	if err := tester.Click("Frieren: Beyond Journey's End"); err != nil {
		t.Fatalf("click watched search result: %v", err)
	}
	if a.tab.Peek() != TabEpisodes || a.pendingResumeEp != "8" || a.pendingResumePos != 315.0 {
		t.Fatalf("expected auto-resume of Ep 8 at 315s, got tab=%v ep=%q pos=%v", a.tab.Peek(), a.pendingResumeEp, a.pendingResumePos)
	}
}

func TestHeadlessRecentlyPlayedResumesSavedEpisodeAndPosition(t *testing.T) {
	fm := &fakeMPV{}
	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry {
				return []history.Entry{{
					ID:          "show2",
					Title:       "Frieren: Beyond Journey's End Season 2",
					Episode:     "5",
					PositionSec: 420.0,
					DurationSec: 1500.0,
					Mode:        "dub",
				}}
			},
			SaveHistory: func([]history.Entry) error { return nil },
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	if !tester.HasText("Recently Played") {
		t.Fatalf("expected Recently Played heading, got texts: %v", tester.Texts())
	}

	if err := tester.Click("Resume Frieren: Beyond Journey's End Season 2"); err != nil {
		t.Fatalf("click history item: %v", err)
	}
	if a.tab.Peek() != TabEpisodes {
		t.Fatalf("tab = %v, want TabEpisodes", a.tab.Peek())
	}
	if a.mode.Peek() != ModeDub {
		t.Fatalf("mode = %v, want ModeDub", a.mode.Peek())
	}
	if a.pendingResumeEp != "5" || a.pendingResumePos != 420.0 {
		t.Fatalf("resume = (%q, %v), want (5, 420)", a.pendingResumeEp, a.pendingResumePos)
	}
	if !a.loadingEpisodes.Peek() {
		t.Fatalf("expected loadingEpisodes to be true")
	}
}

func TestHeadlessEscapeExitsFullscreenAndIINAHandoff(t *testing.T) {
	fm := &fakeMPV{}
	var fsCalls []bool
	var iinaCalled bool
	var iinaStart float64
	var iinaTitle string

	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			HasIINA: true,
			SetFullScreen: func(v bool) {
				fsCalls = append(fsCalls, v)
			},
			OpenIINA: func(st miruro.PlayableStream, title string, startSec float64) error {
				iinaCalled = true
				iinaTitle = title
				iinaStart = startSec
				return nil
			},
			LoadHistory: func() []history.Entry { return nil },
			SaveHistory: func([]history.Entry) error { return nil },
		},
	})
	a.currentAnime.Set(&miruro.AnimeItem{ID: "show1", Title: "Frieren"})
	a.episodes.Set([]string{"1"})
	a.selectedEp.Set(0)
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, TimePos: 123.0, Duration: 1400.0})
	a.variants.Set([]miruro.PlayableStream{{
		Label: "1080p", Height: 1080, Server: "srv", URL: "https://ex/1.m3u8", IsHLS: true,
	}})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Enter fullscreen, verify HUD auto-hides after 3s, then Escape exits fullscreen.
	a.ToggleFullscreen()
	tester.Frame()
	if !a.fullscreen.Peek() || a.sidebarOpen.Peek() {
		t.Fatalf("expected fullscreen=true, sidebarOpen=false")
	}
	if !a.hudVisible.Peek() {
		t.Fatalf("expected HUD visible right after entering fullscreen")
	}
	tester.Advance(3100 * time.Millisecond)
	if a.hudVisible.Peek() {
		t.Fatalf("expected HUD to auto-hide after 3s in fullscreen")
	}

	tester.Key(0, ui.KeyEscape)
	if a.fullscreen.Peek() || !a.sidebarOpen.Peek() || !a.hudVisible.Peek() {
		t.Fatalf("Escape did not exit fullscreen cleanly: fs=%v side=%v hud=%v", a.fullscreen.Peek(), a.sidebarOpen.Peek(), a.hudVisible.Peek())
	}
	if len(fsCalls) != 2 || !fsCalls[0] || fsCalls[1] {
		t.Fatalf("unexpected SetFullScreen calls: %v", fsCalls)
	}

	// Click IINA button -> pauses embedded mpv and hands off to IINA.
	if err := tester.Click("IINA"); err != nil {
		t.Fatalf("click IINA: %v", err)
	}
	if !iinaCalled {
		t.Fatalf("expected OpenIINA to be called")
	}
	if iinaTitle != "Frieren — Episode 1" || iinaStart != 123.0 {
		t.Fatalf("unexpected IINA handoff args: title=%q start=%v", iinaTitle, iinaStart)
	}
	if len(fm.pausedCalls) == 0 || !fm.pausedCalls[len(fm.pausedCalls)-1] {
		t.Fatalf("expected embedded mpv to be paused on IINA handoff")
	}
}

func TestHeadlessSeekBarNeverSeeksOnHoverOnlyClickAndDrag(t *testing.T) {
	fm := &fakeMPV{}
	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry { return nil },
			SaveHistory: func([]history.Entry) error { return nil },
		},
	})
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, TimePos: 100.0, Duration: 1000.0})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	box, ok := tester.Find("Seek timeline")
	if !ok || box.W <= 10 {
		t.Fatalf("could not find Seek timeline bounds: ok=%v box=%+v", ok, box)
	}
	cy := box.Y + box.H*0.5

	// Plain hover move MUST NOT seek.
	tester.MoveTo(ui.Point{X: box.X + box.W*0.5, Y: cy})
	if a.seeking || len(fm.seeksAbs) != 0 {
		t.Fatalf("plain hover triggered seek! seeking=%v seeks=%v", a.seeking, fm.seeksAbs)
	}

	// Primary press starts seeking and seeks to ~500s.
	tester.PressButton(ui.Point{X: box.X + box.W*0.5, Y: cy}, 0, 1)
	if !a.seeking || len(fm.seeksAbs) != 1 || math.Abs(fm.seeksAbs[0]-500.0) > 15.0 {
		t.Fatalf("press did not seek cleanly: seeking=%v seeks=%v", a.seeking, fm.seeksAbs)
	}

	// Drag to 75% seeks to ~750s.
	tester.MoveTo(ui.Point{X: box.X + box.W*0.75, Y: cy})
	if len(fm.seeksAbs) != 2 || math.Abs(fm.seeksAbs[1]-750.0) > 15.0 {
		t.Fatalf("drag did not seek cleanly: seeks=%v", fm.seeksAbs)
	}

	// Release stops seeking.
	tester.ReleaseButton(ui.Point{X: box.X + box.W*0.75, Y: cy}, 0)
	if a.seeking {
		t.Fatalf("expected seeking=false after release")
	}

	// Hover after release MUST NOT seek.
	tester.MoveTo(ui.Point{X: box.X + box.W*0.25, Y: cy})
	if len(fm.seeksAbs) != 2 {
		t.Fatalf("hover after release triggered seek: seeks=%v", fm.seeksAbs)
	}
}

func TestHeadlessSearchInputTypingDoesNotTriggerPlaybackShortcuts(t *testing.T) {
	fm := &fakeMPV{status: mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, Duration: 1000}}
	a := New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry { return nil },
			SaveHistory: func([]history.Entry) error { return nil },
		},
	})
	a.mpvStatus.Set(fm.status)

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	a.FocusSearch()
	tester.Frame()
	tester.Type("frieren film")
	if got := a.searchQuery.Peek(); got != "frieren film" {
		t.Fatalf("searchQuery = %q, want %q", got, "frieren film")
	}
	if a.fullscreen.Peek() || fm.toggleMutes != 0 || fm.togglePauses != 0 || fm.toggleSubs != 0 {
		t.Fatalf("typing into search box triggered playback shortcuts: fs=%v mute=%d pause=%d sub=%d",
			a.fullscreen.Peek(), fm.toggleMutes, fm.togglePauses, fm.toggleSubs)
	}

	// Pressing Enter submits search.
	tester.Key(0, ui.KeyEnter)
	if !a.loadingSearch.Peek() {
		t.Fatalf("expected Enter in search box to submit search")
	}

	// Verify full CPU rasterization completes cleanly with non-empty image.
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != DefaultWinW || img.Bounds().Dy() != DefaultWinH {
		t.Fatalf("unexpected rendered image bounds: %v", img)
	}
}
