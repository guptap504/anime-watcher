package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aniwatch-mygo/internal/miruro"
)

// MaxEntries is the cap on persisted watch history entries.
const MaxEntries = 100

// CompletionThresholdSec is the remaining-time threshold (< 1 minute) below which
// an episode (and a series on its final episode) is considered finished.
const CompletionThresholdSec = 60.0

// Entry represents a single watched anime show/season, backwards-compatible with history.json.
type Entry struct {
	ID              string   `json:"id"`
	AnilistID       string   `json:"anilist_id,omitempty"`
	Title           string   `json:"title"`
	Format          string   `json:"format"`
	Year            uint64   `json:"year"`
	Score           uint64   `json:"score"`
	EpCount         uint64   `json:"ep_count"`
	CoverURL        string   `json:"cover_url"`
	BackdropURL     string   `json:"backdrop_url,omitempty"`
	Episode         string   `json:"episode"`
	PositionSec     float64  `json:"position_sec"`
	DurationSec     float64  `json:"duration_sec"`
	Mode            string   `json:"mode"`
	UpdatedAt       int64    `json:"updated_at,omitempty"`
	WatchedEpisodes []string `json:"watched_episodes,omitempty"`
	Completed       bool     `json:"completed,omitempty"`
	Dismissed       bool     `json:"dismissed,omitempty"`
}

// File is the top-level JSON structure persisted to ~/.local/state/aniwatch/history.json.
type File struct {
	Entries []Entry `json:"entries"`
}

// ToAnimeItem converts a History Entry back into an AnimeItem.
func (e Entry) ToAnimeItem() miruro.AnimeItem {
	return miruro.AnimeItem{
		ID:          e.ID,
		AnilistID:   e.AnilistID,
		Title:       e.Title,
		Format:      e.Format,
		Year:        e.Year,
		Score:       e.Score,
		EpCount:     e.EpCount,
		CoverURL:    e.CoverURL,
		BackdropURL: e.BackdropURL,
	}
}

// IsEpisodeCompleted returns true when the current episode has less than 1 minute remaining.
func (e Entry) IsEpisodeCompleted() bool {
	if e.DurationSec <= CompletionThresholdSec {
		return false
	}
	return (e.DurationSec - e.PositionSec) < CompletionThresholdSec
}

// IsSeriesCompleted returns true when the show is explicitly marked done or the final
// episode has less than 1 minute remaining.
func (e Entry) IsSeriesCompleted() bool {
	if e.Completed {
		return true
	}
	if !e.IsEpisodeCompleted() {
		return false
	}
	curNum := parseEpWhole(e.Episode)
	return e.EpCount > 0 && curNum >= e.EpCount
}

// NextEpisodeAfterCompleted returns the next episode number when the current episode is
// finished (< 1 min left) and more episodes remain in the series; otherwise "".
func (e Entry) NextEpisodeAfterCompleted() string {
	if !e.IsEpisodeCompleted() || e.IsSeriesCompleted() {
		return ""
	}
	curNum := parseEpWhole(e.Episode)
	if curNum == 0 {
		return ""
	}
	if e.EpCount > 0 && curNum >= e.EpCount {
		return ""
	}
	return strconv.FormatUint(curNum+1, 10)
}

// IsInProgress returns true if the show should appear in the Home "Continue Watching" row.
func (e Entry) IsInProgress() bool {
	if e.Episode == "" || e.Dismissed || e.IsSeriesCompleted() {
		return false
	}
	return true
}

// ContinueWatching filters entries down to shows currently in progress and not dismissed.
func ContinueWatching(entries []Entry) []Entry {
	var out []Entry
	for _, e := range entries {
		if e.IsInProgress() {
			out = append(out, e)
		}
	}
	return out
}

// DismissFromContinueWatching hides a show from the Home Continue Watching row while keeping it in History.
func DismissFromContinueWatching(entries []Entry, showID string) []Entry {
	next := make([]Entry, len(entries))
	copy(next, entries)
	for i := range next {
		if next[i].ID == showID {
			next[i].Dismissed = true
			break
		}
	}
	return next
}

