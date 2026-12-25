package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewWatchMode() {
	ui.Show(a.fullscreen,
		func() {
			// Fullscreen: edge-to-edge video with auto-hiding floating HUD overlays
			ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative)).Children(func() {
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

				ui.Box().
					Style(hudStyle, s.Top(0)).
					IgnoreInput(hideInput).
					Children(func() {
						a.viewWatchTopbar(true)
					})

				ui.Box().
					Style(hudStyle, s.Bottom(0), s.Padding(0, 20, 18, 20)).
					IgnoreInput(hideInput).
					Children(func() {
						a.viewPlayerControls(true)
					})
			})
		},
		func() {
			// Windowed Theatre Mode: Topbar + Video Stage (+ optional slide-over Episodes drawer) + Controls Dock
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.viewWatchTopbar(false)
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					a.viewVideoStage()
					ui.Show(a.drawerOpen, func() {
						a.viewEpisodesDrawer()
					})
				})
				a.viewPlayerControls(false)
			})
		},
	)
}

func (a *App) viewWatchTopbar(floating bool) {
	bg := colPanelBg
	bw := float32(1)
	if floating {
		bg = colHudBg
		bw = 0
	}
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(52), s.NoShrink(true),
			s.Background(bg), s.BorderWidth(0, 0, bw, 0), s.BorderColor(colBorder),
			s.Padding(8, 16), s.Align(s.Center), s.Gap(10),
		).
		Children(func() {
			ui.Button("← Back").
				Label("Back to browse").
				Style(stBtnSecondary).
				OnClick(func() { a.BackFromWatch() })

			ui.Text(func() string {
				cur := a.currentAnime.Get()
				epIdx := a.selectedEp.Get()
				eps := a.episodes.Get()
				if cur != nil && epIdx >= 0 && epIdx < len(eps) {
					return truncateText(fmt.Sprintf("%s — Episode %s", cur.Title, eps[epIdx]), 68)
				}
				if cur != nil {
					return truncateText(cur.Title, 68)
				}
				return "Anime Watcher"
			}).Style(stHeading, s.Grow(1), s.MinWidth(0))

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
						stBtnGhost,
						s.When(func() bool {
							cur := a.currentAnime.Get()
							return cur != nil && a.IsSubscribed(cur.ID, cur.AnilistID)
						}, s.Background(colGreenPill), s.TextColor(colWhite)),
					).
					OnClick(func() {
						if cur := a.currentAnime.Peek(); cur != nil {
							a.ToggleSubscribe(*cur)
						}
					})
			})

			// Sub / Dub switcher inside Watch Mode
			a.viewModeToggle()

			if !floating {
				ui.Button(func() string {
					n := len(a.episodes.Get())
					if a.drawerOpen.Get() {
						return "Hide Eps"
					}
					if n > 0 {
						return fmt.Sprintf("Episodes (%d)", n)
					}
					return "Episodes"
				}).
					Style(stBtnSecondary).
					OnClick(func() { a.ToggleDrawer() })
			}

			// Live status pill
			ui.Row().
				Style(
					s.Radius(999), s.BorderWidth(1), s.BorderColor(colBorder),
					s.Padding(4, 10), s.Align(s.Center), s.NoShrink(true),
					s.Background(func() s.Color {
						b := a.playerBadge()
						if b == "Playing" || b == "Casting" {
							return colGreenPill
						}
						if b == "mpv unavailable" {
							return colDangerPill
						}
						return colCardBg
					}),
				).
				Children(func() {
					ui.Text(func() string { return a.playerBadge() }).Style(stMuted)
				})

			if floating {
				ui.Button("Esc · Exit FS").
					Style(stBtnSecondary).
					OnClick(func() { a.ExitFullscreen() })
			}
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
					OnClick(func() { a.drawerOpen.Set(false) })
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

func (a *App) viewVideoStage() {
	stage := ui.Column().
		Focusable().
		Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Position(s.Relative), s.Background(colStageBg), s.Overflow(s.Clip),
			s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(func() s.CursorShape {
				if a.fullscreen.Get() && !a.hudVisible.Get() {
					return s.CursorNone
				}
				return s.CursorDefault
			}),
		).
		OnClick(func() {
			a.BumpHUD()
			if a.stageEl.Valid() {
				a.stageEl.Focus()
			}
			if a.mpvStatus.Peek().HasFrame {
				a.TogglePause()
			}
		}).
		OnPointerMove(func(_, _ float32) { a.BumpHUD() }).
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

		// Netflix-style "Up Next" floating countdown card for local playback
		ui.Show(func() bool { return a.autoNextSec.Get() > 0 }, func() {
			ui.Column().
				Style(
					s.Position(s.Absolute), s.Right(24), s.Bottom(24), s.ZIndex(12),
					s.Width(310), s.Background(colHudBg), s.Radius(12),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(16), s.Gap(10),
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
	})
}

