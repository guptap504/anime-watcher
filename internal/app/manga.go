package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/mangadex"
	"aniwatch-mygo/internal/mangastore"
)

const mangaPageCacheDim = 1600

// ContentKind selects between Anime and Manga top-level sections.
type ContentKind int

const (
	KindAnime ContentKind = iota
	KindManga
)

// ReaderMode selects Single-Page or Vertical Scroll manga reading.
type ReaderMode int

const (
	ReaderSinglePage ReaderMode = iota
	ReaderVerticalScroll
)

// SetContentKind switches the top-level browse mode between Anime and Manga.
func (a *App) SetContentKind(k ContentKind) {
	if k == a.contentKind.Peek() {
		return
	}
	a.detailOpen.Set(false)
	a.mangaDetailOpen.Set(false)
	a.contentKind.Set(k)
	if a.page.Peek() == PageSearch {
		a.searchQuery.Set("")
		a.page.Set(PageHome)
		a.lastBrowsePage = PageHome
	}
	if k == KindManga {
		a.ensureMangaLoaded()
	}
	a.updateWindowTitle()
}

func (a *App) ensureMangaLoaded() {
	if a.noLoops {
		return
	}
	a.mangaInitOnce.Do(func() {
		a.prefetchMangaHistoryAndSubImages()
		a.LoadMangaHome()
		if len(a.mangaSubs.Peek()) > 0 {
			a.RefreshMangaSubscriptions(true)
		}
	})
}

// LoadMangaHome fetches Popular, Recently Updated, and Top Rated manga rows from MangaDex.
func (a *App) LoadMangaHome() {
	a.mangaLoadingHome.Set(true)
	a.mangaHomeError.Set("")
	if a.noLoops {
		return
	}
	go func() {
		cat, err := a.md.FetchCatalog(a.baseCtx)
		a.post(func() {
			a.mangaLoadingHome.Set(false)
			if err != nil {
				a.mangaHomeError.Set(fmt.Sprintf("Could not load MangaDex catalog (%v).", err))
				return
			}
			a.mangaPopular.Set(cat.Popular)
			a.mangaRecent.Set(cat.RecentlyUpdated)
			a.mangaTopRated.Set(cat.TopRated)
			a.prefetchMangaCovers(cat.Popular, 18)
			a.prefetchMangaCovers(cat.RecentlyUpdated, 18)
			a.prefetchMangaCovers(cat.TopRated, 18)
		})
	}()
}

// SubmitMangaSearch queries MangaDex for titles matching searchQuery.
func (a *App) SubmitMangaSearch() {
	q := strings.TrimSpace(a.searchQuery.Peek())
	if q == "" {
		return
	}
	a.mangaDetailOpen.Set(false)
	a.page.Set(PageSearch)
	a.mangaLoadingSearch.Set(true)
	a.mangaError.Set("")

	gen := a.mangaSearchGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		items, err := a.md.Search(a.baseCtx, q)
		a.post(func() {
			if a.mangaSearchGen.Load() != gen {
				return
			}
			a.mangaLoadingSearch.Set(false)
			if err != nil {
				a.mangaError.Set(fmt.Sprintf("Manga search failed: %v", err))
				return
			}
			a.mangaResults.Set(items)
			if len(items) == 0 {
				a.mangaError.Set("No manga results found.")
				return
			}
			a.mangaError.Set("")
			a.prefetchMangaCovers(items, 24)
		})
	}()
}

// OpenMangaDetail opens the Manga Detail modal without auto-opening a chapter.
func (a *App) OpenMangaDetail(m mangadex.Manga) {
	copyM := m
	a.mangaDetailItem.Set(&copyM)
	a.mangaDetailChapters.Set(nil)
	a.mangaDetailError.Set("")
	a.mangaDetailLoading.Set(true)
	a.mangaDetailOpen.Set(true)
	a.requestImage(m.CoverURL, posterCacheDim)

	gen := a.mangaDetailGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		chs, err := a.md.FetchChapters(a.baseCtx, m.ID)
		a.post(func() {
			if a.mangaDetailGen.Load() != gen {
				return
			}
			a.mangaDetailLoading.Set(false)
			if err != nil {
				a.mangaDetailError.Set(fmt.Sprintf("Could not load chapters: %v", err))
				return
			}
			a.mangaDetailChapters.Set(chs)
			if len(chs) == 0 {
				a.mangaDetailError.Set("No English chapters available on MangaDex for this title.")
			}
		})
	}()
}

