package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/subs"
)

func (a *App) viewHomePage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(26), s.Padding(0, 0, 44, 0)).Children(func() {
			// Hero Spotlight
			a.viewHeroSpotlight()

			// Error banner if feed failed
			ui.Show(func() bool { return a.homeError.Get() != "" }, func() {
				ui.Row().
					Style(
						s.Margin(0, 28), s.Padding(12, 16), s.Radius(10),
						s.Background(colDangerPill), s.BorderWidth(1), s.BorderColor(colDanger),
						s.Align(s.Center), s.Gap(12),
					).
					Children(func() {
						ui.Text(a.homeError).Style(stBody, s.Grow(1))
						ui.Button("Retry").Style(stBtnSecondary).OnClick(func() { a.LoadHomeFeed() })
					})
			})

			// 1. Continue Watching carousel (shown when any in-progress, non-dismissed history exists)
			ui.Show(func() bool { return len(history.ContinueWatching(a.historyEntries.Get())) > 0 }, func() {
				a.viewContinueWatchingRow()
			})

			// 2. New Episodes Ready from Subscribed shows
			ui.Show(func() bool { return len(a.NewEpisodeSubs()) > 0 }, func() {
				a.viewNewEpisodesRow()
			})

			// 3. Trending Now
			ui.Show(func() bool { return len(a.trendingItems.Get()) > 0 }, func() {
				a.viewAnimeCarouselRow("Trending Now", "What everyone is watching right now", a.trendingItems)
			})

			// 4. Airing This Week
			ui.Show(func() bool { return len(a.airingItems.Get()) > 0 }, func() {
				a.viewAnimeCarouselRow("Airing Now", "Currently airing seasonal releases", a.airingItems)
			})

			// 5. Upcoming Releases
			ui.Show(func() bool { return len(a.upcomingItems.Get()) > 0 }, func() {
				a.viewAnimeCarouselRow("Coming Soon", "Subscribe early to track premiere dates", a.upcomingItems)
			})

			// 6. Popular All-Time
			ui.Show(func() bool { return len(a.popularItems.Get()) > 0 }, func() {
				a.viewAnimeCarouselRow("Popular All-Time", "Fan favorites and timeless classics", a.popularItems)
			})
		})
	})
}

