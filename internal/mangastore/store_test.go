package mangastore

import (
	"testing"
	"time"

	"aniwatch-mygo/internal/mangadex"
)

func TestMangaHistoryResumeCompletionAndDismiss(t *testing.T) {
	var list []HistoryEntry
	list = UpsertHistory(list, HistoryEntry{
		ID:          "m1",
		Title:       "Frieren",
		Status:      "ongoing",
		ChapterID:   "c1",
		Chapter:     "10",
		Page:        4,
		TotalPages:  20,
	})
	list = UpsertHistory(list, HistoryEntry{
		ID:          "m2",
		Title:       "Completed Manga",
		Status:      "completed",
		LastChapter: "50",
		ChapterID:   "c50",
		Chapter:     "50",
		Page:        19,
		TotalPages:  20,
	})

	// m2 is on final page of final chapter of a completed manga -> marked Completed & excluded from Continue Reading.
	m2, _ := FindHistory(list, "m2")
	if !m2.IsSeriesCompleted() || m2.IsInProgress() {
		t.Fatalf("expected m2 completed and not in progress: %+v", m2)
	}
	cw := ContinueReading(list)
	if len(cw) != 1 || cw[0].ID != "m1" {
		t.Fatalf("expected only m1 in ContinueReading, got %+v", cw)
	}

	// Dismissing m1 hides from ContinueReading while keeping in history.
	list = DismissFromContinueReading(list, "m1")
	if len(ContinueReading(list)) != 0 {
		t.Fatalf("expected m1 dismissed from ContinueReading")
	}
	if _, ok := FindHistory(list, "m1"); !ok {
		t.Fatalf("expected m1 still in full history")
	}
}

func TestMangaSubsAndNewChapterDetection(t *testing.T) {
	now := time.Now()
	sub := FromManga(mangadex.Manga{
		ID:            "m1",
		Title:         "Frieren",
		Status:        "ongoing",
		LatestChapNum: "140",
	}, now)
	subsList := AddSub(nil, sub)
	if !IsSubscribed(subsList, "m1") {
		t.Fatalf("expected m1 subscribed")
	}

	hist := &HistoryEntry{ID: "m1", Chapter: "138", ReadChapters: []string{"137", "138"}}
	if !HasNewChapter(sub, hist) {
		t.Fatalf("expected HasNewChapter=true (140 > 138)")
	}
	hist2 := &HistoryEntry{ID: "m1", Chapter: "140", ReadChapters: []string{"140"}}
	if HasNewChapter(sub, hist2) {
		t.Fatalf("expected HasNewChapter=false when caught up")
	}

	subsList = RemoveSub(subsList, "m1")
	if IsSubscribed(subsList, "m1") {
		t.Fatalf("expected m1 removed")
	}
}
