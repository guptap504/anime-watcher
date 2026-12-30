package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewWatchMode() {
	// Unified YouTube-style Theatre & Fullscreen layout:
	// Edge-to-edge video canvas with auto-hiding top/bottom gradient scrim overlays,
	// plus an optional slide-over Episodes drawer on the right.
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(colStageBg),
		).
		Children(func() {
			ui.Box().
				Style(
					s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
					s.Position(s.Relative), s.Overflow(s.Clip),
				).
				Children(func() {
					a.viewVideoStage()

					hudStyle := s.Of(
						s.Position(s.Absolute), s.Left(0), s.Right(0), s.ZIndex(10),
						s.Opacity(func() float32 {
							if a.hudVisible.Get() {
								return 1
							}
							return 0
						}),
					)
					hideInput := func() bool { return !a.hudVisible.Get() }

					// Top YouTube-style gradient overlay (Back + Title + Subscribe + Sub/Dub)
					ui.Box().
						Style(hudStyle, s.Top(0)).
						IgnoreInput(hideInput).
						OnHover(func(in bool) {
							a.controlsHovered = in
							if in {
								a.hudVisible.Set(true)
								a.cancelHUDTimer()
							} else {
								a.resetHUDTimer()
							}
						}).
						Children(func() {
							a.viewWatchTopbar()
						})

					// Center / Side visual OSD feedback pill (Play/Pause, ±5s/±10s, Volume, Speed, CC)
					a.viewPlayerOSD()

					// Auto-Play Next countdown card (sits cleanly above bottom YouTube controls)
					a.viewUpNextCard()

					// Bottom YouTube-style gradient scrim + red scrubber + icon controls
					ui.Box().
						Style(hudStyle, s.Bottom(0)).
						IgnoreInput(hideInput).
						OnHover(func(in bool) {
							a.controlsHovered = in
							if in {
								a.hudVisible.Set(true)
								a.cancelHUDTimer()
							} else {
								a.resetHUDTimer()
							}
						}).
						Children(func() {
							a.viewPlayerControls()
						})
				})

			// Optional Episodes playlist drawer on the right
			ui.Show(a.drawerOpen, func() {
				a.viewEpisodesDrawer()
			})
		})
}

func (a *App) viewWatchTopbar() {
	ui.Row().
		Style(
			s.Width(s.Fill), s.NoShrink(true),
			ui.GradientFill(ytTopScrimGrad),
			s.Padding(14, 18, 28, 16), s.Align(s.Center), s.Gap(10),
		).
		Children(func() {
			ui.ButtonBase().
				Label("Back to browse").
				Tooltip("Back").
				Style(
					s.Width(36), s.Height(36), s.Radius(999), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.RGBA(0, 0, 0, 0.35)), s.TextColor(colWhite),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.18))),
				).
				OnClick(func() { a.BackFromWatch() }).
				Children(func() {
					ui.Icon(ytIconBack).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
				})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(func() string {
					cur := a.currentAnime.Get()
					epIdx := a.selectedEp.Get()
					eps := a.episodes.Get()
					if cur != nil && epIdx >= 0 && epIdx < len(eps) {
						return truncateText(fmt.Sprintf("%s — Episode %s", cur.Title, eps[epIdx]), 72)
					}
					if cur != nil {
						return truncateText(cur.Title, 72)
					}
					return "Anime Watcher"
				}).Style(
					s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colWhite),
					ui.TextShadow(0, 1, 4, s.RGBA(0, 0, 0, 0.8)),
				)
			})

			// Live status pill (only shown when non-trivial: Buffering / Casting / Error / Resolving)
			ui.Show(func() bool {
				b := a.playerBadge()
				return b != "Playing" && b != "Paused" && b != "Idle"
			}, func() {
				ui.Row().
					Style(
						s.Radius(999), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
						s.Padding(4, 10), s.Align(s.Center), s.NoShrink(true),
						s.Background(func() s.Color {
							b := a.playerBadge()
							if b == "Casting" {
								return colGreenPill
							}
							if b == "mpv unavailable" {
								return colDangerPill
							}
							return s.RGBA(0, 0, 0, 0.55)
						}),
					).
					Children(func() {
						ui.Text(func() string { return a.playerBadge() }).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(colWhite))
					})
			})

			// Quick Subscribe toggle for current show
			ui.Show(func() bool { return a.currentAnime.Get() != nil }, func() {
				ui.Button(func() string {
					cur := a.currentAnime.Get()
					if cur != nil && a.IsSubscribed(cur.ID, cur.AnilistID) {
						return "✓ Subscribed"
					}
					return "+ Subscribe"
				}).
					Style(
						s.Padding(6, 12), s.Radius(999), s.FontSize(12), s.FontWeight(s.Semibold),
						s.NoShrink(true), s.Cursor(s.CursorPointer),
						s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(colWhite),
						s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.18)),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.24))),
						s.When(func() bool {
							cur := a.currentAnime.Get()
							return cur != nil && a.IsSubscribed(cur.ID, cur.AnilistID)
						}, s.Background(colGreenPill), s.BorderColor(colGreen), s.TextColor(colWhite)),
					).
					OnClick(func() {
						if cur := a.currentAnime.Peek(); cur != nil {
							a.ToggleSubscribe(*cur)
						}
						a.focusStage()
					})
			})

			// Sub / Dub switcher
			a.viewModeToggle()
		})
}

