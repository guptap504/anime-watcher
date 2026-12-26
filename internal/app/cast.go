package app

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"aniwatch-mygo/internal/cast"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
)

func (a *App) isCasting() bool {
	return a.castStatus.Peek().Connected
}

func (a *App) isCastingReactive() bool {
	return a.castStatus.Get().Connected
}

// OpenCastPicker opens the Chromecast device picker dialog and starts LAN discovery.
func (a *App) OpenCastPicker() {
	a.castError.Set("")
	a.castDialogOpen.Set(true)
	a.DiscoverCastDevices()
}

// CloseCastPicker dismisses the Chromecast picker dialog.
func (a *App) CloseCastPicker() {
	a.castDialogOpen.Set(false)
}

// DiscoverCastDevices scans the local network for Chromecast / Google TV devices.
func (a *App) DiscoverCastDevices() {
	if a.cast == nil {
		return
	}
	a.castDiscovering.Set(true)
	a.castError.Set("")

	if a.noLoops {
		devs, err := a.cast.Discover(a.baseCtx)
		a.castDiscovering.Set(false)
		if err != nil {
			a.castError.Set(err.Error())
			return
		}
		a.castDevices.Set(devs)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.baseCtx, 2800*time.Millisecond)
		defer cancel()
		devs, err := a.cast.Discover(ctx)
		a.post(func() {
			a.castDiscovering.Set(false)
			if err != nil {
				a.castError.Set(fmt.Sprintf("Discovery failed: %v", err))
				return
			}
			a.castDevices.Set(devs)
		})
	}()
}

// ConnectCastManual connects to a Chromecast by manual IP (or host:port) entry.
func (a *App) ConnectCastManual() {
	raw := strings.TrimSpace(a.castManualAddr.Peek())
	dev, err := cast.DeviceFromAddress(raw)
	if err != nil {
		a.castError.Set("Enter a valid Chromecast IP address (e.g. 192.168.1.50)")
		return
	}
	a.ConnectCastDevice(dev)
}

// ConnectCastDevice connects to dev, pauses local libmpv, and immediately casts the active stream/queue.
func (a *App) ConnectCastDevice(dev cast.Device) {
	if a.cast == nil {
		return
	}
	a.castConnecting.Set(true)
	a.castError.Set("")
	a.cancelAutoNext()

	vars := a.variants.Peek()
	av := a.activeVariant.Peek()
	var activeStream *miruro.PlayableStream
	if av >= 0 && av < len(vars) {
		st := vars[av]
		activeStream = &st
	}
	startSec := a.activeTimePos()
	title, subtitle, coverURL := a.castMediaMeta()

	finishConnect := func(err error) {
		a.castConnecting.Set(false)
		if err != nil {
			a.castError.Set(err.Error())
			return
		}
		a.mpv.SetPause(true)
		a.castStatus.Set(a.cast.Status())
		a.castDialogOpen.Set(false)
		a.toast("Connected to " + dev.DisplayName())

		if activeStream != nil {
			a.castLoadStream(*activeStream, title, subtitle, coverURL, startSec)
		}
	}

	if a.noLoops {
		finishConnect(a.cast.Connect(a.baseCtx, dev))
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.baseCtx, 12*time.Second)
		defer cancel()
		err := a.cast.Connect(ctx, dev)
		a.post(func() {
			finishConnect(err)
		})
	}()
}

// DisconnectCast stops casting and smoothly hands playback position back to local libmpv.
func (a *App) DisconnectCast() {
	if a.cast == nil {
		return
	}
	prev := a.castStatus.Peek()
	resumePos := prev.CurrentTime
	devName := prev.Device.DisplayName()

	a.FlushLiveProgress()
	_ = a.cast.Disconnect()
	a.castStatus.Set(cast.Status{})
	if devName != "" {
		a.toast("Disconnected from " + devName)
	}

	if a.page.Peek() == PageWatch {
		vars := a.variants.Peek()
		av := a.activeVariant.Peek()
		if av >= 0 && av < len(vars) {
			st := a.mpvStatus.Peek()
			if st.FileLoaded {
				if resumePos > 1 {
					a.mpv.SeekAbs(resumePos)
				}
				a.mpv.SetPause(false)
			} else {
				a.playLocalStream(vars[av], resumePos)
			}
		}
	}
}

