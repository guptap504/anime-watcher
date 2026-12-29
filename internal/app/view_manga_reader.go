package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewMangaReader() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colStageBg)).Children(func() {
		a.viewReaderTopbar()

		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			a.viewReaderCanvas()
			ui.Show(a.mangaDrawerOpen, func() {
				a.viewChaptersDrawer()
			})
		})

		a.viewReaderBottomBar()
	})
}

func (a *App) viewReaderTopbar() {
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(52), s.NoShrink(true),
			s.Background(colPanelBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder),
			s.Padding(8, 16), s.Align(s.Center), s.Gap(10),
		).
		Children(func() {
			ui.Button("← Back").
				Label("Back from reader").
				Style(stBtnSecondary).
				OnClick(func() { a.BackFromReader() })

			ui.Text(func() string {
				m := a.currentManga.Get()
				chs := a.mangaChapters.Get()
				idx := a.selectedChapter.Get()
				if m != nil && idx >= 0 && idx < len(chs) {
					ch := chs[idx]
					if ch.Title != "" {
						return truncateText(fmt.Sprintf("%s — Ch %s: %s", m.Title, ch.Chapter, ch.Title), 62)
					}
					return truncateText(fmt.Sprintf("%s — Chapter %s", m.Title, ch.Chapter), 62)
				}
				if m != nil {
					return truncateText(m.Title, 62)
				}
				return "Manga Reader"
			}).Style(stHeading, s.Grow(1), s.MinWidth(0))

			// Subscribe toggle
			ui.Show(func() bool { return a.currentManga.Get() != nil }, func() {
				ui.Button(func() string {
					if m := a.currentManga.Get(); m != nil && a.IsMangaSubscribed(m.ID) {
						return "✓ Subscribed"
					}
					return "+ Subscribe"
				}).
					Style(
						stBtnGhost,
						s.When(func() bool {
							m := a.currentManga.Get()
							return m != nil && a.IsMangaSubscribed(m.ID)
						}, s.Background(colGreenPill), s.TextColor(colWhite)),
					).
					OnClick(func() {
						if m := a.currentManga.Peek(); m != nil {
							a.ToggleMangaSubscribe(*m)
						}
					})
			})

			// Single Page / Vertical Scroll toggle
			ui.Row().
				Style(s.Background(colCardBg), s.Radius(7), s.Padding(2), s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(2), s.NoShrink(true)).
				Children(func() {
					seg := func(lbl string, mode ReaderMode) {
						ui.Button(lbl).
							Style(
								s.Padding(4, 10), s.Radius(5), s.FontSize(11.5), s.FontWeight(s.Semibold),
								s.BorderWidth(0), s.Cursor(s.CursorPointer),
								s.Background(func() s.Color {
									if a.readerMode.Get() == mode {
										return colAccent
									}
									return s.Transparent
								}),
								s.TextColor(func() s.Color {
									if a.readerMode.Get() == mode {
										return colWhite
									}
									return colTextMuted
								}),
							).
							OnClick(func() { a.SetReaderMode(mode) })
					}
					seg("Page", ReaderSinglePage)
					seg("Scroll", ReaderVerticalScroll)
				})

			// Chapters drawer toggle
			ui.Button(func() string {
				if a.mangaDrawerOpen.Get() {
					return "Hide Chs"
				}
				if n := len(a.mangaChapters.Get()); n > 0 {
					return fmt.Sprintf("Chapters (%d)", n)
				}
				return "Chapters"
			}).
				Style(stBtnSecondary).
				OnClick(func() { a.mangaDrawerOpen.Set(!a.mangaDrawerOpen.Peek()) })

			ui.Button(func() string {
				if a.fullscreen.Get() {
					return "Exit FS"
				}
				return "Full"
			}).Style(stBtnSecondary).OnClick(func() { a.ToggleFullscreen() })
		})
}