func (a *App) viewEpisodesDrawer() {
	ui.Column().
		Style(
			s.Width(DrawerW), s.Height(s.Fill), s.NoShrink(true),
			s.Background(colPanelBg),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(colBorder),
			s.Padding(14), s.Gap(12),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("Episodes (%d)", len(a.episodes.Get()))
				}).Style(stHeading)
				ui.Spacer()
				ui.Button("×").
					Label("Close episodes drawer").
					Style(stBtnGhost, s.Padding(4, 8)).
					OnClick(func() {
						a.drawerOpen.Set(false)
						a.focusStage()
					})
			})

			ui.Show(a.loadingEpisodes,
				func() { ui.Text("Loading episodes...").Style(stMuted) },
				func() {
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Dynamic(func() {
							eps := a.episodes.Get()
							ui.Box().
								Style(
									s.Width(s.Fill),
									s.Columns(s.Repeat(4, s.Fr(1))),
									s.Gap(6),
								).
								Children(func() {
									for idx, ep := range eps {
										i := idx
										isCur := func() bool { return a.selectedEp.Get() == i }
										ui.Button(ep).
											Label("Episode "+ep).
											Style(
												s.Width(s.Fill), s.Padding(8, 4), s.Radius(7),
												s.BorderWidth(1), s.FontSize(12.5), s.Cursor(s.CursorPointer),
												s.Background(colCardBg),
												s.BorderColor(colBorder),
												s.TextColor(colTextPri),
												s.Hover(s.Background(colCardHover)),
												s.When(isCur, s.Background(colAccent), s.BorderColor(colAccent), s.Hover(s.Background(colAccent))),
											).
											OnClick(func() { a.SelectEpisode(i) })
									}
								})
						})
					})
				},
			)
		})
}

func (a *App) focusStage() {
	if a.stageEl.Valid() {
		a.stageEl.Focus()
	}
}

func (a *App) viewVideoStage() {
	stage := ui.Column().
		Focusable().
		Label("Video stage").
		Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Position(s.Relative), s.Background(colStageBg), s.Overflow(s.Clip),
			s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(func() s.CursorShape {
				if !a.hudVisible.Get() && !a.castStatus.Get().Connected && a.mpvStatus.Get().HasFrame {
					return s.CursorNone
				}
				return s.CursorDefault
			}),
		).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerMove:
				a.BumpHUD()
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				a.BumpHUD()
				a.focusStage()
				if a.playerSettingsOpen.Peek() {
					a.playerSettingsOpen.Set(false)
					return
				}
				if a.castStatus.Peek().Connected {
					return
				}
				hasFrame := a.mpvStatus.Peek().HasFrame
				if ev.Clicks >= 2 {
					// Double-click toggles fullscreen like YouTube; undo the click-1 pause toggle.
					if hasFrame {
						a.mpv.TogglePause()
					}
					a.osdVisible.Set(false)
					a.ToggleFullscreen()
					return
				}
				if hasFrame {
					a.TogglePause()
				}
			}
		}).
		Ref(&a.stageEl)

	stageSize := stage.Size()
	ui.Effect(func() {
		sz := stageSize.Get()
		a.setStageSize(sz.Width, sz.Height)
	})

	stage.Children(func() {
		ui.Show(func() bool { return a.castStatus.Get().Connected },
			func() {
				a.viewCastingStage()
			},
			func() {
				ui.Show(a.pipOpen,
					func() {
						a.viewPiPStagePlaceholder()
					},
					func() {
						ui.Show(func() bool { return a.mpvStatus.Get().HasFrame },
							func() {
								ui.Image(a.videoBmp).
									Fit(ui.Contain).
									Style(s.Width(s.Fill), s.Height(s.Fill))
							},
							func() {
								a.viewStagePlaceholder()
							},
						)
					},
				)
			},
		)
	})
}

func (a *App) viewPiPStagePlaceholder() {
	ui.Column().
		Style(
			s.Width(420), s.Background(colPanelBg), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(26),
			s.Gap(12), s.Align(s.Center),
		).
		Children(func() {
			ui.Icon(ytIconPiP).Style(s.Width(36), s.Height(36), s.TextColor(colTextMuted))
			ui.Text("Playing in Picture-in-Picture").Style(stTitle)
			ui.Text("You can browse other shows or switch apps while the mini-player floats above.").
				Style(stMuted, s.TextAlign(s.Center))
			ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
				ui.Button("Return to Player").
					Style(stBtnWhite, s.Padding(8, 16), s.FontSize(12.5)).
					OnClick(func() { a.ExitPiP(true) })
				ui.Button("Close PiP").
					Style(stBtnSecondary).
					OnClick(func() { a.ExitPiP(false) })
			})
		})
}