func (a *App) viewStagePlaceholder() {
	ui.Column().
		Style(
			s.Width(460), s.Background(colPanelBg), s.Radius(14),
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
				ui.Text("Shortcuts: Space play/pause · ←/→ seek · ↑/↓ volume · S subs · F fullscreen").
					Style(stMuted, s.TextAlign(s.Center))
			})
		})
}

func (a *App) viewPlayerControls(floating bool) {
	bg := colPanelBg
	radius := float32(0)
	bw := s.BorderWidth(1, 0, 0, 0)
	if floating {
		bg = colHudBg
		radius = 12
		bw = s.BorderWidth(1)
	}

	ui.Column().
		Style(
			s.Width(s.Fill), s.NoShrink(true), s.Background(bg),
			s.Radius(radius), bw, s.BorderColor(colBorder),
			s.Padding(10, 16), s.Gap(8),
		).
		Children(func() {
			a.viewSeekBar()
			a.viewControlButtonsRow()
		})
}

func (a *App) viewSeekBar() {
	var hitEl ui.Element
	hit := ui.Column().
		Label("Seek timeline").
		Style(
			s.Width(s.Fill), s.Height(18), s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
		).
		Ref(&hitEl)

	hit.OnPointer(func(ev ui.PointerEvent) {
		a.BumpHUD()
		w := hitEl.LayoutBounds().W
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.seeking = true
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
		}
	})

	hit.Children(func() {
		ui.Box().
			Style(
				s.Width(s.Fill), s.Height(6), s.Radius(999),
				s.Background(colCardBg), s.Overflow(s.Clip),
			).
			Children(func() {
				ui.Box().Style(
					s.Height(s.Fill), s.Radius(999), s.Background(colAccent),
					s.Width(func() s.Length {
						if cs := a.castStatus.Get(); cs.Connected {
							if cs.Duration <= 0 {
								return s.Percent(0)
							}
							pct := float32(cs.CurrentTime / cs.Duration * 100)
							return s.Percent(max(0, min(pct, 100)))
						}
						st := a.mpvStatus.Get()
						if st.Duration <= 0 {
							return s.Percent(0)
						}
						pct := float32(st.TimePos / st.Duration * 100)
						return s.Percent(max(0, min(pct, 100)))
					}),
				)
			})
	})
}