func (a *App) castLoadStream(st miruro.PlayableStream, title, subtitle, coverURL string, startSec float64) {
	if a.cast == nil {
		return
	}
	a.errorText.Set("")
	devName := a.castStatus.Peek().Device.DisplayName()
	a.statusText.Set(fmt.Sprintf("Casting %s (%s) to %s...", st.Label, st.Server, devName))

	curAnime := a.currentAnime.Peek()
	eps := a.episodes.Peek()
	epIdx := a.selectedEp.Peek()
	useQueue := a.autoNext.Peek() && curAnime != nil && len(eps) > 1 && epIdx >= 0 && epIdx < len(eps)

	var queueItems []cast.QueueItem
	var resolver cast.ResolveEpisodeFunc
	expectSubs := st.SubURL != "" || a.mode.Peek() == ModeSub

	if useQueue {
		showID := curAnime.ID
		playMode := a.mode.Peek()
		stCopy := st
		queueItems = make([]cast.QueueItem, len(eps))
		for i, ep := range eps {
			qi := cast.QueueItem{
				Episode:  ep,
				Title:    title,
				Subtitle: "Episode " + ep,
				CoverURL: coverURL,
			}
			if i == epIdx {
				qi.Stream = &stCopy
			}
			queueItems[i] = qi
		}
		resolver = func(ctx context.Context, ep string) (miruro.PlayableStream, error) {
			return a.resolveEpisodeStream(ctx, showID, ep, playMode)
		}
	}

	doLoad := func(ctx context.Context) error {
		if useQueue {
			return a.cast.LoadQueue(ctx, queueItems, epIdx, startSec, expectSubs, resolver)
		}
		return a.cast.Load(ctx, st, title, subtitle, coverURL, startSec)
	}

	if a.noLoops {
		if err := doLoad(a.baseCtx); err != nil {
			a.errorText.Set(fmt.Sprintf("Cast load failed: %v", err))
		} else {
			a.castStatus.Set(a.cast.Status())
		}
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.baseCtx, 15*time.Second)
		defer cancel()
		err := doLoad(ctx)
		a.post(func() {
			if err != nil {
				a.errorText.Set(fmt.Sprintf("Cast load failed: %v", err))
				return
			}
			a.castStatus.Set(a.cast.Status())
		})
	}()
}

// resolveEpisodeStream resolves a playable miruro stream for a single episode (used by Chromecast's lazy queue proxy).
func (a *App) resolveEpisodeStream(ctx context.Context, showID, ep string, mode PlayMode) (miruro.PlayableStream, error) {
	body, code, err := a.fetch(ctx, miruro.WatchURL(showID, ep), "", "")
	if err != nil || code < 200 || code >= 300 {
		return miruro.PlayableStream{}, fmt.Errorf("watch page HTTP %d: %v", code, err)
	}
	cands := miruro.ParseMediaTracks(string(body), mode.String())
	if len(cands) == 0 {
		return miruro.PlayableStream{}, fmt.Errorf("no %s streams for episode %s", mode.String(), ep)
	}

	for _, cand := range cands {
		if !cand.IsHLS {
			return miruro.PlayableStream{
				Label:   cand.Quality,
				Server:  cand.Server,
				URL:     cand.URL,
				Referer: cand.Referer,
				Origin:  cand.Origin,
				IsHLS:   false,
				SubURL:  cand.SubURL,
			}, nil
		}
		mBody, mCode, mErr := a.fetch(ctx, cand.URL, cand.Referer, cand.Origin)
		if mErr != nil || mCode < 200 || mCode >= 300 {
			continue
		}
		parsed := miruro.ParseM3u8(string(mBody), cand.URL)
		if len(parsed.Variants) > 0 {
			best := parsed.Variants[0]
			return miruro.PlayableStream{
				Label:    best.Label,
				Height:   best.Height,
				Server:   cand.Server,
				URL:      best.URL,
				Referer:  cand.Referer,
				Origin:   cand.Origin,
				IsHLS:    true,
				AudioURL: parsed.AudioURL,
				SubURL:   cand.SubURL,
			}, nil
		}
	}
	return miruro.PlayableStream{}, fmt.Errorf("all servers failed for episode %s", ep)
}