// CloseMangaDetail closes the Manga Detail modal.
func (a *App) CloseMangaDetail() {
	a.mangaDetailOpen.Set(false)
}

// OpenMangaChapter starts reading a specific chapter (by index into chs) at startPage (0-indexed).
func (a *App) OpenMangaChapter(m mangadex.Manga, chs []mangadex.Chapter, chIdx int, startPage int) {
	if chIdx < 0 || chIdx >= len(chs) {
		return
	}
	ch := chs[chIdx]
	a.mangaDetailOpen.Set(false)

	// External-only chapters (e.g. MangaPlus) open cleanly in the default browser.
	if ch.ExternalURL != "" && ch.Pages == 0 {
		a.recordMangaRead(m, ch, 0, 1)
		if a.hooks.OpenExternal != nil {
			a.hooks.OpenExternal(ch.ExternalURL)
			a.toast("Opened Chapter " + ch.Chapter + " in browser")
		} else {
			a.mangaReaderError.Set("Chapter " + ch.Chapter + " is hosted externally: " + ch.ExternalURL)
		}
		return
	}

	copyM := m
	a.currentManga.Set(&copyM)
	a.mangaChapters.Set(chs)
	a.selectedChapter.Set(chIdx)
	a.mangaPageURLs.Set(nil)
	a.mangaPageIndex.Set(max(0, startPage))
	a.mangaReaderError.Set("")
	a.mangaLoadingPages.Set(true)
	a.page.Set(PageRead)
	a.updateWindowTitle()

	a.recordMangaRead(copyM, ch, max(0, startPage), ch.Pages)

	gen := a.mangaPagesGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		cp, err := a.md.FetchChapterPages(a.baseCtx, ch.ID)
		a.post(func() {
			if a.mangaPagesGen.Load() != gen {
				return
			}
			a.mangaLoadingPages.Set(false)
			if err != nil || len(cp.PageURLs) == 0 {
				a.mangaReaderError.Set(fmt.Sprintf("Could not load chapter pages (%v).", err))
				return
			}
			a.mangaPageURLs.Set(cp.PageURLs)
			pIdx := a.mangaPageIndex.Peek()
			if pIdx >= len(cp.PageURLs) {
				pIdx = len(cp.PageURLs) - 1
			}
			if pIdx < 0 {
				pIdx = 0
			}
			a.mangaPageIndex.Set(pIdx)
			a.updateMangaPageHistory(pIdx, len(cp.PageURLs))
			a.prefetchReaderPages(cp.PageURLs, pIdx)
		})
	}()
}

// ResumeMangaHistory opens the manga straight into PageRead at the saved chapter and exact page.
func (a *App) ResumeMangaHistory(h mangastore.HistoryEntry) {
	m := h.ToManga()
	a.mangaDetailOpen.Set(false)
	copyM := m
	a.currentManga.Set(&copyM)
	a.mangaChapters.Set(nil)
	a.selectedChapter.Set(-1)
	a.mangaPageURLs.Set(nil)
	a.mangaPageIndex.Set(max(0, h.Page))
	a.mangaReaderError.Set("")
	a.mangaLoadingPages.Set(true)
	a.page.Set(PageRead)
	a.updateWindowTitle()

	gen := a.mangaPagesGen.Add(1)
	if a.noLoops {
		return
	}
	go func() {
		chs, err := a.md.FetchChapters(a.baseCtx, h.ID)
		a.post(func() {
			if a.mangaPagesGen.Load() != gen {
				return
			}
			if err != nil || len(chs) == 0 {
				a.mangaLoadingPages.Set(false)
				a.mangaReaderError.Set("Could not load chapters to resume reading.")
				return
			}
			idx := 0
			for i, c := range chs {
				if (h.ChapterID != "" && c.ID == h.ChapterID) || c.Chapter == h.Chapter {
					idx = i
					break
				}
			}
			startPage := h.Page
			// If previous chapter was finished and a next chapter exists, jump straight to next chapter page 0!
			if h.IsChapterFinished() && idx+1 < len(chs) {
				idx++
				startPage = 0
			}
			a.OpenMangaChapter(copyM, chs, idx, startPage)
		})
	}()
}

