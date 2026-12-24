package app

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/mpv"
)

const (
	DefaultWinW = 1280
	DefaultWinH = 800
	SidebarW    = 340
)

// SidebarTab selects between search/recent list and episode grid.
type SidebarTab int

const (
	TabResults SidebarTab = iota
	TabEpisodes
)

// PlayMode selects subbed or dubbed anime tracks.
type PlayMode int

const (
	ModeSub PlayMode = iota
	ModeDub
)

func (m PlayMode) String() string {
	if m == ModeDub {
		return "dub"
	}
	return "sub"
}

func PlayModeFromString(s string) PlayMode {
	if s == "dub" {
		return ModeDub
	}
	return ModeSub
}

// FetchFunc abstracts HTTP fetching for testing.
type FetchFunc func(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error)

// WindowHooks bridges native window operations (fullscreen toggle, quit, title).
type WindowHooks struct {
	SetFullScreen func(bool)
	IsFullScreen  func() bool
	SetTitle      func(string)
	Quit          func()
	OpenIINA      func(st miruro.PlayableStream, title string, startSec float64) error
	HasIINA       bool
	LoadHistory   func() []history.Entry
	SaveHistory   func([]history.Entry) error
}

// Options configures a new App controller.
type Options struct {
	MPV          mpv.Backend
	Fetch        FetchFunc
	Hooks        WindowHooks
	DisableLoops bool // used by headless unit tests that drive state directly
}

// App holds all reactive UI state, playback orchestration, and async workers.
type App struct {
	mpv     mpv.Backend
	fetch   FetchFunc
	hooks   WindowHooks
	noLoops bool
	hasIINA bool

	// Reactive UI signals (always written on the UI thread).
	searchQuery *ui.Signal[string]
	mode        *ui.Signal[PlayMode]
	tab         *ui.Signal[SidebarTab]
	sidebarOpen *ui.Signal[bool]
	fullscreen  *ui.Signal[bool]
	hudVisible  *ui.Signal[bool]

	results        *ui.Signal[[]miruro.AnimeItem]
	historyEntries *ui.Signal[[]history.Entry]
	covers         *ui.Signal[map[string]*ui.Bitmap]

	currentAnime *ui.Signal[*miruro.AnimeItem]
	episodes     *ui.Signal[[]string]
	selectedEp   *ui.Signal[int] // -1 = none

	candidates      *ui.Signal[[]miruro.StreamCandidate]
	activeCandidate *ui.Signal[int]
	variants        *ui.Signal[[]miruro.PlayableStream]
	activeVariant   *ui.Signal[int]

	loadingSearch   *ui.Signal[bool]
	loadingEpisodes *ui.Signal[bool]
	loadingStream   *ui.Signal[bool]
	statusText      *ui.Signal[string]
	errorText       *ui.Signal[string]
	mpvError        *ui.Signal[string]

	mpvStatus *ui.Signal[mpv.Status]
	volume    *ui.Signal[float64]

	// Video display bitmap (updated zero-copy via Bitmap.Update on the UI thread).
	videoBmp *ui.Bitmap

	// Element refs captured during View build.
	uiCtx       *ui.Context
	searchInput ui.Element
	stageEl     ui.Element

	// Non-reactive internal tracking (accessed on UI thread unless noted).
	seeking           bool
	pendingResumeEp   string
	pendingResumePos  float64
	pendingStartSec   float64
	lastMpvError      int
	autoFailoverCount int
	lastSavedPos      float64
	hudCancel         func()

	searchGen    atomic.Uint64
	epGen        atomic.Uint64
	streamGen    atomic.Uint64
	coverLoading sync.Map // map[string]struct{}

	stageMu sync.Mutex
	stageW  float32
	stageH  float32

	// Video render double-buffering (owned by video loop goroutine; front buffer handed to UI).
	renderMu   sync.Mutex
	frameBufs  [2]*image.RGBA
	frameIdx   int
	frameWake  chan struct{}
	stopOnce   sync.Once
	stopCh     chan struct{}
	baseCtx    context.Context
	cancelBase context.CancelFunc
}

