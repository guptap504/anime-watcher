package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
)

var (
	colAppBg      = s.RGB(11, 13, 18)
	colPanelBg    = s.RGB(18, 22, 31)
	colCardBg     = s.RGB(26, 32, 45)
	colCardHover  = s.RGB(35, 43, 61)
	colStageBg    = s.RGB(5, 6, 9)
	colPosterBg   = s.RGB(31, 38, 54)
	colBorder     = s.RGB(38, 47, 64)
	colAccent     = s.RGB(99, 102, 241)
	colAccentHov  = s.RGB(115, 118, 248)
	colAccentSoft = s.RGBA(49, 52, 118, 0.55)
	colTextPri    = s.RGB(236, 240, 248)
	colTextMuted  = s.RGB(139, 149, 168)
	colAccentLbl  = s.RGB(165, 180, 252)
	colGreen      = s.RGB(34, 197, 94)
	colGreenPill  = s.RGBA(20, 83, 45, 0.7)
	colDanger     = s.RGB(239, 68, 68)
	colDangerPill = s.RGBA(127, 29, 29, 0.7)
	colHudBg      = s.RGBA(11, 13, 18, 0.84)

	stTitle     = s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stHeading   = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stBody      = s.Of(s.FontSize(12.5), s.FontWeight(s.Regular), s.TextColor(colTextPri))
	stMuted     = s.Of(s.FontSize(11.5), s.FontWeight(s.Regular), s.TextColor(colTextMuted))
	stMono      = s.Of(s.FontSize(12), s.Font("Menlo"), s.TextColor(colTextPri))
	stErr       = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colDanger))
	stScore     = s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colGreen))
	stAccentLbl = s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colAccentLbl))

	stBtnBase = s.Of(
		s.Padding(5, 10), s.Radius(6), s.FontSize(12), s.FontWeight(s.Medium),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
	)
	stBtnPrimary = s.Of(
		stBtnBase,
		s.Background(colAccent), s.TextColor(s.RGB(255, 255, 255)), s.BorderWidth(0),
		s.Hover(s.Background(colAccentHov)),
	)
	stBtnSecondary = s.Of(
		stBtnBase,
		s.Background(colCardBg), s.TextColor(colTextPri), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Hover(s.Background(colCardHover)),
	)
	stBtnGhost = s.Of(
		stBtnBase,
		s.Background(s.Transparent), s.TextColor(colTextPri), s.BorderWidth(0),
		s.Hover(s.Background(colCardBg)),
	)
)

// CustomDarkTheme returns the Anime Watcher dark theme for MyGo native UI.
func CustomDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = colAppBg
	t.Surface = colCardBg
	t.SurfaceHover = colCardHover
	t.SurfacePressed = colBorder
	t.Border = colBorder
	t.Text = colTextPri
	t.TextMuted = colTextMuted
	t.Accent = colAccent
	t.AccentHover = colAccentHov
	t.AccentText = s.RGB(255, 255, 255)
	t.Danger = colDanger
	t.Success = colGreen
	t.FontSize = 13
	return t
}