func (a *App) viewReaderCanvas() {
	ui.Column().
		Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(colStageBg), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() {
			ui.Show(a.mangaLoadingPages,
				func() {
					ui.Text("Loading chapter pages...").Style(stTitle)
				},
				func() {
					ui.Show(func() bool { return a.mangaReaderError.Get() != "" },
						func() {
							ui.Column().
								Style(s.Width(440), s.Background(colPanelBg), s.Radius(14), s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(24), s.Gap(10), s.Align(s.Center)).
								Children(func() {
									ui.Text("Could Not Load Chapter").Style(stTitle)
									ui.Text(a.mangaReaderError).Style(stErr, s.TextAlign(s.Center))
								})
						},
						func() {
							ui.Show(func() bool { return a.readerMode.Get() == ReaderVerticalScroll },
								func() { a.viewVerticalScrollReader() },
								func() { a.viewSinglePageReader() },
							)
						},
					)
				},
			)
		})
}

func (a *App) viewSinglePageReader() {
	var stageBox ui.Element
	box := ui.Box().
		Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
		).
		Ref(&stageBox)

	box.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			w := stageBox.LayoutBounds().W
			if w > 0 && ev.X < w*0.33 {
				a.PrevMangaPage()
			} else {
				a.NextMangaPage()
			}
		}
	})

	box.Children(func() {
		ui.Dynamic(func() {
			urls := a.mangaPageURLs.Get()
			pIdx := a.mangaPageIndex.Get()
			if len(urls) == 0 || pIdx < 0 || pIdx >= len(urls) {
				ui.Text("No pages available").Style(stMuted)
				return
			}
			u := urls[pIdx]
			if bmp := a.imageFor(u, mangaPageCacheDim); bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Column().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(fmt.Sprintf("Loading page %d of %d...", pIdx+1, len(urls))).Style(stHeading)
					ui.Text("Tip: ← / → or click left/right to turn pages · N / P for chapters").Style(stMuted)
				})
			}
		})
	})
}

func (a *App) viewVerticalScrollReader() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(16, 0, 36, 0)).Children(func() {
			ui.Dynamic(func() {
				urls := a.mangaPageURLs.Get()
				for i, pageURL := range urls {
					idx := i
					u := pageURL
					ui.Box().
						Style(s.Width(860), s.MaxWidth(s.Percent(94)), s.MinHeight(420), s.Background(colPanelBg), s.Align(s.Center), s.Justify(s.Center)).
						OnClick(func() { a.updateMangaPageHistory(idx, len(urls)) }).
						Children(func() {
							ui.Show(func() bool { return a.imageFor(u, mangaPageCacheDim) != nil },
								func() {
									ui.Image(func() ui.ImageSource {
										return a.imageFor(u, mangaPageCacheDim)
									}).Fit(ui.Contain).Style(s.Width(s.Fill))
								},
								func() {
									ui.Text(fmt.Sprintf("Loading page %d...", idx+1)).Style(stMuted)
								},
							)
						})
				}

				// Next chapter button at bottom of vertical strip
				idx := a.selectedChapter.Get()
				chs := a.mangaChapters.Get()
				if idx >= 0 && idx+1 < len(chs) {
					ui.Button("▶  Next Chapter (Ch "+chs[idx+1].Chapter+")").
						Style(stBtnPrimary, s.Padding(10, 22), s.FontSize(14), s.Margin(16, 0, 0, 0)).
						OnClick(func() { a.NextMangaChapter() })
				}
			})
		})
	})
}