// New creates a new Anime Watcher application controller.
func New(opts Options) *App {
	backend := opts.MPV
	if backend == nil {
		backend = mpv.NewClient()
	}
	fetchFn := opts.Fetch
	if fetchFn == nil {
		fetchFn = miruro.Fetch
	}
	hooks := opts.Hooks
	if hooks.LoadHistory == nil {
		hooks.LoadHistory = history.Load
	}
	if hooks.SaveHistory == nil {
		hooks.SaveHistory = history.Save
	}
	if hooks.OpenIINA == nil {
		hooks.OpenIINA = mpv.OpenInIINA
		hooks.HasIINA = mpv.HasIINA()
	}

	baseCtx, cancelBase := context.WithCancel(context.Background())

	a := &App{
		mpv:             backend,
		fetch:           fetchFn,
		hooks:           hooks,
		noLoops:         opts.DisableLoops,
		hasIINA:         hooks.HasIINA,
		searchQuery:     ui.NewSignal(""),
		mode:            ui.NewSignal(ModeSub),
		tab:             ui.NewSignal(TabResults),
		sidebarOpen:     ui.NewSignal(true),
		fullscreen:      ui.NewSignal(false),
		hudVisible:      ui.NewSignal(true),
		results:         ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		historyEntries:  ui.NewSignalFunc[[]history.Entry](nil, nil),
		covers:          ui.NewSignalFunc[map[string]*ui.Bitmap](map[string]*ui.Bitmap{}, nil),
		currentAnime:    ui.NewSignalFunc[*miruro.AnimeItem](nil, nil),
		episodes:        ui.NewSignalFunc[[]string](nil, nil),
		selectedEp:      ui.NewSignal(-1),
		candidates:      ui.NewSignalFunc[[]miruro.StreamCandidate](nil, nil),
		activeCandidate: ui.NewSignal(0),
		variants:        ui.NewSignalFunc[[]miruro.PlayableStream](nil, nil),
		activeVariant:   ui.NewSignal(0),
		loadingSearch:   ui.NewSignal(false),
		loadingEpisodes: ui.NewSignal(false),
		loadingStream:   ui.NewSignal(false),
		statusText:      ui.NewSignal("Search for an anime or resume a recently played show"),
		errorText:       ui.NewSignal(""),
		mpvError:        ui.NewSignal(""),
		mpvStatus:       ui.NewSignal(mpv.Status{Volume: 100, SubVisible: true}),
		volume:          ui.NewSignal(100.0),
		videoBmp:        ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))),
		stageW:          900,
		stageH:          540,
		lastSavedPos:    -100,
		frameWake:       make(chan struct{}, 1),
		stopCh:          make(chan struct{}),
		baseCtx:         baseCtx,
		cancelBase:      cancelBase,
	}

	saved := hooks.LoadHistory()
	if len(saved) > 0 {
		a.historyEntries.Set(saved)
	}

	if err := a.mpv.Init(); err != nil {
		a.mpvError.Set(fmt.Sprintf("Could not initialize libmpv (%v). Install mpv via: brew install mpv", err))
	} else {
		a.mpv.SetOnFrame(func() {
			select {
			case a.frameWake <- struct{}{}:
			default:
			}
		})
	}

	return a
}

// StartBackground starts the mpv status/frame polling loop and history cover fetcher.
// Must be called once the UI view has mounted and captured uiCtx.
func (a *App) StartBackground() {
	if a.noLoops {
		return
	}
	a.fetchHistoryCovers()
	go a.videoAndStatusLoop()
}

// Shutdown persists live watch progress, stops background loops, and shuts down libmpv.
func (a *App) Shutdown() {
	a.stopOnce.Do(func() {
		a.FlushLiveProgress()
		a.cancelBase()
		close(a.stopCh)
		a.mpv.SetOnFrame(nil)
		a.mpv.Stop()
		a.mpv.Shutdown()
	})
}

func (a *App) post(fn func()) {
	if a.uiCtx != nil {
		a.uiCtx.Post(fn)
	} else {
		fn()
	}
}

func (a *App) setStageSize(w, h float32) {
	if w <= 100 || h <= 80 {
		return
	}
	a.stageMu.Lock()
	a.stageW = w
	a.stageH = h
	a.stageMu.Unlock()
}

func (a *App) getStageSize() (float32, float32) {
	a.stageMu.Lock()
	defer a.stageMu.Unlock()
	return a.stageW, a.stageH
}

func (a *App) nextFrameRGBA(w, h int) *image.RGBA {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()
	a.frameIdx = 1 - a.frameIdx
	buf := a.frameBufs[a.frameIdx]
	if buf == nil || buf.Rect.Dx() != w || buf.Rect.Dy() != h {
		buf = image.NewRGBA(image.Rect(0, 0, w, h))
		a.frameBufs[a.frameIdx] = buf
	}
	return buf
}

