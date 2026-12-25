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

// ConnectCastDevice connects to dev, pauses local libmpv, and immediately casts the active stream (if any).
func (a *App) ConnectCastDevice(dev cast.Device) {
	if a.cast == nil {
		return
	}
	a.castConnecting.Set(true)
	a.castError.Set("")

	// Capture active stream & position before switching to Cast.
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

	// If we're currently in Watch Mode with a loaded stream, hand back to local libmpv at the same position.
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
	a.statusText.Set(fmt.Sprintf("Casting %s (%s) to %s...", st.Label, st.Server, a.castStatus.Peek().Device.DisplayName()))

	if a.noLoops {
		if err := a.cast.Load(a.baseCtx, st, title, subtitle, coverURL, startSec); err != nil {
			a.errorText.Set(fmt.Sprintf("Cast load failed: %v", err))
		} else {
			a.castStatus.Set(a.cast.Status())
		}
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.baseCtx, 15*time.Second)
		defer cancel()
		err := a.cast.Load(ctx, st, title, subtitle, coverURL, startSec)
		a.post(func() {
			if err != nil {
				a.errorText.Set(fmt.Sprintf("Cast load failed: %v", err))
				return
			}
			a.castStatus.Set(a.cast.Status())
		})
	}()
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

	// Keep watch history updated while casting to the TV.
	curAnime := a.currentAnime.Peek()
	epIdx := a.selectedEp.Peek()
	eps := a.episodes.Peek()
	if curAnime != nil && epIdx >= 0 && epIdx < len(eps) && cs.CurrentTime > 0 {
		ep := eps[epIdx]
		if int64(cs.CurrentTime) != int64(prev.CurrentTime) || int64(cs.Duration) != int64(prev.Duration) {
			entries := append([]history.Entry(nil), a.historyEntries.Peek()...)
			if history.UpdateProgress(entries, curAnime.ID, ep, cs.CurrentTime, cs.Duration) {
				a.historyEntries.Set(entries)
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
