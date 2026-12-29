package mangastore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/mangadex"
)

const MaxHistoryEntries = 100

// HistoryEntry persists reading progress (chapter + 0-indexed page) for a manga title.
type HistoryEntry struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Status          string   `json:"status,omitempty"`
	Year            int      `json:"year,omitempty"`
	CoverURL        string   `json:"cover_url,omitempty"`
	LastChapter     string   `json:"last_chapter,omitempty"` // total/final chapter if known
	ChapterID       string   `json:"chapter_id"`
	Chapter         string   `json:"chapter"`
	ChapterTitle    string   `json:"chapter_title,omitempty"`
	Page            int      `json:"page"`        // 0-indexed current page
	TotalPages      int      `json:"total_pages"` // page count of current chapter
	UpdatedAt       int64    `json:"updated_at,omitempty"`
	ReadChapters    []string `json:"read_chapters,omitempty"`
	Completed       bool     `json:"completed,omitempty"`
	Dismissed       bool     `json:"dismissed,omitempty"`
}

// Subscription persists a subscribed manga tracked for newly published chapters.
type Subscription struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Status            string `json:"status,omitempty"`
	Year              int    `json:"year,omitempty"`
	CoverURL          string `json:"cover_url,omitempty"`
	LastChapter       string `json:"last_chapter,omitempty"`
	LatestChapterNum  string `json:"latest_chapter_num,omitempty"`
	LatestChapterAt   int64  `json:"latest_chapter_at,omitempty"`
	AddedAt           int64  `json:"added_at,omitempty"`
	LastNotifiedChNum string `json:"last_notified_ch_num,omitempty"`
}

type historyFile struct {
	Entries []HistoryEntry `json:"entries"`
}

type subsFile struct {
	Subscriptions []Subscription `json:"subscriptions"`
}

// ToManga converts a HistoryEntry back into a mangadex.Manga.
func (e HistoryEntry) ToManga() mangadex.Manga {
	return mangadex.Manga{
		ID:          e.ID,
		Title:       e.Title,
		Status:      e.Status,
		Year:        e.Year,
		CoverURL:    e.CoverURL,
		LastChapter: e.LastChapter,
	}
}

// ToManga converts a Subscription back into a mangadex.Manga.
func (s Subscription) ToManga() mangadex.Manga {
	return mangadex.Manga{
		ID:            s.ID,
		Title:         s.Title,
		Status:        s.Status,
		Year:          s.Year,
		CoverURL:      s.CoverURL,
		LastChapter:   s.LastChapter,
		LatestChapNum: s.LatestChapterNum,
	}
}

// FromManga creates a Subscription from a mangadex.Manga.
func FromManga(m mangadex.Manga, now time.Time) Subscription {
	latest := m.LatestChapNum
	if latest == "" && m.Status == "completed" {
		latest = m.LastChapter
	}
	return Subscription{
		ID:               m.ID,
		Title:            m.Title,
		Status:           m.Status,
		Year:             m.Year,
		CoverURL:         m.CoverURL,
		LastChapter:      m.LastChapter,
		LatestChapterNum: latest,
		AddedAt:          now.Unix(),
	}
}

// IsChapterFinished returns true when the reader has reached the final page of the chapter.
func (e HistoryEntry) IsChapterFinished() bool {
	return e.TotalPages > 0 && e.Page >= e.TotalPages-1
}

// IsSeriesCompleted returns true when explicitly completed or on the last page of the final chapter of a completed manga.
func (e HistoryEntry) IsSeriesCompleted() bool {
	if e.Completed {
		return true
	}
	if !e.IsChapterFinished() {
		return false
	}
	if strings.EqualFold(e.Status, "completed") && e.LastChapter != "" {
		return mangadex.CompareChapNum(e.Chapter, e.LastChapter) >= 0
	}
	return false
}

// IsInProgress returns true when the manga should appear in Home's Continue Reading carousel.
func (e HistoryEntry) IsInProgress() bool {
	if e.Chapter == "" || e.Dismissed || e.IsSeriesCompleted() {
		return false
	}
	return true
}

