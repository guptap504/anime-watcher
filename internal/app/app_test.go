package app

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/cast"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/imgcache"
	"aniwatch-mygo/internal/mangadex"
	"aniwatch-mygo/internal/mangastore"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/mpv"
	"aniwatch-mygo/internal/subs"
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

type fakeCast struct {
	devices     []cast.Device
	status      cast.Status
	loaded      []miruro.PlayableStream
	loadedStart []float64
	queuedItems [][]cast.QueueItem
	queueNexts  int
	queuePrevs  int
	seeks       []float64
	volumes     []float64
	toggles     int
	mutes       int
	subs        int
	disconnects int
}

func (f *fakeCast) Discover(context.Context) ([]cast.Device, error) { return f.devices, nil }
func (f *fakeCast) Connect(_ context.Context, dev cast.Device) error {
	f.status.Connected = true
	f.status.Device = dev
	f.status.PlayerState = "IDLE"
	f.status.Volume = 80
	return nil
}
func (f *fakeCast) Disconnect() error {
	f.disconnects++
	f.status = cast.Status{}
	return nil
}
func (f *fakeCast) Load(_ context.Context, st miruro.PlayableStream, _, _, _ string, startSec float64) error {
	f.loaded = append(f.loaded, st)
	f.loadedStart = append(f.loadedStart, startSec)
	f.status.PlayerState = "PLAYING"
	f.status.MediaSessionID = 42
	f.status.CurrentTime = startSec
	f.status.Duration = 1440
	f.status.QueueLen = 1
	f.status.HasSubTrack = st.SubURL != ""
	f.status.SubActive = st.SubURL != ""
	return nil
}
func (f *fakeCast) LoadQueue(_ context.Context, items []cast.QueueItem, startIdx int, startSec float64, expectSubs bool, _ cast.ResolveEpisodeFunc) error {
	f.queuedItems = append(f.queuedItems, items)
	if startIdx >= 0 && startIdx < len(items) && items[startIdx].Stream != nil {
		f.loaded = append(f.loaded, *items[startIdx].Stream)
	}
	f.loadedStart = append(f.loadedStart, startSec)
	f.status.PlayerState = "PLAYING"
	f.status.MediaSessionID = 42
	f.status.CurrentTime = startSec
	f.status.Duration = 1440
	f.status.QueueLen = len(items)
	if startIdx >= 0 && startIdx < len(items) {
		f.status.CurrentEpisode = items[startIdx].Episode
	}
	f.status.HasSubTrack = expectSubs
	f.status.SubActive = expectSubs
	return nil
}
func (f *fakeCast) QueueNext() error { f.queueNexts++; return nil }
func (f *fakeCast) QueuePrev() error { f.queuePrevs++; return nil }
func (f *fakeCast) Play() error  { f.status.PlayerState = "PLAYING"; return nil }
func (f *fakeCast) Pause() error { f.status.PlayerState = "PAUSED"; return nil }
func (f *fakeCast) TogglePause() error {
	f.toggles++
	if f.status.PlayerState == "PAUSED" {
		f.status.PlayerState = "PLAYING"
	} else {
		f.status.PlayerState = "PAUSED"
	}
	return nil
}
func (f *fakeCast) Seek(sec float64) error {
	f.seeks = append(f.seeks, sec)
	f.status.CurrentTime = sec
	return nil
}
func (f *fakeCast) SeekRel(delta float64) error { return f.Seek(f.status.CurrentTime + delta) }
func (f *fakeCast) SetVolume(vol float64) error {
	f.volumes = append(f.volumes, vol)
	f.status.Volume = vol
	return nil
}
func (f *fakeCast) ToggleMute() error { f.mutes++; f.status.Muted = !f.status.Muted; return nil }
func (f *fakeCast) ToggleSub() error  { f.subs++; f.status.SubActive = !f.status.SubActive; return nil }
func (f *fakeCast) Status() cast.Status { return f.status }
func (f *fakeCast) Close()              {}