func (a *App) viewPlayerOSD() {
	ui.Show(a.osdVisible, func() {
		// Position left for rewind, right for fast-forward, centered for play/pause/vol/speed/cc
		ui.Row().
			IgnoreInput(true).
			Style(
				s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.ZIndex(11),
				s.Align(s.Center),
				s.Justify(func() s.Alignment {
					switch a.osdKind.Get() {
					case "back":
						return s.Start
					case "fwd":
						return s.End
					default:
						return s.Center
					}
				}),
				s.Padding(0, 110),
			).
			Children(func() {
				ui.Column().
					Style(
						s.MinWidth(74), s.MinHeight(74), s.Padding(12, 18), s.Radius(999),
						s.Background(s.RGBA(0, 0, 0, 0.65)),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
					).
					Children(func() {
						ui.Show(func() bool {
							k := a.osdKind.Get()
							return k == "play" || k == "pause" || k == "back" || k == "fwd" || k == "vol" || k == "mute" || k == "cc"
						}, func() {
							ui.Icon(func() *ui.SVG {
								switch a.osdKind.Get() {
								case "play":
									return ytIconPlay
								case "pause":
									return ytIconPause
								case "back":
									return ytIconRewind
								case "fwd":
									return ytIconForward
								case "mute":
									return ytIconVolMute
								case "vol":
									if a.volume.Get() <= 50 {
										return ytIconVolLow
									}
									return ytIconVolHigh
								case "cc":
									return ytIconCC
								default:
									return ytIconPlay
								}
							}).Style(s.Width(28), s.Height(28), s.TextColor(colWhite))
						})

						ui.Show(func() bool {
							k := a.osdKind.Get()
							return k != "play" && k != "pause" && a.osdText.Get() != ""
						}, func() {
							ui.Text(func() string { return a.osdText.Get() }).
								Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colWhite))
						})
					})
			})
	})
}

func (a *App) viewUpNextCard() {
	ui.Show(func() bool { return a.autoNextSec.Get() > 0 }, func() {
		ui.Column().
			Style(
				s.Position(s.Absolute), s.Right(24), s.Bottom(92), s.ZIndex(12),
				s.Width(310), s.Background(colYTMenuBg), s.Radius(12),
				s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)), s.Padding(16), s.Gap(10),
				s.Shadow(cardShadow),
			).
			Children(func() {
				ui.Text(func() string {
					idx := a.selectedEp.Get()
					eps := a.episodes.Get()
					if idx >= 0 && idx+1 < len(eps) {
						return fmt.Sprintf("Up Next: Episode %s in %ds", eps[idx+1], a.autoNextSec.Get())
					}
					return fmt.Sprintf("Next Episode in %ds", a.autoNextSec.Get())
				}).Style(stHeading)
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Button("▶ Play Now").
						Style(stBtnWhite, s.Padding(6, 14), s.FontSize(12.5)).
						OnClick(func() { a.NextEpisode() })
					ui.Button("Cancel").
						Style(stBtnSecondary).
						OnClick(func() { a.cancelAutoNext() })
				})
			})
	})
}

func (a *App) viewStagePlaceholder() {
	ui.Column().
		Style(
			s.Width(480), s.Background(colPanelBg), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(24),
			s.Gap(10), s.Align(s.Center),
		).
		Children(func() {
			ui.Text(func() string {
				if a.mpvError.Get() != "" {
					return "Embedded Video Engine Error"
				}
				if a.errorText.Get() != "" {
					return "Stream Issue"
				}
				if a.loadingStream.Get() {
					return "Loading Episode..."
				}
				if a.selectedEp.Get() >= 0 {
					return "Buffering Video Stream..."
				}
				return "Ready to Watch"
			}).Style(stTitle)

			ui.Text(func() string {
				if e := a.mpvError.Get(); e != "" {
					return e
				}
				if e := a.errorText.Get(); e != "" {
					return e
				}
				return a.statusText.Get()
			}).Style(
				s.FontSize(12), s.TextAlign(s.Center),
				s.TextColor(func() s.Color {
					if a.errorText.Get() != "" || a.mpvError.Get() != "" {
						return colDanger
					}
					return colTextMuted
				}),
			)

			ui.Show(func() bool {
				return a.errorText.Get() != "" && a.selectedEp.Get() >= 0
			}, func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton("Retry").
						Style(stBtnPrimary).
						OnClick(func() { a.RetryStream() })
					ui.Show(func() bool { return len(a.candidates.Get()) > 1 }, func() {
						ui.Button("Try Next Server").
							Style(stBtnSecondary).
							OnClick(func() { a.NextServer() })
					})
				})
			})

			ui.Show(func() bool {
				return a.selectedEp.Get() < 0 && a.errorText.Get() == "" && a.mpvError.Get() == ""
			}, func() {
				ui.Text("Space/K play · J/L ±10s · ←/→ ±5s · 0-9 jump · ↑/↓ vol · M mute · C subs · F fullscreen").
					Style(stMuted, s.TextAlign(s.Center))
			})
		})
}

