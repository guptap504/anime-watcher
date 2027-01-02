package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/mangadex"
	"aniwatch-mygo/internal/mangastore"
)

func (a *App) viewMangaHomePage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(26), s.Padding(22, 0, 44, 0)).Children(func() {
			// Header banner
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 28), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Manga Library").Style(stPageTitle)
					ui.Text("Discover, subscribe, and read manga with chapter & page resume").Style(stMuted)
				})
				ui.Spacer()
				ui.Button(func() string {
					if a.mangaLoadingHome.Get() {
						return "Loading..."
					}
					return "↻ Refresh"
				}).
					Style(stBtnSecondary).
					Disabled(a.mangaLoadingHome).
					OnClick(func() { a.LoadMangaHome() })
			})

			ui.Show(func() bool { return a.mangaHomeError.Get() != "" }, func() {
				ui.Row().
					Style(
						s.Margin(0, 28), s.Padding(12, 16), s.Radius(10),
						s.Background(colDangerPill), s.BorderWidth(1), s.BorderColor(colDanger),
						s.Align(s.Center), s.Gap(12),
					).
					Children(func() {
						ui.Text(a.mangaHomeError).Style(stBody, s.Grow(1))
						ui.Button("Retry").Style(stBtnSecondary).OnClick(func() { a.LoadMangaHome() })
					})
			})

			// 1. Continue Reading carousel
			ui.Show(func() bool { return len(mangastore.ContinueReading(a.mangaHistory.Get())) > 0 }, func() {
				a.viewContinueReadingRow()
			})

			// 2. New Chapters From Your Subscriptions
			ui.Show(func() bool { return len(a.NewChapterSubs()) > 0 }, func() {
				a.viewNewChaptersRow()
			})

			// 3. Popular Manga
			ui.Show(func() bool { return len(a.mangaPopular.Get()) > 0 }, func() {
				a.viewMangaCarouselRow("Popular Manga", "Most followed English manga on MangaDex", a.mangaPopular)
			})

			// 4. Recently Updated
			ui.Show(func() bool { return len(a.mangaRecent.Get()) > 0 }, func() {
				a.viewMangaCarouselRow("Recently Updated", "Freshly uploaded English chapters", a.mangaRecent)
			})

			// 5. Top Rated
			ui.Show(func() bool { return len(a.mangaTopRated.Get()) > 0 }, func() {
				a.viewMangaCarouselRow("Top Rated Manga", "Highest rated series of all time", a.mangaTopRated)
			})

			// Loading state if nothing loaded yet
			ui.Show(func() bool {
				return a.mangaLoadingHome.Get() && len(a.mangaPopular.Get()) == 0 && len(a.mangaRecent.Get()) == 0
			}, func() {
				ui.Column().
					Style(s.Width(s.Fill), s.Padding(48), s.Align(s.Center), s.Justify(s.Center)).
					Children(func() {
						ui.Text("Loading manga from MangaDex...").Style(stHeading)
					})
			})
		})
	})
}

func (a *App) viewContinueReadingRow() {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader("Continue Reading", "Jump right back to your exact chapter and page", scroller)

		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(
				s.Width(s.Fill), s.Overflow(s.ScrollX),
				s.Padding(4, 28, 8, 28), s.Gap(14),
			).
			Children(func() {
				ui.For(func() []mangastore.HistoryEntry {
					return mangastore.ContinueReading(a.mangaHistory.Get())
				}, func(h mangastore.HistoryEntry) string { return h.ID }, func(h mangastore.HistoryEntry) {
					a.viewContinueReadingCard(h)
				})
			})
	})
}