func (a *App) videoAndStatusLoop() {
	statusTicker := time.NewTicker(100 * time.Millisecond)
	frameTicker := time.NewTicker(16 * time.Millisecond)
	defer statusTicker.Stop()
	defer frameTicker.Stop()

	var pendingFrame atomic.Bool

	renderIfReady := func(st mpv.Status) {
		if !st.Ready || pendingFrame.Load() {
			return
		}
		sw, sh := a.getStageSize()
		rw, rh := mpv.ComputeRenderDims(sw, sh, st.VideoW, st.VideoH)
		buf := a.nextFrameRGBA(rw, rh)
		if a.mpv.RenderFrame(buf.Pix, rw, rh) {
			pendingFrame.Store(true)
			frameCopy := buf
			a.post(func() {
				a.videoBmp.Update(frameCopy)
				cur := a.mpvStatus.Peek()
				if !cur.HasFrame {
					cur.HasFrame = true
					a.mpvStatus.Set(cur)
				}
				pendingFrame.Store(false)
			})
		}
	}

	var lastStatus mpv.Status
	for {
		select {
		case <-a.stopCh:
			return
		case <-a.frameWake:
			renderIfReady(lastStatus)
		case <-frameTicker.C:
			if lastStatus.Ready && (lastStatus.HasFrame || lastStatus.FileLoaded) {
				renderIfReady(lastStatus)
			}
		case <-statusTicker.C:
			st := a.mpv.PollStatus()
			lastStatus = st
			renderIfReady(st)
			a.post(func() {
				a.applyMpvStatus(st)
			})
		}
	}
}

func (a *App) applyMpvStatus(st mpv.Status) {
	prev := a.mpvStatus.Peek()
	changed := st.Paused != prev.Paused ||
		st.Buffering != prev.Buffering ||
		st.EOF != prev.EOF ||
		st.Muted != prev.Muted ||
		st.SubVisible != prev.SubVisible ||
		st.HasFrame != prev.HasFrame ||
		st.FileLoaded != prev.FileLoaded ||
		st.Ready != prev.Ready ||
		st.VideoW != prev.VideoW ||
		st.VideoH != prev.VideoH ||
		st.LastError != prev.LastError ||
		int64(st.TimePos) != int64(prev.TimePos) ||
		int64(st.Duration) != int64(prev.Duration)

	if changed {
		a.mpvStatus.Set(st)
	}

	curAnime := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if curAnime != nil && epIdx >= 0 && epIdx < len(eps) && st.FileLoaded && st.TimePos > 0 {
		ep := eps[epIdx]
		if int64(st.TimePos) != int64(prev.TimePos) || int64(st.Duration) != int64(prev.Duration) {
			entries := a.historyEntries.Peek()
			if history.UpdateProgress(entries, curAnime.ID, ep, st.TimePos, st.Duration) {
				a.historyEntries.Set(entries)
			}
		}
		diff := math.Abs(st.TimePos - a.lastSavedPos)
		justPaused := st.Paused && !prev.Paused
		if diff >= 5.0 || justPaused {
			a.lastSavedPos = st.TimePos
			a.saveHistoryAsync()
		}
	}

	if st.LastError < 0 && st.LastError != a.lastMpvError {
		a.lastMpvError = st.LastError
		cands := a.candidates.Peek()
		ac := a.activeCandidate.Peek()
		if a.autoFailoverCount < 3 && ac+1 < len(cands) {
			a.autoFailoverCount++
			a.loadingStream.Set(true)
			a.statusText.Set(fmt.Sprintf("Playback error (%d), switching server...", st.LastError))
			gen := a.streamGen.Add(1)
			a.startCandidate(ac+1, a.pendingStartSec, gen)
		} else {
			a.errorText.Set(fmt.Sprintf("mpv failed to play stream (error %d). Try another server.", st.LastError))
		}
	}
}

// FlushLiveProgress writes the current episode playback position to disk synchronously.
func (a *App) FlushLiveProgress() {
	cur := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	st := a.mpvStatus.Peek()
	entries := a.historyEntries.Peek()
	if cur != nil && epIdx >= 0 && epIdx < len(eps) && st.FileLoaded && st.TimePos > 0 {
		history.UpdateProgress(entries, cur.ID, eps[epIdx], st.TimePos, st.Duration)
		a.lastSavedPos = st.TimePos
	}
	if a.hooks.SaveHistory != nil && len(entries) > 0 {
		_ = a.hooks.SaveHistory(entries)
	}
}