// PlayMangaFromDetail opens the saved chapter+page if in history, else Chapter 1.
func (a *App) PlayMangaFromDetail() {
	m := a.mangaDetailItem.Peek()
	if m == nil {
		return
	}
	chs := a.mangaDetailChapters.Peek()
	if h, ok := mangastore.FindHistory(a.mangaHistory.Peek(), m.ID); ok && h.Chapter != "" {
		if len(chs) > 0 {
			idx := 0
			for i, c := range chs {
				if (h.ChapterID != "" && c.ID == h.ChapterID) || c.Chapter == h.Chapter {
					idx = i
					break
				}
			}
			startPage := h.Page
			if h.IsChapterFinished() && idx+1 < len(chs) {
				idx++
				startPage = 0
			}
			a.OpenMangaChapter(*m, chs, idx, startPage)
			return
		}
		a.ResumeMangaHistory(h)
		return
	}
	if len(chs) > 0 {
		a.OpenMangaChapter(*m, chs, 0, 0)
	}
}

// ReturnToReader switches back to PageRead when a manga is loaded.
func (a *App) ReturnToReader() {
	if a.currentManga.Peek() == nil {
		return
	}
	a.mangaDetailOpen.Set(false)
	a.page.Set(PageRead)
	a.updateWindowTitle()
}

// BackFromReader returns to the last Browse page from PageRead.
func (a *App) BackFromReader() {
	if a.fullscreen.Peek() {
		a.ExitFullscreen()
	}
	target := a.lastBrowsePage
	if target == PageWatch || target == PageRead {
		target = PageHome
	}
	a.page.Set(target)
	a.updateWindowTitle()
}

// SetMangaPage navigates to page index p (0-indexed) and persists reading progress.
func (a *App) SetMangaPage(p int) {
	urls := a.mangaPageURLs.Peek()
	if len(urls) == 0 {
		return
	}
	if p < 0 {
		a.PrevMangaChapter()
		return
	}
	if p >= len(urls) {
		a.NextMangaChapter()
		return
	}
	a.mangaPageIndex.Set(p)
	a.updateMangaPageHistory(p, len(urls))
	a.prefetchReaderPages(urls, p)
}

func (a *App) NextMangaPage() {
	a.SetMangaPage(a.mangaPageIndex.Peek() + 1)
}

func (a *App) PrevMangaPage() {
	a.SetMangaPage(a.mangaPageIndex.Peek() - 1)
}

func (a *App) NextMangaChapter() {
	m := a.currentManga.Peek()
	chs := a.mangaChapters.Peek()
	idx := a.selectedChapter.Peek()
	if m != nil && idx >= 0 && idx+1 < len(chs) {
		a.OpenMangaChapter(*m, chs, idx+1, 0)
	}
}

func (a *App) PrevMangaChapter() {
	m := a.currentManga.Peek()
	chs := a.mangaChapters.Peek()
	idx := a.selectedChapter.Peek()
	if m != nil && idx > 0 && idx < len(chs) {
		a.OpenMangaChapter(*m, chs, idx-1, 0)
	}
}

func (a *App) SetReaderMode(mode ReaderMode) {
	a.readerMode.Set(mode)
	if mode == ReaderVerticalScroll {
		// Prefetch all pages for smooth vertical reading.
		urls := a.mangaPageURLs.Peek()
		for i := 0; i < min(len(urls), 30); i++ {
			a.requestImage(urls[i], mangaPageCacheDim)
		}
	}
}

func (a *App) prefetchReaderPages(urls []string, cur int) {
	if a.readerMode.Peek() == ReaderVerticalScroll {
		for i := 0; i < min(len(urls), 24); i++ {
			a.requestImage(urls[i], mangaPageCacheDim)
		}
		return
	}
	for delta := 0; delta <= 4; delta++ {
		if idx := cur + delta; idx >= 0 && idx < len(urls) {
			a.requestImage(urls[idx], mangaPageCacheDim)
		}
	}
	if cur-1 >= 0 {
		a.requestImage(urls[cur-1], mangaPageCacheDim)
	}
}

// --- Manga History & Subscriptions ---

