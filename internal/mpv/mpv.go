package mpv

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"aniwatch-mygo/internal/miruro"
)

// Status mirrors the live playback telemetry read from libmpv.
type Status struct {
	TimePos    float64
	Duration   float64
	Volume     float64
	Paused     bool
	Buffering  bool
	EOF        bool
	Muted      bool
	SubVisible bool
	VideoW     int
	VideoH     int
	HasFrame   bool
	Ready      bool
	LastError  int
	CoreIdle   bool
	FileLoaded bool
}

// Backend abstracts the embedded mpv engine for headless UI testing.
type Backend interface {
	Init() error
	Shutdown()
	SetOnFrame(fn func())
	LoadStream(st miruro.PlayableStream, startSec float64) error
	Stop()
	TogglePause()
	SetPause(paused bool)
	SeekAbs(seconds float64)
	SeekRel(delta float64)
	SetVolume(vol float64)
	ToggleMute()
	ToggleSub()
	PollStatus() Status
	RenderFrame(dst []byte, w, h int) bool
}

// libmpv C ABI constants (mpv/client.h & mpv/render.h).
const (
	mpvFormatNone      int32 = 0
	mpvFormatString    int32 = 1
	mpvFormatOSDString int32 = 2
	mpvFormatFlag      int32 = 3
	mpvFormatInt64     int32 = 4
	mpvFormatDouble    int32 = 5

	mpvEventNone            int32 = 0
	mpvEventShutdown        int32 = 1
	mpvEventEndFile         int32 = 7
	mpvEventFileLoaded      int32 = 8
	mpvEventPlaybackRestart int32 = 21

	mpvEndFileReasonEOF   int32 = 0
	mpvEndFileReasonError int32 = 4

	mpvRenderParamInvalid   int32 = 0
	mpvRenderParamAPIType   int32 = 1
	mpvRenderParamSWSize    int32 = 17
	mpvRenderParamSWFormat  int32 = 18
	mpvRenderParamSWStride  int32 = 19
	mpvRenderParamSWPointer int32 = 20

	mpvRenderUpdateFrame uint64 = 1 << 0

	lcNumericDarwin int32 = 4
)

type mpvEvent struct {
	EventID       int32
	Error         int32
	ReplyUserdata uint64
	Data          unsafe.Pointer
}

type mpvEventEndFileData struct {
	Reason int32
	Error  int32
}

type mpvRenderParam struct {
	Type int32
	_    uint32
	Data unsafe.Pointer
}

type libmpvAPI struct {
	create                         func() uintptr
	initialize                     func(ctx uintptr) int32
	terminateDestroy               func(ctx uintptr)
	setOptionString                func(ctx uintptr, name, data *byte) int32
	setProperty                    func(ctx uintptr, name *byte, format int32, data unsafe.Pointer) int32
	setPropertyString              func(ctx uintptr, name, data *byte) int32
	getProperty                    func(ctx uintptr, name *byte, format int32, data unsafe.Pointer) int32
	command                        func(ctx uintptr, args **byte) int32
	waitEvent                      func(ctx uintptr, timeout float64) *mpvEvent
	renderContextCreate            func(res *uintptr, mpv uintptr, params *mpvRenderParam) int32
	renderContextSetUpdateCallback func(ctx uintptr, cb uintptr, cbCtx unsafe.Pointer)
	renderContextUpdate            func(ctx uintptr) uint64
	renderContextRender            func(ctx uintptr, params *mpvRenderParam) int32
	renderContextFree              func(ctx uintptr)
}

var (
	libOnce     sync.Once
	libErr      error
	api         libmpvAPI
	renderCbPtr uintptr
	activeCli   atomic.Pointer[Client]
)

func setLocaleNumericC() {
	if runtime.GOOS != "darwin" {
		return
	}
	sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return
	}
	var fn func(category int32, locale *byte) uintptr
	purego.RegisterLibFunc(&fn, sysLib, "setlocale")
	cLoc := cstr("C")
	fn(lcNumericDarwin, &cLoc[0])
	runtime.KeepAlive(cLoc)
}

