package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	DefaultPiPW = 480
	DefaultPiPH = 270
	PiPMinW     = 280
	PiPMaxW     = 1120
)

// PiPResizeEdge identifies which border or corner of the floating PiP window is being dragged.
type PiPResizeEdge int

const (
	PiPEdgeNone PiPResizeEdge = iota
	PiPEdgeN
	PiPEdgeS
	PiPEdgeE
	PiPEdgeW
	PiPEdgeNW
	PiPEdgeNE
	PiPEdgeSW
	PiPEdgeSE
)

func pipHeightForWidth(w int) int {
	return int(math.Round(float64(w) * 9.0 / 16.0))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ComputePiPResizeBounds computes new 16:9 screen bounds for a PiP window given initial bounds,
// screen-space pointer delta (dx, dy), and the dragged edge/corner.
func ComputePiPResizeBounds(sx, sy, sw, sh, dx, dy int, edge PiPResizeEdge) (x, y, w, h int) {
	dhAsW := func(d int) int {
		return int(math.Round(float64(d) * 16.0 / 9.0))
	}
	pickDelta := func(dw, dh int) int {
		d2 := dhAsW(dh)
		if absInt(dw) >= absInt(d2) {
			return dw
		}
		return d2
	}

	nw := sw
	switch edge {
	case PiPEdgeE:
		nw = sw + dx
	case PiPEdgeW:
		nw = sw - dx
	case PiPEdgeS:
		nw = sw + dhAsW(dy)
	case PiPEdgeN:
		nw = sw - dhAsW(dy)
	case PiPEdgeSE:
		nw = sw + pickDelta(dx, dy)
	case PiPEdgeNW:
		nw = sw + pickDelta(-dx, -dy)
	case PiPEdgeNE:
		nw = sw + pickDelta(dx, -dy)
	case PiPEdgeSW:
		nw = sw + pickDelta(-dx, dy)
	}

	if nw < PiPMinW {
		nw = PiPMinW
	}
	if nw > PiPMaxW {
		nw = PiPMaxW
	}
	nh := pipHeightForWidth(nw)

	nx := sx
	if edge == PiPEdgeW || edge == PiPEdgeNW || edge == PiPEdgeSW {
		nx = sx + sw - nw
	}
	ny := sy
	if edge == PiPEdgeN || edge == PiPEdgeNW || edge == PiPEdgeNE {
		ny = sy + sh - nh
	}
	return nx, ny, nw, nh
}

func (a *App) startPiPResize(edge PiPResizeEdge) {
	if a.hooks.GetPiPBounds == nil || a.hooks.CursorScreenPos == nil {
		return
	}
	x, y, w, h := a.hooks.GetPiPBounds()
	cx, cy := a.hooks.CursorScreenPos()
	a.pipResizing = true
	a.pipResizeEdge = edge
	a.pipResizeStartBox = [4]int{x, y, w, h}
	a.pipResizeStartCur = [2]int{cx, cy}
}

func (a *App) updatePiPResize() {
	if !a.pipResizing || a.hooks.CursorScreenPos == nil || a.hooks.SetPiPBounds == nil {
		return
	}
	cx, cy := a.hooks.CursorScreenPos()
	dx := cx - a.pipResizeStartCur[0]
	dy := cy - a.pipResizeStartCur[1]
	b := a.pipResizeStartBox
	nx, ny, nw, nh := ComputePiPResizeBounds(b[0], b[1], b[2], b[3], dx, dy, a.pipResizeEdge)
	a.hooks.SetPiPBounds(nx, ny, nw, nh)
}

func (a *App) endPiPResize() {
	a.pipResizing = false
	a.pipResizeEdge = PiPEdgeNone
}

// StepPiPSize grows or shrinks the PiP window by deltaW pixels (16:9), anchoring the bottom-right corner.
func (a *App) StepPiPSize(deltaW int) {
	if a.hooks.GetPiPBounds == nil || a.hooks.SetPiPBounds == nil {
		return
	}
	sx, sy, sw, sh := a.hooks.GetPiPBounds()
	nx, ny, nw, nh := ComputePiPResizeBounds(sx, sy, sw, sh, -deltaW, 0, PiPEdgeNW)
	a.hooks.SetPiPBounds(nx, ny, nw, nh)
}

// PiPView builds the declarative UI for the floating Picture-in-Picture window.
func (a *App) PiPView() {
	ui.Current().SetTheme(CustomDarkTheme())

	// PiP window keyboard shortcuts
	ui.Shortcut(0, ui.KeySpace, func() { a.TogglePause() })
	ui.Shortcut(0, ui.KeyK, func() { a.TogglePause() })
	ui.Shortcut(0, ui.KeyLeft, func() { a.SeekRel(-5) })
	ui.Shortcut(0, ui.KeyRight, func() { a.SeekRel(5) })
	ui.Shortcut(0, ui.KeyJ, func() { a.SeekRel(-10) })
	ui.Shortcut(0, ui.KeyL, func() { a.SeekRel(10) })
	ui.Shortcut(0, ui.KeyUp, func() { a.AdjustVolume(5) })
	ui.Shortcut(0, ui.KeyDown, func() { a.AdjustVolume(-5) })
	ui.Shortcut(0, ui.KeyM, func() { a.ToggleMute() })
	ui.Shortcut(0, ui.KeyC, func() { a.ToggleSub() })
	ui.Shortcut(0, ui.KeyS, func() { a.ToggleSub() })
	ui.Shortcut(0, ui.KeyI, func() { a.ExitPiP(true) })
	ui.Shortcut(0, ui.KeyEscape, func() { a.ExitPiP(true) })
	ui.Shortcut(ui.Shift, ui.KeyN, func() { a.NextEpisode() })
	ui.Shortcut(ui.Shift, ui.KeyP, func() { a.PrevEpisode() })
	ui.Shortcut(0, ui.KeyEqual, func() { a.StepPiPSize(80) })
	ui.Shortcut(0, ui.KeyMinus, func() { a.StepPiPSize(-80) })

	showControls := func() bool {
		return a.pipHovered.Get() || a.mpvStatus.Get().Paused || !a.mpvStatus.Get().HasFrame
	}

	root := ui.Box().
		Label("Picture-in-Picture window").
		Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Position(s.Relative), s.Background(colStageBg), s.Overflow(s.Clip),
		).
		OnHover(func(in bool) { a.pipHovered.Set(in) })

	rootSize := root.Size()
	ui.Effect(func() {
		sz := rootSize.Get()
		a.setPipSize(sz.Width, sz.Height)
	})

	root.Children(func() {
		// Full-bleed draggable video canvas (drag anywhere on video to move PiP; double-click returns to main window)
		ui.Column().
			DragWindow().
			OnWindowDoubleClick(func() { a.ExitPiP(true) }).
			Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(colStageBg),
			).
			Children(func() {
				ui.Show(func() bool { return a.mpvStatus.Get().HasFrame },
					func() {
						ui.Image(a.videoBmp).
							Fit(ui.Contain).
							Style(s.Width(s.Fill), s.Height(s.Fill))
					},
					func() {
						ui.Text(func() string {
							if a.loadingStream.Get() {
								return "Loading..."
							}
							return "Buffering..."
						}).Style(stMuted)
					},
				)
			})

		// Hover / Paused overlay controls
		overlayStyle := s.Of(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.ZIndex(10),
			s.Opacity(func() float32 {
				if showControls() {
					return 1
				}
				return 0
			}),
		)
		hideOverlay := func() bool { return !showControls() }

		// Top scrim: compact title + Return to Player + Close
		ui.Row().
			DragWindow().
			OnWindowDoubleClick(func() { a.ExitPiP(true) }).
			IgnoreInput(hideOverlay).
			Style(
				overlayStyle, s.Top(0),
				ui.GradientFill(ytTopScrimGrad),
				s.Padding(10, 14, 18, 14), s.Align(s.Center), s.Gap(6),
			).
			Children(func() {
				ui.Text(func() string {
					cur := a.currentAnime.Get()
					epIdx := a.selectedEp.Get()
					eps := a.episodes.Get()
					if cur != nil && epIdx >= 0 && epIdx < len(eps) {
						return fmt.Sprintf("%s · Ep %s", cur.Title, eps[epIdx])
					}
					if cur != nil {
						return cur.Title
					}
					return "Anime Watcher"
				}).Style(
					s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colWhite),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.85)),
				)

				a.pipMiniBtn("Return to Player", "Back to main player (i)", ytIconPiPExit, func() {
					a.ExitPiP(true)
				})
				a.pipMiniBtn("Close Picture-in-Picture", "Close PiP", ytIconClose, func() {
					a.ExitPiP(false)
				})
			})

		// Center translucent circular transport controls (-10s · Play/Pause · +10s)
		ui.Row().
			DragWindow().
			OnWindowDoubleClick(func() { a.ExitPiP(true) }).
			IgnoreInput(hideOverlay).
			Style(
				s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.ZIndex(9),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(16),
				s.Opacity(func() float32 {
					if showControls() {
						return 1
					}
					return 0
				}),
			).
			Children(func() {
				ui.ButtonBase().
					Label("Rewind 10s").
					Tooltip("Rewind 10s (j)").
					Style(
						s.Width(36), s.Height(36), s.Radius(999),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.RGBA(0, 0, 0, 0.55)), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.RGBA(0, 0, 0, 0.78))),
					).
					OnClick(func() { a.SeekRel(-10) }).
					Children(func() {
						ui.Icon(ytIconRewind).Style(s.Width(17), s.Height(17), s.TextColor(colWhite))
					})

				ui.ButtonBase().
					Label("PiP Play or Pause").
					Tooltip(func() string {
						st := a.mpvStatus.Get()
						if st.HasFrame && !st.Paused {
							return "Pause (Space)"
						}
						return "Play (Space)"
					}).
					Style(
						s.Width(48), s.Height(48), s.Radius(999),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.RGBA(0, 0, 0, 0.65)), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.RGBA(0, 0, 0, 0.85))),
					).
					OnClick(func() { a.TogglePause() }).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							st := a.mpvStatus.Get()
							if st.HasFrame && !st.Paused {
								return ytIconPause
							}
							return ytIconPlay
						}).Style(s.Width(24), s.Height(24), s.TextColor(colWhite))
					})

				ui.ButtonBase().
					Label("Forward 10s").
					Tooltip("Forward 10s (l)").
					Style(
						s.Width(36), s.Height(36), s.Radius(999),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.RGBA(0, 0, 0, 0.55)), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.RGBA(0, 0, 0, 0.78))),
					).
					OnClick(func() { a.SeekRel(10) }).
					Children(func() {
						ui.Icon(ytIconForward).Style(s.Width(17), s.Height(17), s.TextColor(colWhite))
					})
			})

		// Bottom scrim: compact YouTube red scrubber + time + Mute / CC / Next Episode
		ui.Column().
			IgnoreInput(hideOverlay).
			Style(
				overlayStyle, s.Bottom(0),
				ui.GradientFill(ytBottomScrimGrad),
				s.Padding(16, 12, 10, 12), s.Gap(4),
			).
			Children(func() {
				a.viewPiPSeekBar()
				a.viewPiPBottomRow()
			})

		// Interactive 4-edge & 4-corner 16:9 resize handles (works smoothly on macOS, Windows & Linux)
		a.viewPiPResizeHandles()
	})
}