func (a *App) viewHeroSpotlight() {
	ui.Show(func() bool { return len(a.heroItems.Get()) == 0 },
		func() {
			// Loading / empty hero banner placeholder
			ui.Column().
				Style(
					s.Width(s.Fill), s.Height(300), s.Background(colPanelBg),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24),
				).
				Children(func() {
					ui.Text(func() string {
						if a.loadingHome.Get() {
							return "Loading featured anime..."
						}
						return "Welcome to Anime Watcher"
					}).Style(stPageTitle)
					ui.Text("Search above or refresh to explore trending shows and track upcoming episodes.").Style(stMuted)
				})
		},
		func() {
			ui.Dynamic(func() {
				heroes := a.heroItems.Get()
				if len(heroes) == 0 {
					return
				}
				idx := a.heroIndex.Get()
				if idx < 0 || idx >= len(heroes) {
					idx = 0
				}
				hero := heroes[idx]
				item := hero.AnimeItem
				bgURL := item.BackdropURL
				if bgURL == "" {
					bgURL = item.CoverURL
				}
				histEntry, hasHist := history.FindByShow(a.historyEntries.Get(), item.ID, item.AnilistID)
				isSub := a.IsSubscribed(item.ID, item.AnilistID)

				ui.Box().
					Style(
						s.Width(s.Fill), s.Height(420), s.Position(s.Relative),
						s.Background(colStageBg), s.Overflow(s.Clip),
					).
					OnHover(func(over bool) { a.heroHovered = over }).
					Children(func() {
						// Full-bleed backdrop artwork
						ui.Show(func() bool { return a.imageFor(bgURL, backdropCacheDim) != nil }, func() {
							ui.Image(func() ui.ImageSource {
								if bmp := a.imageFor(bgURL, backdropCacheDim); bmp != nil {
									return bmp
								}
								return nil
							}).Fit(ui.Cover).Style(
								s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
								s.Width(s.Fill), s.Height(s.Fill),
							)
						})

						// Dual cinematic gradients (left-to-right + bottom-to-top)
						ui.Box().
							IgnoreInput(true).
							Style(
								s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
								ui.GradientFill(heroLeftGrad),
							)
						ui.Box().
							IgnoreInput(true).
							Style(
								s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
								ui.GradientFill(heroBottomGrad),
							)

						// Hero content column (left side)
						ui.Column().
							Style(
								s.Position(s.Absolute), s.Left(32), s.Bottom(34), s.Width(600),
								s.Gap(12), s.ZIndex(5),
							).
							Children(func() {
								// Spotlight pill
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Box().
										Style(s.Background(colAccent), s.Radius(4), s.Padding(2, 8)).
										Children(func() {
											ui.Text("SPOTLIGHT").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite), s.LetterSpacing(1))
										})
									if item.Score > 0 {
										ui.Text(fmt.Sprintf("%d%% Match", item.Score)).Style(stScore)
									}
									if item.Year > 0 {
										ui.Text(fmt.Sprintf("%d", item.Year)).Style(stSmall)
									}
									if item.Format != "" {
										ui.Text(item.Format).Style(stSmall)
									}
									if hero.LatestEpisode > 0 {
										ui.Text(fmt.Sprintf("Ep %d", hero.LatestEpisode)).Style(stSmall)
									} else if item.EpCount > 0 {
										ui.Text(fmt.Sprintf("%d Episodes", item.EpCount)).Style(stSmall)
									}
								})

								// Title (TMDB logo PNG if loaded, else crisp headline)
								ui.Show(func() bool { return item.LogoURL != "" && a.imageFor(item.LogoURL, logoCacheDim) != nil },
									func() {
										ui.Row().Style(s.Align(s.Center)).Children(func() {
											ui.Image(func() ui.ImageSource {
												if bmp := a.imageFor(item.LogoURL, logoCacheDim); bmp != nil {
													return bmp
												}
												return nil
											}).Fit(ui.Contain).Style(s.Height(88), s.MaxWidth(400))
										})
									},
									func() {
										ui.Text(truncateText(item.Title, 64)).Style(stHeroTitle)
									},
								)

								if item.Description != "" {
									ui.Text(truncateText(item.Description, 200)).Style(stBody, s.TextColor(colTextSec))
								}

								// Hero CTA Buttons
								ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
									playLabel := "▶  Play"
									if hasHist && histEntry.Episode != "" {
										playLabel = fmt.Sprintf("▶  Resume Ep %s", histEntry.Episode)
									}
									ui.Button(playLabel).
										Style(stBtnWhite).
										OnClick(func() { a.PlayItemDirect(item, "", 0) })

									subLabel := "+  Subscribe"
									if isSub {
										subLabel = "✓  Subscribed"
									}
									ui.Button(subLabel).
										Style(
											stBtnGlass,
											s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen)),
										).
										OnClick(func() { a.ToggleSubscribe(item) })

									ui.Button("ⓘ  More Info").
										Style(stBtnGlass).
										OnClick(func() { a.OpenDetail(item) })
								})
							})

						// Spotlight pager dots + prev/next arrows (bottom right)
						if len(heroes) > 1 {
							ui.Row().
								Style(
									s.Position(s.Absolute), s.Right(28), s.Bottom(30),
									s.Align(s.Center), s.Gap(8), s.ZIndex(5),
								).
								Children(func() {
									ui.Button("‹").
										Label("Previous spotlight").
										Style(stBtnGlass, s.Padding(4, 11), s.Radius(999)).
										OnClick(func() { a.SetHeroIndex(idx - 1) })

									for di := 0; di < min(len(heroes), 8); di++ {
										d := di
										active := d == idx
										dotW := float32(8)
										dotCol := s.RGBA(255, 255, 255, 0.35)
										if active {
											dotW = 22
											dotCol = colAccent
										}
										ui.Box().
											Style(
												s.Width(dotW), s.Height(6), s.Radius(999),
												s.Background(dotCol), s.Cursor(s.CursorPointer),
											).
											OnClick(func() { a.SetHeroIndex(d) })
									}

									ui.Button("›").
										Label("Next spotlight").
										Style(stBtnGlass, s.Padding(4, 11), s.Radius(999)).
										OnClick(func() { a.SetHeroIndex(idx + 1) })
								})
						}
					})
			})
		},
	)
}

func (a *App) viewCarouselHeader(title, subtitle string, scroller *ui.ScrollState) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(0, 28), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(title).Style(stRowTitle)
			if subtitle != "" {
				ui.Text(subtitle).Style(stMuted)
			}
		})
		ui.Spacer()
		if scroller != nil {
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.Button("‹").
					Label("Scroll "+title+" left").
					Style(stBtnSecondary, s.Padding(4, 10), s.Radius(999)).
					OnClick(func() {
						target := max(float32(0), scroller.X()-540)
						scroller.ScrollTo(target, 0, ui.Smooth)
					})
				ui.Button("›").
					Label("Scroll "+title+" right").
					Style(stBtnSecondary, s.Padding(4, 10), s.Radius(999)).
					OnClick(func() {
						target := min(scroller.MaxX(), scroller.X()+540)
						scroller.ScrollTo(target, 0, ui.Smooth)
					})
			})
		}
	})
}