func loadLibmpv() error {
	libOnce.Do(func() {
		setLocaleNumericC()
		candidates := []string{
			os.Getenv("ANIWATCH_LIBMPV"),
			"/opt/homebrew/lib/libmpv.2.dylib",
			"/usr/local/lib/libmpv.2.dylib",
			"/Applications/IINA.app/Contents/Frameworks/libmpv.2.dylib",
			"libmpv.2.dylib",
		}
		var handle uintptr
		var lastErr error
		for _, p := range candidates {
			if p == "" {
				continue
			}
			h, err := purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if err == nil {
				handle = h
				break
			}
			lastErr = err
		}
		if handle == 0 {
			if lastErr != nil {
				libErr = fmt.Errorf("failed to load libmpv.2.dylib: %w", lastErr)
			} else {
				libErr = errors.New("failed to load libmpv.2.dylib")
			}
			return
		}

		purego.RegisterLibFunc(&api.create, handle, "mpv_create")
		purego.RegisterLibFunc(&api.initialize, handle, "mpv_initialize")
		purego.RegisterLibFunc(&api.terminateDestroy, handle, "mpv_terminate_destroy")
		purego.RegisterLibFunc(&api.setOptionString, handle, "mpv_set_option_string")
		purego.RegisterLibFunc(&api.setProperty, handle, "mpv_set_property")
		purego.RegisterLibFunc(&api.setPropertyString, handle, "mpv_set_property_string")
		purego.RegisterLibFunc(&api.getProperty, handle, "mpv_get_property")
		purego.RegisterLibFunc(&api.command, handle, "mpv_command")
		purego.RegisterLibFunc(&api.waitEvent, handle, "mpv_wait_event")
		purego.RegisterLibFunc(&api.renderContextCreate, handle, "mpv_render_context_create")
		purego.RegisterLibFunc(&api.renderContextSetUpdateCallback, handle, "mpv_render_context_set_update_callback")
		purego.RegisterLibFunc(&api.renderContextUpdate, handle, "mpv_render_context_update")
		purego.RegisterLibFunc(&api.renderContextRender, handle, "mpv_render_context_render")
		purego.RegisterLibFunc(&api.renderContextFree, handle, "mpv_render_context_free")

		// Allocate the purego callback once per process (purego callbacks are never freed).
		renderCbPtr = purego.NewCallback(func(_ uintptr) uintptr {
			if c := activeCli.Load(); c != nil {
				c.markFrameDirty()
			}
			return 0
		})
	})
	return libErr
}