// ProgressRatio returns 0..1 reading completion for the current chapter.
func (e HistoryEntry) ProgressRatio() float32 {
	if e.TotalPages <= 0 {
		return 0
	}
	r := float32(e.Page+1) / float32(e.TotalPages)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

// ContinueReading filters entries to non-dismissed, in-progress manga.
func ContinueReading(entries []HistoryEntry) []HistoryEntry {
	var out []HistoryEntry
	for _, e := range entries {
		if e.IsInProgress() {
			out = append(out, e)
		}
	}
	return out
}

// UpsertHistory inserts or moves entry to the front, preserving read chapters and clearing Dismissed.
func UpsertHistory(entries []HistoryEntry, entry HistoryEntry) []HistoryEntry {
	if entry.UpdatedAt == 0 {
		entry.UpdatedAt = time.Now().Unix()
	}
	for _, old := range entries {
		if old.ID == entry.ID {
			if entry.Status == "" {
				entry.Status = old.Status
			}
			if entry.LastChapter == "" {
				entry.LastChapter = old.LastChapter
			}
			if entry.CoverURL == "" {
				entry.CoverURL = old.CoverURL
			}
			entry.ReadChapters = mergeUnique(old.ReadChapters, entry.ReadChapters)
			if old.Chapter != "" {
				entry.ReadChapters = appendUnique(entry.ReadChapters, old.Chapter)
			}
			break
		}
	}
	if entry.Chapter != "" {
		entry.ReadChapters = appendUnique(entry.ReadChapters, entry.Chapter)
	}
	entry.Dismissed = false
	entry.Completed = entry.IsSeriesCompleted()

	next := make([]HistoryEntry, 0, len(entries)+1)
	next = append(next, entry)
	for _, item := range entries {
		if item.ID != entry.ID && len(next) < MaxHistoryEntries {
			next = append(next, item)
		}
	}
	return next
}

// UpdatePage updates current page & total pages for mangaID on chapter without reordering.
func UpdatePage(entries []HistoryEntry, mangaID, chapter string, page, totalPages int) bool {
	for i := range entries {
		if entries[i].ID == mangaID && entries[i].Chapter == chapter {
			entries[i].Page = page
			if totalPages > 0 {
				entries[i].TotalPages = totalPages
			}
			entries[i].UpdatedAt = time.Now().Unix()
			entries[i].ReadChapters = appendUnique(entries[i].ReadChapters, chapter)
			if entries[i].IsSeriesCompleted() {
				entries[i].Completed = true
			} else if entries[i].Completed && !entries[i].IsChapterFinished() {
				entries[i].Completed = false
			}
			return true
		}
	}
	return false
}

// DismissFromContinueReading hides a manga from Home's Continue Reading while keeping it in History.
func DismissFromContinueReading(entries []HistoryEntry, mangaID string) []HistoryEntry {
	next := make([]HistoryEntry, len(entries))
	copy(next, entries)
	for i := range next {
		if next[i].ID == mangaID {
			next[i].Dismissed = true
			break
		}
	}
	return next
}

// RemoveHistory deletes mangaID from reading history.
func RemoveHistory(entries []HistoryEntry, mangaID string) []HistoryEntry {
	next := make([]HistoryEntry, 0, len(entries))
	for _, e := range entries {
		if e.ID != mangaID {
			next = append(next, e)
		}
	}
	return next
}

// FindHistory looks up a history entry by MangaDex ID.
func FindHistory(entries []HistoryEntry, mangaID string) (HistoryEntry, bool) {
	for _, e := range entries {
		if e.ID == mangaID {
			return e, true
		}
	}
	return HistoryEntry{}, false
}

// IsChapterRead reports whether chNum has been opened/read.
func IsChapterRead(e HistoryEntry, chNum string) bool {
	if e.Chapter == chNum {
		return true
	}
	for _, c := range e.ReadChapters {
		if c == chNum {
			return true
		}
	}
	return false
}

// HighestReadChapter returns the numerically highest chapter string recorded in e.
func HighestReadChapter(e HistoryEntry) string {
	best := e.Chapter
	for _, c := range e.ReadChapters {
		if best == "" || mangadex.CompareChapNum(c, best) > 0 {
			best = c
		}
	}
	return best
}

// AddSub inserts or updates sub at the front of the subscriptions list.
func AddSub(list []Subscription, sub Subscription) []Subscription {
	next := make([]Subscription, 0, len(list)+1)
	next = append(next, sub)
	for _, item := range list {
		if item.ID != sub.ID {
			next = append(next, item)
		}
	}
	return next
}

// RemoveSub deletes mangaID from subscriptions.
func RemoveSub(list []Subscription, mangaID string) []Subscription {
	next := make([]Subscription, 0, len(list))
	for _, item := range list {
		if item.ID != mangaID {
			next = append(next, item)
		}
	}
	return next
}

// IsSubscribed reports whether mangaID is subscribed.
func IsSubscribed(list []Subscription, mangaID string) bool {
	for _, item := range list {
		if item.ID == mangaID {
			return true
		}
	}
	return false
}

// HasNewChapter returns true if a subscribed manga has a newly published chapter beyond the user's highest read chapter.
func HasNewChapter(sub Subscription, hist *HistoryEntry) bool {
	if sub.LatestChapterNum == "" || hist == nil {
		return false
	}
	highest := HighestReadChapter(*hist)
	if highest == "" {
		return false
	}
	return mangadex.CompareChapNum(sub.LatestChapterNum, highest) > 0
}

// --- Persistence ---

func HistoryFilePath() string {
	return filepath.Join(history.DirPath(), "manga_history.json")
}

func SubsFilePath() string {
	return filepath.Join(history.DirPath(), "manga_subs.json")
}

func LoadHistory() []HistoryEntry {
	b, err := os.ReadFile(HistoryFilePath())
	if err != nil {
		return nil
	}
	var f historyFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil
	}
	return f.Entries
}

func SaveHistory(entries []HistoryEntry) error {
	dir := history.DirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if entries == nil {
		entries = []HistoryEntry{}
	}
	raw, err := json.MarshalIndent(historyFile{Entries: entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp := HistoryFilePath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, HistoryFilePath())
}

func LoadSubs() []Subscription {
	b, err := os.ReadFile(SubsFilePath())
	if err != nil {
		return nil
	}
	var f subsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil
	}
	return f.Subscriptions
}

func SaveSubs(list []Subscription) error {
	dir := history.DirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if list == nil {
		list = []Subscription{}
	}
	raw, err := json.MarshalIndent(subsFile{Subscriptions: list}, "", "  ")
	if err != nil {
		return err
	}
	tmp := SubsFilePath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, SubsFilePath())
}

func appendUnique(list []string, val string) []string {
	if val == "" {
		return list
	}
	for _, x := range list {
		if x == val {
			return list
		}
	}
	out := make([]string, len(list)+1)
	copy(out, list)
	out[len(list)] = val
	return out
}

func mergeUnique(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, x := range b {
		out = appendUnique(out, x)
	}
	return out
}