func (a *App) viewPlayerControls() {
	ui.Column().
		Style(
			s.Width(s.Fill), s.NoShrink(true),
			ui.GradientFill(ytBottomScrimGrad),
			s.Padding(26, 14, 8, 14), s.Gap(4),
		).
		Children(func() {
			a.viewSeekBar()
			a.viewControlButtonsRow()
		})
}

func (a *App) viewSeekBar() {
	var hitEl ui.Element
	hit := ui.Box().
		Label("Seek timeline").
		Style(
			s.Width(s.Fill), s.Height(22), s.Position(s.Relative),
			s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
		).
		Ref(&hitEl)

	hit.OnHover(func(in bool) {
		a.seekHoverActive.Set(in)
		if !in && !a.seeking {
			a.seekHoverRatio.Set(0)
		}
	})

	hit.OnPointerMove(func(x, _ float32) {
		a.BumpHUD()
		w := hitEl.LayoutBounds().W
		if w > 1 {
			ratio := max(float32(0), min(x/w, 1))
			a.seekHoverRatio.Set(ratio)
		}
	})

	hit.OnPointer(func(ev ui.PointerEvent) {
		a.BumpHUD()
		w := hitEl.LayoutBounds().W
		if w > 1 {
			ratio := max(float32(0), min(ev.X/w, 1))
			a.seekHoverRatio.Set(ratio)
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.seeking = true
			a.seekHoverActive.Set(true)
			if w > 1 {
				a.SeekToRatio(ev.X / w)
			}
		case ui.PointerMove:
			// NEVER seek on plain hover — only while actively dragging after primary press!
			if a.seeking && ev.Button == 0 && w > 1 {
				a.SeekToRatio(ev.X / w)
			}
		case ui.PointerRelease, ui.PointerCancel:
			a.seeking = false
			a.focusStage()
		}
	})

	playedPct := func() float32 {
		if cs := a.castStatus.Get(); cs.Connected {
			if cs.Duration <= 0 {
				return 0
			}
			return max(0, min(float32(cs.CurrentTime/cs.Duration*100), 100))
		}
		st := a.mpvStatus.Get()
		if st.Duration <= 0 {
			return 0
		}
		return max(0, min(float32(st.TimePos/st.Duration*100), 100))
	}

	bufferedPct := func() float32 {
		if a.castStatus.Get().Connected {
			return 0
		}
		st := a.mpvStatus.Get()
		if st.Duration <= 0 || st.BufferedEnd <= 0 {
			return 0
		}
		return max(0, min(float32(st.BufferedEnd/st.Duration*100), 100))
	}

	activeBar := func() bool {
		return a.seekHoverActive.Get()
	}

	hit.Children(func() {
		// Floating YouTube hover timestamp pill right above cursor X
		ui.Show(func() bool {
			return a.seekHoverActive.Get() && a.activeDurationReactive() > 0
		}, func() {
			ui.Box().
				IgnoreInput(true).
				Style(
					s.Position(s.Absolute), s.Bottom(24), s.ZIndex(14),
					s.Left(func() s.Length {
						// Clamp pill position so it stays cleanly inside the player edges
						p := a.seekHoverRatio.Get() * 100
						if p < 3 {
							p = 3
						}
						if p > 97 {
							p = 97
						}
						return s.Percent(p)
					}),
					s.Margin(0, 0, 0, -24),
					s.Background(s.RGBA(12, 12, 16, 0.90)), s.Radius(4),
					s.Padding(3, 7),
				).
				Children(func() {
					ui.Text(func() string {
						dur := a.activeDurationReactive()
						return FormatTime(dur * float64(a.seekHoverRatio.Get()))
					}).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colWhite))
				})
		})

		// Track container (expands from 3.5px to 5.5px on hover like YouTube)
		ui.Box().
			Style(
				s.Width(s.Fill), s.Position(s.Relative), s.Radius(999),
				s.Background(s.RGBA(255, 255, 255, 0.24)), s.Overflow(s.Clip),
				s.Height(func() s.Length {
					if activeBar() {
						return s.Px(5.5)
					}
					return s.Px(3.5)
				}),
			).
			Children(func() {
				// Buffered cache segment (translucent light gray)
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0),
					s.Background(s.RGBA(255, 255, 255, 0.36)),
					s.Width(func() s.Length { return s.Percent(bufferedPct()) }),
				)
				// Hover preview segment (brighter translucent white up to cursor)
				ui.Show(activeBar, func() {
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0),
						s.Background(s.RGBA(255, 255, 255, 0.48)),
						s.Width(func() s.Length { return s.Percent(a.seekHoverRatio.Get() * 100) }),
					)
				})
				// Played progress segment (YouTube Red)
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0),
					s.Background(colYTRed), s.Radius(999),
					s.Width(func() s.Length { return s.Percent(playedPct()) }),
				)
			})

		// YouTube red scrubber thumb dot (visible on hover / drag)
		ui.Show(activeBar, func() {
			ui.Box().
				IgnoreInput(true).
				Style(
					s.Position(s.Absolute), s.Top(4.5), s.ZIndex(4),
					s.Width(13), s.Height(13), s.Radius(999),
					s.Background(colYTRed),
					s.Left(func() s.Length { return s.Percent(playedPct()) }),
					s.Margin(0, 0, 0, -6.5),
				)
		})
	})
}