func cstr(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

// Client manages an embedded libmpv instance with software rendering (MPV_RENDER_API_TYPE_SW).
type Client struct {
	mu           sync.Mutex
	handle       uintptr
	rctx         uintptr
	frameDirty   atomic.Bool
	onFrame      atomic.Pointer[func()]
	lastW        int
	lastH        int
	hasFrame     bool
	lastError    int
	fileLoaded   bool
	eofEvent     bool
	pendingAudio string
	pendingSub   string
}

// NewClient constructs a new uninitialized libmpv client.
func NewClient() *Client {
	return &Client{}
}

// SetOnFrame registers an optional non-blocking notification invoked whenever libmpv has a new frame.
func (c *Client) SetOnFrame(fn func()) {
	if fn == nil {
		c.onFrame.Store(nil)
		return
	}
	c.onFrame.Store(&fn)
}

func (c *Client) markFrameDirty() {
	c.frameDirty.Store(true)
	if fp := c.onFrame.Load(); fp != nil && *fp != nil {
		(*fp)()
	}
}

func (c *Client) setOptionStringLocked(name, val string) int32 {
	nb := cstr(name)
	vb := cstr(val)
	rc := api.setOptionString(c.handle, &nb[0], &vb[0])
	runtime.KeepAlive(nb)
	runtime.KeepAlive(vb)
	return rc
}

func (c *Client) setPropertyStringLocked(name, val string) int32 {
	nb := cstr(name)
	vb := cstr(val)
	rc := api.setPropertyString(c.handle, &nb[0], &vb[0])
	runtime.KeepAlive(nb)
	runtime.KeepAlive(vb)
	return rc
}

func (c *Client) setPropertyFlagLocked(name string, flag bool) int32 {
	nb := cstr(name)
	var v int32
	if flag {
		v = 1
	}
	rc := api.setProperty(c.handle, &nb[0], mpvFormatFlag, unsafe.Pointer(&v))
	runtime.KeepAlive(nb)
	runtime.KeepAlive(&v)
	return rc
}

func (c *Client) setPropertyDoubleLocked(name string, val float64) int32 {
	nb := cstr(name)
	v := val
	rc := api.setProperty(c.handle, &nb[0], mpvFormatDouble, unsafe.Pointer(&v))
	runtime.KeepAlive(nb)
	runtime.KeepAlive(&v)
	return rc
}

func (c *Client) getPropertyDoubleLocked(name string) (float64, bool) {
	nb := cstr(name)
	var v float64
	rc := api.getProperty(c.handle, &nb[0], mpvFormatDouble, unsafe.Pointer(&v))
	runtime.KeepAlive(nb)
	return v, rc >= 0
}

func (c *Client) getPropertyFlagLocked(name string) (bool, bool) {
	nb := cstr(name)
	var v int32
	rc := api.getProperty(c.handle, &nb[0], mpvFormatFlag, unsafe.Pointer(&v))
	runtime.KeepAlive(nb)
	return v != 0, rc >= 0
}

func (c *Client) getPropertyInt64Locked(name string) (int64, bool) {
	nb := cstr(name)
	var v int64
	rc := api.getProperty(c.handle, &nb[0], mpvFormatInt64, unsafe.Pointer(&v))
	runtime.KeepAlive(nb)
	return v, rc >= 0
}

func (c *Client) commandLocked(args ...string) int32 {
	bufs := make([][]byte, len(args))
	ptrs := make([]*byte, len(args)+1)
	for i, a := range args {
		bufs[i] = cstr(a)
		ptrs[i] = &bufs[i][0]
	}
	rc := api.command(c.handle, &ptrs[0])
	runtime.KeepAlive(bufs)
	runtime.KeepAlive(ptrs)
	return rc
}

// Init dynamically loads libmpv and creates the MPV_RENDER_API_TYPE_SW render context.
func (c *Client) Init() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle != 0 && c.rctx != 0 {
		return nil
	}
	if err := loadLibmpv(); err != nil {
		return err
	}
	setLocaleNumericC()

	h := api.create()
	if h == 0 {
		return errors.New("mpv_create failed")
	}
	c.handle = h

	opts := [][2]string{
		{"vo", "libmpv"},
		{"hwdec", "auto-copy"},
		{"keep-open", "yes"},
		{"ytdl", "no"},
		{"audio-display", "no"},
		{"sub-auto", "no"},
		{"sub-font-size", "46"},
		{"network-timeout", "15"},
		{"cache", "yes"},
		{"demuxer-max-bytes", "64MiB"},
		{"demuxer-max-back-bytes", "32MiB"},
		{"user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"},
	}
	for _, kv := range opts {
		c.setOptionStringLocked(kv[0], kv[1])
	}

	if rc := api.initialize(c.handle); rc < 0 {
		api.terminateDestroy(c.handle)
		c.handle = 0
		return fmt.Errorf("mpv_initialize failed (code %d)", rc)
	}

	swAPI := cstr("sw")
	params := [2]mpvRenderParam{
		{Type: mpvRenderParamAPIType, Data: unsafe.Pointer(&swAPI[0])},
		{Type: mpvRenderParamInvalid, Data: nil},
	}
	var rctx uintptr
	rc := api.renderContextCreate(&rctx, c.handle, &params[0])
	runtime.KeepAlive(swAPI)
	runtime.KeepAlive(params)
	if rc < 0 || rctx == 0 {
		api.terminateDestroy(c.handle)
		c.handle = 0
		return fmt.Errorf("mpv_render_context_create failed (code %d)", rc)
	}

	c.rctx = rctx
	activeCli.Store(c)
	api.renderContextSetUpdateCallback(c.rctx, renderCbPtr, nil)
	c.frameDirty.Store(false)
	c.hasFrame = false
	c.lastError = 0
	c.fileLoaded = false
	c.eofEvent = false
	return nil
}

