package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"aniwatch-mygo/internal/app"
	"aniwatch-mygo/internal/desktop"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/mangastore"
	"aniwatch-mygo/internal/miruro"
	"aniwatch-mygo/internal/mpv"
	"aniwatch-mygo/internal/subs"
)

func runSelfTest() int {
	fmt.Println("1. init embedded libmpv...")
	player := mpv.NewClient()
	if err := player.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: mpv.Init failed: %v\n", err)
		return 10
	}
	defer player.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	fmt.Println("2. search miruro.cx for frieren...")
	body, code, err := miruro.Fetch(ctx, miruro.SearchURL("frieren"), "", "")
	if err != nil || code < 200 || code >= 300 {
		fmt.Fprintf(os.Stderr, "FAIL: search failed (http=%d err=%v)\n", code, err)
		return 11
	}
	items := miruro.ParseSearchResults(string(body))
	if len(items) == 0 {
		fmt.Fprintln(os.Stderr, "FAIL: 0 search results")
		return 12
	}
	first := items[0]
	fmt.Printf("   found %d anime, first: %s\n", len(items), first.Title)

	fmt.Println("3. fetch episodes + tracks + HLS...")
	wBody, wCode, err := miruro.Fetch(ctx, miruro.WatchURL(first.ID, "1"), "", "")
	if err != nil || wCode < 200 || wCode >= 300 {
		fmt.Fprintf(os.Stderr, "FAIL: watch page failed (http=%d err=%v)\n", wCode, err)
		return 13
	}
	wHTML := string(wBody)
	eps := miruro.ParseEpisodes(wHTML)
	cands := miruro.ParseMediaTracks(wHTML, "sub")
	if len(eps) == 0 || len(cands) == 0 {
		fmt.Fprintf(os.Stderr, "FAIL: eps=%d cands=%d\n", len(eps), len(cands))
		return 14
	}

	var picked *miruro.PlayableStream
	for _, cand := range cands {
		if !cand.IsHLS {
			continue
		}
		mBody, mCode, mErr := miruro.Fetch(ctx, cand.URL, cand.Referer, cand.Origin)
		if mErr != nil || mCode < 200 || mCode >= 300 {
			continue
		}
		parsed := miruro.ParseM3u8(string(mBody), cand.URL)
		if len(parsed.Variants) > 0 {
			best := parsed.Variants[0]
			picked = &miruro.PlayableStream{
				Label:    best.Label,
				Height:   best.Height,
				Server:   cand.Server,
				URL:      best.URL,
				Referer:  cand.Referer,
				Origin:   cand.Origin,
				IsHLS:    true,
				AudioURL: parsed.AudioURL,
				SubURL:   cand.SubURL,
			}
			break
		}
	}
	if picked == nil {
		fmt.Fprintln(os.Stderr, "FAIL: no valid HLS stream")
		return 15
	}

	fmt.Printf("4. load stream (%s · %s) resumed at 60s...\n", picked.Label, picked.Server)
	if err := player.LoadStream(*picked, 60.0); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: LoadStream returned: %v\n", err)
		return 16
	}

	const rw, rh = 320, 180
	px := make([]byte, rw*rh*4)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		st := player.PollStatus()
		if player.RenderFrame(px, rw, rh) {
			fmt.Printf("PASS: embedded libmpv resumed at %s / %s (%dx%d)\n",
				app.FormatTime(st.TimePos), app.FormatTime(st.Duration), st.VideoW, st.VideoH)
			return 0
		}
		time.Sleep(15 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "FAIL: timed out waiting for decoded video frame")
	return 17
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--self-test" {
			os.Exit(runSelfTest())
		}
	}

	desktop.EnsureAppImageDesktopEntry()

	var win *mygo.Window
	var pipWin *mygo.Window
	var controller *app.App

	mygo.Use(updater.Plugin)

	mygo.App.WhenReady(func() {
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{
					Label: "Anime Watcher",
					Submenu: []*mygo.MenuItem{
						{Role: mygo.RoleAbout},
						updater.MenuItem(),
						mygo.Separator(),
						{Role: mygo.RoleHide},
						{Role: mygo.RoleHideOthers},
						{Role: mygo.RoleUnhide},
						mygo.Separator(),
						{Role: mygo.RoleQuit},
					},
				},
				{
					Label: "Edit",
					Submenu: []*mygo.MenuItem{
						{Role: mygo.RoleUndo},
						{Role: mygo.RoleRedo},
						mygo.Separator(),
						{Role: mygo.RoleCut},
						{Role: mygo.RoleCopy},
						{Role: mygo.RolePaste},
						{Role: mygo.RoleSelectAll},
					},
				},
				{
					Label: "View",
					Submenu: []*mygo.MenuItem{
						{Role: mygo.RoleToggleFullScreen},
					},
				},
				{
					Label: "Window",
					Submenu: []*mygo.MenuItem{
						{Role: mygo.RoleMinimize},
						{Role: mygo.RoleZoom},
						{Role: mygo.RoleClose},
					},
				},
			}))
		} else {
			// Hide the in-window menu bar on Windows & Linux since all actions live in the ☰ hamburger menu.
			mygo.App.SetMenu(nil)
		}

		controller = app.New(app.Options{
			Hooks: app.WindowHooks{
				SetFullScreen: func(v bool) {
					if win != nil {
						win.SetFullScreen(v)
					}
				},
				IsFullScreen: func() bool {
					return win != nil && win.IsFullScreen()
				},
				SetTitle: func(t string) {
					if win != nil {
						win.SetTitle(t)
					}
				},
				OpenPiP: func(view func()) {
					if pipWin != nil {
						pipWin.Show()
						return
					}
					pipW, pipH := app.DefaultPiPW, app.DefaultPiPH
					opts := mygo.WindowOptions{
						Title:             "Picture-in-Picture",
						Width:             pipW,
						Height:            pipH,
						UseContentSize:    true,
						MinWidth:          app.PiPMinW,
						MinHeight:         158,
						MaxWidth:          app.PiPMaxW,
						MaxHeight:         630,
						TitleBarStyle:     mygo.TitleBarHidden,
						HideWindowButtons: true,
						AlwaysOnTop:       true,
						Panel:             true,
						SkipTaskbar:       true,
						DisableMinimize:   true,
						DisableMaximize:   true,
						BackgroundColor:   "#040508",
						Content:           ui.View(view),
					}
					if runtime.GOOS != "darwin" {
						opts.CornerRadius = 12
					}
					if disp := mygo.Screen.PrimaryDisplay(); disp.WorkArea.Width > pipW && disp.WorkArea.Height > pipH {
						px := disp.WorkArea.X + disp.WorkArea.Width - pipW - 24
						py := disp.WorkArea.Y + disp.WorkArea.Height - pipH - 24
						opts.Position = &mygo.Point{X: px, Y: py}
					}
					w := mygo.NewWindow(opts)
					w.SetAspectRatio(16.0 / 9.0)
					w.SetVisibleOnAllWorkspaces(true)
					w.OnClosed(func() {
						if pipWin == w {
							pipWin = nil
						}
						controller.OnPiPWindowClosed()
					})
					pipWin = w
				},
				ClosePiP: func() {
					if pipWin != nil {
						w := pipWin
						pipWin = nil
						w.Close()
					}
				},
				GetPiPBounds: func() (int, int, int, int) {
					if pipWin == nil {
						return 0, 0, app.DefaultPiPW, app.DefaultPiPH
					}
					r := pipWin.Bounds()
					return r.X, r.Y, r.Width, r.Height
				},
				SetPiPBounds: func(x, y, w, h int) {
					if pipWin != nil {
						pipWin.SetBounds(mygo.Rectangle{X: x, Y: y, Width: w, Height: h})
					}
				},
				CursorScreenPos: func() (int, int) {
					p := mygo.Screen.CursorScreenPoint()
					return p.X, p.Y
				},
				FocusMain: func() {
					if win != nil {
						if win.IsMinimized() {
							win.Restore()
						}
						win.Show()
						win.Focus()
					}
				},
				Quit: func() {
					mygo.App.Quit()
				},
				CheckUpdates:     updater.CheckForUpdates,
				OpenExternal:     func(u string) { _ = mygo.Shell.OpenExternal(u) },
				HasIINA:          mpv.HasIINA(),
				OpenIINA:         mpv.OpenInIINA,
				LoadHistory:      history.Load,
				SaveHistory:      history.Save,
				LoadSubs:         subs.Load,
				SaveSubs:         subs.Save,
				LoadMangaHistory: mangastore.LoadHistory,
				SaveMangaHistory: mangastore.SaveHistory,
				LoadMangaSubs:    mangastore.LoadSubs,
				SaveMangaSubs:    mangastore.SaveSubs,
			},
		})

		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Anime Watcher",
			Width:           app.DefaultWinW,
			Height:          app.DefaultWinH,
			MinWidth:        860,
			MinHeight:       540,
			BackgroundColor: "#0b0d12",
			Content:         ui.View(controller.View),
		})

		win.OnEnterFullScreen(func() {
			controller.SyncNativeFullscreen(true)
		})
		win.OnLeaveFullScreen(func() {
			controller.SyncNativeFullscreen(false)
		})
		win.OnClose(func(_ *mygo.CloseEvent) {
			controller.Shutdown()
		})
	})

	mygo.App.OnWillQuit(func(_ *mygo.QuitEvent) {
		if controller != nil {
			controller.Shutdown()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