func (a *App) viewContinueReadingCard(h mangastore.HistoryEntry) {
	id := h.ID
	entryFn := func() mangastore.HistoryEntry {
		if found, ok := mangastore.FindHistory(a.mangaHistory.Get(), id); ok {
			return found
		}
		return h
	}

	ui.Column().
		Label("Resume reading "+h.Title).
		Style(
			s.Width(240), s.NoShrink(true), s.Background(colCardBg), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25)), s.Shadow(cardShadow)),
		).
		OnClick(func() { a.ResumeMangaHistory(entryFn()) }).
		Children(func() {
			ui.Box().
				Style(s.Width(s.Fill), s.Height(132), s.Position(s.Relative), s.Background(colPosterBg), s.Overflow(s.Clip)).
				Children(func() {
					a.viewPoster(h.CoverURL, h.Title, 240, 132, 0)
					ui.Box().
						IgnoreInput(true).
						Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(cardBottomGrad))

					ui.Box().
						Style(s.Position(s.Absolute), s.Top(8), s.Left(8), s.Background(colHudBg), s.Radius(5), s.Padding(2, 7)).
						Children(func() {
							ui.Text(func() string {
								cur := entryFn()
								return "CH " + cur.Chapter
							}).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
						})

					ui.Row().
						Style(s.Position(s.Absolute), s.Top(6), s.Right(6), s.Gap(4), s.Align(s.Center)).
						Children(func() {
							ui.Button("ⓘ").
								Label("Details for "+h.Title).
								Style(
									s.Width(26), s.Height(26), s.Radius(999), s.Padding(0),
									s.Align(s.Center), s.Justify(s.Center), s.TextAlign(s.Center),
									s.LineHeight(1), s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
									s.Background(colHudBg), s.TextColor(colWhite), s.BorderWidth(0),
									s.FontSize(12), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colCardHover)),
								).
								OnClick(func() { a.OpenMangaDetail(entryFn().ToManga()) })

							ui.Button("×").
								Label("Remove "+h.Title+" from Continue Reading").
								Style(
									s.Width(26), s.Height(26), s.Radius(999), s.Padding(0),
									s.Align(s.Center), s.Justify(s.Center), s.TextAlign(s.Center),
									s.LineHeight(1), s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
									s.Background(colHudBg), s.TextColor(colWhite), s.BorderWidth(0),
									s.FontSize(14), s.FontWeight(s.Bold), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colAccent)),
								).
								OnClick(func() { a.DismissContinueReading(id, h.Title) })
						})

					// Page progress bar
					ui.Box().
						Style(
							s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(4),
							s.Background(s.RGBA(255, 255, 255, 0.20)),
						).
						Children(func() {
							ui.Box().Style(
								s.Height(s.Fill), s.Background(colAccent),
								s.Width(func() s.Length {
									return s.Percent(entryFn().ProgressRatio() * 100)
								}),
							)
						})
				})

			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(3)).Children(func() {
				ui.Text(truncateText(h.Title, 28)).Style(stCardTitle)
				ui.Text(func() string {
					cur := entryFn()
					if cur.IsChapterFinished() {
						return fmt.Sprintf("Finished Ch %s · Next chapter", cur.Chapter)
					}
					if cur.TotalPages > 0 {
						return fmt.Sprintf("Ch %s · Page %d / %d", cur.Chapter, cur.Page+1, cur.TotalPages)
					}
					return fmt.Sprintf("Ch %s · Page %d", cur.Chapter, cur.Page+1)
				}).Style(stMuted)
			})
		})
}

func (a *App) viewNewChaptersRow() {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader("New Chapters From Your Subscriptions", "Fresh releases ready to read", scroller)
		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(s.Width(s.Fill), s.Overflow(s.ScrollX), s.Padding(4, 28, 8, 28), s.Gap(14)).
			Children(func() {
				ui.Dynamic(func() {
					for _, sub := range a.NewChapterSubs() {
						sItem := sub
						a.viewMangaPosterCard(sItem.ToManga(), "NEW CH "+sItem.LatestChapterNum, colGreen)
					}
				})
			})
	})
}

