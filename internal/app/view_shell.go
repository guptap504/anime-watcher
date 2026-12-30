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
		if a.playerSettingsOpen.Peek() {
			a.playerSettingsOpen.Set(false)
			a.resetHUDTimer()
		} else if a.fullscreen.Peek() {
			a.ExitFullscreen()
		} else if a.castDialogOpen.Peek() {
			a.CloseCastPicker()
		} else if a.mangaDetailOpen.Peek() {
			a.CloseMangaDetail()
		} else if a.detailOpen.Peek() {
			a.CloseDetail()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.FocusSearch() })
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if a.page.Peek() == PageWatch {
			a.ToggleDrawer()
		} else if a.page.Peek() == PageRead {
			a.mangaDrawerOpen.Set(!a.mangaDrawerOpen.Peek())
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() { a.Quit() })

	// Playback & Reader shortcuts (YouTube-style in Watch Mode when no modal is open)
	inWatch := func() bool {
		return a.page.Peek() == PageWatch && !a.detailOpen.Peek() && !a.castDialogOpen.Peek()
	}
	inRead := func() bool {
		return a.page.Peek() == PageRead && !a.mangaDetailOpen.Peek()
	}
	ui.Shortcut(0, ui.KeySpace, func() {
		if inWatch() {
			a.BumpHUD()
			a.TogglePause()
		} else if inRead() {
			a.NextMangaPage()
		}
	})
	ui.Shortcut(0, ui.KeyK, func() {
		if inWatch() {
			a.BumpHUD()
			a.TogglePause()
		}
	})
	ui.Shortcut(0, ui.KeyJ, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(-10)
		}
	})
	ui.Shortcut(0, ui.KeyL, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(10)
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(-5)
		} else if inRead() {
			a.PrevMangaPage()
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if inWatch() {
			a.BumpHUD()
			a.SeekRel(5)
		} else if inRead() {
			a.NextMangaPage()
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if inWatch() {
			a.BumpHUD()
			a.AdjustVolume(5)
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if inWatch() {
			a.BumpHUD()
			a.AdjustVolume(-5)
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleMute()
		}
	})
	ui.Shortcut(0, ui.KeyC, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleSub()
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleSub()
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if inWatch() || inRead() {
			a.ToggleFullscreen()
		}
	})
	ui.Shortcut(0, ui.KeyT, func() {
		if inWatch() {
			a.BumpHUD()
			a.ToggleDrawer()
		}
	})
	ui.Shortcut(0, ui.KeyI, func() {
		if inWatch() || a.pipOpen.Peek() {
			a.TogglePiP()
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyN, func() {
		if inWatch() {
			a.BumpHUD()
			a.NextEpisode()
		}
	})
	ui.Shortcut(0, ui.KeyN, func() {
		if inWatch() {
			a.BumpHUD()
			a.NextEpisode()
		} else if inRead() {
			a.NextMangaChapter()
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyP, func() {
		if inWatch() {
			a.BumpHUD()
			a.PrevEpisode()
		}
	})
	ui.Shortcut(0, ui.KeyP, func() {
		if inWatch() {
			a.BumpHUD()
			a.PrevEpisode()
		} else if inRead() {
			a.PrevMangaChapter()
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyPeriod, func() {
		if inWatch() {
			a.BumpHUD()
			a.StepPlaybackSpeed(1)
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyComma, func() {
		if inWatch() {
			a.BumpHUD()
			a.StepPlaybackSpeed(-1)
		}
	})
	ui.Shortcut(0, ui.KeyPeriod, func() {
		if inWatch() {
			a.BumpHUD()
			a.FrameStep(1)
		}
	})
	ui.Shortcut(0, ui.KeyComma, func() {
		if inWatch() {
			a.BumpHUD()
			a.FrameStep(-1)
		}
	})
	digitKeys := [10]ui.Key{
		ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4,
		ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9,
	}
	for d, k := range digitKeys {
		pct := d * 10
		ui.Shortcut(0, k, func() {
			if inWatch() {
				a.SeekToPercent(pct)
			}
		})
	}

	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colAppBg)).
		OnPointerMove(func(_, _ float32) { a.BumpHUD() }).
		Children(func() {
			ui.Show(func() bool { return a.page.Get() == PageWatch },
				func() {
					a.viewWatchMode()
				},
				func() {
					ui.Show(func() bool { return a.page.Get() == PageRead },
						func() {
							a.viewMangaReader()
						},
						func() {
							a.viewBrowseShell()
						},
					)
				},
			)
		})

	// Global dialogs
	a.viewDetailDialog()
	a.viewMangaDetailDialog()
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
	type browseKey struct {
		kind ContentKind
		page Page
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		a.viewTopNavbar()

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(func() browseKey {
				return browseKey{kind: a.contentKind.Get(), page: a.page.Get()}
			}, func(bk browseKey) {
				if bk.kind == KindManga {
					switch bk.page {
					case PageHome:
						a.viewMangaHomePage()
					case PageSubscribed:
						a.viewMangaSubscribedPage()
					case PageHistory:
						a.viewMangaHistoryPage()
					case PageSearch:
						a.viewMangaSearchPage()
					}
					return
				}
				switch bk.page {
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

			// Anime | Manga segmented switcher
			a.viewContentKindToggle()

			// Primary nav tabs
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				a.viewNavTab("Home", PageHome, nil)
				a.viewNavTab("Subscribed", PageSubscribed, func() int {
					if a.contentKind.Get() == KindManga {
						return a.TotalNewSubscribedMangaChapters()
					}
					return a.TotalNewSubscribedEpisodes()
				})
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

			// Now Playing / Now Reading mini-pill
			ui.Show(func() bool {
				if a.contentKind.Get() == KindManga {
					return a.currentManga.Get() != nil
				}
				return a.currentAnime.Get() != nil
			}, func() {
				ui.Button(func() string {
					if a.contentKind.Get() == KindManga {
						if cur := a.currentManga.Get(); cur != nil {
							return "📖 " + truncateText(cur.Title, 18)
						}
						return ""
					}
					if cur := a.currentAnime.Get(); cur != nil {
						return "▶ " + truncateText(cur.Title, 18)
					}
					return ""
				}).
					Label("Return to player").
					Style(
						s.Padding(5, 11), s.Radius(999), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.Background(colAccentSoft), s.TextColor(colWhite),
						s.BorderWidth(1), s.BorderColor(colAccent), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(colAccent)),
					).
					OnClick(func() {
						if a.contentKind.Peek() == KindManga {
							a.ReturnToReader()
						} else {
							a.ReturnToPlayer()
						}
					})
			})

			// Search bar
			ui.Row().
				Style(
					s.Width(250), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
					s.Background(colCardBg), s.Radius(8),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(2, 6, 2, 10),
				).
				Children(func() {
					ti := ui.TextInput(a.searchQuery).
						Placeholder("Search... (" + cmdKey("K") + ")").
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
						if a.loadingSearch.Get() || a.mangaLoadingSearch.Get() {
							return "..."
						}
						return "Go"
					}).
						Style(stBtnPrimary, s.Padding(4, 10), s.FontSize(11.5)).
						Disabled(func() bool { return a.loadingSearch.Get() || a.mangaLoadingSearch.Get() }).
						OnClick(func() { a.SubmitSearch() })
				})

			// Global Sub / Dub toggle (Anime mode only)
			ui.Show(func() bool { return a.contentKind.Get() == KindAnime }, func() {
				a.viewModeToggle()
			})

			// Top-right hamburger menu
			a.viewHamburgerMenu()
		})
}

func (a *App) viewHamburgerMenu() {
	anchor := ui.Box().
		Label("Open menu").
		Style(
			s.Width(34), s.Height(34), s.Radius(8), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25))),
			s.When(a.menuOpen, s.Background(colCardHover), s.BorderColor(colAccent)),
		).
		OnClick(func() { a.ToggleAppMenu() }).
		Children(func() {
			ui.Text("☰").Style(
				s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(colTextPri),
				s.LineHeight(1), s.TextAlign(s.Center),
				s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
			)
		})

	menuItem := func(label string, rightHint func() string, danger bool, onClick func()) {
		txtCol := colTextPri
		hovBg := colCardHover
		if danger {
			txtCol = colDanger
			hovBg = colDangerPill
		}
		ui.Row().
			Label(label).
			Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Radius(7),
				s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
				s.Background(s.Transparent),
				s.Hover(s.Background(hovBg)),
			).
			OnClick(onClick).
			Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(txtCol), s.Grow(1))
				if rightHint != nil {
					ui.Text(rightHint).Style(stMuted, s.NoShrink(true))
				}
			})
	}

	divider := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colBorder), s.Margin(4, 0))
	}

	ui.Popover(anchor, a.menuOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(256), s.Background(colModalBg), s.Radius(12),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(6),
			s.Shadow(cardShadow),
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			// Refresh feeds & schedules
			menuItem("Refresh Library", nil, false, func() {
				a.RefreshAllFeeds()
			})

			// Chromecast device picker
			menuItem("Cast to TV…", func() string {
				if cs := a.castStatus.Get(); cs.Connected {
					return truncateText(cs.Device.DisplayName(), 12)
				}
				return ""
			}, false, func() {
				a.menuOpen.Set(false)
				a.OpenCastPicker()
			})

			divider()

			// Clear Image Cache with live size readout
			menuItem("Clear Image Cache", func() string {
				return a.cacheUsageText.Get()
			}, false, func() {
				a.ClearImageCache()
			})

			// Clear History (context-aware for Anime vs Manga)
			if a.contentKind.Peek() == KindManga {
				menuItem("Clear Reading History", nil, true, func() {
					a.menuOpen.Set(false)
					a.ClearAllMangaHistory()
				})
			} else {
				menuItem("Clear Watch History", nil, true, func() {
					a.menuOpen.Set(false)
					a.RequestClearHistory()
				})
			}

			divider()

			// Auto-updater check
			if a.hooks.CheckUpdates != nil {
				menuItem("Check for Updates…", nil, false, func() {
					a.menuOpen.Set(false)
					a.CheckForUpdates()
				})
			}

			// Quit
			menuItem("Quit Anime Watcher", func() string { return cmdKey("Q") }, false, func() {
				a.menuOpen.Set(false)
				a.Quit()
			})
		})
	}, ui.Placement{
		Side:           ui.SideBottom,
		Align:          s.End,
		Offset:         8,
		SwallowOutside: true,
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

func (a *App) viewContentKindToggle() {
	ui.Row().
		Style(
			s.Background(colCardBg), s.Radius(8), s.Padding(2),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(2), s.NoShrink(true),
		).
		Children(func() {
			seg := func(label string, k ContentKind) {
				ui.Button(label).
					Label("Switch to "+label).
					Style(
						s.Padding(5, 11), s.Radius(6), s.FontSize(12), s.FontWeight(s.Semibold),
						s.BorderWidth(0), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if a.contentKind.Get() == k {
								return colAccent
							}
							return s.Transparent
						}),
						s.TextColor(func() s.Color {
							if a.contentKind.Get() == k {
								return colWhite
							}
							return colTextMuted
						}),
					).
					OnClick(func() { a.SetContentKind(k) })
			}
			seg("Anime", KindAnime)
			seg("Manga", KindManga)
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