func (a *App) saveHistoryAsync() {
	if a.hooks.SaveHistory == nil {
		return
	}
	entries := append([]history.Entry(nil), a.historyEntries.Peek()...)
	if a.noLoops {
		_ = a.hooks.SaveHistory(entries)
		return
	}
	go func() {
		_ = a.hooks.SaveHistory(entries)
	}()
}

func (a *App) recordHistoryPlay(ep string, posSec, durSec float64) {
	item := a.currentAnime.Peek()
	if item == nil {
		return
	}
	epCount := item.EpCount
	if n := uint64(len(a.episodes.Peek())); n > 0 {
		epCount = n
	}
	entry := history.Entry{
		ID:          item.ID,
		Title:       item.Title,
		Format:      item.Format,
		Year:        item.Year,
		Score:       item.Score,
		EpCount:     epCount,
		CoverURL:    item.CoverURL,
		Episode:     ep,
		PositionSec: posSec,
		DurationSec: durSec,
		Mode:        a.mode.Peek().String(),
	}
	next := history.Upsert(a.historyEntries.Peek(), entry)
	a.historyEntries.Set(next)
	a.saveHistoryAsync()
}

// --- User Actions (invoked on UI thread) ---

func (a *App) SubmitSearch() {
	q := strings.TrimSpace(a.searchQuery.Peek())
	if q == "" {
		return
	}
	a.loadingSearch.Set(true)
	a.errorText.Set("")
	a.tab.Set(TabResults)
	a.statusText.Set(fmt.Sprintf("Searching %q...", q))

	gen := a.searchGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		body, code, err := a.fetch(a.baseCtx, miruro.SearchURL(q), "", "")
		a.post(func() {
			if a.searchGen.Load() != gen {
				return
			}
			a.loadingSearch.Set(false)
			if err != nil || code < 200 || code >= 300 {
				a.errorText.Set(fmt.Sprintf("Search failed (HTTP %d). Check your internet connection.", code))
				a.statusText.Set("Search failed")
				return
			}
			html := string(body)
			if strings.Contains(html, "<title>Just a moment") {
				a.errorText.Set("Blocked by Cloudflare on miruro.cx. Ensure curl-impersonate is installed.")
				a.statusText.Set("Cloudflare blocked")
				return
			}
			items := miruro.ParseSearchResults(html)
			a.results.Set(items)
			if len(items) == 0 {
				a.errorText.Set("No anime results found.")
				a.statusText.Set("No results")
				return
			}
			a.errorText.Set("")
			a.statusText.Set(fmt.Sprintf("Found %d anime — select one to view episodes", len(items)))
			a.fetchResultCovers(items)
		})
	}()
}

func (a *App) ClearSearch() {
	a.searchQuery.Set("")
	a.results.Set(nil)
	a.tab.Set(TabResults)
	a.errorText.Set("")
	a.statusText.Set("Search for an anime or resume a recently played show")
}

func (a *App) SetMode(next PlayMode) {
	if next == a.mode.Peek() {
		return
	}
	a.mode.Set(next)
	item := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if item != nil && epIdx >= 0 && epIdx < len(eps) {
		ep := eps[epIdx]
		st := a.mpvStatus.Peek()
		keepPos := 0.0
		if st.FileLoaded {
			keepPos = st.TimePos
		}
		a.loadingStream.Set(true)
		a.errorText.Set("")
		a.statusText.Set(fmt.Sprintf("Loading Ep %s (%s)...", ep, next.String()))
		a.recordHistoryPlay(ep, keepPos, st.Duration)
		a.fetchMedia(item.ID, ep, next, keepPos)
	}
}

func (a *App) SelectAnime(item miruro.AnimeItem) {
	copyItem := item
	a.currentAnime.Set(&copyItem)
	a.selectedEp.Set(-1)
	a.episodes.Set(nil)
	a.candidates.Set(nil)
	a.variants.Set(nil)
	a.activeCandidate.Set(0)
	a.activeVariant.Set(0)
	a.tab.Set(TabEpisodes)
	a.loadingEpisodes.Set(true)
	a.loadingStream.Set(false)
	a.errorText.Set("")

	if h, ok := history.Find(a.historyEntries.Peek(), item.ID); ok && h.Episode != "" {
		a.mode.Set(PlayModeFromString(h.Mode))
		a.pendingResumeEp = h.Episode
		a.pendingResumePos = history.ResumeStartSec(h.PositionSec, h.DurationSec)
		a.statusText.Set(fmt.Sprintf("Resuming %s Ep %s...", item.Title, h.Episode))
	} else {
		a.pendingResumeEp = ""
		a.pendingResumePos = 0
		a.statusText.Set(fmt.Sprintf("Loading episodes for %s...", item.Title))
	}

	a.updateWindowTitle()
	a.fetchEpisodes(item.ID)
}