func (a *App) castMediaMeta() (title, subtitle, coverURL string) {
	cur := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if cur != nil {
		title = cur.Title
		coverURL = cur.CoverURL
	}
	if epIdx >= 0 && epIdx < len(eps) {
		subtitle = "Episode " + eps[epIdx]
	}
	if title == "" {
		title = "Anime Watcher"
	}
	return title, subtitle, coverURL
}

func (a *App) activeTimePos() float64 {
	if cs := a.castStatus.Peek(); cs.Connected {
		return cs.CurrentTime
	}
	st := a.mpvStatus.Peek()
	if st.FileLoaded {
		return st.TimePos
	}
	return 0
}

func (a *App) activeDuration() float64 {
	if cs := a.castStatus.Peek(); cs.Connected {
		return cs.Duration
	}
	return a.mpvStatus.Peek().Duration
}

func (a *App) applyCastStatus(cs cast.Status) {
	prev := a.castStatus.Peek()
	changed := cs.Connected != prev.Connected ||
		cs.PlayerState != prev.PlayerState ||
		cs.IdleReason != prev.IdleReason ||
		cs.Muted != prev.Muted ||
		cs.SubActive != prev.SubActive ||
		cs.HasSubTrack != prev.HasSubTrack ||
		cs.MediaSessionID != prev.MediaSessionID ||
		cs.CurrentEpisode != prev.CurrentEpisode ||
		cs.QueueLen != prev.QueueLen ||
		cs.LastError != prev.LastError ||
		int64(cs.CurrentTime) != int64(prev.CurrentTime) ||
		int64(cs.Duration) != int64(prev.Duration) ||
		int(cs.Volume) != int(prev.Volume)

	if changed {
		a.castStatus.Set(cs)
	}
	if !cs.Connected {
		return
	}
	if cs.LastError != "" && cs.LastError != prev.LastError {
		a.errorText.Set(cs.LastError)
	}
	if int(cs.Volume) != int(prev.Volume) && cs.Volume >= 0 {
		a.volume.Set(math.Round(cs.Volume))
	}

	// Sync active episode when Chromecast advances the queue (auto-next or TV/phone remote Next/Prev).
	eps := a.episodes.Peek()
	if cs.CurrentEpisode != "" && len(eps) > 0 {
		epIdx := a.selectedEp.Peek()
		curEp := ""
		if epIdx >= 0 && epIdx < len(eps) {
			curEp = eps[epIdx]
		}
		if cs.CurrentEpisode != curEp {
			for i, ep := range eps {
				if ep == cs.CurrentEpisode {
					a.selectedEp.Set(i)
					a.recordHistoryPlay(ep, cs.CurrentTime, cs.Duration)
					a.updateWindowTitle()
					a.statusText.Set(fmt.Sprintf("Casting Episode %s to %s", ep, cs.Device.DisplayName()))
					a.toast("Now casting Episode " + ep)
					break
				}
			}
		}
	}

	// Keep watch history updated while casting to the TV.
	curAnime := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	if curAnime != nil && epIdx >= 0 && epIdx < len(eps) && cs.CurrentTime > 0 {
		ep := eps[epIdx]
		if int64(cs.CurrentTime) != int64(prev.CurrentTime) || int64(cs.Duration) != int64(prev.Duration) {
			entries := append([]history.Entry(nil), a.historyEntries.Peek()...)
			wasDone := false
			if prevE, ok := history.Find(entries, curAnime.ID); ok {
				wasDone = prevE.IsSeriesCompleted()
			}
			if history.UpdateProgress(entries, curAnime.ID, ep, cs.CurrentTime, cs.Duration) {
				a.historyEntries.Set(entries)
				if curE, ok := history.Find(entries, curAnime.ID); ok && curE.IsSeriesCompleted() && !wasDone {
					a.lastSavedPos = cs.CurrentTime
					a.saveHistoryAsync()
				}
			}
		}
		diff := math.Abs(cs.CurrentTime - a.lastSavedPos)
		justPaused := cs.PlayerState == "PAUSED" && prev.PlayerState != "PAUSED"
		if diff >= 5.0 || justPaused {
			a.lastSavedPos = cs.CurrentTime
			a.saveHistoryAsync()
		}
	}
}