// View builds the declarative MyGo native UI element tree once; updates flow through signals.
func (a *App) View() {
	ctx := ui.Current()
	a.uiCtx = ctx
	ctx.SetTheme(CustomDarkTheme())
	a.StartBackground()

	// Global keyboard shortcuts (text inputs naturally consume typing keys, while Cmd+ shortcuts always work).
	ui.Shortcut(0, ui.KeyEscape, func() { a.ExitFullscreen() })
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyB, func() { a.ToggleSidebar() })
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() { a.Quit() })

	// Playback shortcuts (active whenever not typing in the search box).
	ui.Shortcut(0, ui.KeySpace, func() { a.BumpHUD(); a.TogglePause() })
	ui.Shortcut(0, ui.KeyLeft, func() { a.BumpHUD(); a.SeekRel(-10) })
	ui.Shortcut(0, ui.KeyRight, func() { a.BumpHUD(); a.SeekRel(10) })
	ui.Shortcut(0, ui.KeyUp, func() { a.BumpHUD(); a.AdjustVolume(10) })
	ui.Shortcut(0, ui.KeyDown, func() { a.BumpHUD(); a.AdjustVolume(-10) })
	ui.Shortcut(0, ui.KeyM, func() { a.BumpHUD(); a.ToggleMute() })
	ui.Shortcut(0, ui.KeyS, func() { a.BumpHUD(); a.ToggleSub() })
	ui.Shortcut(0, ui.KeyF, func() { a.ToggleFullscreen() })
	ui.Shortcut(0, ui.KeyN, func() { a.BumpHUD(); a.NextEpisode() })
	ui.Shortcut(0, ui.KeyP, func() { a.BumpHUD(); a.PrevEpisode() })

	ui.Row().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colAppBg)).
		OnPointerMove(func(_, _ float32) { a.BumpHUD() }).
		Children(func() {
			ui.Show(a.sidebarOpen, func() {
				a.viewSidebar()
			})
			a.viewMainStage()
		})
}

func (a *App) viewSidebar() {
	ui.Column().
		Style(
			s.Width(SidebarW), s.Height(s.Fill), s.NoShrink(true),
			s.Background(colPanelBg),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(colBorder),
			s.Padding(14), s.Gap(12),
		).
		Children(func() {
			// Brand header + Sub/Dub segmented toggle
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("Anime Watcher").Style(stTitle)
				ui.Spacer()
				a.viewModeToggle()
			})

			// Search bar row
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ti := ui.TextInput(a.searchQuery).
					Placeholder("Search anime...").
					OnSubmit(func() { a.SubmitSearch() })
				ti.Style(
					s.Grow(1), s.MinWidth(60),
					s.Background(colCardBg), s.TextColor(colTextPri),
					s.BorderColor(colBorder), s.Radius(6), s.Padding(6, 10),
				).Ref(&a.searchInput)

				ui.Show(func() bool {
					return len(a.results.Get()) > 0 || a.searchQuery.Get() != ""
				}, func() {
					ui.Button("×").
						Label("Clear search").
						Style(stBtnGhost, s.Padding(5, 8)).
						OnClick(func() { a.ClearSearch() })
				})

				ui.PrimaryButton(func() string {
					if a.loadingSearch.Get() {
						return "..."
					}
					return "Go"
				}).
					Style(stBtnPrimary).
					Disabled(a.loadingSearch).
					OnClick(func() { a.SubmitSearch() })
			})

			// Results / Episodes tab switcher (shown once an anime is selected)
			ui.Show(func() bool { return a.currentAnime.Get() != nil }, func() {
				a.viewSidebarTabs()
			})

			// Sidebar body
			ui.Show(func() bool { return a.tab.Get() == TabResults },
				func() { a.viewResultsOrRecent() },
				func() { a.viewEpisodesPanel() },
			)
		})
}

func (a *App) viewModeToggle() {
	ui.Row().
		Style(
			s.Background(colCardBg), s.Radius(7), s.Padding(2),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(2), s.NoShrink(true),
		).
		Children(func() {
			seg := func(label string, m PlayMode) {
				ui.Button(label).
					Style(
						s.Padding(4, 10), s.Radius(5), s.FontSize(12), s.FontWeight(s.Medium),
						s.BorderWidth(0), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if a.mode.Get() == m {
								return colAccent
							}
							return s.Transparent
						}),
						s.TextColor(func() s.Color {
							if a.mode.Get() == m {
								return s.RGB(255, 255, 255)
							}
							return colTextMuted
						}),
					).
					OnClick(func() { a.SetMode(m) })
			}
			seg("Sub", ModeSub)
			seg("Dub", ModeDub)
		})
}