// Shutdown cleanly tears down the render context and libmpv handle.
func (c *Client) Shutdown() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if activeCli.Load() == c {
		activeCli.Store(nil)
	}
	if c.rctx != 0 {
		api.renderContextSetUpdateCallback(c.rctx, 0, nil)
		api.renderContextFree(c.rctx)
		c.rctx = 0
	}
	if c.handle != 0 {
		api.terminateDestroy(c.handle)
		c.handle = 0
	}
	c.hasFrame = false
	c.fileLoaded = false
}

// LoadStream configures HTTP headers, HLS demuxer, resume position, and loads the video stream.
func (c *Client) LoadStream(st miruro.PlayableStream, startSec float64) error {
	c.mu.Lock()
	if c.handle == 0 || c.rctx == 0 {
		c.mu.Unlock()
		if err := c.Init(); err != nil {
			return err
		}
		c.mu.Lock()
	}
	defer c.mu.Unlock()

	c.setPropertyStringLocked("referrer", st.Referer)
	if st.Origin != "" {
		c.setPropertyStringLocked("http-header-fields", "Origin: "+st.Origin)
	} else {
		c.setPropertyStringLocked("http-header-fields", "")
	}

	if st.IsHLS && st.SubURL == "" {
		c.setPropertyStringLocked("demuxer-lavf-format", "hls")
	} else {
		c.setPropertyStringLocked("demuxer-lavf-format", "")
	}

	c.pendingAudio = st.AudioURL
	c.pendingSub = st.SubURL
	c.lastError = 0
	c.fileLoaded = false
	c.eofEvent = false

	if startSec >= 3.0 {
		c.setPropertyStringLocked("start", fmt.Sprintf("%.3f", startSec))
	} else {
		c.setPropertyStringLocked("start", "none")
	}

	c.setPropertyFlagLocked("pause", false)
	rc := c.commandLocked("loadfile", st.URL, "replace")
	if rc < 0 {
		return fmt.Errorf("mpv loadfile failed (code %d)", rc)
	}
	return nil
}

// Stop stops playback and clears pending tracks.
func (c *Client) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.commandLocked("stop")
	c.hasFrame = false
	c.fileLoaded = false
	c.pendingAudio = ""
	c.pendingSub = ""
}

// TogglePause toggles pause state.
func (c *Client) TogglePause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.commandLocked("cycle", "pause")
}

// SetPause explicitly sets pause state.
func (c *Client) SetPause(paused bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.setPropertyFlagLocked("pause", paused)
}

// SeekAbs seeks to an absolute timestamp in seconds.
func (c *Client) SeekAbs(seconds float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	if seconds < 0 {
		seconds = 0
	}
	c.commandLocked("seek", fmt.Sprintf("%.3f", seconds), "absolute")
}

// SeekRel seeks relative to current playback position by delta seconds.
func (c *Client) SeekRel(delta float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.commandLocked("seek", fmt.Sprintf("%.3f", delta), "relative")
}

// SetVolume sets mpv volume in [0, 130].
func (c *Client) SetVolume(vol float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	if vol < 0 {
		vol = 0
	}
	if vol > 130 {
		vol = 130
	}
	c.setPropertyDoubleLocked("volume", vol)
}

// ToggleMute toggles audio mute.
func (c *Client) ToggleMute() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.commandLocked("cycle", "mute")
}

// ToggleSub toggles subtitle visibility.
func (c *Client) ToggleSub() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handle == 0 {
		return
	}
	c.commandLocked("cycle", "sub-visibility")
}