func (a *App) viewPiPResizeHandles() {
	handle := func(label string, edge PiPResizeEdge, cur s.CursorShape, attrs ...s.Attr) {
		el := ui.Box().
			Label(label).
			Style(append([]s.Attr{
				s.Position(s.Absolute), s.Cursor(cur), s.Background(s.Transparent),
			}, attrs...)...)
		el.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				a.startPiPResize(edge)
			case ui.PointerMove:
				if a.pipResizing && ev.Button == 0 {
					a.updatePiPResize()
				}
			case ui.PointerRelease, ui.PointerCancel:
				a.endPiPResize()
			}
		})
	}

	// 4 edges (6px thick along the perimeter, leaving room for corners)
	handle("Resize PiP top", PiPEdgeN, s.CursorResizeNS, s.Top(0), s.Left(12), s.Right(12), s.Height(6), s.ZIndex(20))
	handle("Resize PiP bottom", PiPEdgeS, s.CursorResizeNS, s.Bottom(0), s.Left(12), s.Right(12), s.Height(6), s.ZIndex(20))
	handle("Resize PiP left", PiPEdgeW, s.CursorResizeEW, s.Left(0), s.Top(12), s.Bottom(12), s.Width(6), s.ZIndex(20))
	handle("Resize PiP right", PiPEdgeE, s.CursorResizeEW, s.Right(0), s.Top(12), s.Bottom(12), s.Width(6), s.ZIndex(20))

	// 4 corners (12x12 grab zones)
	handle("Resize PiP top-left", PiPEdgeNW, s.CursorResizeNWSE, s.Top(0), s.Left(0), s.Width(12), s.Height(12), s.ZIndex(21))
	handle("Resize PiP top-right", PiPEdgeNE, s.CursorResizeNESW, s.Top(0), s.Right(0), s.Width(12), s.Height(12), s.ZIndex(21))
	handle("Resize PiP bottom-left", PiPEdgeSW, s.CursorResizeNESW, s.Bottom(0), s.Left(0), s.Width(12), s.Height(12), s.ZIndex(21))
	handle("Resize PiP bottom-right", PiPEdgeSE, s.CursorResizeNWSE, s.Bottom(0), s.Right(0), s.Width(12), s.Height(12), s.ZIndex(21))
}