func (a *App) recordMangaRead(m mangadex.Manga, ch mangadex.Chapter, page, totalPages int) {
	entry := mangastore.HistoryEntry{
		ID:           m.ID,
		Title:        m.Title,
		Status:       m.Status,
		Year:         m.Year,
		CoverURL:     m.CoverURL,
		LastChapter:  m.LastChapter,
		ChapterID:    ch.ID,
		Chapter:      ch.Chapter,
		ChapterTitle: ch.Title,
		Page:         page,
		TotalPages:   totalPages,
		UpdatedAt:    time.Now().Unix(),
	}
	next := mangastore.UpsertHistory(a.mangaHistory.Peek(), entry)
	a.mangaHistory.Set(next)
	a.saveMangaHistoryAsync()
}

func (a *App) updateMangaPageHistory(page, totalPages int) {
	m := a.currentManga.Peek()
	chs := a.mangaChapters.Peek()
	idx := a.selectedChapter.Peek()
	if m == nil || idx < 0 || idx >= len(chs) {
		return
	}
	entries := append([]mangastore.HistoryEntry(nil), a.mangaHistory.Peek()...)
	if mangastore.UpdatePage(entries, m.ID, chs[idx].Chapter, page, totalPages) {
		a.mangaHistory.Set(entries)
		a.saveMangaHistoryAsync()
	}
}

func (a *App) DismissContinueReading(mangaID, title string) {
	next := mangastore.DismissFromContinueReading(a.mangaHistory.Peek(), mangaID)
	a.mangaHistory.Set(next)
	a.saveMangaHistoryAsync()
	if title != "" {
		a.toast("Removed " + truncateText(title, 34) + " from Continue Reading")
	}
}

func (a *App) RemoveMangaHistoryItem(mangaID string) {
	next := mangastore.RemoveHistory(a.mangaHistory.Peek(), mangaID)
	a.mangaHistory.Set(next)
	a.saveMangaHistoryAsync()
}

func (a *App) ClearAllMangaHistory() {
	a.mangaHistory.Set(nil)
	a.saveMangaHistoryAsync()
	a.toast("Manga reading history cleared")
}

func (a *App) IsMangaSubscribed(id string) bool {
	return mangastore.IsSubscribed(a.mangaSubs.Get(), id)
}

func (a *App) ToggleMangaSubscribe(m mangadex.Manga) {
	list := a.mangaSubs.Peek()
	if mangastore.IsSubscribed(list, m.ID) {
		next := mangastore.RemoveSub(list, m.ID)
		a.mangaSubs.Set(next)
		a.saveMangaSubsAsync()
		a.toast("Removed " + truncateText(m.Title, 34) + " from Manga Subscribed")
		return
	}
	sub := mangastore.FromManga(m, time.Now())
	next := mangastore.AddSub(list, sub)
	a.mangaSubs.Set(next)
	a.saveMangaSubsAsync()
	a.requestImage(sub.CoverURL, posterCacheDim)
	a.toast("Subscribed to " + truncateText(m.Title, 34))
	if !a.noLoops {
		a.RefreshMangaSubscriptions(false)
	}
}

func (a *App) UnsubscribeManga(id, title string) {
	next := mangastore.RemoveSub(a.mangaSubs.Peek(), id)
	a.mangaSubs.Set(next)
	a.saveMangaSubsAsync()
	if title != "" {
		a.toast("Unsubscribed from " + truncateText(title, 34))
	}
}