func (a *App) viewSidebarTabs() {
	ui.Row().
		Style(
			s.Width(s.Fill), s.Background(colCardBg), s.Radius(7), s.Padding(2),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(2),
		).
		Children(func() {
			tabBtn := func(labelFn func() string, t SidebarTab) {
				ui.Button(labelFn).
					Style(
						s.Grow(1), s.Padding(5, 8), s.Radius(5), s.FontSize(12), s.FontWeight(s.Medium),
						s.BorderWidth(0), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if a.tab.Get() == t {
								return colAccent
							}
							return s.Transparent
						}),
						s.TextColor(func() s.Color {
							if a.tab.Get() == t {
								return s.RGB(255, 255, 255)
							}
							return colTextMuted
						}),
					).
					OnClick(func() { a.tab.Set(t) })
			}
			tabBtn(func() string {
				if r := a.results.Get(); len(r) > 0 {
					return fmt.Sprintf("Results (%d)", len(r))
				}
				return fmt.Sprintf("Recent (%d)", len(a.historyEntries.Get()))
			}, TabResults)
			tabBtn(func() string {
				return fmt.Sprintf("Episodes (%d)", len(a.episodes.Get()))
			}, TabEpisodes)
		})
}

func (a *App) viewResultsOrRecent() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Show(func() bool {
			return a.errorText.Get() != "" && len(a.results.Get()) == 0
		}, func() {
			ui.Text(a.errorText).Style(stErr)
		})

		ui.Show(func() bool { return len(a.results.Get()) == 0 },
			func() { a.viewRecentList() },
			func() { a.viewSearchResultsList() },
		)
	})
}

func (a *App) viewRecentList() {
	ui.Show(a.loadingSearch,
		func() {
			ui.Text("Searching miruro.cx...").Style(stMuted)
		},
		func() {
			ui.Text("Recently Played").Style(stHeading)
			ui.Show(func() bool { return len(a.historyEntries.Get()) == 0 },
				func() {
					ui.Column().
						Style(
							s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(14),
						).
						Children(func() {
							ui.Text("No recently watched shows yet. Search for an anime above to start watching.").Style(stMuted)
						})
				},
				func() {
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.For(a.historyEntries, func(h history.Entry) string { return h.ID }, func(h history.Entry) {
								a.viewHistoryCard(h)
							})
						})
					})
				},
			)
		},
	)
}

func (a *App) viewHistoryCard(h history.Entry) {
	id := h.ID
	entryFn := func() history.Entry {
		if found, ok := history.Find(a.historyEntries.Get(), id); ok {
			return found
		}
		return h
	}
	isSel := func() bool {
		cur := a.currentAnime.Get()
		return cur != nil && cur.ID == id
	}

	ui.Row().
		Label("Resume "+h.Title).
		Style(
			s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Radius(10),
			s.BorderWidth(1), s.Padding(8), s.Cursor(s.CursorPointer),
			s.Background(colCardBg),
			s.BorderColor(colBorder),
			s.Hover(s.Background(colCardHover)),
			s.When(isSel, s.Background(colAccentSoft), s.BorderColor(colAccent), s.Hover(s.Background(colAccentSoft))),
		).
		OnClick(func() { a.ResumeHistory(entryFn()) }).
		Children(func() {
			a.viewPoster(h.CoverURL, h.Title, 46, 64)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(truncateText(h.Title, 48)).Style(stBody)
				ui.Text(func() string {
					cur := entryFn()
					modeLbl := "Sub"
					if cur.Mode == "dub" {
						modeLbl = "Dub"
					}
					if cur.PositionSec >= 3 && cur.DurationSec > 0 {
						return fmt.Sprintf("Ep %s · %s / %s · %s", cur.Episode, FormatTime(cur.PositionSec), FormatTime(cur.DurationSec), modeLbl)
					}
					if cur.PositionSec >= 3 {
						return fmt.Sprintf("Ep %s · %s · %s", cur.Episode, FormatTime(cur.PositionSec), modeLbl)
					}
					return fmt.Sprintf("Ep %s · %s", cur.Episode, modeLbl)
				}).Style(stAccentLbl)

				ui.Show(func() bool { return entryFn().DurationSec > 0 }, func() {
					ui.Box().
						Style(
							s.Width(s.Fill), s.Height(3), s.Radius(2),
							s.Background(colBorder), s.Overflow(s.Clip),
						).
						Children(func() {
							ui.Box().Style(
								s.Height(s.Fill), s.Radius(2), s.Background(colAccent),
								s.Width(func() s.Length {
									cur := entryFn()
									if cur.DurationSec <= 0 {
										return s.Percent(0)
									}
									pct := float32(cur.PositionSec / cur.DurationSec * 100)
									return s.Percent(max(0, min(pct, 100)))
								}),
							)
						})
				})
			})
		})
}

