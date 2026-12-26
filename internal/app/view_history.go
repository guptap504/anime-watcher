package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
)

func (a *App) viewHistoryPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(22)).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Watch History").Style(stPageTitle)
					ui.Text(func() string {
						n := len(a.historyEntries.Get())
						if n == 0 {
							return "Shows you watch will appear here with exact episode & timestamp resume"
						}
						return fmt.Sprintf("%d shows in your watch history", n)
					}).Style(stMuted)
				})
				ui.Spacer()

				// Local history filter
				ui.Show(func() bool { return len(a.historyEntries.Get()) > 0 }, func() {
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
							OnClick(func() { a.RequestClearHistory() })
					})
				})
			})

			ui.Show(func() bool { return len(a.historyEntries.Get()) == 0 },
				func() {
					ui.Column().
						Style(
							s.Width(s.Fill), s.Background(colPanelBg), s.Radius(14),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(42),
							s.Align(s.Center), s.Gap(12),
						).
						Children(func() {
							ui.Text("Your watch history is empty").Style(stTitle)
							ui.Text("Start watching any anime and we'll remember your exact episode and playback position.").Style(stMuted)
							ui.Button("Browse Home").
								Style(stBtnPrimary).
								OnClick(func() { a.Navigate(PageHome) })
						})
				},
				func() {
					// Recency-grouped history list
					ui.Dynamic(func() {
						entries := a.historyEntries.Get()
						q := strings.ToLower(strings.TrimSpace(a.historyQuery.Get()))
						now := time.Unix(a.clockTick.Get(), 0)

						bucketsOrder := []string{"Today", "Yesterday", "This Week", "Earlier"}
						grouped := make(map[string][]history.Entry)
						matchedTotal := 0
						for _, e := range entries {
							if q != "" && !strings.Contains(strings.ToLower(e.Title), q) {
								continue
							}
							b := history.RecencyBucket(e.UpdatedAt, now)
							grouped[b] = append(grouped[b], e)
							matchedTotal++
						}

						if matchedTotal == 0 {
							ui.Text("No matching history entries.").Style(stMuted)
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
											a.viewHistoryRowItem(entry)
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

func (a *App) viewHistoryRowItem(h history.Entry) {
	item := h.ToAnimeItem()
	isSub := func() bool { return a.IsSubscribed(h.ID, h.AnilistID) }
	seriesDone := h.IsSeriesCompleted()
	nextEpNum := h.NextEpisodeAfterCompleted()

	ui.Row().
		Label("Resume "+h.Title).
		Style(
			s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(12, 14), s.Gap(14),
			s.Align(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colCardHover), s.BorderColor(s.RGBA(255, 255, 255, 0.22))),
		).
		OnClick(func() {
			if seriesDone {
				a.OpenDetail(item)
				return
			}
			if nextEpNum != "" {
				a.PlayItemDirect(item, nextEpNum, 0)
				return
			}
			a.ResumeHistory(h)
		}).
		Children(func() {
			a.viewPoster(h.CoverURL, h.Title, 52, 74, 6)

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(h.Title).Style(stHeading)
					if seriesDone {
						ui.Box().
							Style(s.Background(colGreenPill), s.Radius(4), s.Padding(1, 7), s.BorderWidth(1), s.BorderColor(colGreen)).
							Children(func() {
								ui.Text("✓ Completed").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colWhite))
							})
					}
					if h.Year > 0 {
						ui.Text(fmt.Sprintf("(%d)", h.Year)).Style(stMuted)
					}
					if h.Score > 0 {
						ui.Text(fmt.Sprintf("★ %d", h.Score)).Style(stScore)
					}
				})

				modeLbl := "Sub"
				if h.Mode == "dub" {
					modeLbl = "Dub"
				}
				progressTxt := fmt.Sprintf("Episode %s · %s", h.Episode, modeLbl)
				if seriesDone {
					if h.EpCount > 0 {
						progressTxt = fmt.Sprintf("Finished all %d episodes · %s", h.EpCount, modeLbl)
					} else {
						progressTxt = fmt.Sprintf("Finished Episode %s · %s", h.Episode, modeLbl)
					}
				} else if nextEpNum != "" {
					progressTxt = fmt.Sprintf("Finished Ep %s · Up Next: Ep %s · %s", h.Episode, nextEpNum, modeLbl)
				} else if h.PositionSec >= 3 && h.DurationSec > 0 {
					progressTxt = fmt.Sprintf("Episode %s · %s / %s · %s", h.Episode, FormatTime(h.PositionSec), FormatTime(h.DurationSec), modeLbl)
				} else if h.PositionSec >= 3 {
					progressTxt = fmt.Sprintf("Episode %s · %s · %s", h.Episode, FormatTime(h.PositionSec), modeLbl)
				}
				if !seriesDone && len(h.WatchedEpisodes) > 1 {
					progressTxt += fmt.Sprintf(" · %d eps watched", len(h.WatchedEpisodes))
				}
				ui.Text(progressTxt).Style(stAccentLbl)

				// Progress bar (hidden once series is completed)
				if !seriesDone && h.DurationSec > 0 {
					ui.Box().
						Style(s.Width(320), s.MaxWidth(s.Fill), s.Height(4), s.Radius(999), s.Background(colBorder), s.Overflow(s.Clip)).
						Children(func() {
							ui.Box().Style(
								s.Height(s.Fill), s.Background(colAccent),
								s.Width(s.Percent(h.ProgressRatio()*100)),
							)
						})
				}
			})

			// Quick action buttons
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				if seriesDone {
					ui.Button("▶ Rewatch").
						Style(stBtnSecondary).
						OnClick(func() { a.PlayItemDirect(item, "1", 0) })
				} else if nextEpNum != "" {
					ep := nextEpNum
					ui.Button("▶ Ep "+ep).
						Style(stBtnPrimary).
						OnClick(func() { a.PlayItemDirect(item, ep, 0) })
				} else {
					ui.Button("▶ Resume").
						Style(stBtnPrimary).
						OnClick(func() { a.ResumeHistory(h) })
				}

				ui.Button(func() string {
					if isSub() {
						return "✓ Subscribed"
					}
					return "+ Subscribe"
				}).
					Style(
						stBtnSecondary,
						s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen)),
					).
					OnClick(func() { a.ToggleSubscribe(item) })

				ui.Button("Details").
					Style(stBtnGhost).
					OnClick(func() { a.OpenDetail(item) })

				ui.Button("×").
					Label("Remove "+h.Title+" from history").
					Style(stBtnGhost, s.Padding(5, 9), s.TextColor(colTextMuted)).
					OnClick(func() { a.RemoveHistoryItem(h.ID) })
			})
		})
}