func (a *App) activeDurationReactive() float64 {
	if cs := a.castStatus.Get(); cs.Connected {
		return cs.Duration
	}
	return a.mpvStatus.Get().Duration
}

func (a *App) ytIconBtn(label string, tip any, icon any, disabled func() bool, onClick func(), extra ...s.Attr) ui.Element {
	btn := ui.ButtonBase().
		Label(label).
		Style(
			s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.TextColor(colWhite),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
		).
		OnClick(func() {
			onClick()
			a.focusStage()
		})
	switch t := tip.(type) {
	case string:
		btn.Tooltip(t)
	case func() string:
		btn.Tooltip(t)
	}
	if len(extra) > 0 {
		btn.Style(extra...)
	}
	if disabled != nil {
		btn.Disabled(disabled)
		btn.Style(s.When(disabled, s.Opacity(0.38), s.Cursor(s.CursorDefault)))
	}
	btn.Children(func() {
		switch ic := icon.(type) {
		case *ui.SVG:
			ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
		case func() *ui.SVG:
			ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
		}
	})
	return btn
}

func (a *App) viewControlButtonsRow() {
	hasPrev := func() bool { return a.selectedEp.Get() > 0 }
	hasNext := func() bool {
		ei := a.selectedEp.Get()
		return ei >= 0 && ei+1 < len(a.episodes.Get())
	}
	isPlaying := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.PlayerState == "PLAYING" || cs.PlayerState == "BUFFERING"
		}
		st := a.mpvStatus.Get()
		return st.HasFrame && !st.Paused
	}
	canTogglePlay := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.MediaSessionID > 0 || cs.PlayerState == "PLAYING" || cs.PlayerState == "PAUSED"
		}
		st := a.mpvStatus.Get()
		return st.HasFrame || st.FileLoaded
	}
	isMuted := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.Muted || a.volume.Get() <= 0
		}
		return a.mpvStatus.Get().Muted || a.volume.Get() <= 0
	}
	isCCOn := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.SubActive
		}
		return a.mpvStatus.Get().SubVisible
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(2)).Children(func() {
		// 1. Play / Pause
		a.ytIconBtn(
			"Play or Pause",
			func() string {
				if isPlaying() {
					return "Pause (k)"
				}
				return "Play (k)"
			},
			func() *ui.SVG {
				if isPlaying() {
					return ytIconPause
				}
				return ytIconPlay
			},
			func() bool { return !canTogglePlay() },
			func() { a.TogglePause() },
		)

		// 2. Previous Episode
		a.ytIconBtn(
			"Previous Episode",
			"Previous episode (Shift+P)",
			ytIconPrev,
			func() bool { return !hasPrev() },
			func() { a.PrevEpisode() },
		)

		// 3. Next Episode
		a.ytIconBtn(
			"Next Episode",
			"Next episode (Shift+N)",
			ytIconNext,
			func() bool { return !hasNext() },
			func() { a.NextEpisode() },
			s.When(func() bool {
				if cs := a.castStatus.Get(); cs.Connected {
					return cs.IdleReason == "FINISHED" && hasNext()
				}
				return a.mpvStatus.Get().EOF && hasNext()
			}, s.Background(colYTRed)),
		)

		// 4. Volume icon + YouTube inline horizontal white volume slider
		a.viewVolumeControl(isMuted)

		// 5. YouTube Time Display ("1:23 / 24:00")
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(0, 8), s.NoShrink(true)).Children(func() {
			ui.Text(func() string {
				if cs := a.castStatus.Get(); cs.Connected {
					return FormatTime(cs.CurrentTime)
				}
				return FormatTime(a.mpvStatus.Get().TimePos)
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colWhite))

			ui.Text(func() string {
				if cs := a.castStatus.Get(); cs.Connected {
					return "/ " + FormatTime(cs.Duration)
				}
				return "/ " + FormatTime(a.mpvStatus.Get().Duration)
			}).Style(s.FontSize(12.5), s.FontWeight(s.Regular), s.TextColor(s.RGBA(255, 255, 255, 0.65)))
		})

		ui.Spacer()

		// Right YouTube Controls Cluster:
		// 6. Autoplay pill toggle (YouTube's signature pill switch)
		a.viewAutoplayPill()

		// 7. Subtitles / CC button with red YouTube underline indicator when active
		ui.ButtonBase().
			Label("Subtitles").
			Tooltip(func() string {
				if isCCOn() {
					return "Subtitles/closed captions on (c)"
				}
				return "Subtitles/closed captions off (c)"
			}).
			Style(
				s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
				s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
			).
			OnClick(func() {
				a.ToggleSub()
				a.focusStage()
			}).
			Children(func() {
				ui.Icon(ytIconCC).Style(
					s.Width(20), s.Height(20),
					s.TextColor(func() s.Color {
						if isCCOn() {
							return colWhite
						}
						return s.RGBA(255, 255, 255, 0.68)
					}),
				)
				// YouTube signature red underline under CC when active
				ui.Show(isCCOn, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute), s.Bottom(4), s.Left(8),
							s.Width(20), s.Height(2.5), s.Radius(999),
							s.Background(colYTRed),
						)
				})
			})

		// 8. Settings Gear button + YouTube Settings Popover (Speed, Quality, Server)
		a.viewSettingsControl()

		// 8b. Picture-in-Picture button (local playback)
		ui.Show(func() bool { return !a.castStatus.Get().Connected }, func() {
			ui.ButtonBase().
				Label("Picture-in-Picture").
				Tooltip(func() string {
					if a.pipOpen.Get() {
						return "Exit Picture-in-Picture (i)"
					}
					return "Picture-in-Picture (i)"
				}).
				Style(
					s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
					s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
				).
				OnClick(func() {
					a.TogglePiP()
					a.focusStage()
				}).
				Children(func() {
					ui.Icon(ytIconPiP).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
					ui.Show(a.pipOpen, func() {
						ui.Box().
							IgnoreInput(true).
							Style(
								s.Position(s.Absolute), s.Bottom(4), s.Left(8),
								s.Width(20), s.Height(2.5), s.Radius(999),
								s.Background(colYTRed),
							)
					})
				})
		})

		// 9. Cast to TV button
		ui.ButtonBase().
			Label("Cast to Chromecast").
			Tooltip(func() string {
				if cs := a.castStatus.Get(); cs.Connected {
					return "Casting to " + cs.Device.DisplayName()
				}
				return "Cast to TV"
			}).
			Style(
				s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
				s.When(func() bool { return a.castStatus.Get().Connected }, s.Background(colGreenPill)),
			).
			OnClick(func() { a.OpenCastPicker() }).
			Children(func() {
				ui.Icon(ytIconCast).Style(
					s.Width(20), s.Height(20),
					s.TextColor(func() s.Color {
						if a.castStatus.Get().Connected {
							return colGreen
						}
						return colWhite
					}),
				)
			})

		// 10. Optional IINA handoff button (macOS when IINA installed)
		ui.Show(func() bool { return a.hasIINA && len(a.variants.Get()) > 0 }, func() {
			a.ytIconBtn("IINA", "Open in IINA", ytIconExternal, nil, func() { a.OpenInIINA() })
		})

		// 11. Episodes Drawer toggle (Playlist / Theatre icon)
		ui.ButtonBase().
			Label("Episodes").
			Tooltip("Episodes (t)").
			Style(
				s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
				s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
			).
			OnClick(func() {
				a.ToggleDrawer()
				a.focusStage()
			}).
			Children(func() {
				ui.Icon(ytIconEpisodes).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
				ui.Show(a.drawerOpen, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute), s.Bottom(4), s.Left(9),
							s.Width(18), s.Height(2.5), s.Radius(999),
							s.Background(colYTRed),
						)
				})
			})

		// 12. Fullscreen / Exit Fullscreen toggle
		a.ytIconBtn(
			"Fullscreen",
			func() string {
				if a.fullscreen.Get() {
					return "Exit full screen (f)"
				}
				return "Full screen (f)"
			},
			func() *ui.SVG {
				if a.fullscreen.Get() {
					return ytIconExitFullscreen
				}
				return ytIconFullscreen
			},
			nil,
			func() { a.ToggleFullscreen() },
		)
	})
}

