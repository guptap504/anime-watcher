package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/subs"
)

func (a *App) viewDetailDialog() {
	ui.Dialog(a.detailOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(860), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(88)),
			s.Background(colModalBg), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
			s.Padding(0),
		)

		ui.Dynamic(func() {
			item := a.detailAnime.Get()
			if item == nil {
				return
			}
			it := *item
			histEntry, hasHist := history.FindByShow(a.historyEntries.Get(), it.ID, it.AnilistID)
			isSub := a.IsSubscribed(it.ID, it.AnilistID)
			bgURL := it.BackdropURL
			if bgURL == "" {
				bgURL = it.CoverURL
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(680)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
					// Banner Header
					ui.Box().
						Style(s.Width(s.Fill), s.Height(270), s.Position(s.Relative), s.Background(colStageBg), s.Overflow(s.Clip)).
						Children(func() {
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

							ui.Box().
								IgnoreInput(true).
								Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(modalBannerGrad))

							// Close button (top-right)
							ui.Box().
								Label("Close details").
								Style(
									s.Position(s.Absolute), s.Top(14), s.Right(14), s.ZIndex(6),
									s.Width(34), s.Height(34), s.Radius(999),
									s.Align(s.Center), s.Justify(s.Center),
									s.Background(colHudBg),
									s.BorderWidth(1), s.BorderColor(colBorder), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colCardHover)),
								).
								OnClick(func() { a.CloseDetail() }).
								Children(func() {
									ui.Text("×").Style(
										s.FontSize(18), s.FontWeight(s.Medium), s.TextColor(colWhite),
										s.LineHeight(1), s.TextAlign(s.Center),
										s.TextBoxTrim(s.TrimBoth), s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic),
									)
								})

							// Title + Primary CTAs anchored at bottom-left of banner
							ui.Row().
								Style(
									s.Position(s.Absolute), s.Left(24), s.Right(24), s.Bottom(18),
									s.Align(s.End), s.Gap(16), s.ZIndex(5),
								).
								Children(func() {
									a.viewPoster(it.CoverURL, it.Title, 92, 132, 8)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
										ui.Text(it.Title).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(colWhite))
										ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
											if it.Score > 0 {
												ui.Text(fmt.Sprintf("%d%% Score", it.Score)).Style(stScore)
											}
											if it.Year > 0 {
												ui.Text(fmt.Sprintf("%d", it.Year)).Style(stSmall)
											}
											if it.Format != "" {
												ui.Text(it.Format).Style(stSmall)
											}
											if it.Status != "" {
												ui.Box().
													Style(s.Background(colCardBg), s.Radius(4), s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(colBorder)).
													Children(func() {
														ui.Text(statusDisplay(it.Status)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(colTextSec))
													})
											}
										})

										ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
											playLbl := "▶  Play Ep 1"
											if hasHist && histEntry.Episode != "" {
												if histEntry.PositionSec >= 3 {
													playLbl = fmt.Sprintf("▶  Resume Ep %s · %s", histEntry.Episode, FormatTime(histEntry.PositionSec))
												} else {
													playLbl = fmt.Sprintf("▶  Resume Ep %s", histEntry.Episode)
												}
											}
											ui.Button(playLbl).
												Style(stBtnWhite, s.Padding(8, 18), s.FontSize(13)).
												OnClick(func() { a.PlayFromDetail("") })

											subLbl := "+  Subscribe"
											if isSub {
												subLbl = "✓  Subscribed"
											}
											ui.Button(subLbl).
												Style(
													stBtnGlass, s.Padding(8, 16), s.FontSize(13),
													s.When(isSub, s.Background(colGreenPill), s.BorderColor(colGreen)),
												).
												OnClick(func() { a.ToggleSubscribe(it) })
										})
									})
								})
						})

					// Modal Body
					ui.Column().Style(s.Width(s.Fill), s.Padding(20, 24, 24, 24), s.Gap(18)).Children(func() {
						// Next Airing Callout Banner
						if it.NextAiringAt > 0 {
							nextAt := it.NextAiringAt
							nextEp := it.NextAiringEp
							ui.Show(func() bool {
								cd := subs.FormatCountdown(nextAt, time.Unix(a.clockTick.Get(), 0))
								return cd != "" && cd != "Aired"
							}, func() {
								ui.Row().
									Style(
										s.Width(s.Fill), s.Padding(10, 14), s.Radius(8),
										s.Background(colAmberPill), s.BorderWidth(1), s.BorderColor(colAmber),
										s.Align(s.Center), s.Gap(10),
									).
									Children(func() {
										ui.Text(func() string {
											cd := subs.FormatCountdown(nextAt, time.Unix(a.clockTick.Get(), 0))
											return fmt.Sprintf("Upcoming: Episode %d airs in %s (%s)",
												nextEp, cd, subs.FormatAirDayTime(nextAt))
										}).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colWhite))
									})
							})
						}

						// Genres + Synopsis
						if len(it.Genres) > 0 {
							ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
								for _, g := range it.Genres {
									ui.Box().
										Style(s.Background(colCardBg), s.Radius(999), s.Padding(3, 10), s.BorderWidth(1), s.BorderColor(colBorder)).
										Children(func() {
											ui.Text(g).Style(stMuted)
										})
								}
							})
						}
						if it.Description != "" {
							ui.Text(truncateText(it.Description, 460)).Style(stBody)
						}

						// Related Seasons (Prequel / Sequel)
						ui.Show(func() bool { return len(a.detailRelations.Get()) > 0 }, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Text("Related Seasons").Style(stHeading)
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
									ui.Dynamic(func() {
										for _, rel := range a.detailRelations.Get() {
											r := rel
											relLbl := strings.ReplaceAll(strings.Title(strings.ToLower(r.RelationType)), "_", " ")
											ui.Row().
												Label("Open "+r.Title).
												Style(
													s.Background(colCardBg), s.Radius(8), s.Padding(8, 10),
													s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(8), s.Align(s.Center),
													s.Cursor(s.CursorPointer), s.Hover(s.Background(colCardHover)),
												).
												OnClick(func() { a.OpenRelatedSeason(r) }).
												Children(func() {
													a.viewPoster(r.CoverURL, r.Title, 34, 48, 4)
													ui.Column().Style(s.Gap(2)).Children(func() {
														ui.Text(relLbl).Style(stAccentLbl)
														ui.Text(truncateText(r.Title, 28)).Style(stSmall)
													})
												})
										}
									})
								})
							})
						})

						// Episodes Grid
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								ui.Text(func() string {
									eps := a.detailEpisodes.Get()
									if len(eps) > 0 {
										return fmt.Sprintf("Episodes (%d)", len(eps))
									}
									return "Episodes"
								}).Style(stHeading)
								ui.Spacer()
								if hasHist && histEntry.Episode != "" {
									ui.Text("Last watched: Ep "+histEntry.Episode).Style(stAccentLbl)
								}
							})

							ui.Show(a.detailLoadingEps,
								func() {
									ui.Text("Fetching episodes from miruro.cx...").Style(stMuted)
								},
								func() {
									ui.Show(func() bool { return a.detailError.Get() != "" }, func() {
										ui.Text(a.detailError).Style(stErr)
									})
									ui.Show(func() bool { return len(a.detailEpisodes.Get()) > 0 }, func() {
										ui.Dynamic(func() {
											eps := a.detailEpisodes.Get()
											ui.Box().
												Style(
													s.Width(s.Fill),
													s.Columns(s.Repeat(6, s.Fr(1))),
													s.Gap(8),
												).
												Children(func() {
													for _, ep := range eps {
														epNum := ep
														watched := hasHist && history.IsEpisodeWatched(histEntry, epNum)
														isCurrent := hasHist && histEntry.Episode == epNum
														lbl := "Ep " + epNum
														if watched && !isCurrent {
															lbl = "✓ Ep " + epNum
														}
														ui.Button(lbl).
															Label("Play Episode "+epNum).
															Style(
																s.Width(s.Fill), s.Padding(9, 6), s.Radius(7),
																s.BorderWidth(1), s.FontSize(12.5), s.Cursor(s.CursorPointer),
																s.Background(colCardBg), s.BorderColor(colBorder), s.TextColor(colTextPri),
																s.Hover(s.Background(colAccent), s.BorderColor(colAccent)),
																s.When(watched, s.Background(s.RGB(28, 36, 44)), s.TextColor(colTextSec)),
																s.When(isCurrent, s.Background(colAccentSoft), s.BorderColor(colAccent), s.TextColor(colWhite)),
															).
															OnClick(func() { a.PlayFromDetail(epNum) })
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
	})
}