// RefreshMangaSubscriptions checks MangaDex for the latest English chapter of each subscribed manga.
func (a *App) RefreshMangaSubscriptions(notifyDrops bool) {
	list := a.mangaSubs.Peek()
	if len(list) == 0 || a.noLoops {
		return
	}
	a.mangaRefreshingSubs.Set(true)
	snapshot := append([]mangastore.Subscription(nil), list...)

	go func() {
		type res struct {
			id   string
			ch   mangadex.Chapter
			have bool
		}
		results := make([]res, len(snapshot))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i, sub := range snapshot {
			idx := i
			id := sub.ID
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(a.baseCtx, 10*time.Second)
				defer cancel()
				ch, ok, err := a.md.FetchLatestChapter(ctx, id)
				if err == nil && ok {
					results[idx] = res{id: id, ch: ch, have: true}
				}
			}()
		}
		wg.Wait()

		a.post(func() {
			a.mangaRefreshingSubs.Set(false)
			cur := append([]mangastore.Subscription(nil), a.mangaSubs.Peek()...)
			hist := a.mangaHistory.Peek()
			byID := make(map[string]mangadex.Chapter, len(results))
			for _, r := range results {
				if r.have {
					byID[r.id] = r.ch
				}
			}
			changed := false
			var dropped []string
			for i := range cur {
				ch, ok := byID[cur[i].ID]
				if !ok {
					continue
				}
				if ch.Chapter != cur[i].LatestChapterNum || ch.PublishAt != cur[i].LatestChapterAt {
					cur[i].LatestChapterNum = ch.Chapter
					cur[i].LatestChapterAt = ch.PublishAt
					changed = true
				}
				if notifyDrops && cur[i].LastNotifiedChNum != ch.Chapter {
					var hPtr *mangastore.HistoryEntry
					if h, found := mangastore.FindHistory(hist, cur[i].ID); found {
						hPtr = &h
					}
					if mangastore.HasNewChapter(cur[i], hPtr) {
						dropped = append(dropped, fmt.Sprintf("%s Ch %s", cur[i].Title, ch.Chapter))
						cur[i].LastNotifiedChNum = ch.Chapter
						changed = true
					}
				}
			}
			if changed {
				a.mangaSubs.Set(cur)
				a.saveMangaSubsAsync()
			}
			if len(dropped) == 1 {
				a.toast("New chapter ready: " + dropped[0])
			} else if len(dropped) > 1 {
				a.toast(fmt.Sprintf("%d subscribed manga have new chapters!", len(dropped)))
			}
		})
	}()
}

// TotalNewSubscribedMangaChapters returns how many subscribed manga have unread newer chapters.
func (a *App) TotalNewSubscribedMangaChapters() int {
	list := a.mangaSubs.Get()
	hist := a.mangaHistory.Get()
	count := 0
	for _, sub := range list {
		var hPtr *mangastore.HistoryEntry
		if h, ok := mangastore.FindHistory(hist, sub.ID); ok {
			hPtr = &h
		}
		if mangastore.HasNewChapter(sub, hPtr) {
			count++
		}
	}
	return count
}

// NewChapterSubs returns subscribed manga with unread newer chapters.
func (a *App) NewChapterSubs() []mangastore.Subscription {
	list := a.mangaSubs.Get()
	hist := a.mangaHistory.Get()
	var out []mangastore.Subscription
	for _, sub := range list {
		var hPtr *mangastore.HistoryEntry
		if h, ok := mangastore.FindHistory(hist, sub.ID); ok {
			hPtr = &h
		}
		if mangastore.HasNewChapter(sub, hPtr) {
			out = append(out, sub)
		}
	}
	return out
}

func (a *App) saveMangaHistoryAsync() {
	if a.hooks.SaveMangaHistory == nil {
		return
	}
	entries := append([]mangastore.HistoryEntry(nil), a.mangaHistory.Peek()...)
	if a.noLoops {
		_ = a.hooks.SaveMangaHistory(entries)
		return
	}
	go func() {
		_ = a.hooks.SaveMangaHistory(entries)
	}()
}

func (a *App) saveMangaSubsAsync() {
	if a.hooks.SaveMangaSubs == nil {
		return
	}
	list := append([]mangastore.Subscription(nil), a.mangaSubs.Peek()...)
	if a.noLoops {
		_ = a.hooks.SaveMangaSubs(list)
		return
	}
	go func() {
		_ = a.hooks.SaveMangaSubs(list)
	}()
}

func (a *App) prefetchMangaCovers(items []mangadex.Manga, limit int) {
	n := min(len(items), limit)
	for i := 0; i < n; i++ {
		a.requestImage(items[i].CoverURL, posterCacheDim)
	}
}

func (a *App) prefetchMangaHistoryAndSubImages() {
	for i, h := range a.mangaHistory.Peek() {
		if i >= 20 {
			break
		}
		a.requestImage(h.CoverURL, posterCacheDim)
	}
	for i, sub := range a.mangaSubs.Peek() {
		if i >= 24 {
			break
		}
		a.requestImage(sub.CoverURL, posterCacheDim)
	}
}

func mangaStatusDisplay(status string) string {
	switch strings.ToLower(status) {
	case "ongoing":
		return "Ongoing"
	case "completed":
		return "Completed"
	case "hiatus":
		return "Hiatus"
	case "cancelled":
		return "Cancelled"
	default:
		return status
	}
}

// Keep unused history import guard clean: RecencyBucket is shared by Manga History view.
var _ = history.RecencyBucket