func newTestApp(fm *fakeMPV, hooks WindowHooks) *App {
	if hooks.LoadHistory == nil {
		hooks.LoadHistory = func() []history.Entry { return nil }
	}
	if hooks.SaveHistory == nil {
		hooks.SaveHistory = func([]history.Entry) error { return nil }
	}
	if hooks.LoadSubs == nil {
		hooks.LoadSubs = func() []subs.Subscription { return nil }
	}
	if hooks.SaveSubs == nil {
		hooks.SaveSubs = func([]subs.Subscription) error { return nil }
	}
	if hooks.LoadMangaHistory == nil {
		hooks.LoadMangaHistory = func() []mangastore.HistoryEntry { return nil }
	}
	if hooks.SaveMangaHistory == nil {
		hooks.SaveMangaHistory = func([]mangastore.HistoryEntry) error { return nil }
	}
	if hooks.LoadMangaSubs == nil {
		hooks.LoadMangaSubs = func() []mangastore.Subscription { return nil }
	}
	if hooks.SaveMangaSubs == nil {
		hooks.SaveMangaSubs = func([]mangastore.Subscription) error { return nil }
	}
	return New(Options{
		MPV:          fm,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks:        hooks,
	})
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

func TestHeadlessHomeDetailAndPlayRecordsHistoryWithoutAutoPlay(t *testing.T) {
	fm := &fakeMPV{}
	var saved [][]history.Entry
	a := newTestApp(fm, WindowHooks{
		SaveHistory: func(e []history.Entry) error {
			saved = append(saved, e)
			return nil
		},
	})
	a.heroItems.Set([]miruro.HeroItem{{
		AnimeItem: miruro.AnimeItem{
			ID:          "hero1",
			AnilistID:   "154587",
			Title:       "Frieren: Beyond Journey's End",
			Year:        2023,
			Score:       91,
			EpCount:     28,
			Description: "An elf mage reflects on a decade-long adventure.",
		},
		LatestEpisode: 28,
	}})
	a.trendingItems.Set([]miruro.AnimeItem{{
		ID:        "show1",
		AnilistID: "154587",
		Title:     "Frieren: Beyond Journey's End",
		Year:      2023,
		Score:     91,
		EpCount:   28,
	}})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	if !tester.HasText("Trending Now") {
		t.Fatalf("expected Trending Now row on Home")
	}

	// Click show card -> opens Show Detail modal, does NOT auto-play Ep 1 or enter Watch Mode.
	if err := tester.Click("Frieren: Beyond Journey's End"); err != nil {
		t.Fatalf("click trending show: %v", err)
	}
	if !a.detailOpen.Peek() {
		t.Fatalf("expected detail modal to open")
	}
	if a.page.Peek() != PageHome || a.selectedEp.Peek() != -1 {
		t.Fatalf("new show must not auto-play: page=%v selectedEp=%d", a.page.Peek(), a.selectedEp.Peek())
	}

	// Simulate episodes arriving in Detail modal, then click Episode 2 -> enters Watch Mode & records history.
	a.detailLoadingEps.Set(false)
	a.detailEpisodes.Set([]string{"1", "2", "3"})
	tester.Frame()

	if err := tester.Click("Play Episode 2"); err != nil {
		t.Fatalf("click Play Episode 2: %v", err)
	}
	if a.detailOpen.Peek() {
		t.Fatalf("expected detail modal to close when starting playback")
	}
	if a.page.Peek() != PageWatch || a.selectedEp.Peek() != 1 {
		t.Fatalf("expected Watch Mode on ep idx 1, got page=%v selectedEp=%d", a.page.Peek(), a.selectedEp.Peek())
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

func TestHeadlessContinueWatchingResumesDirectlyInWatchMode(t *testing.T) {
	fm := &fakeMPV{}
	a := newTestApp(fm, WindowHooks{
		LoadHistory: func() []history.Entry {
			return []history.Entry{{
				ID:          "show2",
				Title:       "Frieren Season 2",
				Episode:     "5",
				PositionSec: 420.0,
				DurationSec: 1500.0,
				Mode:        "dub",
				UpdatedAt:   time.Now().Unix(),
			}}
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	if !tester.HasText("Continue Watching") {
		t.Fatalf("expected Continue Watching row on Home")
	}
	if err := tester.Click("Resume Frieren Season 2"); err != nil {
		t.Fatalf("click Continue Watching card: %v", err)
	}
	if a.page.Peek() != PageWatch {
		t.Fatalf("expected PageWatch, got %v", a.page.Peek())
	}
	if a.mode.Peek() != ModeDub {
		t.Fatalf("expected ModeDub, got %v", a.mode.Peek())
	}
	if a.pendingResumeEp != "5" || a.pendingResumePos != 420.0 {
		t.Fatalf("expected resume (5, 420), got (%q, %v)", a.pendingResumeEp, a.pendingResumePos)
	}

	// Click ← Back returns cleanly to Home and pauses playback if playing.
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, Paused: false})
	tester.Frame()
	if err := tester.Click("Back to browse"); err != nil {
		t.Fatalf("click Back: %v", err)
	}
	if a.page.Peek() != PageHome {
		t.Fatalf("expected return to PageHome, got %v", a.page.Peek())
	}
	if len(fm.pausedCalls) == 0 || !fm.pausedCalls[len(fm.pausedCalls)-1] {
		t.Fatalf("expected playback to pause when leaving Watch Mode")
	}
}

func TestHeadlessSubscribedTrackingScheduleAndFilters(t *testing.T) {
	fm := &fakeMPV{}
	now := time.Now()
	var savedSubs [][]subs.Subscription
	a := newTestApp(fm, WindowHooks{
		LoadHistory: func() []history.Entry {
			return []history.Entry{{
				ID:              "op1",
				AnilistID:       "21",
				Title:           "ONE PIECE",
				Episode:         "1180",
				WatchedEpisodes: []string{"1180"},
				PositionSec:     1400,
				DurationSec:     1420,
				UpdatedAt:       now.Unix(),
			}}
		},
		LoadSubs: func() []subs.Subscription {
			return []subs.Subscription{
				{
					ID:            "op1",
					AnilistID:     "21",
					Title:         "ONE PIECE",
					Status:        "RELEASING",
					LatestAiredEp: 1182,
					NextAiringEp:  1183,
					NextAiringAt:  now.Add(5 * time.Hour).Unix(),
				},
				{
					ID:            "done1",
					AnilistID:     "154587",
					Title:         "Frieren",
					Status:        "FINISHED",
					TotalEpisodes: 28,
					LatestAiredEp: 28,
				},
			}
		},
		SaveSubs: func(list []subs.Subscription) error {
			savedSubs = append(savedSubs, list)
			return nil
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Home shows New Episodes From Your Subscriptions row for ONE PIECE (+2 new).
	if !tester.HasText("New Episodes From Your Subscriptions") {
		t.Fatalf("expected New Episodes row on Home")
	}
	if got := a.TotalNewSubscribedEpisodes(); got != 1 {
		t.Fatalf("expected 1 subscribed show with new episodes, got %d", got)
	}

	// Switch to Subscribed tab.
	if err := tester.Click("Subscribed"); err != nil {
		t.Fatalf("click Subscribed tab: %v", err)
	}
	if a.page.Peek() != PageSubscribed {
		t.Fatalf("expected PageSubscribed, got %v", a.page.Peek())
	}
	if !tester.HasText("Upcoming Episode Schedule") {
		t.Fatalf("expected Upcoming Episode Schedule strip")
	}
	if !tester.HasText("+2 NEW EPS") {
		t.Fatalf("expected +2 NEW EPS badge for ONE PIECE, texts: %v", tester.Texts())
	}

	// Filter to Completed -> Frieren stays, ONE PIECE hidden.
	if err := tester.Click("Completed"); err != nil {
		t.Fatalf("click Completed filter: %v", err)
	}
	if !tester.HasText("Frieren") {
		t.Fatalf("expected Frieren under Completed filter")
	}

	// Unsubscribe Frieren -> persists updated list.
	if err := tester.Click("Unsubscribe Frieren"); err != nil {
		t.Fatalf("click Unsubscribe Frieren: %v", err)
	}
	if len(a.subscriptions.Peek()) != 1 || len(savedSubs) == 0 {
		t.Fatalf("expected 1 remaining sub & SaveSubs call, got len=%d saves=%d", len(a.subscriptions.Peek()), len(savedSubs))
	}
	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if ow := tester.OwnedWrites(); len(ow) != 0 {
		t.Fatalf("unexpected owned writes: %v", ow)
	}
}

func TestHeadlessHistoryPageFilterAndRemove(t *testing.T) {
	fm := &fakeMPV{}
	now := time.Now()
	a := newTestApp(fm, WindowHooks{
		LoadHistory: func() []history.Entry {
			return []history.Entry{
				{ID: "h1", Title: "Frieren", Episode: "4", PositionSec: 300, DurationSec: 1500, UpdatedAt: now.Unix()},
				{ID: "h2", Title: "Dandadan", Episode: "9", PositionSec: 600, DurationSec: 1400, UpdatedAt: now.Add(-48 * time.Hour).Unix()},
			}
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	if err := tester.Click("History"); err != nil {
		t.Fatalf("click History tab: %v", err)
	}
	if a.page.Peek() != PageHistory {
		t.Fatalf("expected PageHistory, got %v", a.page.Peek())
	}
	if !tester.HasText("Watch History") || !tester.HasText("Today") || !tester.HasText("Frieren") || !tester.HasText("Dandadan") {
		t.Fatalf("missing expected history content")
	}

	if err := tester.Click("Remove Dandadan from history"); err != nil {
		t.Fatalf("click remove Dandadan: %v", err)
	}
	if len(a.historyEntries.Peek()) != 1 || a.historyEntries.Peek()[0].ID != "h1" {
		t.Fatalf("expected Dandadan removed, got %+v", a.historyEntries.Peek())
	}
}

func TestHeadlessWatchModeFullscreenHUDAndIINAHandoff(t *testing.T) {
	fm := &fakeMPV{}
	var fsCalls []bool
	var iinaCalled bool
	var iinaStart float64
	var iinaTitle string

	a := newTestApp(fm, WindowHooks{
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
	})
	a.page.Set(PageWatch)
	a.currentAnime.Set(&miruro.AnimeItem{ID: "show1", Title: "Frieren"})
	a.episodes.Set([]string{"1", "2"})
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
	if !a.fullscreen.Peek() || !a.hudVisible.Peek() {
		t.Fatalf("expected fullscreen=true, hudVisible=true")
	}
	tester.Advance(3100 * time.Millisecond)
	if a.hudVisible.Peek() {
		t.Fatalf("expected HUD to auto-hide after 3s in fullscreen")
	}

	tester.Key(0, ui.KeyEscape)
	if a.fullscreen.Peek() || !a.hudVisible.Peek() {
		t.Fatalf("Escape did not exit fullscreen cleanly: fs=%v hud=%v", a.fullscreen.Peek(), a.hudVisible.Peek())
	}
	if len(fsCalls) != 2 || !fsCalls[0] || fsCalls[1] {
		t.Fatalf("unexpected SetFullScreen calls: %v", fsCalls)
	}

	// Click IINA button -> pauses embedded mpv and hands off to IINA.
	if err := tester.Click("IINA"); err != nil {
		t.Fatalf("click IINA: %v", err)
	}
	if !iinaCalled || iinaTitle != "Frieren — Episode 1" || iinaStart != 123.0 {
		t.Fatalf("unexpected IINA handoff: called=%v title=%q start=%v", iinaCalled, iinaTitle, iinaStart)
	}
	if len(fm.pausedCalls) == 0 || !fm.pausedCalls[len(fm.pausedCalls)-1] {
		t.Fatalf("expected embedded mpv to be paused on IINA handoff")
	}
}

func TestHeadlessSeekBarNeverSeeksOnHoverOnlyClickAndDrag(t *testing.T) {
	fm := &fakeMPV{}
	a := newTestApp(fm, WindowHooks{})
	a.page.Set(PageWatch)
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

func TestHeadlessSearchInputTypingAndRender(t *testing.T) {
	fm := &fakeMPV{status: mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, Duration: 1000}}
	a := newTestApp(fm, WindowHooks{})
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

	// Pressing Enter switches to PageSearch and begins search.
	tester.Key(0, ui.KeyEnter)
	if a.page.Peek() != PageSearch || !a.loadingSearch.Peek() {
		t.Fatalf("expected Enter to enter PageSearch & start loading: page=%v loading=%v", a.page.Peek(), a.loadingSearch.Peek())
	}

	// Full CPU rasterization completes cleanly.
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != DefaultWinW || img.Bounds().Dy() != DefaultWinH {
		t.Fatalf("unexpected rendered image bounds: %v", img)
	}
}

func TestHeadlessChromecastPickerHandoffAndControls(t *testing.T) {
	fm := &fakeMPV{}
	fc := &fakeCast{
		devices: []cast.Device{{
			ID:    "cc-1",
			Name:  "Living Room TV",
			Model: "Chromecast with Google TV",
			Host:  "192.168.1.50",
			Port:  8009,
		}},
	}
	a := New(Options{
		MPV:          fm,
		Cast:         fc,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			LoadHistory: func() []history.Entry { return nil },
			SaveHistory: func([]history.Entry) error { return nil },
			LoadSubs:    func() []subs.Subscription { return nil },
			SaveSubs:    func([]subs.Subscription) error { return nil },
		},
	})
	a.page.Set(PageWatch)
	a.currentAnime.Set(&miruro.AnimeItem{ID: "show1", Title: "Frieren"})
	a.episodes.Set([]string{"1", "2"})
	a.selectedEp.Set(0)
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, TimePos: 150.0, Duration: 1440.0})
	a.variants.Set([]miruro.PlayableStream{{
		Label: "1080p", Height: 1080, Server: "srv", URL: "https://ex/1.m3u8", SubURL: "https://ex/en.vtt", IsHLS: true,
	}})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Click Cast button -> opens Cast picker dialog and lists Living Room TV.
	if err := tester.Click("Cast to Chromecast"); err != nil {
		t.Fatalf("click Cast button: %v", err)
	}
	if !a.castDialogOpen.Peek() || !tester.HasText("Living Room TV") {
		t.Fatalf("expected Cast picker dialog with Living Room TV, open=%v texts=%v", a.castDialogOpen.Peek(), tester.Texts())
	}

	// Click Living Room TV -> pauses local libmpv and loads full Cast Media Queue starting at Ep 1 @ 150s.
	if err := tester.Click("Cast to Living Room TV"); err != nil {
		t.Fatalf("click Living Room TV: %v", err)
	}
	if !a.castStatus.Peek().Connected || a.castDialogOpen.Peek() {
		t.Fatalf("expected connected and dialog closed: status=%+v open=%v", a.castStatus.Peek(), a.castDialogOpen.Peek())
	}
	if len(fc.queuedItems) != 1 || len(fc.queuedItems[0]) != 2 || fc.loadedStart[0] != 150.0 {
		t.Fatalf("expected Cast LoadQueue with 2 episodes at 150s, got queues=%d starts=%v", len(fc.queuedItems), fc.loadedStart)
	}
	if len(fm.pausedCalls) == 0 || !fm.pausedCalls[len(fm.pausedCalls)-1] {
		t.Fatalf("expected local libmpv paused when casting started")
	}
	if !tester.HasText("CASTING TO Living Room TV") {
		t.Fatalf("expected Casting stage card, got texts: %v", tester.Texts())
	}

	// Playback controls & Next Episode route to Chromecast queue.
	a.TogglePause()
	a.SeekRel(30)
	a.ToggleMute()
	a.ToggleSub()
	a.NextEpisode()
	if fc.toggles != 1 || len(fc.seeks) != 1 || fc.seeks[0] != 180.0 || fc.mutes != 1 || fc.subs != 1 || fc.queueNexts != 1 {
		t.Fatalf("controls did not route to Cast: toggles=%d seeks=%v mutes=%d subs=%d qnext=%d",
			fc.toggles, fc.seeks, fc.mutes, fc.subs, fc.queueNexts)
	}
	if fm.togglePauses != 0 || len(fm.seeksRel) != 0 {
		t.Fatalf("local mpv should not receive commands while casting")
	}

	// Simulate TV advancing the queue to Episode 2 (via auto-next or TV/phone remote) -> app syncs selectedEp & history!
	cs := fc.Status()
	cs.CurrentEpisode = "2"
	cs.CurrentTime = 180.0
	a.applyCastStatus(cs)
	if a.selectedEp.Peek() != 1 {
		t.Fatalf("expected selectedEp synced to 1 (Ep 2), got %d", a.selectedEp.Peek())
	}
	if h := a.historyEntries.Peek(); len(h) == 0 || h[0].Episode != "2" {
		t.Fatalf("expected history updated to Ep 2 when TV advanced queue, got %+v", h)
	}

	// Stop Casting hands playback back to local libmpv at 180s.
	if err := tester.Click("Stop Casting"); err != nil {
		t.Fatalf("click Stop Casting: %v", err)
	}
	if a.castStatus.Peek().Connected || fc.disconnects != 1 {
		t.Fatalf("expected Cast disconnected")
	}
	if len(fm.seeksAbs) == 0 || fm.seeksAbs[len(fm.seeksAbs)-1] != 180.0 {
		t.Fatalf("expected local libmpv seeked back to 180s on disconnect, got %v", fm.seeksAbs)
	}
	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if ow := tester.OwnedWrites(); len(ow) != 0 {
		t.Fatalf("unexpected owned writes: %v", ow)
	}
}

func TestHeadlessLocalAutoNextCountdownAndCancel(t *testing.T) {
	fm := &fakeMPV{}
	a := newTestApp(fm, WindowHooks{})
	a.page.Set(PageWatch)
	a.currentAnime.Set(&miruro.AnimeItem{ID: "show1", Title: "Frieren"})
	a.episodes.Set([]string{"1", "2", "3"})
	a.selectedEp.Set(0)
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, TimePos: 1438, Duration: 1440})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Episode 1 reaches EOF -> 5s Up Next countdown starts.
	a.applyMpvStatus(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, EOF: true, TimePos: 1440, Duration: 1440})
	tester.Frame()
	if a.autoNextSec.Peek() != 5 || !tester.HasText("Up Next: Episode 2 in 5s") {
		t.Fatalf("expected 5s Up Next card, sec=%d texts=%v", a.autoNextSec.Peek(), tester.Texts())
	}

	// Cancel aborts countdown cleanly.
	if err := tester.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if a.autoNextSec.Peek() != 0 || a.selectedEp.Peek() != 0 {
		t.Fatalf("expected countdown cancelled, sec=%d ep=%d", a.autoNextSec.Peek(), a.selectedEp.Peek())
	}

	// Restart EOF and let 5 seconds elapse -> auto-advances to Episode 2!
	a.mpvStatus.Set(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, EOF: false, TimePos: 1439, Duration: 1440})
	a.applyMpvStatus(mpv.Status{Ready: true, FileLoaded: true, HasFrame: true, EOF: true, TimePos: 1440, Duration: 1440})
	tester.Advance(5200 * time.Millisecond)
	if a.selectedEp.Peek() != 1 || a.autoNextSec.Peek() != 0 {
		t.Fatalf("expected auto-advance to Episode 2 (idx 1), got ep=%d sec=%d", a.selectedEp.Peek(), a.autoNextSec.Peek())
	}
}

func TestHeadlessContinueWatchingCompletedHiddenAndFrontpageDismiss(t *testing.T) {
	fm := &fakeMPV{}
	now := time.Now().Unix()
	a := newTestApp(fm, WindowHooks{
		LoadHistory: func() []history.Entry {
			return []history.Entry{
				{
					ID:          "finished1",
					Title:       "Completed Anime",
					Episode:     "12",
					EpCount:     12,
					PositionSec: 1410, // 30s remaining (< 1 min) on final episode -> DONE!
					DurationSec: 1440,
					UpdatedAt:   now,
				},
				{
					ID:          "inprog1",
					Title:       "Ongoing Anime",
					Episode:     "4",
					EpCount:     12,
					PositionSec: 500,
					DurationSec: 1440,
					UpdatedAt:   now,
				},
			}
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Completed Anime (< 1 min left on Ep 12/12) MUST NOT appear in Continue Watching on Home.
	if tester.HasText("Completed Anime") {
		t.Fatalf("completed series should be excluded from Continue Watching on Home")
	}
	if !tester.HasText("Ongoing Anime") {
		t.Fatalf("expected Ongoing Anime in Continue Watching")
	}

	// Clicking the × button on the frontpage removes Ongoing Anime from Continue Watching
	// WITHOUT launching Watch Mode, while keeping it in History.
	if err := tester.Click("Remove Ongoing Anime from Continue Watching"); err != nil {
		t.Fatalf("click remove from Continue Watching: %v", err)
	}
	if a.page.Peek() != PageHome {
		t.Fatalf("clicking × on Continue Watching card must stay on PageHome, got %v", a.page.Peek())
	}
	if len(history.ContinueWatching(a.historyEntries.Peek())) != 0 || tester.HasText("Pick up right where you left off") {
		t.Fatalf("expected Continue Watching row hidden after dismissing last in-progress show, texts: %v", tester.Texts())
	}

	// Navigate to History tab -> both shows are still listed, and Completed Anime has ✓ Completed badge.
	if err := tester.Click("History"); err != nil {
		t.Fatalf("click History: %v", err)
	}
	if !tester.HasText("Completed Anime") || !tester.HasText("✓ Completed") || !tester.HasText("Ongoing Anime") {
		t.Fatalf("expected both shows and ✓ Completed badge in History, texts: %v", tester.Texts())
	}
}

func TestHeadlessMangaSwitcherSubscribeDetailAndReaderResume(t *testing.T) {
	fm := &fakeMPV{}
	var savedHist [][]mangastore.HistoryEntry
	var savedSubs [][]mangastore.Subscription

	a := newTestApp(fm, WindowHooks{
		LoadMangaHistory: func() []mangastore.HistoryEntry {
			return []mangastore.HistoryEntry{{
				ID:         "m1",
				Title:      "Sousou no Frieren",
				Status:     "ongoing",
				ChapterID:  "ch10",
				Chapter:    "10",
				Page:       5,
				TotalPages: 20,
				UpdatedAt:  time.Now().Unix(),
			}}
		},
		SaveMangaHistory: func(entries []mangastore.HistoryEntry) error {
			savedHist = append(savedHist, entries)
			return nil
		},
		LoadMangaSubs: func() []mangastore.Subscription {
			return []mangastore.Subscription{{
				ID:               "m1",
				Title:            "Sousou no Frieren",
				Status:           "ongoing",
				LatestChapterNum: "12",
			}}
		},
		SaveMangaSubs: func(list []mangastore.Subscription) error {
			savedSubs = append(savedSubs, list)
			return nil
		},
	})
	a.mangaPopular.Set([]mangadex.Manga{
		{ID: "m2", Title: "Kagurabachi", Status: "ongoing", Year: 2023},
	})

	tester := ui.NewTester(a.View, DefaultWinW, 1100)
	defer tester.Close()

	// Switch top-bar pill to Manga.
	if err := tester.Click("Switch to Manga"); err != nil {
		t.Fatalf("switch to Manga: %v", err)
	}
	if a.contentKind.Peek() != KindManga {
		t.Fatalf("expected KindManga")
	}
	if !tester.HasText("Manga Library") || !tester.HasText("Continue Reading") || !tester.HasText("New Chapters From Your Subscriptions") || !tester.HasText("Kagurabachi") {
		t.Fatalf("missing expected Manga Home sections, texts: %v", tester.Texts())
	}

	// Subscribe to Kagurabachi from the card's centered + bubble without opening Detail modal.
	if err := tester.Click("Toggle subscribe manga Kagurabachi"); err != nil {
		t.Fatalf("subscribe Kagurabachi: %v", err)
	}
	if a.mangaDetailOpen.Peek() || !mangastore.IsSubscribed(a.mangaSubs.Peek(), "m2") || len(savedSubs) == 0 {
		t.Fatalf("expected Kagurabachi subscribed without opening detail modal")
	}

	// Click Kagurabachi -> opens Manga Detail modal; click Read Chapter 2 -> enters PageRead & tracks page turns!
	if err := tester.Click("Kagurabachi"); err != nil {
		t.Fatalf("click Kagurabachi: %v", err)
	}
	if !a.mangaDetailOpen.Peek() {
		t.Fatalf("expected manga detail modal open")
	}
	a.mangaDetailLoading.Set(false)
	a.mangaDetailChapters.Set([]mangadex.Chapter{
		{ID: "kb1", Chapter: "1", Pages: 18},
		{ID: "kb2", Chapter: "2", Pages: 20},
	})
	tester.Frame()

	if err := tester.Click("Read Chapter 2"); err != nil {
		t.Fatalf("click Read Chapter 2: %v", err)
	}
	if a.page.Peek() != PageRead || a.selectedChapter.Peek() != 1 {
		t.Fatalf("expected PageRead on chapter index 1, got page=%v ch=%d", a.page.Peek(), a.selectedChapter.Peek())
	}

	// Simulate page URLs loaded & press Right arrow -> advances to page 1 (2nd page) and persists history.
	a.mangaLoadingPages.Set(false)
	a.mangaPageURLs.Set([]string{"https://p/1.png", "https://p/2.png", "https://p/3.png"})
	tester.Frame()
	tester.Key(0, ui.KeyRight)
	if a.mangaPageIndex.Peek() != 1 {
		t.Fatalf("expected page index 1 after Right arrow, got %d", a.mangaPageIndex.Peek())
	}
	h, ok := mangastore.FindHistory(a.mangaHistory.Peek(), "m2")
	if !ok || h.Chapter != "2" || h.Page != 1 || len(savedHist) == 0 {
		t.Fatalf("expected manga history updated to Ch 2 Page 1, got %+v (ok=%v)", h, ok)
	}

	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if ow := tester.OwnedWrites(); len(ow) != 0 {
		t.Fatalf("unexpected owned writes: %v", ow)
	}
}

func TestHeadlessHamburgerMenuClearCacheAndCheckUpdates(t *testing.T) {
	fm := &fakeMPV{}
	cacheDir := t.TempDir()
	cache := imgcache.New(cacheDir, 10, 2)
	var updateChecked bool

	a := New(Options{
		MPV:          fm,
		ImageCache:   cache,
		Fetch:        noopFetch,
		DisableLoops: true,
		Hooks: WindowHooks{
			CheckUpdates:     func() { updateChecked = true },
			LoadHistory:      func() []history.Entry { return nil },
			SaveHistory:      func([]history.Entry) error { return nil },
			LoadSubs:         func() []subs.Subscription { return nil },
			SaveSubs:         func([]subs.Subscription) error { return nil },
			LoadMangaHistory: func() []mangastore.HistoryEntry { return nil },
			SaveMangaHistory: func([]mangastore.HistoryEntry) error { return nil },
			LoadMangaSubs:    func() []mangastore.Subscription { return nil },
			SaveMangaSubs:    func([]mangastore.Subscription) error { return nil },
		},
	})

	tester := ui.NewTester(a.View, DefaultWinW, DefaultWinH)
	defer tester.Close()

	// Open top-right hamburger menu.
	if err := tester.Click("Open menu"); err != nil {
		t.Fatalf("click hamburger menu: %v", err)
	}
	if !a.menuOpen.Peek() || !tester.HasText("Clear Image Cache") || !tester.HasText("Check for Updates…") || !tester.HasText("Cast to TV…") {
		t.Fatalf("expected hamburger menu items visible, open=%v texts=%v", a.menuOpen.Peek(), tester.Texts())
	}

	// Click Clear Image Cache -> closes menu cleanly.
	if err := tester.Click("Clear Image Cache"); err != nil {
		t.Fatalf("click Clear Image Cache: %v", err)
	}
	if a.menuOpen.Peek() {
		t.Fatalf("expected menu closed after Clear Image Cache")
	}

	// Re-open menu and trigger Check for Updates…
	if err := tester.Click("Open menu"); err != nil {
		t.Fatalf("re-open menu: %v", err)
	}
	if err := tester.Click("Check for Updates…"); err != nil {
		t.Fatalf("click Check for Updates: %v", err)
	}
	if !updateChecked || a.menuOpen.Peek() {
		t.Fatalf("expected CheckUpdates called and menu closed: checked=%v open=%v", updateChecked, a.menuOpen.Peek())
	}
	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if ow := tester.OwnedWrites(); len(ow) != 0 {
		t.Fatalf("unexpected owned writes: %v", ow)
	}
}