func (a *App) viewMangaCarouselRow(title, subtitle string, itemsSig *ui.Signal[[]mangadex.Manga]) {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader(title, subtitle, scroller)

		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(s.Width(s.Fill), s.Overflow(s.ScrollX), s.Padding(4, 28, 10, 28), s.Gap(14)).
			Children(func() {
				ui.For(itemsSig, func(m mangadex.Manga) string { return m.ID }, func(m mangadex.Manga) {
					badge := ""
					badgeCol := colIndigoSoft
					if m.Status == "completed" {
						badge = "COMPLETED"
					}
					a.viewMangaPosterCard(m, badge, badgeCol)
				})
			})
	})
}

func (a *App) viewMangaPosterCard(m mangadex.Manga, topBadge string, badgeCol s.Color) {
	isSub := func() bool { return a.IsMangaSubscribed(m.ID) }

	ui.Column().
		Label(m.Title).
		Style(
			s.Width(164), s.NoShrink(true), s.Background(colCardBg), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.28)), s.Shadow(cardShadow)),
		).
		OnClick(func() { a.OpenMangaDetail(m) }).
		Children(func() {
			ui.Box().
				Style(s.Width(164), s.Height(232), s.Position(s.Relative), s.Background(colPosterBg), s.Overflow(s.Clip)).
				Children(func() {
					a.viewPoster(m.CoverURL, m.Title, 164, 232, 0)
					ui.Box().
						IgnoreInput(true).
						Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(cardBottomGrad))

					if topBadge != "" {
						ui.Box().
							Style(s.Position(s.Absolute), s.Top(8), s.Left(8), s.Background(badgeCol), s.Radius(5), s.Padding(2, 7)).
							Children(func() {
								ui.Text(topBadge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colWhite))
							})
					}

					// Centered + / ✓ subscribe toggle bubble
					ui.Box().
						Label("Toggle subscribe manga "+m.Title).
						Style(
							s.Position(s.Absolute), s.Top(6), s.Right(6),
							s.Width(28), s.Height(28), s.Radius(999),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(colHudBg),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.28)),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(colAccent), s.BorderColor(colAccent)),
							s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen)),
						).
						OnClick(func() { a.ToggleMangaSubscribe(m) }).
						Children(func() {
							ui.Text(func() string {
								if isSub() {
									return "✓"
								}
								return "+"
							}).Style(
								s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colWhite),
								s.LineHeight(1), s.TextAlign(s.Center),
								s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
							)
						})

					ui.Row().
						Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8), s.Align(s.Center), s.Gap(6)).
						Children(func() {
							if m.Year > 0 {
								ui.Text(fmt.Sprintf("%d", m.Year)).Style(stSmall)
							}
							ui.Spacer()
							if m.LastChapter != "" {
								ui.Text("Ch "+m.LastChapter).Style(stSmall)
							}
						})
				})

			ui.Column().Style(s.Width(s.Fill), s.Padding(9, 10), s.Gap(3)).Children(func() {
				ui.Text(truncateText(m.Title, 22)).Style(stCardTitle)
				meta := mangaStatusDisplay(m.Status)
				if meta == "" {
					meta = "Manga"
				}
				ui.Text(meta).Style(stMuted)
			})
		})
}