func (a *App) ResumeHistory(h history.Entry) {
	item := h.ToAnimeItem()
	a.currentAnime.Set(&item)
	a.mode.Set(PlayModeFromString(h.Mode))
	a.pendingResumeEp = h.Episode
	a.pendingResumePos = history.ResumeStartSec(h.PositionSec, h.DurationSec)
	a.selectedEp.Set(-1)
	a.episodes.Set(nil)
	a.candidates.Set(nil)
	a.variants.Set(nil)
	a.activeCandidate.Set(0)
	a.activeVariant.Set(0)
	a.tab.Set(TabEpisodes)
	a.loadingEpisodes.Set(true)
	a.loadingStream.Set(false)
	a.errorText.Set("")
	a.statusText.Set(fmt.Sprintf("Resuming %s Ep %s...", h.Title, h.Episode))

	a.updateWindowTitle()
	a.fetchEpisodes(h.ID)
}

func (a *App) SelectEpisode(idx int) {
	item := a.currentAnime.Peek()
	eps := a.episodes.Peek()
	if item == nil || idx < 0 || idx >= len(eps) {
		return
	}
	ep := eps[idx]
	a.selectedEp.Set(idx)
	a.pendingResumeEp = ""
	a.pendingResumePos = 0
	a.candidates.Set(nil)
	a.variants.Set(nil)
	a.activeCandidate.Set(0)
	a.activeVariant.Set(0)
	a.loadingStream.Set(true)
	a.errorText.Set("")
	a.statusText.Set(fmt.Sprintf("Resolving Episode %s (%s)...", ep, a.mode.Peek().String()))
	a.recordHistoryPlay(ep, 0, 0)
	a.updateWindowTitle()
	if a.stageEl.Valid() {
		a.stageEl.Focus()
	}
	a.fetchMedia(item.ID, ep, a.mode.Peek(), 0)
}

func (a *App) PrevEpisode() {
	if idx := a.selectedEp.Peek(); idx > 0 {
		a.SelectEpisode(idx - 1)
	}
}

func (a *App) NextEpisode() {
	idx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if idx >= 0 && idx+1 < len(eps) {
		a.SelectEpisode(idx + 1)
	}
}

func (a *App) SelectVariant(idx int) {
	vars := a.variants.Peek()
	if idx < 0 || idx >= len(vars) {
		return
	}
	a.activeVariant.Set(idx)
	a.errorText.Set("")
	st := vars[idx]
	cur := a.mpvStatus.Peek()
	keepPos := 0.0
	if cur.FileLoaded {
		keepPos = cur.TimePos
	}
	a.statusText.Set(fmt.Sprintf("Switching to %s (%s)...", st.Label, st.Server))
	a.playStream(st, keepPos)
}

func (a *App) NextServer() {
	cands := a.candidates.Peek()
	if len(cands) == 0 {
		return
	}
	cur := a.mpvStatus.Peek()
	keepPos := 0.0
	if cur.FileLoaded {
		keepPos = cur.TimePos
	}
	nextIdx := a.activeCandidate.Peek() + 1
	if nextIdx >= len(cands) {
		nextIdx = 0
	}
	a.activeCandidate.Set(nextIdx)
	a.variants.Set(nil)
	a.activeVariant.Set(0)
	a.loadingStream.Set(true)
	a.errorText.Set("")
	a.statusText.Set(fmt.Sprintf("Trying server %s...", cands[nextIdx].Server))
	gen := a.streamGen.Add(1)
	a.startCandidate(nextIdx, keepPos, gen)
}

func (a *App) RetryStream() {
	item := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if item == nil || epIdx < 0 || epIdx >= len(eps) {
		return
	}
	ep := eps[epIdx]
	cur := a.mpvStatus.Peek()
	keepPos := 0.0
	if cur.FileLoaded {
		keepPos = cur.TimePos
	}
	a.loadingStream.Set(true)
	a.errorText.Set("")
	a.statusText.Set(fmt.Sprintf("Retrying Episode %s...", ep))
	a.fetchMedia(item.ID, ep, a.mode.Peek(), keepPos)
}