func (a *App) viewVolumeControl(isMuted func() bool) {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).
		OnHover(func(in bool) { a.volumeHover.Set(in) }).
		Children(func() {
			a.ytIconBtn(
				"Mute",
				func() string {
					if isMuted() {
						return "Unmute (m)"
					}
					return fmt.Sprintf("Mute (m) · %.0f%%", a.volume.Get())
				},
				func() *ui.SVG {
					if isMuted() {
						return ytIconVolMute
					}
					if a.volume.Get() <= 50 {
						return ytIconVolLow
					}
					return ytIconVolHigh
				},
				nil,
				func() { a.ToggleMute() },
			)

			// Inline YouTube white volume slider
			var volEl ui.Element
			volHit := ui.Box().
				Label("Volume slider").
				Tooltip(func() string {
					if isMuted() {
						return "Muted"
					}
					return fmt.Sprintf("Volume %.0f%%", a.volume.Get())
				}).
				Style(
					s.Width(64), s.Height(28), s.NoShrink(true),
					s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer), s.Margin(0, 4, 0, 0),
				).
				Ref(&volEl)

			setVolFromX := func(x float32) {
				w := volEl.LayoutBounds().W
				if w <= 1 {
					return
				}
				ratio := max(float32(0), min(x/w, 1))
				if isMuted() && ratio > 0 {
					a.ToggleMute()
				}
				a.SetVolume(math.Round(float64(ratio) * 100))
			}

			volHit.OnPointer(func(ev ui.PointerEvent) {
				a.BumpHUD()
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					a.volDragging = true
					setVolFromX(ev.X)
				case ui.PointerMove:
					if a.volDragging && ev.Button == 0 {
						setVolFromX(ev.X)
					}
				case ui.PointerRelease, ui.PointerCancel:
					a.volDragging = false
					a.focusStage()
				}
			})

			volPct := func() float32 {
				if isMuted() {
					return 0
				}
				return max(0, min(float32(a.volume.Get()), 100))
			}

			volHit.Children(func() {
				ui.Box().
					Style(
						s.Width(s.Fill), s.Height(3.5), s.Radius(999),
						s.Background(s.RGBA(255, 255, 255, 0.28)), s.Overflow(s.Clip),
					).
					Children(func() {
						ui.Box().Style(
							s.Height(s.Fill), s.Radius(999), s.Background(colWhite),
							s.Width(func() s.Length { return s.Percent(volPct()) }),
						)
					})
				ui.Box().
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute), s.Top(8.5),
						s.Width(11), s.Height(11), s.Radius(999),
						s.Background(colWhite),
						s.Left(func() s.Length { return s.Percent(volPct()) }),
						s.Margin(0, 0, 0, -5.5),
					)
			})
		})
}

