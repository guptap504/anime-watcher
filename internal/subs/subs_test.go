package subs

import (
	"testing"
	"time"

	"aniwatch-mygo/internal/anilist"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
)

func TestAddRemoveFindAndJSONRoundtrip(t *testing.T) {
	now := time.Unix(1700000000, 0)
	s1 := FromAnimeItem(miruro.AnimeItem{
		ID:        "show-1",
		AnilistID: "21",
		Title:     "One Piece",
		Status:    "RELEASING",
		SubCount:  1180,
	}, now)
	s2 := FromAnimeItem(miruro.AnimeItem{
		ID:        "show-2",
		AnilistID: "154587",
		Title:     "Frieren",
		Status:    "FINISHED",
		EpCount:   28,
	}, now)

	list := Add(nil, s1)
	list = Add(list, s2)
	if len(list) != 2 || list[0].ID != "show-2" {
		t.Fatalf("expected show-2 at front, got %+v", list)
	}
	if !IsSubscribed(list, "", "21") {
		t.Fatalf("expected match by anilist ID")
	}

	raw := Encode(list)
	decoded := Decode(raw)
	if len(decoded) != 2 || decoded[1].Title != "One Piece" {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}

	list = Remove(list, "show-2", "")
	if len(list) != 1 || IsSubscribed(list, "show-2", "154587") {
		t.Fatalf("expected show-2 removed, got %+v", list)
	}
}

func TestMergeAiringAndUnwatchedEpisodes(t *testing.T) {
	now := time.Unix(1700000000, 0)
	sub := Subscription{
		ID:            "show-1",
		AnilistID:     "21",
		Title:         "One Piece",
		LatestAiredEp: 1180,
	}
	info := anilist.MediaInfo{
		ID:     21,
		Status: "RELEASING",
		NextAiring: &anilist.AiringEpisode{
			Episode:  1183,
			AiringAt: now.Add(26 * time.Hour).Unix(),
		},
	}
	updated, dropped := MergeAiring(sub, info, now)
	if !dropped || updated.LatestAiredEp != 1182 || updated.NextAiringEp != 1183 {
		t.Fatalf("unexpected MergeAiring: dropped=%v sub=%+v", dropped, updated)
	}

	hist := &history.Entry{
		ID:              "show-1",
		Episode:         "1180",
		WatchedEpisodes: []string{"1179", "1180"},
		PositionSec:     1400,
		DurationSec:     1420,
	}
	if n := UnwatchedNewEpisodes(updated, hist, now); n != 2 {
		t.Fatalf("expected 2 unwatched new episodes, got %d", n)
	}
	if next := NextUnwatchedEpisode(updated, hist, now); next != "1181" {
		t.Fatalf("expected next unwatched ep 1181, got %q", next)
	}
	// If user has never watched show-1, don't report 1182 unwatched episodes
	if n := UnwatchedNewEpisodes(updated, nil, now); n != 0 {
		t.Fatalf("expected 0 unwatched for never-started show, got %d", n)
	}
}

func TestCountdownAndScheduleBuckets(t *testing.T) {
	loc := time.FixedZone("TEST", 0)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, loc)

	if got := FormatCountdown(now.Add(2*24*time.Hour+5*time.Hour).Unix(), now); got != "2d 5h" {
		t.Fatalf("expected 2d 5h, got %q", got)
	}
	if got := FormatCountdown(now.Add(3*time.Hour+15*time.Minute).Unix(), now); got != "3h 15m" {
		t.Fatalf("expected 3h 15m, got %q", got)
	}
	if got := ScheduleBucket(now.Add(3*time.Hour).Unix(), now); got != "Today" {
		t.Fatalf("expected Today, got %q", got)
	}
	if got := ScheduleBucket(now.Add(24*time.Hour).Unix(), now); got != "Tomorrow" {
		t.Fatalf("expected Tomorrow, got %q", got)
	}
	if got := ScheduleBucket(now.Add(4*24*time.Hour).Unix(), now); got != "This Week" {
		t.Fatalf("expected This Week, got %q", got)
	}
	if got := ScheduleBucket(now.Add(10*24*time.Hour).Unix(), now); got != "Later" {
		t.Fatalf("expected Later, got %q", got)
	}
}