func (a *App) OpenInIINA() {
	vars := a.variants.Peek()
	av := a.activeVariant.Peek()
	if av < 0 || av >= len(vars) || a.hooks.OpenIINA == nil {
		return
	}
	st := vars[av]
	cur := a.mpvStatus.Peek()
	keepPos := 0.0
	if cur.FileLoaded {
		keepPos = cur.TimePos
	}
	a.mpv.SetPause(true)
	if err := a.hooks.OpenIINA(st, a.mediaWindowTitle(), keepPos); err != nil {
		a.errorText.Set(fmt.Sprintf("Failed to launch IINA: %v", err))
	}
}

func (a *App) TogglePause() {
	st := a.mpvStatus.Peek()
	if st.HasFrame || st.FileLoaded {
		a.mpv.TogglePause()
	}
}

func (a *App) SeekRel(delta float64) {
	if a.mpvStatus.Peek().Duration > 0 {
		a.mpv.SeekRel(delta)
	}
}

func (a *App) SeekToRatio(ratio float32) {
	dur := a.mpvStatus.Peek().Duration
	if dur <= 0 {
		return
	}
	r := max(float32(0), min(ratio, 1))
	a.mpv.SeekAbs(dur * float64(r))
}

func (a *App) AdjustVolume(delta float64) {
	next := max(0.0, min(a.volume.Peek()+delta, 130.0))
	a.volume.Set(next)
	a.mpv.SetVolume(next)
}

func (a *App) ToggleMute() {
	a.mpv.ToggleMute()
}

func (a *App) ToggleSub() {
	a.mpv.ToggleSub()
}

func (a *App) ToggleSidebar() {
	a.sidebarOpen.Set(!a.sidebarOpen.Peek())
}

func (a *App) ToggleFullscreen() {
	next := !a.fullscreen.Peek()
	a.applyFullscreenState(next)
	if a.hooks.SetFullScreen != nil {
		a.hooks.SetFullScreen(next)
	}
}

func (a *App) ExitFullscreen() {
	if !a.fullscreen.Peek() {
		return
	}
	a.applyFullscreenState(false)
	if a.hooks.SetFullScreen != nil {
		a.hooks.SetFullScreen(false)
	}
}

// SyncNativeFullscreen updates UI state when macOS native fullscreen changes externally.
func (a *App) SyncNativeFullscreen(fs bool) {
	a.post(func() {
		if a.fullscreen.Peek() != fs {
			a.applyFullscreenState(fs)
		}
	})
}

func (a *App) applyFullscreenState(fs bool) {
	a.fullscreen.Set(fs)
	a.hudVisible.Set(true)
	if fs {
		a.sidebarOpen.Set(false)
		if a.stageEl.Valid() {
			a.stageEl.Focus()
		}
		a.resetHUDTimer()
	} else {
		a.sidebarOpen.Set(true)
		a.cancelHUDTimer()
	}
}

func (a *App) BumpHUD() {
	if !a.fullscreen.Peek() {
		return
	}
	if !a.hudVisible.Peek() {
		a.hudVisible.Set(true)
	}
	a.resetHUDTimer()
}

func (a *App) cancelHUDTimer() {
	if a.hudCancel != nil {
		a.hudCancel()
		a.hudCancel = nil
	}
}

func (a *App) resetHUDTimer() {
	a.cancelHUDTimer()
	if a.uiCtx == nil || !a.fullscreen.Peek() {
		return
	}
	a.hudCancel = a.uiCtx.After(3*time.Second, func() {
		if a.fullscreen.Peek() && !a.seeking {
			a.hudVisible.Set(false)
		}
	})
}

func (a *App) FocusSearch() {
	a.sidebarOpen.Set(true)
	if a.searchInput.Valid() {
		a.searchInput.Focus()
	}
}

func (a *App) Quit() {
	a.FlushLiveProgress()
	a.mpv.Stop()
	if a.hooks.Quit != nil {
		a.hooks.Quit()
	}
}

// --- Async Miruro Fetches ---