func (a *App) viewSearchResultsList() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.For(a.results, func(it miruro.AnimeItem) string { return it.ID }, func(item miruro.AnimeItem) {
				a.viewSearchResultCard(item)
			})
		})
	})
}

func (a *App) viewSearchResultCard(item miruro.AnimeItem) {
	isSel := func() bool {
		cur := a.currentAnime.Get()
		return cur != nil && cur.ID == item.ID
	}

	fmtStr := item.Format
	if fmtStr == "" {
		fmtStr = "ANIME"
	}
	yrStr := ""
	if item.Year > 0 {
		yrStr = fmt.Sprintf(" · %d", item.Year)
	}
	epN := item.SubCount
	if epN == 0 {
		epN = item.EpCount
	}
	epStr := ""
	if epN > 0 {
		epStr = fmt.Sprintf(" · %d ep", epN)
	}

	ui.Row().
		Label(item.Title).
		Style(
			s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Radius(10),
			s.BorderWidth(1), s.Padding(8), s.Cursor(s.CursorPointer),
			s.Background(colCardBg),
			s.BorderColor(colBorder),
			s.Hover(s.Background(colCardHover)),
			s.When(isSel, s.Background(colAccentSoft), s.BorderColor(colAccent), s.Hover(s.Background(colAccentSoft))),
		).
		OnClick(func() { a.SelectAnime(item) }).
		Children(func() {
			a.viewPoster(item.CoverURL, item.Title, 46, 64)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(truncateText(item.Title, 48)).Style(stBody)
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(fmtStr + yrStr + epStr).Style(stMuted)
					if item.Score > 0 {
						ui.Text(fmt.Sprintf("★ %d", item.Score)).Style(stScore)
					}
				})
				ui.Show(func() bool {
					h, ok := history.Find(a.historyEntries.Get(), item.ID)
					return ok && h.Episode != ""
				}, func() {
					ui.Text(func() string {
						if h, ok := history.Find(a.historyEntries.Get(), item.ID); ok && h.Episode != "" {
							return "Resume Ep " + h.Episode
						}
						return ""
					}).Style(stAccentLbl)
				})
			})
		})
}

func (a *App) viewPoster(coverURL, title string, w, h float32) {
	ui.Column().
		Style(
			s.Width(w), s.Height(h), s.NoShrink(true),
			s.Background(colPosterBg), s.Radius(6), s.Overflow(s.Clip),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Show(func() bool {
				if coverURL == "" {
					return false
				}
				return a.covers.Get()[coverURL] != nil
			},
				func() {
					ui.Image(func() ui.ImageSource {
						if bmp := a.covers.Get()[coverURL]; bmp != nil {
							return bmp
						}
						return nil
					}).Fit(ui.Cover).Style(s.Width(w), s.Height(h))
				},
				func() {
					ui.Text(monogramOf(title)).Style(stHeading)
				},
			)
		})
}