func (a *App) viewMangaSearchPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(18)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(func() string {
						if q := a.searchQuery.Get(); q != "" {
							return fmt.Sprintf("Manga results for %q", q)
						}
						return "Search Manga"
					}).Style(stPageTitle)
					ui.Text(func() string {
						if a.mangaLoadingSearch.Get() {
							return "Searching MangaDex..."
						}
						if n := len(a.mangaResults.Get()); n > 0 {
							return fmt.Sprintf("%d titles found — click any manga for chapters & details", n)
						}
						return "Type a manga title in the search bar above"
					}).Style(stMuted)
				})
				ui.Spacer()
				ui.Button("Back to Browse").Style(stBtnSecondary).OnClick(func() { a.ClearSearch() })
			})

			ui.Show(func() bool { return a.mangaError.Get() != "" }, func() {
				ui.Text(a.mangaError).Style(stErr)
			})

			ui.Show(a.mangaLoadingSearch,
				func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(40), s.Align(s.Center)).Children(func() {
						ui.Text("Searching MangaDex...").Style(stHeading)
					})
				},
				func() {
					ui.Show(func() bool { return len(a.mangaResults.Get()) == 0 },
						func() {
							ui.Column().
								Style(s.Width(s.Fill), s.Background(colPanelBg), s.Radius(12), s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(32), s.Align(s.Center)).
								Children(func() {
									ui.Text("No manga results found").Style(stHeading)
								})
						},
						func() {
							ui.Box().
								Style(s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fixed(164))), s.Gap(16)).
								Children(func() {
									ui.For(a.mangaResults, func(m mangadex.Manga) string { return m.ID }, func(m mangadex.Manga) {
										badge := ""
										badgeCol := colAccent
										if h, ok := mangastore.FindHistory(a.mangaHistory.Peek(), m.ID); ok && h.Chapter != "" {
											badge = "RESUME CH " + h.Chapter
										}
										a.viewMangaPosterCard(m, badge, badgeCol)
									})
								})
						},
					)
				},
			)
		})
	})
}

func (a *App) viewMangaSubscribedPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(22)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Subscribed Manga").Style(stPageTitle)
					ui.Text(func() string {
						list := a.mangaSubs.Get()
						newCnt := a.TotalNewSubscribedMangaChapters()
						if len(list) == 0 {
							return "Subscribe to manga to track newly uploaded English chapters"
						}
						return fmt.Sprintf("%d tracked · %d with new chapters", len(list), newCnt)
					}).Style(stMuted)
				})
				ui.Spacer()
				ui.Button(func() string {
					if a.mangaRefreshingSubs.Get() {
						return "Refreshing..."
					}
					return "↻ Check Chapters"
				}).
					Style(stBtnSecondary).
					Disabled(a.mangaRefreshingSubs).
					OnClick(func() { a.RefreshMangaSubscriptions(true) })
			})

			ui.Show(func() bool { return len(a.mangaSubs.Get()) == 0 },
				func() {
					ui.Column().
						Style(
							s.Width(s.Fill), s.Background(colPanelBg), s.Radius(14),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(42),
							s.Align(s.Center), s.Gap(12),
						).
						Children(func() {
							ui.Text("No subscribed manga yet").Style(stTitle)
							ui.Text("Click + Subscribe on any manga to track newly released chapters here.").Style(stMuted)
							ui.Button("Explore Manga").Style(stBtnPrimary).OnClick(func() { a.Navigate(PageHome) })
						})
				},
				func() {
					ui.Dynamic(func() {
						list := a.mangaSubs.Get()
						hist := a.mangaHistory.Get()
						ui.Box().
							Style(s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fixed(290))), s.Gap(14)).
							Children(func() {
								for _, sub := range list {
									sItem := sub
									var hPtr *mangastore.HistoryEntry
									if h, ok := mangastore.FindHistory(hist, sItem.ID); ok {
										hc := h
										hPtr = &hc
									}
									hasNew := mangastore.HasNewChapter(sItem, hPtr)
									badge := mangaStatusDisplay(sItem.Status)
									badgeBg := colCardHover
									if hasNew {
										badge = "NEW CH " + sItem.LatestChapterNum
										badgeBg = colGreenPill
									} else if hPtr != nil && sItem.LatestChapterNum != "" {
										badge = "CAUGHT UP · CH " + sItem.LatestChapterNum
										badgeBg = colIndigoSoft
									}

									ui.Row().
										Label(sItem.Title).
										Style(
											s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
											s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(12), s.Gap(12),
											s.Align(s.Center), s.Cursor(s.CursorPointer),
											s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25))),
										).
										OnClick(func() { a.OpenMangaDetail(sItem.ToManga()) }).
										Children(func() {
											a.viewPoster(sItem.CoverURL, sItem.Title, 64, 92, 7)
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
												if badge != "" {
													ui.Row().Children(func() {
														ui.Box().Style(s.Background(badgeBg), s.Radius(4), s.Padding(2, 7)).Children(func() {
															ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colWhite))
														})
													})
												}
												ui.Text(truncateText(sItem.Title, 32)).Style(stHeading)
												if hPtr != nil && hPtr.Chapter != "" {
													ui.Text(fmt.Sprintf("Read Ch %s (Page %d)", hPtr.Chapter, hPtr.Page+1)).Style(stMuted)
												} else if sItem.LatestChapterNum != "" {
													ui.Text("Latest: Chapter "+sItem.LatestChapterNum).Style(stMuted)
												}
												ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
													btnLbl := "▶ Read"
													if hPtr != nil && hPtr.Chapter != "" {
														btnLbl = "▶ Resume"
													}
													ui.Button(btnLbl).
														Label("Read "+sItem.Title).
														Style(stBtnPrimary, s.Padding(4, 10), s.FontSize(11.5)).
														OnClick(func() {
															if hPtr != nil {
																a.ResumeMangaHistory(*hPtr)
															} else {
																a.OpenMangaDetail(sItem.ToManga())
															}
														})
													ui.Button("Remove").
														Label("Unsubscribe manga "+sItem.Title).
														Style(stBtnGhost, s.Padding(4, 8), s.FontSize(11.5), s.TextColor(colTextMuted)).
														OnClick(func() { a.UnsubscribeManga(sItem.ID, sItem.Title) })
												})
											})
										})
								}
							})
					})
				},
			)
		})
	})
}