func (a *App) viewControlButtonsRow() {
	hasPrev := func() bool { return a.selectedEp.Get() > 0 }
	hasNext := func() bool {
		ei := a.selectedEp.Get()
		return ei >= 0 && ei+1 < len(a.episodes.Get())
	}
	hasDur := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.Duration > 0
		}
		return a.mpvStatus.Get().Duration > 0
	}
	canTogglePlay := func() bool {
		if cs := a.castStatus.Get(); cs.Connected {
			return cs.MediaSessionID > 0 || cs.PlayerState == "PLAYING" || cs.PlayerState == "PAUSED"
		}
		st := a.mpvStatus.Get()
		return st.HasFrame || st.FileLoaded
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Button("Prev").
			Style(stBtnSecondary).
			Disabled(func() bool { return !hasPrev() }).
			OnClick(func() { a.PrevEpisode() })

		ui.Button("-10s").
			Style(stBtnGhost).
			Disabled(func() bool { return !hasDur() }).
			OnClick(func() { a.SeekRel(-10) })

		ui.PrimaryButton(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				if cs.PlayerState == "PLAYING" || cs.PlayerState == "BUFFERING" {
					return "Pause"
				}
				return "Play"
			}
			st := a.mpvStatus.Get()
			if st.HasFrame && !st.Paused {
				return "Pause"
			}
			return "Play"
		}).
			Style(stBtnPrimary).
			Disabled(func() bool { return !canTogglePlay() }).
			OnClick(func() { a.TogglePause() })

		ui.Button("+10s").
			Style(stBtnGhost).
			Disabled(func() bool { return !hasDur() }).
			OnClick(func() { a.SeekRel(10) })

		ui.Button("Next").
			Style(
				stBtnSecondary,
				s.When(func() bool {
					if cs := a.castStatus.Get(); cs.Connected {
						return cs.IdleReason == "FINISHED" && hasNext()
					}
					return a.mpvStatus.Get().EOF && hasNext()
				}, stBtnPrimary),
			).
			Disabled(func() bool { return !hasNext() }).
			OnClick(func() { a.NextEpisode() })

		ui.Text(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				return fmt.Sprintf("%s / %s", FormatTime(cs.CurrentTime), FormatTime(cs.Duration))
			}
			st := a.mpvStatus.Get()
			return fmt.Sprintf("%s / %s", FormatTime(st.TimePos), FormatTime(st.Duration))
		}).Style(stMono, s.NoShrink(true), s.Padding(0, 4))

		ui.Spacer()

		// Quality selector (up to 4 variants)
		ui.Dynamic(func() {
			vars := a.variants.Get()
			if len(vars) > 1 {
				lim := min(len(vars), 4)
				for qi := 0; qi < lim; qi++ {
					idx := qi
					lbl := vars[qi].Label
					ui.Button(lbl).
						Style(
							stBtnGhost,
							s.When(func() bool { return a.activeVariant.Get() == idx }, stBtnPrimary),
						).
						OnClick(func() { a.SelectVariant(idx) })
				}
			} else if len(vars) == 1 {
				ui.Text(vars[0].Label).Style(stMuted, s.NoShrink(true))
			}
		})

		// Server switcher
		ui.Show(func() bool { return len(a.candidates.Get()) > 1 }, func() {
			ui.Button(func() string {
				return fmt.Sprintf("Srv %d/%d", a.activeCandidate.Get()+1, len(a.candidates.Get()))
			}).
				Style(stBtnGhost).
				OnClick(func() { a.NextServer() })
		})

		// Auto-Next toggle
		ui.Button(func() string {
			if a.autoNext.Get() {
				return "Auto-Next"
			}
			return "Auto Off"
		}).
			Label("Toggle auto-play next episode").
			Style(
				stBtnGhost,
				s.When(a.autoNext, stBtnSecondary),
			).
			OnClick(func() { a.ToggleAutoNext() })

		// CC subtitle toggle
		ui.Button(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				if cs.SubActive {
					return "CC On"
				}
				return "CC Off"
			}
			if a.mpvStatus.Get().SubVisible {
				return "CC On"
			}
			return "CC Off"
		}).
			Style(
				stBtnGhost,
				s.When(func() bool {
					if cs := a.castStatus.Get(); cs.Connected {
						return cs.SubActive
					}
					return a.mpvStatus.Get().SubVisible
				}, stBtnSecondary),
			).
			OnClick(func() { a.ToggleSub() })

		// Volume controls
		ui.Button("-").Label("Volume down").Style(stBtnGhost, s.Padding(5, 8)).OnClick(func() { a.AdjustVolume(-10) })
		ui.Text(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				if cs.Muted {
					return "Muted"
				}
				return fmt.Sprintf("%.0f%%", a.volume.Get())
			}
			if a.mpvStatus.Get().Muted {
				return "Muted"
			}
			return fmt.Sprintf("%.0f%%", a.volume.Get())
		}).Style(stMono, s.Width(44), s.TextAlign(s.Center), s.NoShrink(true))
		ui.Button("+").Label("Volume up").Style(stBtnGhost, s.Padding(5, 8)).OnClick(func() { a.AdjustVolume(10) })
		ui.Button(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				if cs.Muted {
					return "Unmute"
				}
				return "Mute"
			}
			if a.mpvStatus.Get().Muted {
				return "Unmute"
			}
			return "Mute"
		}).Style(stBtnGhost).OnClick(func() { a.ToggleMute() })

		// Chromecast picker button
		ui.Button(func() string {
			if cs := a.castStatus.Get(); cs.Connected {
				return "Cast · " + truncateText(cs.Device.DisplayName(), 12)
			}
			return "Cast"
		}).
			Label("Cast to Chromecast").
			Style(
				stBtnGhost,
				s.When(func() bool { return a.castStatus.Get().Connected }, s.Background(colGreenPill), s.TextColor(colWhite)),
			).
			OnClick(func() { a.OpenCastPicker() })

		// Optional IINA handoff button
		ui.Show(func() bool { return a.hasIINA && len(a.variants.Get()) > 0 }, func() {
			ui.Button("IINA").Style(stBtnGhost).OnClick(func() { a.OpenInIINA() })
		})

		// Fullscreen toggle
		ui.Button(func() string {
			if a.fullscreen.Get() {
				return "Exit FS"
			}
			return "Full"
		}).Style(stBtnSecondary).OnClick(func() { a.ToggleFullscreen() })
	})
}