func (a *App) viewChaptersDrawer() {
	ui.Column().
		Style(
			s.Width(DrawerW), s.Height(s.Fill), s.NoShrink(true),
			s.Background(colPanelBg), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colBorder),
			s.Padding(14), s.Gap(12),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("Chapters (%d)", len(a.mangaChapters.Get()))
				}).Style(stHeading)
				ui.Spacer()
				ui.Button("×").
					Label("Close chapters drawer").
					Style(stBtnGhost, s.Padding(4, 8)).
					OnClick(func() { a.mangaDrawerOpen.Set(false) })
			})

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Dynamic(func() {
					m := a.currentManga.Get()
					chs := a.mangaChapters.Get()
					if m == nil {
						return
					}
					ui.Box().
						Style(s.Width(s.Fill), s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(6)).
						Children(func() {
							for idx, ch := range chs {
								i := idx
								c := ch
								isCur := func() bool { return a.selectedChapter.Get() == i }
								ui.Button("Ch "+c.Chapter).
									Label("Chapter "+c.Chapter).
									Style(
										s.Width(s.Fill), s.Padding(8, 4), s.Radius(7),
										s.BorderWidth(1), s.FontSize(12), s.Cursor(s.CursorPointer),
										s.Background(colCardBg), s.BorderColor(colBorder), s.TextColor(colTextPri),
										s.Hover(s.Background(colCardHover)),
										s.When(isCur, s.Background(colAccent), s.BorderColor(colAccent), s.TextColor(colWhite)),
									).
									OnClick(func() { a.OpenMangaChapter(*m, chs, i, 0) })
							}
						})
				})
			})
		})
}

func (a *App) viewReaderBottomBar() {
	hasPrevCh := func() bool { return a.selectedChapter.Get() > 0 }
	hasNextCh := func() bool {
		idx := a.selectedChapter.Get()
		return idx >= 0 && idx+1 < len(a.mangaChapters.Get())
	}

	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(52), s.NoShrink(true),
			s.Background(colPanelBg), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder),
			s.Padding(8, 16), s.Align(s.Center), s.Gap(8),
		).
		Children(func() {
			ui.Button("Prev Ch").
				Style(stBtnSecondary).
				Disabled(func() bool { return !hasPrevCh() }).
				OnClick(func() { a.PrevMangaChapter() })

			ui.Button("‹ Prev Page").
				Style(stBtnGhost).
				Disabled(func() bool { return a.mangaPageIndex.Get() <= 0 && !hasPrevCh() }).
				OnClick(func() { a.PrevMangaPage() })

			// Page progress scrubber bar
			var barEl ui.Element
			bar := ui.Column().
				Label("Page progress").
				Style(s.Grow(1), s.Height(18), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
				Ref(&barEl)
			bar.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 {
					w := barEl.LayoutBounds().W
					n := len(a.mangaPageURLs.Peek())
					if w > 1 && n > 0 {
						ratio := max(float32(0), min(ev.X/w, 1))
						target := int(ratio * float32(n))
						if target >= n {
							target = n - 1
						}
						a.SetMangaPage(target)
					}
				}
			})
			bar.Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(999), s.Background(colCardBg), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Style(
						s.Height(s.Fill), s.Radius(999), s.Background(colAccent),
						s.Width(func() s.Length {
							n := len(a.mangaPageURLs.Get())
							if n <= 0 {
								return s.Percent(0)
							}
							pct := float32(a.mangaPageIndex.Get()+1) / float32(n) * 100
							return s.Percent(max(0, min(pct, 100)))
						}),
					)
				})
			})

			ui.Text(func() string {
				n := len(a.mangaPageURLs.Get())
				if n == 0 {
					return "0 / 0"
				}
				return fmt.Sprintf("Page %d / %d", a.mangaPageIndex.Get()+1, n)
			}).Style(stMono, s.NoShrink(true), s.Padding(0, 6))

			ui.Button("Next Page ›").
				Style(stBtnPrimary).
				Disabled(func() bool {
					n := len(a.mangaPageURLs.Get())
					return n == 0 || (a.mangaPageIndex.Get() >= n-1 && !hasNextCh())
				}).
				OnClick(func() { a.NextMangaPage() })

			ui.Button("Next Ch").
				Style(stBtnSecondary).
				Disabled(func() bool { return !hasNextCh() }).
				OnClick(func() { a.NextMangaChapter() })
		})
}