func (a *App) fetchEpisodes(showID string) {
	gen := a.epGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		body, code, err := a.fetch(a.baseCtx, miruro.WatchURL(showID, "1"), "", "")
		a.post(func() {
			if a.epGen.Load() != gen {
				return
			}
			a.loadingEpisodes.Set(false)
			if err != nil || code < 200 || code >= 300 {
				a.errorText.Set(fmt.Sprintf("Could not load episodes (HTTP %d).", code))
				a.statusText.Set("Episode fetch failed")
				return
			}
			html := string(body)
			eps := miruro.ParseEpisodes(html)
			a.episodes.Set(eps)
			if len(eps) == 0 {
				a.errorText.Set("No episodes released yet.")
				a.statusText.Set("No episodes")
				return
			}

			if a.pendingResumeEp != "" {
				targetEp := a.pendingResumeEp
				targetPos := a.pendingResumePos
				a.pendingResumeEp = ""
				a.pendingResumePos = 0

				epIdx := findEpIndex(eps, targetEp)
				ep := eps[epIdx]
				a.selectedEp.Set(epIdx)
				a.loadingStream.Set(true)
				a.errorText.Set("")
				savedDur := 0.0
				if h, ok := history.Find(a.historyEntries.Peek(), showID); ok {
					savedDur = h.DurationSec
				}
				a.recordHistoryPlay(ep, targetPos, savedDur)
				a.updateWindowTitle()

				if ep == "1" {
					cands := miruro.ParseMediaTracks(html, a.mode.Peek().String())
					if len(cands) > 0 {
						a.candidates.Set(cands)
						a.activeCandidate.Set(0)
						a.statusText.Set(fmt.Sprintf("Resuming Episode 1 at %s...", FormatTime(targetPos)))
						sgen := a.streamGen.Add(1)
						a.autoFailoverCount = 0
						a.startCandidate(0, targetPos, sgen)
						return
					}
				}
				a.statusText.Set(fmt.Sprintf("Resuming Episode %s at %s...", ep, FormatTime(targetPos)))
				a.fetchMedia(showID, ep, a.mode.Peek(), targetPos)
				return
			}

			a.errorText.Set("")
			a.statusText.Set(fmt.Sprintf("Loaded %d episodes — pick an episode to watch", len(eps)))
		})
	}()
}

func (a *App) fetchMedia(showID, ep string, mode PlayMode, startSec float64) {
	gen := a.streamGen.Add(1)
	a.autoFailoverCount = 0
	if a.noLoops {
		return
	}
	go func() {
		body, code, err := a.fetch(a.baseCtx, miruro.WatchURL(showID, ep), "", "")
		a.post(func() {
			if a.streamGen.Load() != gen {
				return
			}
			if err != nil || code < 200 || code >= 300 {
				a.loadingStream.Set(false)
				a.errorText.Set(fmt.Sprintf("Failed to fetch episode %s (HTTP %d).", ep, code))
				a.statusText.Set("Stream fetch failed")
				return
			}
			cands := miruro.ParseMediaTracks(string(body), mode.String())
			if len(cands) == 0 {
				a.loadingStream.Set(false)
				a.errorText.Set(fmt.Sprintf("No %s sources found for Episode %s.", mode.String(), ep))
				a.statusText.Set("No sources")
				return
			}
			a.candidates.Set(cands)
			a.activeCandidate.Set(0)
			a.startCandidate(0, startSec, gen)
		})
	}()
}

func (a *App) startCandidate(idx int, startSec float64, gen uint64) {
	cands := a.candidates.Peek()
	if idx < 0 || idx >= len(cands) {
		a.loadingStream.Set(false)
		a.errorText.Set("No working stream servers found for this episode.")
		a.statusText.Set("Stream unavailable")
		return
	}
	a.activeCandidate.Set(idx)
	a.pendingStartSec = startSec
	cand := cands[idx]

	if !cand.IsHLS {
		st := miruro.PlayableStream{
			Label:    cand.Quality,
			Server:   cand.Server,
			URL:      cand.URL,
			Referer:  cand.Referer,
			Origin:   cand.Origin,
			IsHLS:    false,
			AudioURL: "",
			SubURL:   cand.SubURL,
		}
		a.variants.Set([]miruro.PlayableStream{st})
		a.activeVariant.Set(0)
		a.loadingStream.Set(false)
		a.statusText.Set(fmt.Sprintf("Starting %s (%s)...", st.Label, st.Server))
		a.playStream(st, startSec)
		return
	}

	if a.noLoops {
		return
	}
	go func() {
		body, code, err := a.fetch(a.baseCtx, cand.URL, cand.Referer, cand.Origin)
		a.post(func() {
			if a.streamGen.Load() != gen {
				return
			}
			playlist := ""
			if err == nil && code >= 200 && code < 300 {
				playlist = string(body)
			}
			parsed := miruro.ParseM3u8(playlist, cand.URL)
			if len(parsed.Variants) == 0 {
				if idx+1 < len(cands) {
					a.statusText.Set(fmt.Sprintf("Server %s unavailable, trying next...", cand.Server))
					a.startCandidate(idx+1, startSec, gen)
				} else {
					a.loadingStream.Set(false)
					a.errorText.Set("All servers failed to return a valid HLS playlist.")
					a.statusText.Set("Stream error")
				}
				return
			}
			list := make([]miruro.PlayableStream, 0, len(parsed.Variants))
			for _, v := range parsed.Variants {
				list = append(list, miruro.PlayableStream{
					Label:    v.Label,
					Height:   v.Height,
					Server:   cand.Server,
					URL:      v.URL,
					Referer:  cand.Referer,
					Origin:   cand.Origin,
					IsHLS:    true,
					AudioURL: parsed.AudioURL,
					SubURL:   cand.SubURL,
				})
			}
			a.variants.Set(list)
			a.activeVariant.Set(0)
			a.loadingStream.Set(false)
			a.errorText.Set("")
			best := list[0]
			a.statusText.Set(fmt.Sprintf("Playing %s (%s)", best.Label, best.Server))
			a.playStream(best, startSec)
		})
	}()
}