func (a *App) viewAutoplayPill() {
	ui.ButtonBase().
		Label("Toggle auto-play next episode").
		Tooltip(func() string {
			if a.autoNext.Get() {
				return "Autoplay is on"
			}
			return "Autoplay is off"
		}).
		Style(
			s.Width(42), s.Height(36), s.Radius(6), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
		).
		OnClick(func() {
			a.ToggleAutoNext()
			if a.autoNext.Peek() {
				a.showPlayerOSD("text", "Autoplay On")
			} else {
				a.showPlayerOSD("text", "Autoplay Off")
			}
			a.focusStage()
		}).
		Children(func() {
			// Pill track (30x12) + sliding knob (16x16)
			ui.Box().
				Style(
					s.Width(30), s.Height(12), s.Radius(999), s.Position(s.Relative),
					s.Background(func() s.Color {
						if a.autoNext.Get() {
							return s.RGBA(255, 255, 255, 0.48)
						}
						return s.RGBA(255, 255, 255, 0.22)
					}),
				).
				Children(func() {
					ui.Box().
						Style(
							s.Position(s.Absolute), s.Top(-2),
							s.Width(16), s.Height(16), s.Radius(999),
							s.Align(s.Center), s.Justify(s.Center),
							s.Left(func() s.Length {
								if a.autoNext.Get() {
									return s.Px(14)
								}
								return s.Px(0)
							}),
							s.Background(func() s.Color {
								if a.autoNext.Get() {
									return colWhite
								}
								return s.RGBA(210, 214, 224, 0.85)
							}),
						).
						Children(func() {
							ui.Icon(func() *ui.SVG {
								if a.autoNext.Get() {
									return ytIconPlay
								}
								return ytIconPause
							}).Style(s.Width(9), s.Height(9), s.TextColor(colBlack))
						})
				})
		})
}

func (a *App) viewSettingsControl() {
	isHD := func() bool {
		vars := a.variants.Get()
		av := a.activeVariant.Get()
		return av >= 0 && av < len(vars) && vars[av].Height >= 720
	}

	anchor := ui.ButtonBase().
		Label("Settings").
		Tooltip("Settings").
		Style(
			s.Width(36), s.Height(36), s.Radius(6), s.NoShrink(true),
			s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
			s.When(a.playerSettingsOpen, s.Background(s.RGBA(255, 255, 255, 0.18))),
		).
		OnClick(func() { a.TogglePlayerSettings() }).
		Children(func() {
			ui.Icon(ytIconSettings).Style(s.Width(20), s.Height(20), s.TextColor(colWhite))
			// YouTube's tiny red "HD" badge over the gear when >= 720p
			ui.Show(isHD, func() {
				ui.Box().
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute), s.Top(4), s.Right(2),
						s.Background(colYTRed), s.Radius(2), s.Padding(0, 2.5),
					).
					Children(func() {
						ui.Text("HD").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
					})
			})
		})

	ui.Popover(anchor, a.playerSettingsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(260), s.Background(colYTMenuBg), s.Radius(12),
			s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.12)),
			s.Padding(6), s.Overflow(s.Clip), s.Shadow(cardShadow),
		)

		ui.DynamicOn(func() string {
			return a.playerSettingsMenu.Get()
		}, func(view string) {
			switch view {
			case "speed":
				a.viewSettingsSpeedMenu()
			case "quality":
				a.viewSettingsQualityMenu()
			case "server":
				a.viewSettingsServerMenu()
			default:
				a.viewSettingsMainMenu()
			}
		})
	}, ui.Placement{
		Side:           ui.SideTop,
		Align:          s.End,
		Offset:         28,
		SwallowOutside: true,
	})
}