func (a *App) viewMangaHistoryPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(22)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Reading History").Style(stPageTitle)
					ui.Text(func() string {
						n := len(a.mangaHistory.Get())
						if n == 0 {
							return "Manga you read will appear here with exact chapter & page resume"
						}
						return fmt.Sprintf("%d manga in your reading history", n)
					}).Style(stMuted)
				})
				ui.Spacer()
				ui.Show(func() bool { return len(a.mangaHistory.Get()) > 0 }, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.TextInput(a.historyQuery).
							Placeholder("Filter history...").
							Style(
								s.Width(210), s.Background(colCardBg), s.TextColor(colTextPri),
								s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(7), s.Padding(6, 10),
								s.FontSize(12.5),
							)
						ui.Button("Clear All").
							Style(stBtnDanger).
							OnClick(func() { a.ClearAllMangaHistory() })
					})
				})
			})

			ui.Show(func() bool { return len(a.mangaHistory.Get()) == 0 },
				func() {
					ui.Column().
						Style(s.Width(s.Fill), s.Background(colPanelBg), s.Radius(14), s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(42), s.Align(s.Center), s.Gap(12)).
						Children(func() {
							ui.Text("Your reading history is empty").Style(stTitle)
							ui.Text("Open any manga chapter and we'll save your exact chapter and page.").Style(stMuted)
							ui.Button("Browse Manga").Style(stBtnPrimary).OnClick(func() { a.Navigate(PageHome) })
						})
				},
				func() {
					ui.Dynamic(func() {
						entries := a.mangaHistory.Get()
						q := strings.ToLower(strings.TrimSpace(a.historyQuery.Get()))
						now := time.Unix(a.clockTick.Get(), 0)
						bucketsOrder := []string{"Today", "Yesterday", "This Week", "Earlier"}
						grouped := make(map[string][]mangastore.HistoryEntry)
						matched := 0
						for _, e := range entries {
							if q != "" && !strings.Contains(strings.ToLower(e.Title), q) {
								continue
							}
							b := history.RecencyBucket(e.UpdatedAt, now)
							grouped[b] = append(grouped[b], e)
							matched++
						}
						if matched == 0 {
							ui.Text("No matching reading history entries.").Style(stMuted)
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
							for _, bucket := range bucketsOrder {
								group := grouped[bucket]
								if len(group) == 0 {
									continue
								}
								ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.Text(bucket).Style(stRowTitle)
									ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
										for _, entry := range group {
											h := entry
											m := h.ToManga()
											isSub := func() bool { return a.IsMangaSubscribed(h.ID) }
											done := h.IsSeriesCompleted()

											ui.Row().
												Label("Resume "+h.Title).
												Style(
													s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
													s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(12, 14), s.Gap(14),
													s.Align(s.Center), s.Cursor(s.CursorPointer),
													s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.22))),
												).
												OnClick(func() { a.ResumeMangaHistory(h) }).
												Children(func() {
													a.viewPoster(h.CoverURL, h.Title, 52, 74, 6)
													ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
														ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
															ui.Text(h.Title).Style(stHeading)
															if done {
																ui.Box().Style(s.Background(colGreenPill), s.Radius(4), s.Padding(1, 7), s.BorderWidth(1), s.BorderColor(colGreen)).Children(func() {
																	ui.Text("✓ Completed").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
																})
															}
														})
														progTxt := fmt.Sprintf("Chapter %s · Page %d / %d", h.Chapter, h.Page+1, max(1, h.TotalPages))
														if done {
															progTxt = fmt.Sprintf("Finished Chapter %s", h.Chapter)
														}
														ui.Text(progTxt).Style(stAccentLbl)
														if !done && h.TotalPages > 0 {
															ui.Box().Style(s.Width(320), s.MaxWidth(s.Fill), s.Height(4), s.Radius(999), s.Background(colBorder), s.Overflow(s.Clip)).Children(func() {
																ui.Box().Style(s.Height(s.Fill), s.Background(colAccent), s.Width(s.Percent(h.ProgressRatio()*100)))
															})
														}
													})
													ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
														ui.Button("▶ Resume").Style(stBtnPrimary).OnClick(func() { a.ResumeMangaHistory(h) })
														ui.Button(func() string {
															if isSub() {
																return "✓ Subscribed"
															}
															return "+ Subscribe"
														}).Style(stBtnSecondary, s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen))).OnClick(func() { a.ToggleMangaSubscribe(m) })
														ui.Button("Details").Style(stBtnGhost).OnClick(func() { a.OpenMangaDetail(m) })
														ui.Button("×").Label("Remove "+h.Title+" from reading history").Style(stBtnGhost, s.Padding(5, 9), s.TextColor(colTextMuted)).OnClick(func() { a.RemoveMangaHistoryItem(h.ID) })
													})
												})
										}
									})
								})
							}
						})
					})
				},
			)
		})
	})
}