func (a *App) playStream(st miruro.PlayableStream, startSec float64) {
	a.lastMpvError = 0
	a.pendingStartSec = startSec
	a.lastSavedPos = startSec
	if err := a.mpv.LoadStream(st, startSec); err != nil {
		a.errorText.Set(fmt.Sprintf("Failed to load stream: %v", err))
	}
}

func (a *App) fetchCoverURL(url string) {
	if url == "" || a.noLoops {
		return
	}
	if _, loaded := a.coverLoading.LoadOrStore(url, struct{}{}); loaded {
		return
	}
	go func() {
		body, code, err := a.fetch(a.baseCtx, url, "", "")
		if err != nil || code < 200 || code >= 300 || len(body) == 0 {
			a.coverLoading.Delete(url)
			return
		}
		bmp, err := ui.DecodeBitmapScaled(body, 220)
		if err != nil || bmp == nil {
			a.coverLoading.Delete(url)
			return
		}
		a.post(func() {
			prev := a.covers.Peek()
			next := make(map[string]*ui.Bitmap, len(prev)+1)
			for k, v := range prev {
				next[k] = v
			}
			next[url] = bmp
			a.covers.Set(next)
		})
	}()
}

func (a *App) fetchResultCovers(items []miruro.AnimeItem) {
	limit := min(len(items), 12)
	for i := 0; i < limit; i++ {
		a.fetchCoverURL(items[i].CoverURL)
	}
}

func (a *App) fetchHistoryCovers() {
	entries := a.historyEntries.Peek()
	limit := min(len(entries), 12)
	for i := 0; i < limit; i++ {
		a.fetchCoverURL(entries[i].CoverURL)
	}
}

func (a *App) updateWindowTitle() {
	if a.hooks.SetTitle != nil {
		a.hooks.SetTitle(a.mediaWindowTitle())
	}
}

func (a *App) mediaWindowTitle() string {
	cur := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	title := ""
	if cur != nil {
		title = cur.Title
	}
	ep := ""
	if epIdx >= 0 && epIdx < len(eps) {
		ep = eps[epIdx]
	}
	if title != "" && ep != "" {
		return fmt.Sprintf("%s — Episode %s", title, ep)
	}
	if title != "" {
		return title
	}
	return "Anime Watcher"
}

func (a *App) playerBadge() string {
	if a.mpvError.Get() != "" {
		return "mpv unavailable"
	}
	if a.loadingStream.Get() {
		return "Resolving..."
	}
	st := a.mpvStatus.Get()
	if st.HasFrame {
		if st.EOF {
			return "Finished"
		}
		if st.Buffering {
			return "Buffering..."
		}
		if st.Paused {
			return "Paused"
		}
		return "Playing"
	}
	if a.selectedEp.Get() >= 0 {
		return "Loading video..."
	}
	return "Idle"
}

func findEpIndex(episodes []string, target string) int {
	for i, ep := range episodes {
		if ep == target {
			return i
		}
	}
	return 0
}

// FormatTime formats seconds as MM:SS or H:MM:SS.
func FormatTime(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return "00:00"
	}
	total := uint64(seconds)
	hrs := total / 3600
	mins := (total % 3600) / 60
	secs := total % 60
	if hrs > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hrs, mins, secs)
	}
	return fmt.Sprintf("%02d:%02d", mins, secs)
}

func truncateText(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

func monogramOf(s string) string {
	if s == "" {
		return "A"
	}
	ch := s[0]
	if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
		return strings.ToUpper(string(ch))
	}
	return "A"
}