// ProgressRatio returns 0..1 playback completion for the current episode.
func (e Entry) ProgressRatio() float32 {
	if e.DurationSec <= 0 || e.PositionSec <= 0 {
		return 0
	}
	r := float32(e.PositionSec / e.DurationSec)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

// Upsert inserts or moves entry to the front (most recent on top), preserving watched episode set, and caps at MaxEntries.
func Upsert(entries []Entry, entry Entry) []Entry {
	if entry.Mode == "" {
		entry.Mode = "sub"
	}
	if entry.UpdatedAt == 0 {
		entry.UpdatedAt = time.Now().Unix()
	}

	// Merge existing metadata & watched episodes from previous record for this show.
	for _, old := range entries {
		if old.ID == entry.ID {
			if entry.AnilistID == "" {
				entry.AnilistID = old.AnilistID
			}
			if entry.BackdropURL == "" {
				entry.BackdropURL = old.BackdropURL
			}
			entry.WatchedEpisodes = mergeWatchedEps(old.WatchedEpisodes, entry.WatchedEpisodes)
			if old.Episode != "" {
				entry.WatchedEpisodes = appendUniqueEp(entry.WatchedEpisodes, old.Episode)
			}
			break
		}
	}
	if entry.Episode != "" {
		entry.WatchedEpisodes = appendUniqueEp(entry.WatchedEpisodes, entry.Episode)
	}
	// Starting or resuming an episode brings the show back to Continue Watching
	// unless it is already completed on the final episode (< 1 min remaining).
	entry.Dismissed = false
	entry.Completed = entry.IsSeriesCompleted()

	next := make([]Entry, 0, len(entries)+1)
	next = append(next, entry)
	for _, item := range entries {
		if item.ID != entry.ID && len(next) < MaxEntries {
			next = append(next, item)
		}
	}
	return next
}

// Remove deletes a show from watch history by ID.
func Remove(entries []Entry, showID string) []Entry {
	next := make([]Entry, 0, len(entries))
	for _, item := range entries {
		if item.ID != showID {
			next = append(next, item)
		}
	}
	return next
}

// UpdateProgress updates playback position and duration for showID on episode without reordering.
// Automatically marks the series as Completed when the final episode has < 1 minute remaining.
func UpdateProgress(entries []Entry, showID, episode string, pos, dur float64) bool {
	for i := range entries {
		if entries[i].ID == showID && entries[i].Episode == episode {
			entries[i].PositionSec = pos
			if dur > 0 {
				entries[i].DurationSec = dur
			}
			entries[i].UpdatedAt = time.Now().Unix()
			entries[i].WatchedEpisodes = appendUniqueEp(entries[i].WatchedEpisodes, episode)
			if entries[i].IsSeriesCompleted() {
				entries[i].Completed = true
			} else if entries[i].Completed && entries[i].DurationSec > CompletionThresholdSec && (entries[i].DurationSec-entries[i].PositionSec) >= CompletionThresholdSec {
				entries[i].Completed = false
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

// FindByShow looks up a saved history entry by Miruro ID or AniList ID.
func FindByShow(entries []Entry, showID, anilistID string) (Entry, bool) {
	if showID != "" {
		if e, ok := Find(entries, showID); ok {
			return e, true
		}
	}
	if anilistID != "" {
		for _, item := range entries {
			if item.AnilistID != "" && item.AnilistID == anilistID {
				return item, true
			}
		}
	}
	return Entry{}, false
}

// IsEpisodeWatched reports whether ep has been started/watched for entry.
func IsEpisodeWatched(e Entry, ep string) bool {
	if e.Episode == ep {
		return true
	}
	for _, w := range e.WatchedEpisodes {
		if w == ep {
			return true
		}
	}
	return false
}

// HighestWatchedEp returns the highest whole episode number watched for entry.
func HighestWatchedEp(e Entry) uint64 {
	best := parseEpWhole(e.Episode)
	for _, ep := range e.WatchedEpisodes {
		if n := parseEpWhole(ep); n > best {
			best = n
		}
	}
	return best
}

// RecencyBucket groups an entry's UpdatedAt into "Today", "Yesterday", "This Week", or "Earlier".
func RecencyBucket(updatedAt int64, now time.Time) string {
	if updatedAt <= 0 {
		return "Earlier"
	}
	t := time.Unix(updatedAt, 0).In(now.Location())
	nY, nM, nD := now.Date()
	todayStart := time.Date(nY, nM, nD, 0, 0, 0, 0, now.Location())
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	weekStart := todayStart.AddDate(0, 0, -7)

	switch {
	case !t.Before(todayStart):
		return "Today"
	case !t.Before(yesterdayStart):
		return "Yesterday"
	case !t.Before(weekStart):
		return "This Week"
	default:
		return "Earlier"
	}
}

// ResumeStartSec computes the resume start timestamp in seconds (resets to 0 if near start or < 1 min from end).
func ResumeStartSec(pos, dur float64) float64 {
	if pos < 3.0 {
		return 0.0
	}
	if dur > CompletionThresholdSec && (dur-pos) < CompletionThresholdSec {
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

// Save atomically writes watch history to disk, creating parent directories if needed.
func Save(entries []Entry) error {
	dir := DirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := FilePath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(Encode(entries)), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, FilePath())
}

func parseEpWhole(ep string) uint64 {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return 0
	}
	if dot := strings.IndexByte(ep, '.'); dot >= 0 {
		ep = ep[:dot]
	}
	n, err := strconv.ParseUint(ep, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func appendUniqueEp(list []string, ep string) []string {
	if ep == "" {
		return list
	}
	for _, existing := range list {
		if existing == ep {
			return list
		}
	}
	out := make([]string, len(list)+1)
	copy(out, list)
	out[len(list)] = ep
	return out
}

func mergeWatchedEps(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, ep := range b {
		out = appendUniqueEp(out, ep)
	}
	return out
}