func (a *App) pipMiniBtn(label, tip string, icon *ui.SVG, onClick func()) {
	ui.ButtonBase().
		Label(label).
		Tooltip(tip).
		Style(
			s.Width(28), s.Height(28), s.Radius(999), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.45)), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22))),
		).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(colWhite))
		})
}

func (a *App) viewPiPSeekBar() {
	var hitEl ui.Element
	hit := ui.Box().
		Label("PiP seek timeline").
		Style(
			s.Width(s.Fill), s.Height(14), s.Position(s.Relative),
			s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
		).
		Ref(&hitEl)

	hit.OnPointer(func(ev ui.PointerEvent) {
		w := hitEl.LayoutBounds().W
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.pipSeeking = true
			if w > 1 {
				a.SeekToRatio(ev.X / w)
			}
		case ui.PointerMove:
			if a.pipSeeking && ev.Button == 0 && w > 1 {
				a.SeekToRatio(ev.X / w)
			}
		case ui.PointerRelease, ui.PointerCancel:
			a.pipSeeking = false
		}
	})

	playedPct := func() float32 {
		st := a.mpvStatus.Get()
		if st.Duration <= 0 {
			return 0
		}
		return max(0, min(float32(st.TimePos/st.Duration*100), 100))
	}

	hit.Children(func() {
		ui.Box().
			Style(
				s.Width(s.Fill), s.Height(4), s.Radius(999),
				s.Background(s.RGBA(255, 255, 255, 0.26)), s.Overflow(s.Clip),
			).
			Children(func() {
				ui.Box().Style(
					s.Height(s.Fill), s.Radius(999), s.Background(colYTRed),
					s.Width(func() s.Length { return s.Percent(playedPct()) }),
				)
			})
		ui.Box().
			IgnoreInput(true).
			Style(
				s.Position(s.Absolute), s.Top(2),
				s.Width(10), s.Height(10), s.Radius(999),
				s.Background(colYTRed),
				s.Left(func() s.Length { return s.Percent(playedPct()) }),
				s.Margin(0, 0, 0, -5),
			)
	})
}