func (a *App) viewContinueWatchingRow() {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader("Continue Watching", "Pick up right where you left off", scroller)

		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(
				s.Width(s.Fill), s.Overflow(s.ScrollX),
				s.Padding(4, 28, 8, 28), s.Gap(14),
			).
			Children(func() {
				ui.For(func() []history.Entry {
					return history.ContinueWatching(a.historyEntries.Get())
				}, func(h history.Entry) string { return h.ID }, func(h history.Entry) {
					a.viewContinueCard(h)
				})
			})
	})
}

func (a *App) viewContinueCard(h history.Entry) {
	id := h.ID
	entryFn := func() history.Entry {
		if found, ok := history.Find(a.historyEntries.Get(), id); ok {
			return found
		}
		return h
	}

	ui.Column().
		Label("Resume "+h.Title).
		Style(
			s.Width(240), s.NoShrink(true), s.Background(colCardBg), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25)), s.Shadow(cardShadow)),
		).
		OnClick(func() {
			cur := entryFn()
			if nextEp := cur.NextEpisodeAfterCompleted(); nextEp != "" {
				a.PlayItemDirect(cur.ToAnimeItem(), nextEp, 0)
				return
			}
			a.ResumeHistory(cur)
		}).
		Children(func() {
			// Landscape artwork area with play overlay + progress bar
			ui.Box().
				Style(s.Width(s.Fill), s.Height(132), s.Position(s.Relative), s.Background(colPosterBg), s.Overflow(s.Clip)).
				Children(func() {
					artURL := h.BackdropURL
					artDim := backdropCacheDim
					if artURL == "" {
						artURL = h.CoverURL
						artDim = posterCacheDim
					}
					ui.Show(func() bool { return a.imageFor(artURL, artDim) != nil },
						func() {
							ui.Image(func() ui.ImageSource {
								if bmp := a.imageFor(artURL, artDim); bmp != nil {
									return bmp
								}
								return nil
							}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
						},
						func() {
							ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text(monogramOf(h.Title)).Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(colTextMuted))
							})
						},
					)

					ui.Box().
						IgnoreInput(true).
						Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(cardBottomGrad))

					// Episode pill (top-left)
					ui.Box().
						Style(
							s.Position(s.Absolute), s.Top(8), s.Left(8),
							s.Background(colHudBg), s.Radius(5), s.Padding(2, 7),
						).
						Children(func() {
							ui.Text(func() string {
								cur := entryFn()
								if nextEp := cur.NextEpisodeAfterCompleted(); nextEp != "" {
									return "NEXT EP " + nextEp
								}
								return "EP " + cur.Episode
							}).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
						})

					// Quick Details & Remove buttons (top-right)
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
								OnClick(func() { a.OpenDetail(entryFn().ToAnimeItem()) })

							ui.Button("×").
								Label("Remove "+h.Title+" from Continue Watching").
								Style(
									s.Width(26), s.Height(26), s.Radius(999), s.Padding(0),
									s.Align(s.Center), s.Justify(s.Center), s.TextAlign(s.Center),
									s.LineHeight(1), s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
									s.Background(colHudBg), s.TextColor(colWhite), s.BorderWidth(0),
									s.FontSize(14), s.FontWeight(s.Bold), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colAccent)),
								).
								OnClick(func() { a.DismissContinueWatching(id, h.Title) })
						})

					// Bottom progress bar
					ui.Box().
						Style(
							s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(4),
							s.Background(s.RGBA(255, 255, 255, 0.20)),
						).
						Children(func() {
							ui.Box().Style(
								s.Height(s.Fill), s.Background(colAccent),
								s.Width(func() s.Length {
									cur := entryFn()
									if cur.NextEpisodeAfterCompleted() != "" {
										return s.Percent(0)
									}
									return s.Percent(cur.ProgressRatio() * 100)
								}),
							)
						})
				})

			// Metadata footer
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(3)).Children(func() {
				ui.Text(truncateText(h.Title, 28)).Style(stCardTitle)
				ui.Text(func() string {
					cur := entryFn()
					modeLbl := "Sub"
					if cur.Mode == "dub" {
						modeLbl = "Dub"
					}
					if nextEp := cur.NextEpisodeAfterCompleted(); nextEp != "" {
						return fmt.Sprintf("Up Next: Ep %s · %s", nextEp, modeLbl)
					}
					if cur.PositionSec >= 3 && cur.DurationSec > 0 {
						rem := max(0.0, cur.DurationSec-cur.PositionSec)
						return fmt.Sprintf("Ep %s · %s left · %s", cur.Episode, FormatTime(rem), modeLbl)
					}
					return fmt.Sprintf("Ep %s · %s", cur.Episode, modeLbl)
				}).Style(stMuted)
			})
		})
}

