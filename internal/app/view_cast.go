package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/cast"
)

func (a *App) viewCastDialog() {
	ui.Dialog(a.castDialogOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(460), s.MaxWidth(s.Percent(90)),
			s.Background(colModalBg), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(colBorder),
			s.Padding(20), s.Gap(14),
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Cast to TV").Style(stTitle)
					ui.Text("Select a Chromecast or Google TV on your Wi-Fi").Style(stMuted)
				})
				ui.Spacer()
				ui.Button(func() string {
					if a.castDiscovering.Get() {
						return "Scanning..."
					}
					return "↻ Rescan"
				}).
					Style(stBtnSecondary).
					Disabled(a.castDiscovering).
					OnClick(func() { a.DiscoverCastDevices() })

				ui.Button("×").
					Label("Close Cast dialog").
					Style(stBtnGhost, s.Padding(4, 9), s.FontSize(16)).
					OnClick(func() { a.CloseCastPicker() })
			})

			// Active connection banner
			ui.Show(func() bool { return a.castStatus.Get().Connected }, func() {
				ui.Row().
					Style(
						s.Width(s.Fill), s.Background(colGreenPill), s.Radius(10),
						s.BorderWidth(1), s.BorderColor(colGreen), s.Padding(12), s.Align(s.Center), s.Gap(10),
					).
					Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(func() string {
								return "Casting to " + a.castStatus.Get().Device.DisplayName()
							}).Style(stHeading)
							ui.Text(func() string {
								cs := a.castStatus.Get()
								return fmt.Sprintf("%s · %s / %s", cs.PlayerState, FormatTime(cs.CurrentTime), FormatTime(cs.Duration))
							}).Style(stSmall)
						})
						ui.Button("Stop Casting").
							Style(stBtnDanger).
							OnClick(func() { a.DisconnectCast() })
					})
			})

			// Error message
			ui.Show(func() bool { return a.castError.Get() != "" }, func() {
				ui.Text(a.castError).Style(stErr)
			})

			// Discovered devices list
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Show(a.castDiscovering,
					func() {
						ui.Row().
							Style(
								s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
								s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(16), s.Justify(s.Center),
							).
							Children(func() {
								ui.Text("Searching local network for Chromecast devices...").Style(stMuted)
							})
					},
					func() {
						ui.Show(func() bool { return len(a.castDevices.Get()) == 0 },
							func() {
								ui.Column().
									Style(
										s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
										s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(16), s.Gap(4), s.Align(s.Center),
									).
									Children(func() {
										ui.Text("No Chromecast devices found automatically").Style(stHeading)
										ui.Text("Ensure your TV is on the same Wi-Fi, allow Local Network access, or enter its IP below.").
											Style(stMuted, s.TextAlign(s.Center))
									})
							},
							func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
									ui.For(a.castDevices, func(d cast.Device) string {
										return d.ID + ":" + d.Host
									}, func(dev cast.Device) {
										d := dev
										isCurrent := func() bool {
											cs := a.castStatus.Get()
											return cs.Connected && cs.Device.Host == d.Host && cs.Device.Port == d.Port
										}
										ui.Row().
											Label("Cast to "+d.DisplayName()).
											Style(
												s.Width(s.Fill), s.Background(colCardBg), s.Radius(10),
												s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(10, 12),
												s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
												s.Hover(s.Background(colCardHover)),
												s.When(isCurrent, s.BorderColor(colGreen), s.Background(colGreenPill)),
											).
											OnClick(func() { a.ConnectCastDevice(d) }).
											Children(func() {
												ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
													ui.Text(d.DisplayName()).Style(stHeading)
													sub := d.Host
													if d.Model != "" {
														sub = fmt.Sprintf("%s · %s", d.Model, d.Host)
													}
													ui.Text(sub).Style(stMuted)
												})
												ui.Button(func() string {
													if isCurrent() {
														return "Connected"
													}
													if a.castConnecting.Get() {
														return "..."
													}
													return "Connect"
												}).
													Style(stBtnPrimary, s.Padding(5, 12)).
													Disabled(a.castConnecting).
													OnClick(func() { a.ConnectCastDevice(d) })
											})
									})
								})
							},
						)
					},
				)
			})

			// Manual IP fallback
			ui.Column().
				Style(
					s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder),
					s.Padding(12, 0, 0, 0), s.Gap(6),
				).
				Children(func() {
					ui.Text("Connect manually by IP").Style(stSmall)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.TextInput(a.castManualAddr).
							Placeholder("e.g. 192.168.1.50").
							OnSubmit(func() { a.ConnectCastManual() }).
							Style(
								s.Grow(1), s.MinWidth(80),
								s.Background(colCardBg), s.TextColor(colTextPri),
								s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(7), s.Padding(6, 10),
								s.FontSize(12.5),
							)
						ui.Button(func() string {
							if a.castConnecting.Get() {
								return "..."
							}
							return "Connect IP"
						}).
							Style(stBtnSecondary).
							Disabled(a.castConnecting).
							OnClick(func() { a.ConnectCastManual() })
					})
				})
		})
	})
}

func (a *App) viewCastingStage() {
	ui.Column().
		Style(
			s.Width(480), s.Background(colPanelBg), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(26),
			s.Gap(16), s.Align(s.Center),
		).
		Children(func() {
			ui.Dynamic(func() {
				cur := a.currentAnime.Get()
				if cur != nil {
					a.viewPoster(cur.CoverURL, cur.Title, 110, 158, 10)
				}
			})

			ui.Box().
				Style(s.Background(colGreenPill), s.BorderWidth(1), s.BorderColor(colGreen), s.Radius(999), s.Padding(4, 12)).
				Children(func() {
					ui.Text(func() string {
						return "CASTING TO " + a.castStatus.Get().Device.DisplayName()
					}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colWhite), s.LetterSpacing(0.6))
				})

			ui.Text(func() string {
				return a.mediaWindowTitle()
			}).Style(stTitle, s.TextAlign(s.Center))

			ui.Text(func() string {
				if e := a.errorText.Get(); e != "" {
					return e
				}
				cs := a.castStatus.Get()
				if cs.Duration > 0 {
					return fmt.Sprintf("%s · %s / %s", cs.PlayerState, FormatTime(cs.CurrentTime), FormatTime(cs.Duration))
				}
				return a.statusText.Get()
			}).Style(stMuted, s.TextAlign(s.Center))

			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button("Switch Device").
					Style(stBtnSecondary).
					OnClick(func() { a.OpenCastPicker() })

				ui.Button("Stop Casting").
					Style(stBtnDanger).
					OnClick(func() { a.DisconnectCast() })
			})
		})
}
