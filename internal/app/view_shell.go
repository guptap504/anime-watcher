package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View builds the declarative Netflix-style MyGo native UI element tree once; updates flow through signals.
func (a *App) View() {
	ctx := ui.Current()
	a.uiCtx = ctx
	ctx.SetTheme(CustomDarkTheme())
	a.StartBackground()

	// Global keyboard shortcuts
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.fullscreen.Peek() {
			a.ExitFullscreen()
		} else if a.castDialogOpen.Peek() {
			a.CloseCastPicker()
		} else if a.detailOpen.Peek() {
			a.CloseDetail()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if a.page.Peek() == PageWatch {
			a.ToggleDrawer()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() { a.Quit() })

	// Playback shortcuts (only active in Watch Mode when no modal is open)
	inWatch := func() bool {
		return a.page.Peek() == PageWatch && !a.detailOpen.Peek() && !a.castDialogOpen.Peek()
	}
	ui.Shortcut(0, ui.KeySpace, func() {
		if inWatch() {
			a.BumpHUD()
			a.TogglePause()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(-10)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(10)
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if inWatch() {
			a.BumpHUD()
			a.AdjustVolume(10)
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if inWatch() {
			a.BumpHUD()
			a.AdjustVolume(-10)
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleMute()
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleSub()
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if inWatch() {
			a.ToggleFullscreen()
		}
	})
	ui.Shortcut(0, ui.KeyN, func() {
		if inWatch() {
			a.BumpHUD()
			a.NextEpisode()
		}
	})
	ui.Shortcut(0, ui.KeyP, func() {
		if inWatch() {
			a.BumpHUD()
			a.PrevEpisode()
		}
	})

	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colAppBg)).
		OnPointerMove(func(_, _ float32) { a.BumpHUD() }).
		Children(func() {
			ui.Show(func() bool { return a.page.Get() == PageWatch },
				func() {
					a.viewWatchMode()
				},
				func() {
					a.viewBrowseShell()
				},
			)
		})

	// Global dialogs
	a.viewDetailDialog()
	a.viewCastDialog()
	ui.AlertDialog(
		a.confirmClearHistory,
		"Clear Watch History?",
		"This removes all Continue Watching progress and watch history entries.",
		ui.AlertButton{Label: "Cancel"},
		ui.AlertButton{Label: "Clear History", Destructive: true, OnClick: func() { a.ClearAllHistory() }},
	)
}

func (a *App) viewBrowseShell() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		a.viewTopNavbar()

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(a.page.Get, func(p Page) {
				switch p {
				case PageHome:
					a.viewHomePage()
				case PageSubscribed:
					a.viewSubscribedPage()
				case PageHistory:
					a.viewHistoryPage()
				case PageSearch:
					a.viewSearchPage()
				}
			})
		})
	})
}

