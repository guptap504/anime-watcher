package app

import (
	"context"
	"fmt"
	"image"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/anilist"
	"aniwatch-mygo/internal/cast"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/imgcache"
	"aniwatch-mygo/internal/mangadex"
	"aniwatch-mygo/internal/mangastore"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/mpv"
	"aniwatch-mygo/internal/subs"
)

const (
	DefaultWinW = 1280
	DefaultWinH = 800
	DrawerW     = 330

	posterCacheDim   = 260
	backdropCacheDim = 1100
	logoCacheDim     = 520
)

// Page identifies the top-level screen in Anime Watcher.
type Page int

const (
	PageHome Page = iota
	PageSubscribed
	PageHistory
	PageSearch
	PageWatch
	PageRead
)

// SubFilter filters the Subscribed library view.
type SubFilter int

const (
	SubFilterAll SubFilter = iota
	SubFilterNew
	SubFilterAiring
	SubFilterUpcoming
	SubFilterCompleted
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

// WindowHooks bridges native window operations and persistence.
type WindowHooks struct {
	SetFullScreen   func(bool)
	IsFullScreen    func() bool
	SetTitle        func(string)
	OpenPiP         func(view func())
	ClosePiP        func()
	GetPiPBounds    func() (x, y, w, h int)
	SetPiPBounds    func(x, y, w, h int)
	CursorScreenPos func() (x, y int)
	FocusMain       func()
	Quit            func()
	CheckUpdates     func()
	OpenExternal     func(string)
	OpenIINA         func(st miruro.PlayableStream, title string, startSec float64) error
	HasIINA          bool
	LoadHistory      func() []history.Entry
	SaveHistory      func([]history.Entry) error
	LoadSubs         func() []subs.Subscription
	SaveSubs         func([]subs.Subscription) error
	LoadMangaHistory func() []mangastore.HistoryEntry
	SaveMangaHistory func([]mangastore.HistoryEntry) error
	LoadMangaSubs    func() []mangastore.Subscription
	SaveMangaSubs    func([]mangastore.Subscription) error
}

// Options configures a new App controller.
type Options struct {
	MPV          mpv.Backend
	Cast         cast.Controller
	Fetch        FetchFunc
	AniList      *anilist.Client
	MangaDex     *mangadex.Client
	ImageCache   *imgcache.Cache
	Hooks        WindowHooks
	DisableLoops bool // used by headless unit tests that drive state directly
}

// App holds all reactive UI state, playback orchestration, and async workers.
type App struct {
	mpv          mpv.Backend
	cast         cast.Controller
	fetch        FetchFunc
	imgFetch     imgcache.FetchFunc
	al           *anilist.Client
	md           *mangadex.Client
	imgCache *imgcache.Cache
	hooks    WindowHooks
	noLoops  bool
	hasIINA  bool

	// Navigation & Browse state
	contentKind         *ui.Signal[ContentKind]
	page                *ui.Signal[Page]
	lastBrowsePage      Page
	subFilter           *ui.Signal[SubFilter]
	searchQuery         *ui.Signal[string]
	historyQuery        *ui.Signal[string]
	confirmClearHistory *ui.Signal[bool]
	menuOpen            *ui.Signal[bool]
	cacheUsageText      *ui.Signal[string]
	mode                *ui.Signal[PlayMode]
	clockTick           *ui.Signal[int64]

	// Home discovery feeds
	heroItems     *ui.Signal[[]miruro.HeroItem]
	heroIndex     *ui.Signal[int]
	trendingItems *ui.Signal[[]miruro.AnimeItem]
	airingItems   *ui.Signal[[]miruro.AnimeItem]
	upcomingItems *ui.Signal[[]miruro.AnimeItem]
	popularItems  *ui.Signal[[]miruro.AnimeItem]
	loadingHome   *ui.Signal[bool]
	homeError     *ui.Signal[string]

	// Search, History, Subscriptions, Image bitmaps
	results        *ui.Signal[[]miruro.AnimeItem]
	historyEntries *ui.Signal[[]history.Entry]
	subscriptions  *ui.Signal[[]subs.Subscription]
	refreshingSubs *ui.Signal[bool]
	images         *ui.Signal[map[string]*ui.Bitmap]

	// Show Detail Modal state
	detailOpen       *ui.Signal[bool]
	detailAnime      *ui.Signal[*miruro.AnimeItem]
	detailEpisodes   *ui.Signal[[]string]
	detailLoadingEps *ui.Signal[bool]
	detailRelations  *ui.Signal[[]anilist.RelationItem]
	detailError      *ui.Signal[string]

	// Active Watch Mode & Playback state
	currentAnime    *ui.Signal[*miruro.AnimeItem]
	episodes        *ui.Signal[[]string]
	selectedEp      *ui.Signal[int] // -1 = none
	drawerOpen      *ui.Signal[bool]
	fullscreen      *ui.Signal[bool]
	hudVisible      *ui.Signal[bool]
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

	mpvStatus          *ui.Signal[mpv.Status]
	volume             *ui.Signal[float64]
	playbackSpeed      *ui.Signal[float64]
	autoNext           *ui.Signal[bool]
	autoNextSec        *ui.Signal[int]
	playerSettingsOpen *ui.Signal[bool]
	playerSettingsMenu *ui.Signal[string] // "main", "speed", "quality", "server"
	seekHoverActive    *ui.Signal[bool]
	seekHoverRatio     *ui.Signal[float32]
	volumeHover        *ui.Signal[bool]
	osdVisible         *ui.Signal[bool]
	osdKind            *ui.Signal[string] // "play", "pause", "back", "fwd", "vol", "mute", "cc", "speed", "text"
	osdText            *ui.Signal[string]
	pipOpen            *ui.Signal[bool]
	pipHovered         *ui.Signal[bool]

	// Chromecast state
	castDialogOpen  *ui.Signal[bool]
	castDevices     *ui.Signal[[]cast.Device]
	castDiscovering *ui.Signal[bool]
	castConnecting  *ui.Signal[bool]
	castManualAddr  *ui.Signal[string]
	castError       *ui.Signal[string]
	castStatus      *ui.Signal[cast.Status]

	// Manga state
	mangaPopular        *ui.Signal[[]mangadex.Manga]
	mangaRecent         *ui.Signal[[]mangadex.Manga]
	mangaTopRated       *ui.Signal[[]mangadex.Manga]
	mangaLoadingHome    *ui.Signal[bool]
	mangaHomeError      *ui.Signal[string]
	mangaResults        *ui.Signal[[]mangadex.Manga]
	mangaLoadingSearch  *ui.Signal[bool]
	mangaError          *ui.Signal[string]
	mangaHistory        *ui.Signal[[]mangastore.HistoryEntry]
	mangaSubs           *ui.Signal[[]mangastore.Subscription]
	mangaRefreshingSubs *ui.Signal[bool]
	mangaDetailOpen     *ui.Signal[bool]
	mangaDetailItem     *ui.Signal[*mangadex.Manga]
	mangaDetailChapters *ui.Signal[[]mangadex.Chapter]
	mangaDetailLoading  *ui.Signal[bool]
	mangaDetailError    *ui.Signal[string]
	currentManga        *ui.Signal[*mangadex.Manga]
	mangaChapters       *ui.Signal[[]mangadex.Chapter]
	selectedChapter     *ui.Signal[int]
	mangaPageURLs       *ui.Signal[[]string]
	mangaPageIndex      *ui.Signal[int]
	mangaLoadingPages   *ui.Signal[bool]
	mangaReaderError    *ui.Signal[string]
	readerMode          *ui.Signal[ReaderMode]
	mangaDrawerOpen     *ui.Signal[bool]
	mangaSearchGen      atomic.Uint64
	mangaDetailGen      atomic.Uint64
	mangaPagesGen       atomic.Uint64
	mangaInitOnce       sync.Once

	// Video display bitmap (updated zero-copy via Bitmap.Update on the UI thread).
	videoBmp *ui.Bitmap

	// Element refs captured during View build.
	uiCtx       *ui.Context
	searchInput ui.Element
	stageEl     ui.Element

	// Non-reactive internal tracking (accessed on UI thread unless noted).
	seeking           bool
	pipSeeking        bool
	pipResizing       bool
	pipResizeEdge     PiPResizeEdge
	pipResizeStartCur [2]int
	pipResizeStartBox [4]int
	volDragging       bool
	controlsHovered   bool
	heroHovered       bool
	pendingResumeEp   string
	pendingResumePos  float64
	pendingStartSec   float64
	lastMpvError      int
	autoFailoverCount int
	lastSavedPos      float64
	hudCancel         func()
	osdCancel         func()
	autoNextCancel    func()

	searchGen atomic.Uint64
	epGen     atomic.Uint64
	detailGen atomic.Uint64
	streamGen atomic.Uint64

	idMapMu         sync.RWMutex
	anilistToMiruro map[string]string

	stageMu   sync.Mutex
	stageW    float32
	stageH    float32
	pipW      float32
	pipH      float32
	pipActive bool

	// Video render double-buffering (owned by video loop goroutine; front buffer handed to UI).
	renderMu   sync.Mutex
	frameBufs  [2]*image.RGBA
	frameIdx   int
	frameWake  chan struct{}
	bgOnce     sync.Once
	stopOnce   sync.Once
	stopCh     chan struct{}
	baseCtx    context.Context
	cancelBase context.CancelFunc
}

// New creates a new Netflix-style Anime Watcher application controller.
func New(opts Options) *App {
	backend := opts.MPV
	if backend == nil {
		backend = mpv.NewClient()
	}
	castCtrl := opts.Cast
	if castCtrl == nil {
		castCtrl = cast.NewClient()
	}
	fetchFn := opts.Fetch
	var imgFetchFn imgcache.FetchFunc
	if fetchFn == nil {
		fetchFn = miruro.Fetch
		imgFetchFn = func(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error) {
			body, code, err := imgcache.FetchHTTP(ctx, targetURL, referer, origin)
			if err == nil && code >= 200 && code < 300 && len(body) > 0 {
				return body, code, nil
			}
			return miruro.Fetch(ctx, targetURL, referer, origin)
		}
	} else {
		imgFetchFn = imgcache.FetchFunc(fetchFn)
	}
	alClient := opts.AniList
	if alClient == nil {
		alClient = anilist.NewClient()
	}
	mdClient := opts.MangaDex
	if mdClient == nil {
		mdClient = mangadex.NewClient()
	}
	cache := opts.ImageCache
	if cache == nil {
		cache = imgcache.New("", 180, 6)
	}
	hooks := opts.Hooks
	if hooks.LoadHistory == nil {
		hooks.LoadHistory = history.Load
	}
	if hooks.SaveHistory == nil {
		hooks.SaveHistory = history.Save
	}
	if hooks.LoadSubs == nil {
		hooks.LoadSubs = subs.Load
	}
	if hooks.SaveSubs == nil {
		hooks.SaveSubs = subs.Save
	}
	if hooks.LoadMangaHistory == nil {
		hooks.LoadMangaHistory = mangastore.LoadHistory
	}
	if hooks.SaveMangaHistory == nil {
		hooks.SaveMangaHistory = mangastore.SaveHistory
	}
	if hooks.LoadMangaSubs == nil {
		hooks.LoadMangaSubs = mangastore.LoadSubs
	}
	if hooks.SaveMangaSubs == nil {
		hooks.SaveMangaSubs = mangastore.SaveSubs
	}
	if hooks.OpenIINA == nil {
		hooks.OpenIINA = mpv.OpenInIINA
		hooks.HasIINA = mpv.HasIINA()
	}

	baseCtx, cancelBase := context.WithCancel(context.Background())

	a := &App{
		mpv:                 backend,
		cast:                castCtrl,
		fetch:               fetchFn,
		imgFetch:            imgFetchFn,
		al:                  alClient,
		md:                  mdClient,
		imgCache:            cache,
		hooks:               hooks,
		noLoops:             opts.DisableLoops,
		hasIINA:             hooks.HasIINA,
		contentKind:         ui.NewSignal(KindAnime),
		page:                ui.NewSignal(PageHome),
		lastBrowsePage:      PageHome,
		subFilter:           ui.NewSignal(SubFilterAll),
		searchQuery:         ui.NewSignal(""),
		historyQuery:        ui.NewSignal(""),
		confirmClearHistory: ui.NewSignal(false),
		menuOpen:            ui.NewSignal(false),
		cacheUsageText:      ui.NewSignal(""),
		mode:                ui.NewSignal(ModeSub),
		clockTick:           ui.NewSignal(time.Now().Unix()),
		heroItems:           ui.NewSignalFunc[[]miruro.HeroItem](nil, nil),
		heroIndex:           ui.NewSignal(0),
		trendingItems:       ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		airingItems:         ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		upcomingItems:       ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		popularItems:        ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		loadingHome:         ui.NewSignal(false),
		homeError:           ui.NewSignal(""),
		results:             ui.NewSignalFunc[[]miruro.AnimeItem](nil, nil),
		historyEntries:      ui.NewSignalFunc[[]history.Entry](nil, nil),
		subscriptions:       ui.NewSignalFunc[[]subs.Subscription](nil, nil),
		refreshingSubs:      ui.NewSignal(false),
		images:              ui.NewSignalFunc[map[string]*ui.Bitmap](map[string]*ui.Bitmap{}, nil),
		detailOpen:          ui.NewSignal(false),
		detailAnime:         ui.NewSignalFunc[*miruro.AnimeItem](nil, nil),
		detailEpisodes:      ui.NewSignalFunc[[]string](nil, nil),
		detailLoadingEps:    ui.NewSignal(false),
		detailRelations:     ui.NewSignalFunc[[]anilist.RelationItem](nil, nil),
		detailError:         ui.NewSignal(""),
		currentAnime:        ui.NewSignalFunc[*miruro.AnimeItem](nil, nil),
		episodes:            ui.NewSignalFunc[[]string](nil, nil),
		selectedEp:          ui.NewSignal(-1),
		drawerOpen:          ui.NewSignal(false),
		fullscreen:          ui.NewSignal(false),
		hudVisible:          ui.NewSignal(true),
		candidates:          ui.NewSignalFunc[[]miruro.StreamCandidate](nil, nil),
		activeCandidate:     ui.NewSignal(0),
		variants:            ui.NewSignalFunc[[]miruro.PlayableStream](nil, nil),
		activeVariant:       ui.NewSignal(0),
		loadingSearch:       ui.NewSignal(false),
		loadingEpisodes:     ui.NewSignal(false),
		loadingStream:       ui.NewSignal(false),
		statusText:          ui.NewSignal("Pick a show from Home or search to start watching"),
		errorText:           ui.NewSignal(""),
		mpvError:            ui.NewSignal(""),
		mpvStatus:          ui.NewSignal(mpv.Status{Volume: 100, Speed: 1.0, SubVisible: true}),
		volume:             ui.NewSignal(100.0),
		playbackSpeed:      ui.NewSignal(1.0),
		autoNext:           ui.NewSignal(true),
		autoNextSec:        ui.NewSignal(0),
		playerSettingsOpen: ui.NewSignal(false),
		playerSettingsMenu: ui.NewSignal("main"),
		seekHoverActive:    ui.NewSignal(false),
		seekHoverRatio:     ui.NewSignal(float32(0)),
		volumeHover:        ui.NewSignal(false),
		osdVisible:         ui.NewSignal(false),
		osdKind:            ui.NewSignal(""),
		osdText:            ui.NewSignal(""),
		pipOpen:            ui.NewSignal(false),
		pipHovered:         ui.NewSignal(false),
		castDialogOpen:      ui.NewSignal(false),
		castDevices:         ui.NewSignalFunc[[]cast.Device](nil, nil),
		castDiscovering:     ui.NewSignal(false),
		castConnecting:      ui.NewSignal(false),
		castManualAddr:      ui.NewSignal(""),
		castError:           ui.NewSignal(""),
		castStatus:          ui.NewSignal(cast.Status{}),
		mangaPopular:        ui.NewSignalFunc[[]mangadex.Manga](nil, nil),
		mangaRecent:         ui.NewSignalFunc[[]mangadex.Manga](nil, nil),
		mangaTopRated:       ui.NewSignalFunc[[]mangadex.Manga](nil, nil),
		mangaLoadingHome:    ui.NewSignal(false),
		mangaHomeError:      ui.NewSignal(""),
		mangaResults:        ui.NewSignalFunc[[]mangadex.Manga](nil, nil),
		mangaLoadingSearch:  ui.NewSignal(false),
		mangaError:          ui.NewSignal(""),
		mangaHistory:        ui.NewSignalFunc[[]mangastore.HistoryEntry](nil, nil),
		mangaSubs:           ui.NewSignalFunc[[]mangastore.Subscription](nil, nil),
		mangaRefreshingSubs: ui.NewSignal(false),
		mangaDetailOpen:     ui.NewSignal(false),
		mangaDetailItem:     ui.NewSignalFunc[*mangadex.Manga](nil, nil),
		mangaDetailChapters: ui.NewSignalFunc[[]mangadex.Chapter](nil, nil),
		mangaDetailLoading:  ui.NewSignal(false),
		mangaDetailError:    ui.NewSignal(""),
		currentManga:        ui.NewSignalFunc[*mangadex.Manga](nil, nil),
		mangaChapters:       ui.NewSignalFunc[[]mangadex.Chapter](nil, nil),
		selectedChapter:     ui.NewSignal(-1),
		mangaPageURLs:       ui.NewSignalFunc[[]string](nil, nil),
		mangaPageIndex:      ui.NewSignal(0),
		mangaLoadingPages:   ui.NewSignal(false),
		mangaReaderError:    ui.NewSignal(""),
		readerMode:          ui.NewSignal(ReaderSinglePage),
		mangaDrawerOpen:     ui.NewSignal(false),
		videoBmp:            ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))),
		anilistToMiruro:     make(map[string]string),
		stageW:              960,
		stageH:              560,
		lastSavedPos:        -100,
		frameWake:           make(chan struct{}, 1),
		stopCh:              make(chan struct{}),
		baseCtx:             baseCtx,
		cancelBase:          cancelBase,
	}

	if saved := hooks.LoadHistory(); len(saved) > 0 {
		a.historyEntries.Set(saved)
		for _, h := range saved {
			a.rememberIDMapping(h.AnilistID, h.ID)
		}
	}
	if savedSubs := hooks.LoadSubs(); len(savedSubs) > 0 {
		a.subscriptions.Set(savedSubs)
		for _, s := range savedSubs {
			a.rememberIDMapping(s.AnilistID, s.ID)
		}
	}
	if savedMH := hooks.LoadMangaHistory(); len(savedMH) > 0 {
		a.mangaHistory.Set(savedMH)
	}
	if savedMS := hooks.LoadMangaSubs(); len(savedMS) > 0 {
		a.mangaSubs.Set(savedMS)
	}

	if err := a.mpv.Init(); err != nil {
		a.mpvError.Set(fmt.Sprintf("Could not initialize libmpv (%v). %s", err, mpv.InstallHint()))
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

// StartBackground launches the mpv loop, initial Home feed, subscription refresh, and live countdown ticker.
func (a *App) StartBackground() {
	if a.noLoops {
		return
	}
	a.bgOnce.Do(func() {
		go a.imgCache.PruneDisk(imgcache.DefaultMaxDiskBytes, imgcache.DefaultDiskTTL)
		a.prefetchHistoryAndSubImages()
		a.LoadHomeFeed()
		if len(a.subscriptions.Peek()) > 0 {
			a.RefreshSubscriptions(true)
		}
		go a.videoAndStatusLoop()
		go a.periodicLoop()
	})
}

// Shutdown persists live watch progress, stops background loops, and shuts down libmpv & Chromecast.
func (a *App) Shutdown() {
	a.stopOnce.Do(func() {
		a.cancelAutoNext()
		if a.pipOpen.Peek() {
			a.pipOpen.Set(false)
			if a.hooks.ClosePiP != nil {
				a.hooks.ClosePiP()
			}
		}
		a.FlushLiveProgress()
		a.cancelBase()
		close(a.stopCh)
		if a.cast != nil {
			a.cast.Close()
		}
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

func (a *App) toast(msg string) {
	if a.uiCtx != nil && msg != "" {
		a.uiCtx.Toast(msg)
	}
}

func (a *App) rememberIDMapping(anilistID, miruroID string) {
	if anilistID == "" || miruro.IsVirtualID(miruroID) {
		return
	}
	a.idMapMu.Lock()
	a.anilistToMiruro[anilistID] = miruroID
	a.idMapMu.Unlock()
}

func (a *App) lookupMiruroID(anilistID string) string {
	if anilistID == "" {
		return ""
	}
	a.idMapMu.RLock()
	id := a.anilistToMiruro[anilistID]
	a.idMapMu.RUnlock()
	return id
}

func (a *App) periodicLoop() {
	minuteTick := time.NewTicker(60 * time.Second)
	heroTick := time.NewTicker(12 * time.Second)
	subRefreshTick := time.NewTicker(30 * time.Minute)
	defer minuteTick.Stop()
	defer heroTick.Stop()
	defer subRefreshTick.Stop()

	for {
		select {
		case <-a.stopCh:
			return
		case now := <-minuteTick.C:
			ts := now.Unix()
			a.post(func() {
				a.clockTick.Set(ts)
			})
		case <-heroTick.C:
			a.post(func() {
				if a.page.Peek() == PageHome && !a.detailOpen.Peek() && !a.heroHovered {
					heroes := a.heroItems.Peek()
					if len(heroes) > 1 {
						a.heroIndex.Set((a.heroIndex.Peek() + 1) % len(heroes))
					}
				}
			})
		case <-subRefreshTick.C:
			a.post(func() {
				if len(a.subscriptions.Peek()) > 0 {
					a.RefreshSubscriptions(true)
				}
			})
		}
	}
}

// --- Navigation Actions ---

func (a *App) Navigate(p Page) {
	if p != PageWatch {
		a.cancelAutoNext()
		a.playerSettingsOpen.Set(false)
		a.cancelHUDTimer()
	}
	if p != PageWatch && p != PageSearch {
		a.lastBrowsePage = p
	}
	if p != PageWatch && a.fullscreen.Peek() {
		a.ExitFullscreen()
	}
	if p != PageWatch && a.page.Peek() == PageWatch {
		a.FlushLiveProgress()
		if !a.pipOpen.Peek() {
			st := a.mpvStatus.Peek()
			if st.HasFrame && !st.Paused {
				a.mpv.SetPause(true)
			}
		}
	}
	a.page.Set(p)
	a.updateWindowTitle()
}

func (a *App) BackFromWatch() {
	a.cancelAutoNext()
	a.playerSettingsOpen.Set(false)
	a.cancelHUDTimer()
	if a.fullscreen.Peek() {
		a.ExitFullscreen()
	}
	a.FlushLiveProgress()
	if !a.pipOpen.Peek() {
		st := a.mpvStatus.Peek()
		if st.HasFrame && !st.Paused {
			a.mpv.SetPause(true)
		}
	}
	target := a.lastBrowsePage
	if target == PageWatch {
		target = PageHome
	}
	a.page.Set(target)
	a.updateWindowTitle()
}

func (a *App) ReturnToPlayer() {
	if a.currentAnime.Peek() == nil {
		return
	}
	a.detailOpen.Set(false)
	a.page.Set(PageWatch)
	a.updateWindowTitle()
}

func (a *App) SetHeroIndex(idx int) {
	heroes := a.heroItems.Peek()
	if len(heroes) == 0 {
		return
	}
	idx = ((idx % len(heroes)) + len(heroes)) % len(heroes)
	a.heroIndex.Set(idx)
}

func (a *App) FocusSearch() {
	if a.page.Peek() == PageWatch {
		a.BackFromWatch()
	} else if a.page.Peek() == PageRead {
		a.BackFromReader()
	}
	a.detailOpen.Set(false)
	a.mangaDetailOpen.Set(false)
	if a.searchInput.Valid() {
		a.searchInput.Focus()
	}
}

// --- Home Feed Loading ---

func (a *App) LoadHomeFeed() {
	a.loadingHome.Set(true)
	a.homeError.Set("")
	if a.noLoops {
		return
	}

	// 1) Fetch miruro.cx/ home page (Hero Spotlight with HD backdrops + Airing + Upcoming)
	go func() {
		body, code, err := a.fetch(a.baseCtx, miruro.HomeURL(), "", "")
		a.post(func() {
			a.loadingHome.Set(false)
			if err != nil || code < 200 || code >= 300 {
				if len(a.trendingItems.Peek()) == 0 {
					a.homeError.Set(fmt.Sprintf("Could not load miruro.cx home feed (HTTP %d).", code))
				}
				return
			}
			feed := miruro.ParseHome(string(body))
			for _, h := range feed.Hero {
				a.rememberIDMapping(h.AnilistID, h.ID)
			}
			for _, it := range feed.Airing {
				a.rememberIDMapping(it.AnilistID, it.ID)
			}
			for _, it := range feed.Upcoming {
				a.rememberIDMapping(it.AnilistID, it.ID)
			}

			if len(feed.Hero) > 0 {
				a.heroItems.Set(feed.Hero)
				a.heroIndex.Set(0)
				for i, h := range feed.Hero {
					if i < 6 {
						a.requestImage(h.BackdropURL, backdropCacheDim)
						a.requestImage(h.LogoURL, logoCacheDim)
						a.requestImage(h.CoverURL, posterCacheDim)
					}
				}
			}
			if len(feed.Airing) > 0 {
				a.airingItems.Set(feed.Airing)
				if len(a.trendingItems.Peek()) == 0 {
					a.trendingItems.Set(feed.Airing)
				}
				a.prefetchItemImages(feed.Airing, 18)
			}
			if len(feed.Upcoming) > 0 {
				a.upcomingItems.Set(feed.Upcoming)
				a.prefetchItemImages(feed.Upcoming, 14)
			}
		})
	}()

	// 2) Enrich with AniList GraphQL Catalog (Trending + Popular + HD banners)
	go func() {
		cat, err := a.al.FetchCatalog(a.baseCtx)
		if err != nil {
			return
		}
		a.post(func() {
			toItems := func(list []anilist.MediaInfo) []miruro.AnimeItem {
				out := make([]miruro.AnimeItem, 0, len(list))
				for _, m := range list {
					it := m.ToAnimeItem()
					if known := a.lookupMiruroID(it.AnilistID); known != "" {
						it.ID = known
					}
					out = append(out, it)
				}
				return out
			}

			trending := toItems(cat.Trending)
			popular := toItems(cat.Popular)
			if len(trending) > 0 {
				a.trendingItems.Set(trending)
				a.prefetchItemImages(trending, 18)
				// Fallback Hero from AniList trending if miruro hero was empty
				if len(a.heroItems.Peek()) == 0 {
					var fallback []miruro.HeroItem
					for _, it := range trending {
						if it.BackdropURL != "" {
							fallback = append(fallback, miruro.HeroItem{AnimeItem: it})
							a.requestImage(it.BackdropURL, backdropCacheDim)
						}
						if len(fallback) >= 5 {
							break
						}
					}
					if len(fallback) > 0 {
						a.heroItems.Set(fallback)
					}
				}
			}
			if len(popular) > 0 {
				a.popularItems.Set(popular)
				a.prefetchItemImages(popular, 18)
			}
		})
	}()
}

// --- Show Detail Modal & On-Demand Resolution ---

// OpenDetail opens the Netflix-style Show Detail modal without auto-playing any episode.
func (a *App) OpenDetail(item miruro.AnimeItem) {
	if miruro.IsVirtualID(item.ID) {
		if known := a.lookupMiruroID(item.AnilistID); known != "" {
			item.ID = known
		}
	}
	if sub, ok := subs.Find(a.subscriptions.Peek(), item.ID, item.AnilistID); ok {
		if item.BackdropURL == "" {
			item.BackdropURL = sub.BackdropURL
		}
		if item.NextAiringAt == 0 && sub.NextAiringAt > 0 {
			item.NextAiringEp = sub.NextAiringEp
			item.NextAiringAt = sub.NextAiringAt
		}
		if item.Status == "" {
			item.Status = sub.Status
		}
	}
	copyItem := item
	a.detailAnime.Set(&copyItem)
	a.detailEpisodes.Set(nil)
	a.detailRelations.Set(nil)
	a.detailError.Set("")
	a.detailLoadingEps.Set(true)
	a.detailOpen.Set(true)

	a.requestImage(item.CoverURL, posterCacheDim)
	a.requestImage(item.BackdropURL, backdropCacheDim)
	a.requestImage(item.LogoURL, logoCacheDim)

	gen := a.detailGen.Add(1)
	if a.noLoops {
		return
	}

	// Fetch AniList extended metadata (banner, genres, nextAiringEpisode, related seasons)
	if alID := miruro.ParseAnilistID(item.AnilistID); alID > 0 {
		go func() {
			info, err := a.al.FetchMediaDetails(a.baseCtx, alID)
			if err != nil {
				return
			}
			a.post(func() {
				if a.detailGen.Load() != gen {
					return
				}
				cur := a.detailAnime.Peek()
				if cur == nil {
					return
				}
				merged := *cur
				if merged.BackdropURL == "" && info.BannerURL != "" {
					merged.BackdropURL = info.BannerURL
					a.requestImage(info.BannerURL, backdropCacheDim)
				}
				if merged.CoverURL == "" && info.CoverURL != "" {
					merged.CoverURL = info.CoverURL
					a.requestImage(info.CoverURL, posterCacheDim)
				}
				if merged.Description == "" && info.Description != "" {
					merged.Description = info.Description
				}
				if len(merged.Genres) == 0 && len(info.Genres) > 0 {
					merged.Genres = info.Genres
				}
				if merged.Score == 0 && info.Score > 0 {
					merged.Score = uint64(info.Score)
				}
				if merged.Year == 0 && info.Year > 0 {
					merged.Year = uint64(info.Year)
				}
				if merged.EpCount == 0 && info.Episodes > 0 {
					merged.EpCount = uint64(info.Episodes)
				}
				if info.Status != "" {
					merged.Status = info.Status
				}
				if info.NextAiring != nil {
					merged.NextAiringEp = uint64(max(0, info.NextAiring.Episode))
					merged.NextAiringAt = info.NextAiring.AiringAt
				}
				a.detailAnime.Set(&merged)
				a.detailRelations.Set(info.Relations)
				for _, rel := range info.Relations {
					a.requestImage(rel.CoverURL, posterCacheDim)
				}
			})
		}()
	}

	// Resolve Miruro ID if needed, then fetch Miruro episodes list
	go func() {
		showID := item.ID
		if miruro.IsVirtualID(showID) {
			resolved, ok := a.resolveMiruroShow(a.baseCtx, item.AnilistID, item.Title)
			if !ok {
				a.post(func() {
					if a.detailGen.Load() != gen {
						return
					}
					a.detailLoadingEps.Set(false)
					a.detailError.Set("Not found on miruro.cx yet. You can still subscribe to track releases.")
				})
				return
			}
			showID = resolved.ID
			a.rememberIDMapping(item.AnilistID, showID)
			a.post(func() {
				if a.detailGen.Load() != gen {
					return
				}
				if cur := a.detailAnime.Peek(); cur != nil {
					updated := *cur
					updated.ID = showID
					if updated.SubCount == 0 {
						updated.SubCount = resolved.SubCount
					}
					if updated.DubCount == 0 {
						updated.DubCount = resolved.DubCount
					}
					a.detailAnime.Set(&updated)
				}
			})
		}

		body, code, err := a.fetch(a.baseCtx, miruro.WatchURL(showID, "1"), "", "")
		a.post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			a.detailLoadingEps.Set(false)
			if err != nil || code < 200 || code >= 300 {
				a.detailError.Set(fmt.Sprintf("Could not load episodes (HTTP %d).", code))
				return
			}
			eps := miruro.ParseEpisodes(string(body))
			a.detailEpisodes.Set(eps)
			if len(eps) == 0 {
				a.detailError.Set("No episodes released yet.")
			}
		})
	}()
}

// CloseDetail dismisses the Show Detail modal.
func (a *App) CloseDetail() {
	a.detailOpen.Set(false)
}

// OpenRelatedSeason switches the Show Detail modal to a prequel/sequel season.
func (a *App) OpenRelatedSeason(rel anilist.RelationItem) {
	item := miruro.AnimeItem{
		ID:          fmt.Sprintf("anilist:%d", rel.ID),
		AnilistID:   strconv.Itoa(rel.ID),
		Title:       rel.Title,
		Romaji:      rel.Romaji,
		Format:      rel.Format,
		Status:      rel.Status,
		Year:        uint64(max(0, rel.Year)),
		Score:       uint64(max(0, rel.Score)),
		EpCount:     uint64(max(0, rel.Episodes)),
		CoverURL:    rel.CoverURL,
		BackdropURL: rel.BannerURL,
	}
	a.OpenDetail(item)
}

func (a *App) resolveMiruroShow(ctx context.Context, anilistID, title string) (miruro.AnimeItem, bool) {
	if known := a.lookupMiruroID(anilistID); known != "" {
		return miruro.AnimeItem{ID: known, AnilistID: anilistID, Title: title}, true
	}
	if strings.TrimSpace(title) == "" {
		return miruro.AnimeItem{}, false
	}
	body, code, err := a.fetch(ctx, miruro.SearchURL(title), "", "")
	if err != nil || code < 200 || code >= 300 {
		return miruro.AnimeItem{}, false
	}
	items := miruro.ParseSearchResults(string(body))
	matched, ok := miruro.MatchByAnilistOrTitle(items, anilistID, title)
	if ok {
		a.rememberIDMapping(anilistID, matched.ID)
	}
	return matched, ok
}

// PlayFromDetail starts watching a specific episode (or resumes saved progress when ep == "") from the Detail modal.
func (a *App) PlayFromDetail(ep string) {
	item := a.detailAnime.Peek()
	if item == nil {
		return
	}
	eps := a.detailEpisodes.Peek()
	copyItem := *item
	a.detailOpen.Set(false)

	// If history exists and no specific episode was requested, resume saved episode & timestamp!
	if ep == "" {
		if h, ok := history.FindByShow(a.historyEntries.Peek(), copyItem.ID, copyItem.AnilistID); ok && h.Episode != "" {
			if miruro.IsVirtualID(h.ID) && !miruro.IsVirtualID(copyItem.ID) {
				h.ID = copyItem.ID
			}
			a.ResumeHistory(h)
			return
		}
		if len(eps) > 0 {
			ep = eps[0]
		} else {
			ep = "1"
		}
	}

	a.startWatchShow(copyItem, eps, ep, 0)
}

// PlayItemDirect resolves (if needed) and enters Watch Mode for an item (e.g., Hero Play or Subscribed Play Next).
func (a *App) PlayItemDirect(item miruro.AnimeItem, ep string, startSec float64) {
	if miruro.IsVirtualID(item.ID) {
		if known := a.lookupMiruroID(item.AnilistID); known != "" {
			item.ID = known
		}
	}
	if ep == "" {
		if h, ok := history.FindByShow(a.historyEntries.Peek(), item.ID, item.AnilistID); ok && h.Episode != "" {
			if !miruro.IsVirtualID(item.ID) {
				h.ID = item.ID
			}
			a.ResumeHistory(h)
			return
		}
		ep = "1"
	}
	a.startWatchShow(item, nil, ep, startSec)
}

func (a *App) startWatchShow(item miruro.AnimeItem, knownEps []string, targetEp string, startSec float64) {
	copyItem := item
	a.currentAnime.Set(&copyItem)
	a.selectedEp.Set(-1)
	a.candidates.Set(nil)
	a.variants.Set(nil)
	a.activeCandidate.Set(0)
	a.activeVariant.Set(0)
	a.errorText.Set("")
	a.page.Set(PageWatch)

	if len(knownEps) > 0 && !miruro.IsVirtualID(copyItem.ID) {
		a.episodes.Set(knownEps)
		a.loadingEpisodes.Set(false)
		epIdx := findEpIndex(knownEps, targetEp)
		a.selectedEp.Set(epIdx)
		ep := knownEps[epIdx]
		a.loadingStream.Set(true)
		a.statusText.Set(fmt.Sprintf("Loading %s Episode %s (%s)...", copyItem.Title, ep, a.mode.Peek().String()))
		savedDur := 0.0
		if h, ok := history.FindByShow(a.historyEntries.Peek(), copyItem.ID, copyItem.AnilistID); ok && h.Episode == ep {
			savedDur = h.DurationSec
		}
		a.recordHistoryPlay(ep, startSec, savedDur)
		a.updateWindowTitle()
		a.fetchMedia(copyItem.ID, ep, a.mode.Peek(), startSec)
		return
	}

	a.episodes.Set(nil)
	a.loadingEpisodes.Set(true)
	a.loadingStream.Set(true)
	a.pendingResumeEp = targetEp
	a.pendingResumePos = startSec
	a.statusText.Set(fmt.Sprintf("Loading %s Episode %s...", copyItem.Title, targetEp))
	a.updateWindowTitle()

	if miruro.IsVirtualID(copyItem.ID) {
		if a.noLoops {
			return
		}
		gen := a.epGen.Add(1)
		go func() {
			resolved, ok := a.resolveMiruroShow(a.baseCtx, copyItem.AnilistID, copyItem.Title)
			a.post(func() {
				if a.epGen.Load() != gen {
					return
				}
				if !ok {
					a.loadingEpisodes.Set(false)
					a.loadingStream.Set(false)
					a.errorText.Set("Could not find this show on miruro.cx.")
					return
				}
				copyItem.ID = resolved.ID
				a.currentAnime.Set(&copyItem)
				a.fetchEpisodes(copyItem.ID)
			})
		}()
		return
	}

	a.fetchEpisodes(copyItem.ID)
}

// --- Subscriptions ---

func (a *App) IsSubscribed(id, anilistID string) bool {
	return subs.IsSubscribed(a.subscriptions.Get(), id, anilistID)
}

func (a *App) ToggleSubscribe(item miruro.AnimeItem) {
	list := a.subscriptions.Peek()
	if subs.IsSubscribed(list, item.ID, item.AnilistID) {
		next := subs.Remove(list, item.ID, item.AnilistID)
		a.subscriptions.Set(next)
		a.saveSubsAsync()
		a.toast("Removed " + truncateText(item.Title, 36) + " from Subscribed")
		return
	}

	if miruro.IsVirtualID(item.ID) {
		if known := a.lookupMiruroID(item.AnilistID); known != "" {
			item.ID = known
		}
	}
	sub := subs.FromAnimeItem(item, time.Now())
	next := subs.Add(list, sub)
	a.subscriptions.Set(next)
	a.saveSubsAsync()
	a.requestImage(sub.CoverURL, posterCacheDim)
	a.toast("Subscribed to " + truncateText(item.Title, 36))

	if !a.noLoops && miruro.ParseAnilistID(sub.AnilistID) > 0 {
		a.RefreshSubscriptions(false)
	}
}

func (a *App) Unsubscribe(id, anilistID, title string) {
	next := subs.Remove(a.subscriptions.Peek(), id, anilistID)
	a.subscriptions.Set(next)
	a.saveSubsAsync()
	if title != "" {
		a.toast("Unsubscribed from " + truncateText(title, 36))
	}
}

func (a *App) saveSubsAsync() {
	if a.hooks.SaveSubs == nil {
		return
	}
	list := append([]subs.Subscription(nil), a.subscriptions.Peek()...)
	if a.noLoops {
		_ = a.hooks.SaveSubs(list)
		return
	}
	go func() {
		_ = a.hooks.SaveSubs(list)
	}()
}

// RefreshSubscriptions batch-queries AniList GraphQL for live airing schedules of all subscribed shows.
func (a *App) RefreshSubscriptions(notifyDrops bool) {
	list := a.subscriptions.Peek()
	if len(list) == 0 {
		return
	}
	ids := make([]int, 0, len(list))
	for _, sub := range list {
		if id := miruro.ParseAnilistID(sub.AnilistID); id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || a.noLoops {
		return
	}
	a.refreshingSubs.Set(true)
	go func() {
		byID, err := a.al.FetchByIDs(a.baseCtx, ids)
		a.post(func() {
			a.refreshingSubs.Set(false)
			if err != nil {
				return
			}
			now := time.Now()
			cur := append([]subs.Subscription(nil), a.subscriptions.Peek()...)
			hist := a.historyEntries.Peek()
			changed := false
			var newlyDropped []string

			for i := range cur {
				alID := miruro.ParseAnilistID(cur[i].AnilistID)
				if alID <= 0 {
					continue
				}
				info, ok := byID[alID]
				if !ok {
					continue
				}
				updated, dropped := subs.MergeAiring(cur[i], info, now)
				if updated != cur[i] {
					cur[i] = updated
					changed = true
				}
				a.requestImage(updated.CoverURL, posterCacheDim)
				if notifyDrops && (dropped || (updated.LatestAiredEp > updated.LastNotifiedEp && updated.LastNotifiedEp > 0)) {
					var hPtr *history.Entry
					if h, found := history.FindByShow(hist, updated.ID, updated.AnilistID); found {
						hPtr = &h
					}
					if subs.UnwatchedNewEpisodes(updated, hPtr, now) > 0 {
						newlyDropped = append(newlyDropped, fmt.Sprintf("%s Ep %d", updated.Title, updated.LatestAiredEp))
						cur[i].LastNotifiedEp = updated.LatestAiredEp
						changed = true
					}
				}
			}

			if changed {
				a.subscriptions.Set(cur)
				a.saveSubsAsync()
			}
			if len(newlyDropped) == 1 {
				a.toast("New episode ready: " + newlyDropped[0])
			} else if len(newlyDropped) > 1 {
				a.toast(fmt.Sprintf("%d subscribed shows have new episodes!", len(newlyDropped)))
			}
		})
	}()
}

// TotalNewSubscribedEpisodes returns the total count of subscribed shows with unwatched newly aired episodes.
func (a *App) TotalNewSubscribedEpisodes() int {
	list := a.subscriptions.Get()
	hist := a.historyEntries.Get()
	now := time.Unix(a.clockTick.Get(), 0)
	count := 0
	for _, sub := range list {
		var hPtr *history.Entry
		if h, ok := history.FindByShow(hist, sub.ID, sub.AnilistID); ok {
			hPtr = &h
		}
		if subs.UnwatchedNewEpisodes(sub, hPtr, now) > 0 {
			count++
		}
	}
	return count
}

// NewEpisodeSubs returns subscribed shows that currently have unwatched newly aired episodes.
func (a *App) NewEpisodeSubs() []subs.Subscription {
	list := a.subscriptions.Get()
	hist := a.historyEntries.Get()
	now := time.Unix(a.clockTick.Get(), 0)
	var out []subs.Subscription
	for _, sub := range list {
		var hPtr *history.Entry
		if h, ok := history.FindByShow(hist, sub.ID, sub.AnilistID); ok {
			hPtr = &h
		}
		if subs.UnwatchedNewEpisodes(sub, hPtr, now) > 0 {
			out = append(out, sub)
		}
	}
	return out
}

// --- History Management ---

func (a *App) DismissContinueWatching(showID, title string) {
	next := history.DismissFromContinueWatching(a.historyEntries.Peek(), showID)
	a.historyEntries.Set(next)
	a.saveHistoryAsync()
	if title != "" {
		a.toast("Removed " + truncateText(title, 34) + " from Continue Watching")
	}
}

func (a *App) RemoveHistoryItem(showID string) {
	next := history.Remove(a.historyEntries.Peek(), showID)
	a.historyEntries.Set(next)
	a.saveHistoryAsync()
}

func (a *App) RequestClearHistory() {
	if len(a.historyEntries.Peek()) == 0 {
		return
	}
	a.confirmClearHistory.Set(true)
}

func (a *App) ClearAllHistory() {
	a.historyEntries.Set(nil)
	a.saveHistoryAsync()
	a.toast("Watch history cleared")
}

// --- Image Prefetching ---

func (a *App) requestImage(url string, maxDim int) {
	if url == "" || a.noLoops {
		return
	}
	if bmp := a.imgCache.Get(url, maxDim); bmp != nil {
		k := imgcache.Key(url, maxDim)
		if a.images.Peek()[k] == nil {
			a.putImageSignal(k, bmp)
		}
		return
	}
	go func() {
		bmp, ok, err := a.imgCache.LoadOrFetch(a.baseCtx, url, maxDim, a.imgFetch)
		if err != nil || !ok || bmp == nil {
			return
		}
		k := imgcache.Key(url, maxDim)
		a.post(func() {
			a.putImageSignal(k, bmp)
		})
	}()
}

func (a *App) putImageSignal(key string, bmp *ui.Bitmap) {
	prev := a.images.Peek()
	if prev[key] == bmp {
		return
	}
	next := make(map[string]*ui.Bitmap, len(prev)+1)
	for k, v := range prev {
		next[k] = v
	}
	next[key] = bmp
	a.images.Set(next)
}

func (a *App) imageFor(url string, maxDim int) *ui.Bitmap {
	if url == "" {
		return nil
	}
	return a.images.Get()[imgcache.Key(url, maxDim)]
}

func (a *App) prefetchItemImages(items []miruro.AnimeItem, limit int) {
	n := min(len(items), limit)
	for i := 0; i < n; i++ {
		a.requestImage(items[i].CoverURL, posterCacheDim)
	}
}

func (a *App) prefetchHistoryAndSubImages() {
	for i, h := range a.historyEntries.Peek() {
		if i >= 20 {
			break
		}
		a.requestImage(h.CoverURL, posterCacheDim)
		a.requestImage(h.BackdropURL, backdropCacheDim)
	}
	for i, sub := range a.subscriptions.Peek() {
		if i >= 24 {
			break
		}
		a.requestImage(sub.CoverURL, posterCacheDim)
	}
}

// --- Playback, Video Rendering & Miruro Fetching ---

func (a *App) setStageSize(w, h float32) {
	if w <= 100 || h <= 80 {
		return
	}
	a.stageMu.Lock()
	a.stageW = w
	a.stageH = h
	a.stageMu.Unlock()
}

func (a *App) setPipSize(w, h float32) {
	if w <= 100 || h <= 60 {
		return
	}
	a.stageMu.Lock()
	a.pipW = w
	a.pipH = h
	a.stageMu.Unlock()
}

func (a *App) setPipActive(v bool) {
	a.stageMu.Lock()
	a.pipActive = v
	a.stageMu.Unlock()
}

func (a *App) getStageSize() (float32, float32) {
	a.stageMu.Lock()
	defer a.stageMu.Unlock()
	if a.pipActive && a.pipW > 100 && a.pipH > 60 {
		// Render at least 640x360 so Retina/HiDPI PiP stays crisp.
		return max(a.pipW*2, 640), max(a.pipH*2, 360)
	}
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
			var cs cast.Status
			if a.cast != nil {
				cs = a.cast.Status()
			}
			a.post(func() {
				a.applyMpvStatus(st)
				a.applyCastStatus(cs)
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
		int64(st.Duration) != int64(prev.Duration) ||
		int64(st.BufferedEnd) != int64(prev.BufferedEnd) ||
		math.Abs(st.Speed-prev.Speed) > 0.01

	if changed {
		a.mpvStatus.Set(st)
		if st.Paused && !prev.Paused && a.page.Peek() == PageWatch {
			a.hudVisible.Set(true)
			a.cancelHUDTimer()
		} else if !st.Paused && prev.Paused && a.page.Peek() == PageWatch {
			a.resetHUDTimer()
		} else if st.HasFrame && !prev.HasFrame && !st.Paused && a.page.Peek() == PageWatch {
			a.resetHUDTimer()
		}
	}

	curAnime := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if curAnime != nil && epIdx >= 0 && epIdx < len(eps) && st.FileLoaded && st.TimePos > 0 {
		ep := eps[epIdx]
		if int64(st.TimePos) != int64(prev.TimePos) || int64(st.Duration) != int64(prev.Duration) {
			entries := append([]history.Entry(nil), a.historyEntries.Peek()...)
			wasDone := false
			if prevE, ok := history.Find(entries, curAnime.ID); ok {
				wasDone = prevE.IsSeriesCompleted()
			}
			if history.UpdateProgress(entries, curAnime.ID, ep, st.TimePos, st.Duration) {
				a.historyEntries.Set(entries)
				if curE, ok := history.Find(entries, curAnime.ID); ok && curE.IsSeriesCompleted() && !wasDone {
					a.lastSavedPos = st.TimePos
					a.saveHistoryAsync()
				}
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

	// Trigger Netflix-style 5s Auto-Play Next countdown when local episode reaches EOF.
	if st.EOF && !prev.EOF && !a.isCasting() && a.autoNext.Peek() && a.page.Peek() == PageWatch {
		if epIdx >= 0 && epIdx+1 < len(eps) {
			a.startAutoNextCountdown()
		}
	} else if !st.EOF && a.autoNextSec.Peek() > 0 {
		a.cancelAutoNext()
	}
}

// FlushLiveProgress writes the current episode playback position to disk synchronously.
func (a *App) FlushLiveProgress() {
	cur := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	entries := a.historyEntries.Peek()
	pos := a.activeTimePos()
	dur := a.activeDuration()
	if cur != nil && epIdx >= 0 && epIdx < len(eps) && pos > 0 {
		history.UpdateProgress(entries, cur.ID, eps[epIdx], pos, dur)
		a.lastSavedPos = pos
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
		AnilistID:   item.AnilistID,
		Title:       item.Title,
		Format:      item.Format,
		Year:        item.Year,
		Score:       item.Score,
		EpCount:     epCount,
		CoverURL:    item.CoverURL,
		BackdropURL: item.BackdropURL,
		Episode:     ep,
		PositionSec: posSec,
		DurationSec: durSec,
		Mode:        a.mode.Peek().String(),
		UpdatedAt:   time.Now().Unix(),
	}
	next := history.Upsert(a.historyEntries.Peek(), entry)
	a.historyEntries.Set(next)
	a.saveHistoryAsync()
}

// --- Search & Playback Actions ---

func (a *App) SubmitSearch() {
	if a.contentKind.Peek() == KindManga {
		a.SubmitMangaSearch()
		return
	}
	q := strings.TrimSpace(a.searchQuery.Peek())
	if q == "" {
		return
	}
	a.detailOpen.Set(false)
	a.page.Set(PageSearch)
	a.loadingSearch.Set(true)
	a.errorText.Set("")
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
			for _, it := range items {
				a.rememberIDMapping(it.AnilistID, it.ID)
			}
			a.results.Set(items)
			if len(items) == 0 {
				a.errorText.Set("No anime results found.")
				a.statusText.Set("No results")
				return
			}
			a.errorText.Set("")
			a.statusText.Set(fmt.Sprintf("Found %d anime", len(items)))
			a.prefetchItemImages(items, 24)
		})
	}()
}

func (a *App) ClearSearch() {
	a.searchQuery.Set("")
	a.results.Set(nil)
	a.mangaResults.Set(nil)
	a.errorText.Set("")
	a.mangaError.Set("")
	if a.page.Peek() == PageSearch {
		a.Navigate(a.lastBrowsePage)
	}
}

func (a *App) SetMode(next PlayMode) {
	if next == a.mode.Peek() {
		return
	}
	a.mode.Set(next)
	if a.page.Peek() != PageWatch {
		return
	}
	item := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if item != nil && epIdx >= 0 && epIdx < len(eps) {
		ep := eps[epIdx]
		keepPos := a.activeTimePos()
		a.loadingStream.Set(true)
		a.errorText.Set("")
		a.statusText.Set(fmt.Sprintf("Loading Ep %s (%s)...", ep, next.String()))
		a.recordHistoryPlay(ep, keepPos, a.activeDuration())
		a.fetchMedia(item.ID, ep, next, keepPos)
	}
}

// ResumeHistory jumps straight into Watch Mode at the saved episode and timestamp.
func (a *App) ResumeHistory(h history.Entry) {
	item := h.ToAnimeItem()
	a.detailOpen.Set(false)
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
	a.loadingEpisodes.Set(true)
	a.loadingStream.Set(true)
	a.errorText.Set("")
	a.statusText.Set(fmt.Sprintf("Resuming %s Ep %s...", h.Title, h.Episode))
	a.page.Set(PageWatch)

	a.updateWindowTitle()
	a.fetchEpisodes(h.ID)
}

func (a *App) SelectEpisode(idx int) {
	a.cancelAutoNext()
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
	idx := a.selectedEp.Peek()
	if idx <= 0 {
		return
	}
	if a.isCasting() && a.castStatus.Peek().QueueLen > 1 && a.cast.QueuePrev() == nil {
		return
	}
	a.SelectEpisode(idx - 1)
}

func (a *App) NextEpisode() {
	idx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if idx < 0 || idx+1 >= len(eps) {
		return
	}
	if a.isCasting() && a.castStatus.Peek().QueueLen > 1 && a.cast.QueueNext() == nil {
		return
	}
	a.SelectEpisode(idx + 1)
}

// ToggleAutoNext toggles automatic next-episode playback for both local playback and Chromecast queues.
func (a *App) ToggleAutoNext() {
	next := !a.autoNext.Peek()
	a.autoNext.Set(next)
	if !next {
		a.cancelAutoNext()
	}
}

func (a *App) startAutoNextCountdown() {
	a.cancelAutoNext()
	a.autoNextSec.Set(5)
	a.scheduleAutoNextTick(5)
}

func (a *App) scheduleAutoNextTick(rem int) {
	if a.uiCtx == nil {
		return
	}
	a.autoNextCancel = a.uiCtx.After(time.Second, func() {
		if a.autoNextSec.Peek() == 0 || !a.autoNext.Peek() || a.page.Peek() != PageWatch {
			a.autoNextSec.Set(0)
			return
		}
		next := rem - 1
		if next <= 0 {
			a.autoNextSec.Set(0)
			a.autoNextCancel = nil
			a.NextEpisode()
			return
		}
		a.autoNextSec.Set(next)
		a.scheduleAutoNextTick(next)
	})
}

func (a *App) cancelAutoNext() {
	if a.autoNextCancel != nil {
		a.autoNextCancel()
		a.autoNextCancel = nil
	}
	if a.autoNextSec.Peek() != 0 {
		a.autoNextSec.Set(0)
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
	keepPos := a.activeTimePos()
	a.statusText.Set(fmt.Sprintf("Switching to %s (%s)...", st.Label, st.Server))
	a.playStream(st, keepPos)
}

func (a *App) NextServer() {
	cands := a.candidates.Peek()
	if len(cands) == 0 {
		return
	}
	keepPos := a.activeTimePos()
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
	keepPos := a.activeTimePos()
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
	if a.isCasting() {
		wasPlaying := a.castStatus.Peek().PlayerState == "PLAYING"
		_ = a.cast.TogglePause()
		a.castStatus.Set(a.cast.Status())
		if wasPlaying {
			a.showPlayerOSD("pause", "Paused")
		} else {
			a.showPlayerOSD("play", "Playing")
		}
		a.BumpHUD()
		return
	}
	st := a.mpvStatus.Peek()
	if st.HasFrame || st.FileLoaded {
		a.mpv.TogglePause()
		if st.Paused {
			a.showPlayerOSD("play", "Playing")
		} else {
			a.showPlayerOSD("pause", "Paused")
		}
		a.BumpHUD()
	}
}

func (a *App) SeekRel(delta float64) {
	if a.isCasting() {
		if a.castStatus.Peek().Duration > 0 {
			_ = a.cast.SeekRel(delta)
			a.castStatus.Set(a.cast.Status())
			a.showSeekOSD(delta)
		}
		return
	}
	if a.mpvStatus.Peek().Duration > 0 {
		a.mpv.SeekRel(delta)
		a.showSeekOSD(delta)
	}
}

func (a *App) showSeekOSD(delta float64) {
	if delta < 0 {
		a.showPlayerOSD("back", fmt.Sprintf("-%.0fs", -delta))
	} else {
		a.showPlayerOSD("fwd", fmt.Sprintf("+%.0fs", delta))
	}
}

func (a *App) SeekToRatio(ratio float32) {
	r := max(float32(0), min(ratio, 1))
	if a.isCasting() {
		dur := a.castStatus.Peek().Duration
		if dur <= 0 {
			return
		}
		_ = a.cast.Seek(dur * float64(r))
		a.castStatus.Set(a.cast.Status())
		return
	}
	dur := a.mpvStatus.Peek().Duration
	if dur <= 0 {
		return
	}
	a.mpv.SeekAbs(dur * float64(r))
}

// SeekToPercent jumps to a percentage (0..100) of the video (YouTube 0-9 shortcuts).
func (a *App) SeekToPercent(pct int) {
	dur := a.activeDuration()
	if dur <= 0 {
		return
	}
	r := float32(pct) / 100.0
	a.SeekToRatio(r)
	a.showPlayerOSD("text", FormatTime(dur*float64(r)))
	a.BumpHUD()
}

// SetVolume sets absolute playback volume (0-100 for Cast, 0-100 for YouTube slider / up to 130 via keys).
func (a *App) SetVolume(val float64) {
	maxV := 100.0
	if !a.isCasting() {
		maxV = 130.0
	}
	next := max(0.0, min(val, maxV))
	a.volume.Set(next)
	if a.isCasting() {
		_ = a.cast.SetVolume(next)
		a.castStatus.Set(a.cast.Status())
		return
	}
	a.mpv.SetVolume(next)
}

func (a *App) AdjustVolume(delta float64) {
	if a.isCasting() {
		next := max(0.0, min(a.volume.Peek()+delta, 100.0))
		a.volume.Set(next)
		_ = a.cast.SetVolume(next)
		a.castStatus.Set(a.cast.Status())
		a.showPlayerOSD("vol", fmt.Sprintf("%.0f%%", next))
		return
	}
	next := max(0.0, min(a.volume.Peek()+delta, 130.0))
	a.volume.Set(next)
	a.mpv.SetVolume(next)
	a.showPlayerOSD("vol", fmt.Sprintf("%.0f%%", next))
}

// SetPlaybackSpeed sets playback speed multiplier (0.25x to 2.0x).
func (a *App) SetPlaybackSpeed(speed float64) {
	if speed < 0.25 {
		speed = 0.25
	}
	if speed > 2.0 {
		speed = 2.0
	}
	// Round to nearest 0.25 for clean display.
	speed = math.Round(speed*4) / 4
	a.playbackSpeed.Set(speed)
	if !a.isCasting() {
		a.mpv.SetSpeed(speed)
	}
	a.showPlayerOSD("speed", formatSpeedLabel(speed))
}

// StepPlaybackSpeed adjusts playback speed by dir * 0.25x (YouTube Shift+, / Shift+.).
func (a *App) StepPlaybackSpeed(dir int) {
	cur := a.playbackSpeed.Peek()
	if cur <= 0 {
		cur = 1.0
	}
	a.SetPlaybackSpeed(cur + float64(dir)*0.25)
}

// FrameStep steps one frame forward or backward when paused (YouTube , / . shortcuts).
func (a *App) FrameStep(delta int) {
	if a.isCasting() || delta == 0 {
		return
	}
	st := a.mpvStatus.Peek()
	if !st.HasFrame && !st.FileLoaded {
		return
	}
	a.mpv.FrameStep(delta)
	if delta > 0 {
		a.showPlayerOSD("fwd", "+1 frame")
	} else {
		a.showPlayerOSD("back", "-1 frame")
	}
}

func formatSpeedLabel(speed float64) string {
	if math.Abs(speed-1.0) < 0.01 {
		return "Normal"
	}
	if math.Abs(speed-math.Round(speed)) < 0.01 {
		return fmt.Sprintf("%.0fx", speed)
	}
	if math.Abs(speed*10-math.Round(speed*10)) < 0.01 {
		return fmt.Sprintf("%.1fx", speed)
	}
	return fmt.Sprintf("%.2fx", speed)
}

func (a *App) ToggleMute() {
	if a.isCasting() {
		wasMuted := a.castStatus.Peek().Muted
		_ = a.cast.ToggleMute()
		a.castStatus.Set(a.cast.Status())
		if wasMuted {
			a.showPlayerOSD("vol", fmt.Sprintf("%.0f%%", a.volume.Peek()))
		} else {
			a.showPlayerOSD("mute", "Muted")
		}
		return
	}
	wasMuted := a.mpvStatus.Peek().Muted
	a.mpv.ToggleMute()
	if wasMuted {
		a.showPlayerOSD("vol", fmt.Sprintf("%.0f%%", a.volume.Peek()))
	} else {
		a.showPlayerOSD("mute", "Muted")
	}
}

func (a *App) ToggleSub() {
	if a.isCasting() {
		wasOn := a.castStatus.Peek().SubActive
		_ = a.cast.ToggleSub()
		a.castStatus.Set(a.cast.Status())
		if wasOn {
			a.showPlayerOSD("cc", "CC Off")
		} else {
			a.showPlayerOSD("cc", "CC On")
		}
		return
	}
	wasOn := a.mpvStatus.Peek().SubVisible
	a.mpv.ToggleSub()
	if wasOn {
		a.showPlayerOSD("cc", "CC Off")
	} else {
		a.showPlayerOSD("cc", "CC On")
	}
}

// TogglePlayerSettings opens or closes the YouTube-style Settings popover.
func (a *App) TogglePlayerSettings() {
	next := !a.playerSettingsOpen.Peek()
	if next {
		a.playerSettingsMenu.Set("main")
		a.hudVisible.Set(true)
		a.cancelHUDTimer()
	} else {
		a.resetHUDTimer()
	}
	a.playerSettingsOpen.Set(next)
}

func (a *App) showPlayerOSD(kind, text string) {
	a.osdKind.Set(kind)
	a.osdText.Set(text)
	a.osdVisible.Set(true)
	if a.osdCancel != nil {
		a.osdCancel()
		a.osdCancel = nil
	}
	if a.uiCtx == nil {
		return
	}
	a.osdCancel = a.uiCtx.After(750*time.Millisecond, func() {
		a.osdVisible.Set(false)
		a.osdCancel = nil
	})
}

func (a *App) ToggleDrawer() {
	a.drawerOpen.Set(!a.drawerOpen.Peek())
}

// EnterPiP opens the floating always-on-top Picture-in-Picture mini-player window.
func (a *App) EnterPiP() {
	if a.pipOpen.Peek() {
		return
	}
	if a.isCasting() {
		a.toast("Picture-in-Picture is only available for local playback")
		return
	}
	if a.currentAnime.Peek() == nil && !a.mpvStatus.Peek().HasFrame {
		return
	}
	if a.fullscreen.Peek() {
		a.ExitFullscreen()
	}
	a.playerSettingsOpen.Set(false)
	a.drawerOpen.Set(false)
	a.pipHovered.Set(false)
	a.setPipActive(true)
	a.pipOpen.Set(true)
	a.hudVisible.Set(true)
	a.cancelHUDTimer()
	if a.hooks.OpenPiP != nil {
		a.hooks.OpenPiP(a.PiPView)
	}
}

// ExitPiP closes the floating Picture-in-Picture window. If returnToWatch is true,
// the main window returns to Watch Mode and focuses; otherwise playback pauses if not in Watch Mode.
func (a *App) ExitPiP(returnToWatch bool) {
	if !a.pipOpen.Peek() {
		return
	}
	a.setPipActive(false)
	a.pipOpen.Set(false)
	a.pipHovered.Set(false)
	a.pipSeeking = false
	if a.hooks.ClosePiP != nil {
		a.hooks.ClosePiP()
	}
	if returnToWatch {
		a.detailOpen.Set(false)
		a.page.Set(PageWatch)
		a.hudVisible.Set(true)
		a.resetHUDTimer()
		a.updateWindowTitle()
		if a.hooks.FocusMain != nil {
			a.hooks.FocusMain()
		}
		return
	}
	a.FlushLiveProgress()
	if a.page.Peek() != PageWatch {
		st := a.mpvStatus.Peek()
		if st.HasFrame && !st.Paused {
			a.mpv.SetPause(true)
		}
	}
}

// TogglePiP toggles floating Picture-in-Picture mode.
func (a *App) TogglePiP() {
	if a.pipOpen.Peek() {
		a.ExitPiP(true)
		return
	}
	a.EnterPiP()
}

// OnPiPWindowClosed handles the OS closing the PiP window externally.
func (a *App) OnPiPWindowClosed() {
	a.post(func() {
		if !a.pipOpen.Peek() {
			return
		}
		a.setPipActive(false)
		a.pipOpen.Set(false)
		a.pipHovered.Set(false)
		a.pipSeeking = false
		a.FlushLiveProgress()
		if a.page.Peek() != PageWatch {
			st := a.mpvStatus.Peek()
			if st.HasFrame && !st.Paused {
				a.mpv.SetPause(true)
			}
		}
	})
}

func (a *App) ToggleFullscreen() {
	if a.page.Peek() != PageWatch && a.page.Peek() != PageRead {
		return
	}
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
		a.drawerOpen.Set(false)
		if a.stageEl.Valid() {
			a.stageEl.Focus()
		}
		a.resetHUDTimer()
	} else {
		a.cancelHUDTimer()
	}
}

func (a *App) shouldKeepHUDVisible() bool {
	if a.seeking || a.volDragging || a.controlsHovered || a.playerSettingsOpen.Peek() || a.pipOpen.Peek() {
		return true
	}
	if a.isCasting() {
		return true
	}
	st := a.mpvStatus.Peek()
	if !st.HasFrame || st.Paused || st.EOF {
		return true
	}
	return false
}

func (a *App) BumpHUD() {
	if a.page.Peek() != PageWatch {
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
	if a.uiCtx == nil || a.page.Peek() != PageWatch {
		return
	}
	a.hudCancel = a.uiCtx.After(3*time.Second, func() {
		if a.page.Peek() == PageWatch && !a.shouldKeepHUDVisible() {
			a.hudVisible.Set(false)
		}
	})
}

func (a *App) Quit() {
	a.FlushLiveProgress()
	a.mpv.Stop()
	if a.hooks.Quit != nil {
		a.hooks.Quit()
	}
}

// CheckForUpdates opens the MyGo Sparkle-style auto-updater check window.
func (a *App) CheckForUpdates() {
	if a.hooks.CheckUpdates != nil {
		a.hooks.CheckUpdates()
	}
}

// ToggleAppMenu opens or closes the top-right hamburger menu, refreshing live cache size on open.
func (a *App) ToggleAppMenu() {
	next := !a.menuOpen.Peek()
	if next {
		a.refreshCacheUsageLabel()
	}
	a.menuOpen.Set(next)
}

func (a *App) refreshCacheUsageLabel() {
	if a.imgCache == nil {
		a.cacheUsageText.Set("")
		return
	}
	files, bytes := a.imgCache.DiskUsage()
	if files == 0 && bytes == 0 {
		a.cacheUsageText.Set("Empty")
		return
	}
	a.cacheUsageText.Set(formatBytes(bytes))
}

// ClearImageCache wipes both in-memory and on-disk image caches and notifies the user.
func (a *App) ClearImageCache() {
	a.menuOpen.Set(false)
	var removed int
	var freed int64
	if a.imgCache != nil {
		removed, freed = a.imgCache.Clear()
	}
	a.images.Set(map[string]*ui.Bitmap{})
	a.cacheUsageText.Set("Empty")
	if removed > 0 {
		a.toast(fmt.Sprintf("Cleared %s (%d cached images)", formatBytes(freed), removed))
	} else {
		a.toast("Image cache cleared")
	}
	// Re-fetch currently visible library thumbnails cleanly in background.
	if !a.noLoops {
		if a.contentKind.Peek() == KindManga {
			a.prefetchMangaHistoryAndSubImages()
			a.prefetchMangaCovers(a.mangaPopular.Peek(), 12)
			a.prefetchMangaCovers(a.mangaRecent.Peek(), 12)
		} else {
			a.prefetchHistoryAndSubImages()
			a.prefetchItemImages(a.trendingItems.Peek(), 12)
			a.prefetchItemImages(a.airingItems.Peek(), 12)
		}
	}
}

// RefreshAllFeeds refreshes the current Anime or Manga home catalog and subscriptions.
func (a *App) RefreshAllFeeds() {
	a.menuOpen.Set(false)
	if a.contentKind.Peek() == KindManga {
		a.LoadMangaHome()
		a.RefreshMangaSubscriptions(true)
		a.toast("Refreshing Manga library & chapters...")
		return
	}
	a.LoadHomeFeed()
	a.RefreshSubscriptions(true)
	a.toast("Refreshing Anime library & schedules...")
}

func cmdKey(key string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + key
	}
	return "Ctrl+" + key
}

func formatBytes(b int64) string {
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", float64(b)/(1024*1024*1024))
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.0f KB", float64(b)/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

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
				a.loadingStream.Set(false)
				a.errorText.Set(fmt.Sprintf("Could not load episodes (HTTP %d).", code))
				a.statusText.Set("Episode fetch failed")
				return
			}
			html := string(body)
			eps := miruro.ParseEpisodes(html)
			a.episodes.Set(eps)
			if len(eps) == 0 {
				a.loadingStream.Set(false)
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

			a.loadingStream.Set(false)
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
			Label:   cand.Quality,
			Server:  cand.Server,
			URL:     cand.URL,
			Referer: cand.Referer,
			Origin:  cand.Origin,
			IsHLS:   false,
			SubURL:  cand.SubURL,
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
	if a.isCasting() {
		a.mpv.SetPause(true)
		title, subtitle, coverURL := a.castMediaMeta()
		a.castLoadStream(st, title, subtitle, coverURL, startSec)
		return
	}
	a.playLocalStream(st, startSec)
}

func (a *App) playLocalStream(st miruro.PlayableStream, startSec float64) {
	if err := a.mpv.LoadStream(st, startSec); err != nil {
		a.errorText.Set(fmt.Sprintf("Failed to load stream: %v", err))
		return
	}
	if spd := a.playbackSpeed.Peek(); spd > 0 && math.Abs(spd-1.0) > 0.01 {
		a.mpv.SetSpeed(spd)
	}
}

func (a *App) updateWindowTitle() {
	if a.hooks.SetTitle != nil {
		a.hooks.SetTitle(a.mediaWindowTitle())
	}
}

func (a *App) mediaWindowTitle() string {
	if a.page.Peek() == PageRead {
		cur := a.currentManga.Peek()
		chs := a.mangaChapters.Peek()
		idx := a.selectedChapter.Peek()
		if cur != nil && idx >= 0 && idx < len(chs) {
			return fmt.Sprintf("%s — Chapter %s", cur.Title, chs[idx].Chapter)
		}
		if cur != nil {
			return cur.Title
		}
	}
	if a.page.Peek() == PageWatch {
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
	}
	return "Anime Watcher"
}

func (a *App) playerBadge() string {
	if cs := a.castStatus.Get(); cs.Connected {
		switch cs.PlayerState {
		case "PLAYING":
			return "Casting"
		case "PAUSED":
			return "Cast Paused"
		case "BUFFERING":
			return "Cast Buffering..."
		default:
			if cs.IdleReason == "FINISHED" {
				return "Finished"
			}
			return "Cast Ready"
		}
	}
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

// SortedUpcomingSubs returns subscribed shows with an upcoming airing timestamp sorted soonest-first.
func (a *App) SortedUpcomingSubs() []subs.Subscription {
	list := a.subscriptions.Get()
	now := time.Unix(a.clockTick.Get(), 0).Unix()
	var out []subs.Subscription
	for _, sub := range list {
		if sub.NextAiringAt > now {
			out = append(out, sub)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NextAiringAt < out[j].NextAiringAt
	})
	return out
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

func statusDisplay(status string) string {
	switch status {
	case "RELEASING":
		return "Airing"
	case "FINISHED":
		return "Completed"
	case "NOT_YET_RELEASED":
		return "Upcoming"
	default:
		return status
	}
}