func (a *App) viewPiPBottomRow() {
	hasNext := func() bool {
		ei := a.selectedEp.Get()
		return ei >= 0 && ei+1 < len(a.episodes.Get())
	}
	isMuted := func() bool {
		return a.mpvStatus.Get().Muted || a.volume.Get() <= 0
	}
	isCCOn := func() bool {
		return a.mpvStatus.Get().SubVisible
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(func() string {
			st := a.mpvStatus.Get()
			return fmt.Sprintf("%s / %s", FormatTime(st.TimePos), FormatTime(st.Duration))
		}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colWhite), s.NoShrink(true))

		ui.Spacer()

		// Mute button
		ui.ButtonBase().
			Label("PiP Mute").
			Tooltip("Mute (m)").
			Style(
				s.Width(26), s.Height(26), s.Radius(6), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))),
			).
			OnClick(func() { a.ToggleMute() }).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if isMuted() {
						return ytIconVolMute
					}
					if a.volume.Get() <= 50 {
						return ytIconVolLow
					}
					return ytIconVolHigh
				}).Style(s.Width(16), s.Height(16), s.TextColor(colWhite))
			})

		// Subtitles toggle
		ui.ButtonBase().
			Label("PiP Subtitles").
			Tooltip("Subtitles (c)").
			Style(
				s.Width(26), s.Height(26), s.Radius(6), s.NoShrink(true),
				s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))),
			).
			OnClick(func() { a.ToggleSub() }).
			Children(func() {
				ui.Icon(ytIconCC).Style(s.Width(16), s.Height(16), s.TextColor(colWhite))
				ui.Show(isCCOn, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute), s.Bottom(2), s.Left(5),
							s.Width(16), s.Height(2), s.Radius(999),
							s.Background(colYTRed),
						)
				})
			})

		// Next episode
		ui.Show(hasNext, func() {
			ui.ButtonBase().
				Label("PiP Next Episode").
				Tooltip("Next episode (Shift+N)").
				Style(
					s.Width(26), s.Height(26), s.Radius(6), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))),
				).
				OnClick(func() { a.NextEpisode() }).
				Children(func() {
					ui.Icon(ytIconNext).Style(s.Width(16), s.Height(16), s.TextColor(colWhite))
				})
		})
	})
}
