package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
)

func (a *App) viewSearchPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28, 44, 28), s.Gap(18)).Children(func() {
			// Search page header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(func() string {
						q := a.searchQuery.Get()
						if q != "" {
							return fmt.Sprintf("Search results for %q", q)
						}
						return "Search Anime"
					}).Style(stPageTitle)
					ui.Text(func() string {
						if a.loadingSearch.Get() {
							return "Searching miruro.cx..."
						}
						n := len(a.results.Get())
						if n > 0 {
							return fmt.Sprintf("%d titles found — click any show for episodes & details", n)
						}
						return "Type an anime title in the search bar above"
					}).Style(stMuted)
				})
				ui.Spacer()
				ui.Button("Back to Browse").Style(stBtnSecondary).OnClick(func() { a.ClearSearch() })
			})

			ui.Show(func() bool { return a.errorText.Get() != "" }, func() {
				ui.Text(a.errorText).Style(stErr)
			})

			ui.Show(a.loadingSearch,
				func() {
					ui.Column().
						Style(s.Width(s.Fill), s.Padding(40), s.Align(s.Center), s.Justify(s.Center)).
						Children(func() {
							ui.Text("Searching miruro.cx...").Style(stHeading)
						})
				},
				func() {
					ui.Show(func() bool { return len(a.results.Get()) == 0 },
						func() {
							ui.Column().
								Style(
									s.Width(s.Fill), s.Background(colPanelBg), s.Radius(12),
									s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(32),
									s.Align(s.Center), s.Gap(6),
								).
								Children(func() {
									ui.Text("No results to show").Style(stHeading)
									ui.Text("Try another title or press " + cmdKey("K") + " to search again.").Style(stMuted)
								})
						},
						func() {
							ui.Box().
								Style(
									s.Width(s.Fill),
									s.Columns(s.RepeatAutoFill(s.Fixed(164))),
									s.Gap(16),
								).
								Children(func() {
									ui.For(a.results, func(it miruro.AnimeItem) string { return it.ID }, func(item miruro.AnimeItem) {
										badge := ""
										badgeCol := colAccent
										if h, ok := history.FindByShow(a.historyEntries.Peek(), item.ID, item.AnilistID); ok && h.Episode != "" {
											badge = "RESUME EP " + h.Episode
										}
										a.viewPosterCard(item, badge, badgeCol)
									})
								})
						},
					)
				},
			)
		})
	})
}