func (a *App) viewEpisodesPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			item := a.currentAnime.Get()
			if item == nil {
				ui.Text("No anime selected").Style(stMuted)
				return
			}
			ui.Column().
				Style(
					s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(10), s.Gap(6),
				).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
						a.viewPoster(item.CoverURL, item.Title, 52, 74)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(item.Title).Style(stHeading)
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								if item.Year > 0 {
									ui.Text(fmt.Sprintf("%d", item.Year)).Style(stMuted)
								}
								if item.Format != "" {
									ui.Text(item.Format).Style(stMuted)
								}
								if item.Score > 0 {
									ui.Text(fmt.Sprintf("★ %d", item.Score)).Style(stScore)
								}
							})
							if item.Description != "" {
								ui.Text(truncateText(item.Description, 120)).Style(stMuted)
							}
						})
					})
				})
		})

		ui.Show(a.loadingEpisodes,
			func() { ui.Text("Fetching episode list...").Style(stMuted) },
			func() {
				ui.Show(func() bool { return len(a.episodes.Get()) == 0 },
					func() { ui.Text("No episodes found yet.").Style(stMuted) },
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
			},
		)
	})
}

func (a *App) viewMainStage() {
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
						a.viewTopbar(true)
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
			// Windowed: stacked Topbar + Video Stage + Controls Dock
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				a.viewTopbar(false)
				a.viewVideoStage()
				a.viewPlayerControls(false)
			})
		},
	)
}

func (a *App) viewTopbar(floating bool) {
	bg := colPanelBg
	bw := float32(1)
	if floating {
		bg = colHudBg
		bw = 0
	}
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(48), s.NoShrink(true),
			s.Background(bg), s.BorderWidth(0, 0, bw, 0), s.BorderColor(colBorder),
			s.Padding(8, 14), s.Align(s.Center), s.Gap(10),
		).
		Children(func() {
			ui.Button(func() string {
				if a.sidebarOpen.Get() {
					return "Hide"
				}
				return "Browse"
			}).Style(stBtnGhost).OnClick(func() { a.ToggleSidebar() })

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
				return "Select an anime to start watching"
			}).Style(stHeading, s.Grow(1), s.MinWidth(0))

			// Live status pill
			ui.Row().
				Style(
					s.Radius(999), s.BorderWidth(1), s.BorderColor(colBorder),
					s.Padding(4, 10), s.Align(s.Center), s.NoShrink(true),
					s.Background(func() s.Color {
						b := a.playerBadge()
						if b == "Playing" {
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

func (a *App) viewVideoStage() {
	stage := ui.Column().
		Focusable().
		Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(colStageBg), s.Overflow(s.Clip),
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
	hasDur := func() bool { return a.mpvStatus.Get().Duration > 0 }
	canTogglePlay := func() bool {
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
					return a.mpvStatus.Get().EOF && hasNext()
				}, stBtnPrimary),
			).
			Disabled(func() bool { return !hasNext() }).
			OnClick(func() { a.NextEpisode() })

		ui.Text(func() string {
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

		// CC subtitle toggle
		ui.Button(func() string {
			if a.mpvStatus.Get().SubVisible {
				return "CC On"
			}
			return "CC Off"
		}).
			Style(
				stBtnGhost,
				s.When(func() bool { return a.mpvStatus.Get().SubVisible }, stBtnSecondary),
			).
			OnClick(func() { a.ToggleSub() })

		// Volume controls
		ui.Button("-").Label("Volume down").Style(stBtnGhost, s.Padding(5, 8)).OnClick(func() { a.AdjustVolume(-10) })
		ui.Text(func() string {
			if a.mpvStatus.Get().Muted {
				return "Muted"
			}
			return fmt.Sprintf("%.0f%%", a.volume.Get())
		}).Style(stMono, s.Width(44), s.TextAlign(s.Center), s.NoShrink(true))
		ui.Button("+").Label("Volume up").Style(stBtnGhost, s.Padding(5, 8)).OnClick(func() { a.AdjustVolume(10) })
		ui.Button(func() string {
			if a.mpvStatus.Get().Muted {
				return "Unmute"
			}
			return "Mute"
		}).Style(stBtnGhost).OnClick(func() { a.ToggleMute() })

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