func (a *App) viewTopNavbar() {
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(58), s.NoShrink(true),
			s.Background(colNavBg),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorderSub),
			s.Padding(0, 24), s.Align(s.Center), s.Gap(18),
		).
		Children(func() {
			// Brand logo
			ui.Button("ANIME WATCHER").
				Label("Go Home").
				Style(
					stBrand, s.Background(s.Transparent), s.BorderWidth(0),
					s.Padding(4, 2), s.Cursor(s.CursorPointer), s.NoShrink(true),
				).
				OnClick(func() { a.Navigate(PageHome) })

			// Primary nav tabs
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				a.viewNavTab("Home", PageHome, nil)
				a.viewNavTab("Subscribed", PageSubscribed, func() int { return a.TotalNewSubscribedEpisodes() })
				a.viewNavTab("History", PageHistory, nil)
			})

			ui.Spacer()

			// Cast status pill in Browse Mode when connected
			ui.Show(func() bool { return a.castStatus.Get().Connected }, func() {
				ui.Button(func() string {
					return "Cast · " + truncateText(a.castStatus.Get().Device.DisplayName(), 16)
				}).
					Label("Manage Cast").
					Style(
						s.Padding(5, 11), s.Radius(999), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.Background(colGreenPill), s.TextColor(colWhite),
						s.BorderWidth(1), s.BorderColor(colGreen), s.Cursor(s.CursorPointer),
					).
					OnClick(func() { a.OpenCastPicker() })
			})

			// Now Playing mini-pill (returns straight to Watch Mode if a show is loaded)
			ui.Show(func() bool { return a.currentAnime.Get() != nil }, func() {
				ui.Button(func() string {
					cur := a.currentAnime.Get()
					if cur == nil {
						return ""
					}
					return "▶ " + truncateText(cur.Title, 20)
				}).
					Label("Return to player").
					Style(
						s.Padding(5, 11), s.Radius(999), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.Background(colAccentSoft), s.TextColor(colWhite),
						s.BorderWidth(1), s.BorderColor(colAccent), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(colAccent)),
					).
					OnClick(func() { a.ReturnToPlayer() })
			})

			// Search bar
			ui.Row().
				Style(
					s.Width(270), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
					s.Background(colCardBg), s.Radius(8),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(2, 6, 2, 10),
				).
				Children(func() {
					ti := ui.TextInput(a.searchQuery).
						Placeholder("Search anime... (⌘K)").
						OnSubmit(func() { a.SubmitSearch() })
					ti.Style(
						s.Grow(1), s.MinWidth(80),
						s.Background(s.Transparent), s.TextColor(colTextPri),
						s.BorderWidth(0), s.Padding(5, 2), s.FontSize(12.5),
					).Ref(&a.searchInput)

					ui.Show(func() bool {
						return a.searchQuery.Get() != "" || a.page.Get() == PageSearch
					}, func() {
						ui.Button("×").
							Label("Clear search").
							Style(stBtnGhost, s.Padding(3, 6), s.FontSize(13)).
							OnClick(func() { a.ClearSearch() })
					})

					ui.Button(func() string {
						if a.loadingSearch.Get() {
							return "..."
						}
						return "Go"
					}).
						Style(stBtnPrimary, s.Padding(4, 10), s.FontSize(11.5)).
						Disabled(a.loadingSearch).
						OnClick(func() { a.SubmitSearch() })
				})

			// Global Sub / Dub toggle
			a.viewModeToggle()

			// Cross-platform Check for Updates button (useful on Windows/Linux alongside macOS menu)
			if a.hooks.CheckUpdates != nil {
				ui.Button("↻").
					Label("Check for Updates").
					Style(stBtnGhost, s.Padding(5, 8), s.FontSize(14), s.TextColor(colTextMuted)).
					OnClick(func() { a.CheckForUpdates() })
			}
		})
}

func (a *App) viewNavTab(label string, target Page, badgeFn func() int) {
	isActive := func() bool { return a.page.Get() == target }
	ui.Row().
		Label(label).
		Style(
			s.Padding(6, 12), s.Radius(7), s.Align(s.Center), s.Gap(6),
			s.Cursor(s.CursorPointer), s.NoShrink(true),
			s.Background(s.Transparent),
			s.Hover(s.Background(colCardBg)),
			s.When(isActive, s.Background(colCardBg)),
		).
		OnClick(func() { a.Navigate(target) }).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(13.5), s.FontWeight(s.Medium),
				s.TextColor(func() s.Color {
					if isActive() {
						return colWhite
					}
					return colTextMuted
				}),
				s.When(isActive, s.FontWeight(s.Semibold)),
			)
			if badgeFn != nil {
				ui.Show(func() bool { return badgeFn() > 0 }, func() {
					ui.Box().
						Style(
							s.Background(colAccent), s.Radius(999), s.Padding(1, 6),
							s.Align(s.Center), s.Justify(s.Center),
						).
						Children(func() {
							ui.Text(func() string {
								return fmt.Sprintf("%d", badgeFn())
							}).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
						})
				})
			}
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
						s.Padding(4, 10), s.Radius(5), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.BorderWidth(0), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if a.mode.Get() == m {
								return colAccent
							}
							return s.Transparent
						}),
						s.TextColor(func() s.Color {
							if a.mode.Get() == m {
								return colWhite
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

// viewPoster renders a poster image from the cache with a clean monogram fallback.
func (a *App) viewPoster(coverURL, title string, w, h float32, radius float32) {
	ui.Column().
		Style(
			s.Width(w), s.Height(h), s.NoShrink(true),
			s.Background(colPosterBg), s.Radius(radius), s.Overflow(s.Clip),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Show(func() bool { return a.imageFor(coverURL, posterCacheDim) != nil },
				func() {
					ui.Image(func() ui.ImageSource {
						if bmp := a.imageFor(coverURL, posterCacheDim); bmp != nil {
							return bmp
						}
						return nil
					}).Fit(ui.Cover).Style(s.Width(w), s.Height(h))
				},
				func() {
					ui.Text(monogramOf(title)).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(colTextMuted))
				},
			)
		})
}