func (a *App) settingsRow(label string, valueFn func() string, hasSubmenu bool, onClick func()) {
	ui.Row().
		Label(label).
		Style(
			s.Width(s.Fill), s.MinWidth(0), s.Padding(9, 10), s.Radius(8),
			s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.10))),
		).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colWhite), s.NoShrink(true))
			ui.Spacer()
			if valueFn != nil {
				ui.Text(valueFn).
					TooltipTruncated().
					Style(
						s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.72)),
						s.MaxWidth(118), s.MinWidth(0), s.SingleLine(true),
					)
			}
			if hasSubmenu {
				ui.Icon(ytIconChevronRight).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(s.RGBA(255, 255, 255, 0.65)))
			}
		})
}

func (a *App) settingsSubHeader(title string) {
	ui.Row().
		Label("Back to settings").
		Style(
			s.Width(s.Fill), s.Padding(7, 8), s.Radius(8),
			s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
			s.Margin(0, 0, 4, 0),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
		).
		OnClick(func() { a.playerSettingsMenu.Set("main") }).
		Children(func() {
			ui.Icon(ytIconChevronLeft).Style(s.Width(15), s.Height(15), s.TextColor(colWhite))
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colWhite))
		})
}

func (a *App) settingsOptionRow(label string, selected func() bool, onClick func()) {
	ui.Row().
		Label(label).
		Style(
			s.Width(s.Fill), s.MinWidth(0), s.Padding(8, 10), s.Radius(8),
			s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.10))),
		).
		OnClick(onClick).
		Children(func() {
			ui.Box().Style(s.Width(16), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(selected, func() {
					ui.Icon(ytIconCheck).Style(s.Width(15), s.Height(15), s.TextColor(colWhite))
				})
			})
			ui.Text(label).
				TooltipTruncated().
				Style(
					s.FontSize(13), s.TextColor(colWhite),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					s.When(selected, s.FontWeight(s.Semibold)),
				)
		})
}

func (a *App) viewSettingsMainMenu() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		// Playback speed
		a.settingsRow("Playback speed", func() string {
			return formatSpeedLabel(a.playbackSpeed.Get())
		}, true, func() {
			a.playerSettingsMenu.Set("speed")
		})

		// Quality
		a.settingsRow("Quality", func() string {
			vars := a.variants.Get()
			av := a.activeVariant.Get()
			if av >= 0 && av < len(vars) {
				return vars[av].Label
			}
			return "Auto"
		}, true, func() {
			a.playerSettingsMenu.Set("quality")
		})

		// Server switcher (shown when multiple servers exist)
		ui.Show(func() bool { return len(a.candidates.Get()) > 1 }, func() {
			a.settingsRow("Server", func() string {
				cands := a.candidates.Get()
				idx := a.activeCandidate.Get()
				if idx >= 0 && idx < len(cands) && cands[idx].Server != "" {
					return cands[idx].Server
				}
				return fmt.Sprintf("%d/%d", idx+1, len(cands))
			}, true, func() {
				a.playerSettingsMenu.Set("server")
			})
		})
	})
}

func (a *App) viewSettingsSpeedMenu() {
	speeds := []float64{0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 1.75, 2.0}
	ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
		a.settingsSubHeader("Playback speed")
		for _, sp := range speeds {
			val := sp
			lbl := formatSpeedLabel(val)
			a.settingsOptionRow(lbl, func() bool {
				return math.Abs(a.playbackSpeed.Get()-val) < 0.01
			}, func() {
				a.SetPlaybackSpeed(val)
				a.playerSettingsOpen.Set(false)
				a.resetHUDTimer()
				a.focusStage()
			})
		}
	})
}

func (a *App) viewSettingsQualityMenu() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
		a.settingsSubHeader("Quality")
		ui.Dynamic(func() {
			vars := a.variants.Get()
			if len(vars) == 0 {
				ui.Text("Auto").Style(stMuted, s.Padding(8, 12))
				return
			}
			for qi, v := range vars {
				idx := qi
				lbl := v.Label
				a.settingsOptionRow(lbl, func() bool {
					return a.activeVariant.Get() == idx
				}, func() {
					a.SelectVariant(idx)
					a.playerSettingsOpen.Set(false)
					a.resetHUDTimer()
					a.focusStage()
				})
			}
		})
	})
}

func (a *App) viewSettingsServerMenu() {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(1)).Children(func() {
		a.settingsSubHeader("Server")
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Dynamic(func() {
					cands := a.candidates.Get()
					for ci, c := range cands {
						idx := ci
						lbl := c.Server
						if lbl == "" {
							lbl = fmt.Sprintf("Server %d", idx+1)
						}
						a.settingsOptionRow(lbl, func() bool {
							return a.activeCandidate.Get() == idx
						}, func() {
							keepPos := a.activeTimePos()
							a.activeCandidate.Set(idx)
							a.variants.Set(nil)
							a.activeVariant.Set(0)
							a.loadingStream.Set(true)
							a.errorText.Set("")
							gen := a.streamGen.Add(1)
							a.startCandidate(idx, keepPos, gen)
							a.playerSettingsOpen.Set(false)
							a.resetHUDTimer()
							a.focusStage()
						})
					}
				})
			})
		})
	})
}