// PollStatus drains pending libmpv events (attaching pending audio/sub tracks on file load)
// and reads current playback telemetry.
func (c *Client) PollStatus() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := Status{
		Volume:     100.0,
		SubVisible: true,
		Ready:      c.handle != 0 && c.rctx != 0,
		HasFrame:   c.hasFrame,
		LastError:  c.lastError,
		FileLoaded: c.fileLoaded,
	}
	if c.handle == 0 {
		return st
	}

	for {
		ev := api.waitEvent(c.handle, 0.0)
		if ev == nil || ev.EventID == mpvEventNone {
			break
		}
		switch ev.EventID {
		case mpvEventFileLoaded:
			c.fileLoaded = true
			c.eofEvent = false
			c.setPropertyStringLocked("start", "none")
			if c.pendingAudio != "" {
				c.commandLocked("audio-add", c.pendingAudio, "select")
				c.pendingAudio = ""
			}
			if c.pendingSub != "" {
				c.commandLocked("sub-add", c.pendingSub, "select")
				c.pendingSub = ""
			}
		case mpvEventEndFile:
			if ev.Data != nil {
				ef := (*mpvEventEndFileData)(ev.Data)
				if ef.Reason == mpvEndFileReasonError && ef.Error < 0 {
					c.lastError = int(ef.Error)
				} else if ef.Reason == mpvEndFileReasonEOF {
					c.eofEvent = true
				}
			}
		}
	}

	if v, ok := c.getPropertyDoubleLocked("time-pos"); ok {
		st.TimePos = v
	}
	if v, ok := c.getPropertyDoubleLocked("duration"); ok {
		st.Duration = v
	}
	if v, ok := c.getPropertyDoubleLocked("volume"); ok {
		st.Volume = v
	}
	if v, ok := c.getPropertyFlagLocked("pause"); ok {
		st.Paused = v
	}
	if v, ok := c.getPropertyFlagLocked("paused-for-cache"); ok {
		st.Buffering = v
	}
	if v, ok := c.getPropertyFlagLocked("eof-reached"); ok {
		st.EOF = v || c.eofEvent
	}
	if v, ok := c.getPropertyFlagLocked("mute"); ok {
		st.Muted = v
	}
	if v, ok := c.getPropertyFlagLocked("sub-visibility"); ok {
		st.SubVisible = v
	}
	if v, ok := c.getPropertyFlagLocked("core-idle"); ok {
		st.CoreIdle = v
	}
	if v, ok := c.getPropertyInt64Locked("dwidth"); ok {
		st.VideoW = int(v)
	}
	if v, ok := c.getPropertyInt64Locked("dheight"); ok {
		st.VideoH = int(v)
	}

	st.HasFrame = c.hasFrame
	st.LastError = c.lastError
	st.FileLoaded = c.fileLoaded
	return st
}

// RenderFrame renders the latest video frame into dst as premultiplied opaque RGBA (4*w*h bytes).
// Returns true if a new frame was written into dst.
func (c *Client) RenderFrame(dst []byte, w, h int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rctx == 0 || w <= 0 || h <= 0 {
		return false
	}
	need := w * h * 4
	if len(dst) < need {
		return false
	}

	dirty := c.frameDirty.Swap(false)
	resized := w != c.lastW || h != c.lastH
	if !dirty && !(resized && c.hasFrame) {
		return false
	}

	flags := api.renderContextUpdate(c.rctx)
	if (flags&mpvRenderUpdateFrame) == 0 && !(resized && c.hasFrame) {
		return false
	}

	size := [2]int32{int32(w), int32(h)}
	fmtStr := cstr("rgba")
	stride := uintptr(w) * 4
	params := [5]mpvRenderParam{
		{Type: mpvRenderParamSWSize, Data: unsafe.Pointer(&size[0])},
		{Type: mpvRenderParamSWFormat, Data: unsafe.Pointer(&fmtStr[0])},
		{Type: mpvRenderParamSWStride, Data: unsafe.Pointer(&stride)},
		{Type: mpvRenderParamSWPointer, Data: unsafe.Pointer(&dst[0])},
		{Type: mpvRenderParamInvalid, Data: nil},
	}
	rc := api.renderContextRender(c.rctx, &params[0])
	runtime.KeepAlive(size)
	runtime.KeepAlive(fmtStr)
	runtime.KeepAlive(stride)
	runtime.KeepAlive(params)
	runtime.KeepAlive(dst)
	if rc < 0 {
		return false
	}

	// Ensure alpha channel is 0xFF so opaque video frames composite cleanly as premultiplied RGBA.
	pxCount := w * h
	px32 := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), pxCount)
	for i := range px32 {
		px32[i] |= 0xFF000000
	}

	c.lastW = w
	c.lastH = h
	c.hasFrame = true
	return true
}