func (a *App) viewNewEpisodesRow() {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader("New Episodes From Your Subscriptions", "Fresh releases ready to watch", scroller)

		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(
				s.Width(s.Fill), s.Overflow(s.ScrollX),
				s.Padding(4, 28, 8, 28), s.Gap(14),
			).
			Children(func() {
				ui.Dynamic(func() {
					list := a.NewEpisodeSubs()
					hist := a.historyEntries.Get()
					now := time.Unix(a.clockTick.Get(), 0)
					for _, sub := range list {
						sItem := sub
						var hPtr *history.Entry
						if h, ok := history.FindByShow(hist, sItem.ID, sItem.AnilistID); ok {
							hPtr = &h
						}
						unwatched := subs.UnwatchedNewEpisodes(sItem, hPtr, now)
						nextEp := subs.NextUnwatchedEpisode(sItem, hPtr, now)
						badge := fmt.Sprintf("NEW EP %s", nextEp)
						if unwatched > 1 {
							badge = fmt.Sprintf("+%d NEW", unwatched)
						}
						a.viewPosterCard(sItem.ToAnimeItem(), badge, colGreen)
					}
				})
			})
	})
}

func (a *App) viewAnimeCarouselRow(title, subtitle string, itemsSig *ui.Signal[[]miruro.AnimeItem]) {
	scroller := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.viewCarouselHeader(title, subtitle, scroller)

		ui.Row().
			TrackScroll(scroller).
			Scrollbars(false).
			Style(
				s.Width(s.Fill), s.Overflow(s.ScrollX),
				s.Padding(4, 28, 10, 28), s.Gap(14),
			).
			Children(func() {
				ui.For(itemsSig, func(it miruro.AnimeItem) string {
					if it.ID != "" {
						return it.ID
					}
					return it.AnilistID + ":" + it.Title
				}, func(item miruro.AnimeItem) {
					badge := ""
					badgeCol := colIndigo
					if item.NextAiringAt > 0 {
						now := time.Unix(a.clockTick.Peek(), 0)
						if cd := subs.FormatCountdown(item.NextAiringAt, now); cd != "" && cd != "Aired" {
							badge = fmt.Sprintf("EP %d · %s", item.NextAiringEp, cd)
							badgeCol = colAmberPill
						}
					} else if item.Status == "NOT_YET_RELEASED" {
						badge = "UPCOMING"
						badgeCol = colIndigoSoft
					}
					a.viewPosterCard(item, badge, badgeCol)
				})
			})
	})
}

func (a *App) viewPosterCard(item miruro.AnimeItem, topBadge string, badgeCol s.Color) {
	isSub := func() bool { return a.IsSubscribed(item.ID, item.AnilistID) }

	ui.Column().
		Label(item.Title).
		Style(
			s.Width(164), s.NoShrink(true), s.Background(colCardBg), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.28)), s.Shadow(cardShadow)),
		).
		OnClick(func() { a.OpenDetail(item) }).
		Children(func() {
			ui.Box().
				Style(s.Width(164), s.Height(232), s.Position(s.Relative), s.Background(colPosterBg), s.Overflow(s.Clip)).
				Children(func() {
					a.viewPoster(item.CoverURL, item.Title, 164, 232, 0)

					ui.Box().
						IgnoreInput(true).
						Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(cardBottomGrad))

					if topBadge != "" {
						ui.Box().
							Style(
								s.Position(s.Absolute), s.Top(8), s.Left(8),
								s.Background(badgeCol), s.Radius(5), s.Padding(2, 7),
							).
							Children(func() {
								ui.Text(topBadge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colWhite))
							})
					}

					// Quick subscribe toggle pill (top-right)
					ui.Box().
						Label("Toggle subscribe "+item.Title).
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
						OnClick(func() { a.ToggleSubscribe(item) }).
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

					// Bottom score + ep count strip inside poster
					ui.Row().
						Style(
							s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8),
							s.Align(s.Center), s.Gap(6),
						).
						Children(func() {
							if item.Score > 0 {
								ui.Text(fmt.Sprintf("★ %d", item.Score)).Style(stScore)
							}
							ui.Spacer()
							epN := item.SubCount
							if epN == 0 {
								epN = item.EpCount
							}
							if epN > 0 {
								ui.Text(fmt.Sprintf("%d ep", epN)).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(colTextSec))
							}
						})
				})

			ui.Column().Style(s.Width(s.Fill), s.Padding(9, 10), s.Gap(3)).Children(func() {
				ui.Text(truncateText(item.Title, 22)).Style(stCardTitle)
				meta := item.Format
				if meta == "" {
					meta = "ANIME"
				}
				if item.Year > 0 {
					meta = fmt.Sprintf("%s · %d", meta, item.Year)
				}
				ui.Text(meta).Style(stMuted)
			})
		})
}
