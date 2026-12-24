package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"aniwatch-mygo/internal/miruro"
)

// MaxEntries is the cap on persisted watch history entries.
const MaxEntries = 50

// Entry represents a single watched anime show/season, matching src/history.blood JSON schema.
type Entry struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Format      string  `json:"format"`
	Year        uint64  `json:"year"`
	Score       uint64  `json:"score"`
	EpCount     uint64  `json:"ep_count"`
	CoverURL    string  `json:"cover_url"`
	Episode     string  `json:"episode"`
	PositionSec float64 `json:"position_sec"`
	DurationSec float64 `json:"duration_sec"`
	Mode        string  `json:"mode"`
}

// File is the top-level JSON structure persisted to ~/.local/state/aniwatch/history.json.
type File struct {
	Entries []Entry `json:"entries"`
}

// ToAnimeItem converts a History Entry back into an AnimeItem for display in the Episodes panel.
func (e Entry) ToAnimeItem() miruro.AnimeItem {
	return miruro.AnimeItem{
		ID:       e.ID,
		Title:    e.Title,
		Format:   e.Format,
		Year:     e.Year,
		Score:    e.Score,
		EpCount:  e.EpCount,
		CoverURL: e.CoverURL,
	}
}

// Upsert inserts or moves entry to the front (most recent on top) and caps length at MaxEntries.
func Upsert(entries []Entry, entry Entry) []Entry {
	if entry.Mode == "" {
		entry.Mode = "sub"
	}
	next := make([]Entry, 0, len(entries)+1)
	next = append(next, entry)
	for _, item := range entries {
		if item.ID != entry.ID && len(next) < MaxEntries {
			next = append(next, item)
		}
	}
	return next
}

// UpdateProgress updates playback position and duration for showID on episode without reordering.
func UpdateProgress(entries []Entry, showID, episode string, pos, dur float64) bool {
	for i := range entries {
		if entries[i].ID == showID && entries[i].Episode == episode {
			entries[i].PositionSec = pos
			if dur > 0 {
				entries[i].DurationSec = dur
			}
			return true
		}
	}
	return false
}

// Find looks up a saved history entry by miruro show ID.
func Find(entries []Entry, showID string) (Entry, bool) {
	for _, item := range entries {
		if item.ID == showID {
			return item, true
		}
	}
	return Entry{}, false
}

// ResumeStartSec computes the resume start timestamp in seconds (resets to 0 if near start or finished).
func ResumeStartSec(pos, dur float64) float64 {
	if pos < 3.0 {
		return 0.0
	}
	if dur > 60.0 && pos >= dur-10.0 {
		return 0.0
	}
	return pos
}

// Encode serializes history entries to JSON matching the shared aniwatch schema.
func Encode(entries []Entry) string {
	if entries == nil {
		entries = []Entry{}
	}
	b, err := json.Marshal(File{Entries: entries})
	if err != nil {
		return `{"entries":[]}`
	}
	return string(b)
}

// Decode deserializes history entries from JSON, returning empty slice on malformed/empty input.
func Decode(raw string) []Entry {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var f File
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return nil
	}
	for i := range f.Entries {
		if f.Entries[i].Mode == "" {
			f.Entries[i].Mode = "sub"
		}
	}
	return f.Entries
}

// DirPath returns $HOME/.local/state/aniwatch.
func DirPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, ".local", "state", "aniwatch")
}

// FilePath returns $HOME/.local/state/aniwatch/history.json.
func FilePath() string {
	return filepath.Join(DirPath(), "history.json")
}

// Load reads persisted watch history from disk (returns nil if missing or unreadable).
func Load() []Entry {
	b, err := os.ReadFile(FilePath())
	if err != nil {
		return nil
	}
	return Decode(string(b))
}

// Save writes watch history to disk, creating parent directories if needed.
func Save(entries []Entry) error {
	dir := DirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(FilePath(), []byte(Encode(entries)), 0o644)
}