// FitVideoSize computes letterboxed (w, h) inside (stageW, stageH) for video aspect (vw, vh).
func FitVideoSize(stageW, stageH float32, vw, vh int) (float32, float32) {
	sw := max(stageW, 160)
	sh := max(stageH, 90)
	aspect := float32(16.0 / 9.0)
	if vw > 0 && vh > 0 {
		aspect = float32(vw) / float32(vh)
	}
	boxAspect := sw / sh
	if boxAspect > aspect {
		fh := sh
		return fh * aspect, fh
	}
	fw := sw
	return fw, fw / aspect
}

// ComputeRenderDims chooses even software-render dimensions capped at 1280x720 for smooth CPU blits.
func ComputeRenderDims(stageW, stageH float32, vw, vh int) (int, int) {
	fw, fh := FitVideoSize(stageW, stageH, vw, vh)
	const maxW, maxH float32 = 1280, 720
	scaleW := float32(1)
	if fw > maxW {
		scaleW = maxW / fw
	}
	scaleH := float32(1)
	if fh > maxH {
		scaleH = maxH / fh
	}
	s := min(scaleW, scaleH)
	rw := int(fw * s)
	rh := int(fh * s)
	if rw < 160 {
		rw = 160
	} else {
		rw = (rw / 2) * 2
	}
	if rh < 90 {
		rh = 90
	} else {
		rh = (rh / 2) * 2
	}
	return rw, rh
}

// FindIINACLI locates an executable IINA CLI binary if installed on macOS.
func FindIINACLI() string {
	paths := []string{
		"/Applications/IINA.app/Contents/MacOS/iina-cli",
		"/opt/homebrew/bin/iina",
		"/usr/local/bin/iina",
	}
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// HasIINA reports whether IINA CLI handoff is available.
func HasIINA() bool {
	return FindIINACLI() != ""
}

func escapeColons(s string) string {
	return strings.ReplaceAll(s, ":", `\:`)
}

// BuildIINAArgs builds CLI flags for launching a stream in IINA with headers, tracks, and resume time.
func BuildIINAArgs(st miruro.PlayableStream, title string, startSec float64) []string {
	args := []string{
		"--no-stdin",
		"--mpv-resume-playback=no",
	}
	if st.Referer != "" {
		args = append(args, "--mpv-referrer="+st.Referer)
	}
	if st.Origin != "" {
		args = append(args, "--mpv-http-header-fields=Origin: "+st.Origin)
	}
	if st.IsHLS && st.SubURL == "" {
		args = append(args, "--mpv-demuxer-lavf-format=hls")
	}
	if st.AudioURL != "" {
		args = append(args, "--mpv-audio-files="+escapeColons(st.AudioURL))
	}
	if st.SubURL != "" {
		args = append(args, "--mpv-sub-files="+escapeColons(st.SubURL))
	}
	if title != "" {
		args = append(args, "--mpv-force-media-title="+title)
	}
	if startSec >= 3.0 {
		args = append(args, fmt.Sprintf("--mpv-start=%.3f", startSec))
	}
	args = append(args, st.URL)
	return args
}

// OpenInIINA launches the stream in IINA without blocking the caller.
func OpenInIINA(st miruro.PlayableStream, title string, startSec float64) error {
	bin := FindIINACLI()
	if bin == "" {
		return errors.New("iina-cli not found")
	}
	cmd := exec.Command(bin, BuildIINAArgs(st, title, startSec)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
