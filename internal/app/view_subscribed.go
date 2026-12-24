package app

import (
	"fmt"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/subs"
)

func (a *App) viewSubscribedPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(22)).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Subscribed").Style(stPageTitle)
					ui.Text(func() string {
						list := a.subscriptions.Get()
						newCnt := a.TotalNewSubscribedEpisodes()
						airingCnt := len(a.SortedUpcomingSubs())
						if len(list) == 0 {
							return "Subscribe to shows to track new drops and upcoming episode countdowns"
						}
						return fmt.Sprintf("%d tracked · %d with new episodes · %d airing soon", len(list), newCnt, airingCnt)
					}).Style(stMuted)
				})
				ui.Spacer()
				ui.Button(func() string {
					if a.refreshingSubs.Get() {
						return "Refreshing..."
					}
					return "↻ Refresh Schedule"
				}).
					Style(stBtnSecondary).
					Disabled(a.refreshingSubs).
					OnClick(func() { a.RefreshSubscriptions(true) })
			})

			ui.Show(func() bool { return len(a.subscriptions.Get()) == 0 },
				func() {
					ui.Column().
						Style(
							s.Width(s.Fill), s.Background(colPanelBg), s.Radius(14),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(42),
							s.Align(s.Center), s.Gap(12),
						).
						Children(func() {
							ui.Text("No subscribed shows yet").Style(stTitle)
							ui.Text("Click + Subscribe on any anime from Home or Search to track airing schedules and upcoming episodes here.").
								Style(stMuted, s.TextAlign(s.Center))
							ui.Button("Explore Trending").
								Style(stBtnPrimary).
								OnClick(func() { a.Navigate(PageHome) })
						})
				},
				func() {
					// Upcoming Airing Schedule Strip (shown if any tracked shows have upcoming episodes)
					ui.Show(func() bool { return len(a.SortedUpcomingSubs()) > 0 }, func() {
						a.viewUpcomingScheduleStrip()
					})

					// Filter Pills Row
					a.viewSubFilterPills()

					// Filtered Subscribed Shows Grid
					a.viewSubscribedGrid()
				},
			)
		})
	})
}

func (a *App) viewUpcomingScheduleStrip() {
	scroller := ui.NewScrollState()
	ui.Column().
		Style(
			s.Width(s.Fill), s.Background(colPanelBg), s.Radius(12),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(16, 18), s.Gap(12),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Upcoming Episode Schedule").Style(stRowTitle)
					ui.Text("Live airing countdowns for your subscribed shows").Style(stMuted)
				})
				ui.Spacer()
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Button("‹").
						Label("Scroll schedule left").
						Style(stBtnSecondary, s.Padding(4, 10), s.Radius(999)).
						OnClick(func() { scroller.ScrollTo(max(float32(0), scroller.X()-400), 0, ui.Smooth) })
					ui.Button("›").
						Label("Scroll schedule right").
						Style(stBtnSecondary, s.Padding(4, 10), s.Radius(999)).
						OnClick(func() { scroller.ScrollTo(min(scroller.MaxX(), scroller.X()+400), 0, ui.Smooth) })
				})
			})

			ui.Row().
				TrackScroll(scroller).
				Scrollbars(false).
				Style(s.Width(s.Fill), s.Overflow(s.ScrollX), s.Gap(12), s.Padding(2, 0)).
				Children(func() {
					ui.Dynamic(func() {
						upcoming := a.SortedUpcomingSubs()
						now := time.Unix(a.clockTick.Get(), 0)
						for _, sub := range upcoming {
							sItem := sub
							bucket := subs.ScheduleBucket(sItem.NextAiringAt, now)
							cd := subs.FormatCountdown(sItem.NextAiringAt, now)
							dayTime := subs.FormatAirDayTime(sItem.NextAiringAt)

							bucketCol := colCardHover
							if bucket == "Today" {
								bucketCol = colAccent
							} else if bucket == "Tomorrow" {
								bucketCol = colAmberPill
							}

							ui.Row().
								Label("Upcoming "+sItem.Title).
								Style(
									s.Width(286), s.NoShrink(true), s.Background(colCardBg), s.Radius(10),
									s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(10), s.Gap(10),
									s.Align(s.Center), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25))),
								).
								OnClick(func() { a.OpenDetail(sItem.ToAnimeItem()) }).
								Children(func() {
									a.viewPoster(sItem.CoverURL, sItem.Title, 48, 68, 6)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Box().
												Style(s.Background(bucketCol), s.Radius(4), s.Padding(1, 6)).
												Children(func() {
													ui.Text(bucket).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colWhite))
												})
											ui.Text(fmt.Sprintf("Ep %d", sItem.NextAiringEp)).Style(stAccentLbl)
										})
										ui.Text(truncateText(sItem.Title, 26)).Style(stCardTitle)
										ui.Text(fmt.Sprintf("In %s · %s", cd, dayTime)).Style(stMuted)
									})
								})
						}
					})
				})
		})
}

func (a *App) viewSubFilterPills() {
	pill := func(label string, f SubFilter) {
		active := func() bool { return a.subFilter.Get() == f }
		ui.Button(label).
			Style(
				s.Padding(6, 14), s.Radius(999), s.FontSize(12.5), s.FontWeight(s.Medium),
				s.BorderWidth(1), s.Cursor(s.CursorPointer), s.NoShrink(true),
				s.Background(colCardBg), s.BorderColor(colBorder), s.TextColor(colTextSec),
				s.Hover(s.Background(colCardHover)),
				s.When(active, s.Background(colAccent), s.BorderColor(colAccent), s.TextColor(colWhite)),
			).
			OnClick(func() { a.subFilter.Set(f) })
	}

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
		pill("All", SubFilterAll)
		pill("New Episodes", SubFilterNew)
		pill("Airing Soon", SubFilterAiring)
		pill("Upcoming", SubFilterUpcoming)
		pill("Completed", SubFilterCompleted)
	})
}

