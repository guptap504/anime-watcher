package history

import (
	"fmt"
	"testing"
)

func TestUpsertAndCap(t *testing.T) {
	var list []Entry
	list = Upsert(list, Entry{ID: "s1", Title: "Frieren", Episode: "1", PositionSec: 120.0, DurationSec: 1500.0})
	list = Upsert(list, Entry{ID: "s2", Title: "Frieren Season 2", Episode: "3", PositionSec: 400.0, DurationSec: 1440.0})
	if len(list) != 2 || list[0].ID != "s2" || list[1].ID != "s1" {
		t.Fatalf("unexpected order: %+v", list)
	}

	list = Upsert(list, Entry{ID: "s1", Title: "Frieren", Episode: "2", PositionSec: 65.0, DurationSec: 1500.0})
	if len(list) != 2 || list[0].ID != "s1" || list[0].Episode != "2" || list[0].PositionSec != 65.0 || list[1].ID != "s2" {
		t.Fatalf("unexpected upsert result: %+v", list)
	}

	for i := 0; i < MaxEntries+15; i++ {
		list = Upsert(list, Entry{ID: fmt.Sprintf("id-%d", i), Title: "Show", Episode: "1"})
	}
	if len(list) != MaxEntries {
		t.Fatalf("len(list) = %d, want %d", len(list), MaxEntries)
	}
}

func TestUpdateProgress(t *testing.T) {
	list := []Entry{{ID: "s1", Title: "Frieren", Episode: "4", PositionSec: 10.0, DurationSec: 1500.0}}
	if !UpdateProgress(list, "s1", "4", 512.5, 1559.0) {
		t.Fatalf("expected UpdateProgress to return true")
	}
	if list[0].PositionSec != 512.5 || list[0].DurationSec != 1559.0 {
		t.Fatalf("unexpected entry: %+v", list[0])
	}
	if UpdateProgress(list, "s1", "5", 10.0, 1500.0) {
		t.Fatalf("expected UpdateProgress to return false for non-matching episode")
	}
}

func TestResumeStartSec(t *testing.T) {
	if got := ResumeStartSec(1.5, 1500.0); got != 0.0 {
		t.Fatalf("got %v, want 0", got)
	}
	if got := ResumeStartSec(320.0, 1500.0); got != 320.0 {
		t.Fatalf("got %v, want 320", got)
	}
	if got := ResumeStartSec(1495.0, 1500.0); got != 0.0 {
		t.Fatalf("got %v, want 0", got)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	list := []Entry{{
		ID:          "wHWR9m4",
		Title:       "Frieren: Beyond Journey's End",
		Format:      "TV",
		Year:        2023,
		Score:       91,
		EpCount:     28,
		CoverURL:    "https://img.example/f.jpg",
		Episode:     "5",
		PositionSec: 660.5,
		DurationSec: 1559.0,
		Mode:        "sub",
	}}
	raw := Encode(list)
	back := Decode(raw)
	if len(back) != 1 {
		t.Fatalf("len(back) = %d", len(back))
	}
	if back[0] != list[0] {
		t.Fatalf("mismatch:\ngot:  %+v\nwant: %+v", back[0], list[0])
	}
	if got := Decode("not json"); len(got) != 0 {
		t.Fatalf("expected empty on malformed JSON, got %+v", got)
	}
}