func (a *App) viewMangaDetailDialog() {
	ui.Dialog(a.mangaDetailOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(840), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(88)),
			s.Background(colModalBg), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Padding(0),
		)

		ui.Dynamic(func() {
			mPtr := a.mangaDetailItem.Get()
			if mPtr == nil {
				return
			}
			m := *mPtr
			histEntry, hasHist := mangastore.FindHistory(a.mangaHistory.Get(), m.ID)
			isSub := a.IsMangaSubscribed(m.ID)

			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(680)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(18)).Children(func() {
					// Top Header Row
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(18)).Children(func() {
						a.viewPoster(m.CoverURL, m.Title, 118, 168, 10)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
								ui.Text(m.Title).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(colWhite), s.Grow(1), s.MinWidth(0))
								ui.Box().
									Label("Close manga details").
									Style(
										s.Width(32), s.Height(32), s.Radius(999), s.NoShrink(true),
										s.Align(s.Center), s.Justify(s.Center),
										s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder),
										s.Cursor(s.CursorPointer), s.Hover(s.Background(colCardHover)),
									).
									OnClick(func() { a.CloseMangaDetail() }).
									Children(func() {
										ui.Text("×").Style(
											s.FontSize(17), s.TextColor(colWhite), s.LineHeight(1),
											s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
										)
									})
							})

							ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
								if m.Year > 0 {
									ui.Text(fmt.Sprintf("%d", m.Year)).Style(stSmall)
								}
								if m.Status != "" {
									ui.Box().Style(s.Background(colCardBg), s.Radius(4), s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(colBorder)).Children(func() {
										ui.Text(mangaStatusDisplay(m.Status)).Style(stSmall)
									})
								}
								if m.LastChapter != "" {
									ui.Text("Final: Ch "+m.LastChapter).Style(stMuted)
								}
							})

							if len(m.Tags) > 0 {
								ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
									for _, tg := range m.Tags {
										ui.Box().Style(s.Background(colCardBg), s.Radius(999), s.Padding(2, 9), s.BorderWidth(1), s.BorderColor(colBorder)).Children(func() {
											ui.Text(tg).Style(stMuted)
										})
									}
								})
							}

							ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
								playLbl := "▶  Read Ch 1"
								if hasHist && histEntry.Chapter != "" {
									playLbl = fmt.Sprintf("▶  Resume Ch %s · p.%d", histEntry.Chapter, histEntry.Page+1)
								}
								ui.Button(playLbl).
									Style(stBtnWhite, s.Padding(8, 18), s.FontSize(13)).
									Disabled(func() bool { return len(a.mangaDetailChapters.Get()) == 0 }).
									OnClick(func() { a.PlayMangaFromDetail() })

								subLbl := "+  Subscribe"
								if isSub {
									subLbl = "✓  Subscribed"
								}
								ui.Button(subLbl).
									Style(stBtnGlass, s.Padding(8, 16), s.FontSize(13), s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen))).
									OnClick(func() { a.ToggleMangaSubscribe(m) })
							})
						})
					})

					if m.Description != "" {
						ui.Text(truncateText(m.Description, 460)).Style(stBody)
					}

					// Chapters Grid
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(func() string {
								chs := a.mangaDetailChapters.Get()
								if len(chs) > 0 {
									return fmt.Sprintf("Chapters (%d)", len(chs))
								}
								return "Chapters"
							}).Style(stHeading)
							ui.Spacer()
							if hasHist && histEntry.Chapter != "" {
								ui.Text(fmt.Sprintf("Last read: Ch %s (Page %d)", histEntry.Chapter, histEntry.Page+1)).Style(stAccentLbl)
							}
						})

						ui.Show(a.mangaDetailLoading,
							func() { ui.Text("Fetching chapters from MangaDex...").Style(stMuted) },
							func() {
								ui.Show(func() bool { return a.mangaDetailError.Get() != "" }, func() {
									ui.Text(a.mangaDetailError).Style(stErr)
								})
								ui.Show(func() bool { return len(a.mangaDetailChapters.Get()) > 0 }, func() {
									ui.Dynamic(func() {
										chs := a.mangaDetailChapters.Get()
										ui.Box().
											Style(s.Width(s.Fill), s.Columns(s.Repeat(5, s.Fr(1))), s.Gap(8)).
											Children(func() {
												for idx, ch := range chs {
													i := idx
													c := ch
													read := hasHist && mangastore.IsChapterRead(histEntry, c.Chapter)
													isCur := hasHist && histEntry.Chapter == c.Chapter
													lbl := "Ch " + c.Chapter
													if c.ExternalURL != "" && c.Pages == 0 {
														lbl += " ↗"
													} else if read && !isCur {
														lbl = "✓ Ch " + c.Chapter
													}
													ui.Button(lbl).
														Label("Read Chapter "+c.Chapter).
														Style(
															s.Width(s.Fill), s.Padding(8, 6), s.Radius(7),
															s.BorderWidth(1), s.FontSize(12), s.Cursor(s.CursorPointer),
															s.Background(colCardBg), s.BorderColor(colBorder), s.TextColor(colTextPri),
															s.Hover(s.Background(colAccent), s.BorderColor(colAccent)),
															s.When(read, s.Background(s.RGB(28, 36, 44)), s.TextColor(colTextSec)),
															s.When(isCur, s.Background(colAccentSoft), s.BorderColor(colAccent), s.TextColor(colWhite)),
														).
														OnClick(func() { a.OpenMangaChapter(m, chs, i, 0) })
												}
											})
									})
								})
							},
						)
					})
				})
			})
		})
	})
}