func (a *App) viewSubscribedGrid() {
	ui.Dynamic(func() {
		list := a.subscriptions.Get()
		hist := a.historyEntries.Get()
		filter := a.subFilter.Get()
		now := time.Unix(a.clockTick.Get(), 0)

		type subView struct {
			sub       subs.Subscription
			hist      *history.Entry
			unwatched int
		}
		var filtered []subView
		for _, sub := range list {
			var hPtr *history.Entry
			if h, ok := history.FindByShow(hist, sub.ID, sub.AnilistID); ok {
				hCopy := h
				hPtr = &hCopy
			}
			unw := subs.UnwatchedNewEpisodes(sub, hPtr, now)
			match := false
			switch filter {
			case SubFilterAll:
				match = true
			case SubFilterNew:
				match = unw > 0
			case SubFilterAiring:
				match = sub.NextAiringAt > now.Unix() || sub.Status == "RELEASING"
			case SubFilterUpcoming:
				match = sub.Status == "NOT_YET_RELEASED"
			case SubFilterCompleted:
				match = sub.Status == "FINISHED"
			}
			if match {
				filtered = append(filtered, subView{sub: sub, hist: hPtr, unwatched: unw})
			}
		}

		if filter == SubFilterAiring {
			sort.Slice(filtered, func(i, j int) bool {
				ai, aj := filtered[i].sub.NextAiringAt, filtered[j].sub.NextAiringAt
				if ai == 0 {
					return false
				}
				if aj == 0 {
					return true
				}
				return ai < aj
			})
		}

		if len(filtered) == 0 {
			ui.Column().
				Style(
					s.Width(s.Fill), s.Background(colPanelBg), s.Radius(12),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(28),
					s.Align(s.Center),
				).
				Children(func() {
					ui.Text("No subscribed shows match this filter.").Style(stMuted)
				})
			return
		}

		ui.Box().
			Style(
				s.Width(s.Fill),
				s.Columns(s.RepeatAutoFill(s.Fixed(290))),
				s.Gap(14),
			).
			Children(func() {
				for _, sv := range filtered {
					item := sv
					sub := item.sub

					statusBadge := statusDisplay(sub.Status)
					badgeBg := colCardHover
					if item.unwatched > 0 {
						nextEp := subs.NextUnwatchedEpisode(sub, item.hist, now)
						if item.unwatched == 1 {
							statusBadge = "NEW EP " + nextEp
						} else {
							statusBadge = fmt.Sprintf("+%d NEW EPS", item.unwatched)
						}
						badgeBg = colGreenPill
					} else if sub.NextAiringAt > now.Unix() {
						statusBadge = fmt.Sprintf("EP %d IN %s", sub.NextAiringEp, subs.FormatCountdown(sub.NextAiringAt, now))
						badgeBg = colAmberPill
					} else if item.hist != nil && sub.LatestAiredEp > 0 {
						statusBadge = "CAUGHT UP"
						badgeBg = colIndigoSoft
					}

					ui.Row().
						Label(sub.Title).
						Style(
							s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(12), s.Gap(12),
							s.Align(s.Center), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.25))),
						).
						OnClick(func() { a.OpenDetail(sub.ToAnimeItem()) }).
						Children(func() {
							a.viewPoster(sub.CoverURL, sub.Title, 64, 92, 7)

							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
								if statusBadge != "" {
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.Box().
											Style(s.Background(badgeBg), s.Radius(4), s.Padding(2, 7)).
											Children(func() {
												ui.Text(statusBadge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colWhite))
											})
									})
								}

								ui.Text(truncateText(sub.Title, 32)).Style(stHeading)

								subtitle := ""
								if item.hist != nil && item.hist.Episode != "" {
									subtitle = fmt.Sprintf("Watched Ep %s", item.hist.Episode)
									if sub.LatestAiredEp > 0 {
										subtitle += fmt.Sprintf(" / %d aired", sub.LatestAiredEp)
									}
								} else if sub.NextAiringAt > now.Unix() {
									subtitle = "Airs " + subs.FormatAirDayTime(sub.NextAiringAt)
								} else if sub.TotalEpisodes > 0 {
									subtitle = fmt.Sprintf("%d episodes", sub.TotalEpisodes)
								}
								if subtitle != "" {
									ui.Text(subtitle).Style(stMuted)
								}

								ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 0, 0, 0)).Children(func() {
									playLbl := "▶ Watch"
									targetEp := ""
									if item.unwatched > 0 {
										targetEp = subs.NextUnwatchedEpisode(sub, item.hist, now)
										playLbl = "▶ Ep " + targetEp
									} else if item.hist != nil && item.hist.Episode != "" {
										playLbl = "▶ Resume"
									}
									ui.Button(playLbl).
										Label("Play "+sub.Title).
										Style(stBtnPrimary, s.Padding(4, 10), s.FontSize(11.5)).
										OnClick(func() {
											if targetEp != "" {
												a.PlayItemDirect(sub.ToAnimeItem(), targetEp, 0)
											} else if item.hist != nil {
												a.ResumeHistory(*item.hist)
											} else {
												a.OpenDetail(sub.ToAnimeItem())
											}
										})

									ui.Button("Remove").
										Label("Unsubscribe "+sub.Title).
										Style(stBtnGhost, s.Padding(4, 8), s.FontSize(11.5), s.TextColor(colTextMuted)).
										OnClick(func() { a.Unsubscribe(sub.ID, sub.AnilistID, sub.Title) })
								})
							})
						})
				}
			})
	})
}
