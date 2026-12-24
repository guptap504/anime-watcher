package subs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aniwatch-mygo/internal/anilist"
	"aniwatch-mygo/internal/history"
	"aniwatch-mygo/internal/miruro"
)

// Subscription represents a user-subscribed anime show tracked for new & upcoming episodes.
type Subscription struct {
	ID             string `json:"id"`
	AnilistID      string `json:"anilist_id,omitempty"`
	Title          string `json:"title"`
	Format         string `json:"format,omitempty"`
	Year           uint64 `json:"year,omitempty"`
	Score          uint64 `json:"score,omitempty"`
	Status         string `json:"status,omitempty"`
	CoverURL       string `json:"cover_url,omitempty"`
	BackdropURL    string `json:"backdrop_url,omitempty"`
	TotalEpisodes  uint64 `json:"total_episodes,omitempty"`
	LatestAiredEp  uint64 `json:"latest_aired_ep,omitempty"`
	NextAiringEp   uint64 `json:"next_airing_ep,omitempty"`
	NextAiringAt   int64  `json:"next_airing_at,omitempty"`
	AddedAt        int64  `json:"added_at,omitempty"`
	LastNotifiedEp uint64 `json:"last_notified_ep,omitempty"`
}

// File is the top-level JSON structure persisted to ~/.local/state/aniwatch/subscriptions.json.
type File struct {
	Subscriptions []Subscription `json:"subscriptions"`
}

// FromAnimeItem builds a Subscription from a miruro.AnimeItem.
func FromAnimeItem(item miruro.AnimeItem, now time.Time) Subscription {
	latest := item.SubCount
	if latest == 0 && item.NextAiringEp > 1 {
		latest = item.NextAiringEp - 1
	} else if latest == 0 && item.Status == "FINISHED" {
		latest = item.EpCount
	}
	return Subscription{
		ID:            item.ID,
		AnilistID:     item.AnilistID,
		Title:         item.Title,
		Format:        item.Format,
		Year:          item.Year,
		Score:         item.Score,
		Status:        item.Status,
		CoverURL:      item.CoverURL,
		BackdropURL:   item.BackdropURL,
		TotalEpisodes: item.EpCount,
		LatestAiredEp: latest,
		NextAiringEp:  item.NextAiringEp,
		NextAiringAt:  item.NextAiringAt,
		AddedAt:       now.Unix(),
	}
}

// ToAnimeItem converts a Subscription back into a miruro.AnimeItem.
func (s Subscription) ToAnimeItem() miruro.AnimeItem {
	return miruro.AnimeItem{
		ID:           s.ID,
		AnilistID:    s.AnilistID,
		Title:        s.Title,
		Format:       s.Format,
		Year:         s.Year,
		Score:        s.Score,
		Status:       s.Status,
		EpCount:      s.TotalEpisodes,
		SubCount:     s.LatestAiredEp,
		CoverURL:     s.CoverURL,
		BackdropURL:  s.BackdropURL,
		NextAiringEp: s.NextAiringEp,
		NextAiringAt: s.NextAiringAt,
	}
}

// Matches returns true if s refers to the same anime by Miruro ID or AniList ID.
func (s Subscription) Matches(id, anilistID string) bool {
	if id != "" && s.ID == id {
		return true
	}
	if anilistID != "" && s.AnilistID != "" && s.AnilistID == anilistID {
		return true
	}
	return false
}

// Add inserts or updates sub at the front of the list (most recently subscribed first).
func Add(list []Subscription, sub Subscription) []Subscription {
	next := make([]Subscription, 0, len(list)+1)
	next = append(next, sub)
	for _, existing := range list {
		if !existing.Matches(sub.ID, sub.AnilistID) {
			next = append(next, existing)
		}
	}
	return next
}

// Remove deletes any subscription matching id or anilistID.
func Remove(list []Subscription, id, anilistID string) []Subscription {
	next := make([]Subscription, 0, len(list))
	for _, item := range list {
		if !item.Matches(id, anilistID) {
			next = append(next, item)
		}
	}
	return next
}

// Find looks up a subscription by Miruro ID or AniList ID.
func Find(list []Subscription, id, anilistID string) (Subscription, bool) {
	for _, item := range list {
		if item.Matches(id, anilistID) {
			return item, true
		}
	}
	return Subscription{}, false
}

// IsSubscribed returns true if the show is currently subscribed.
func IsSubscribed(list []Subscription, id, anilistID string) bool {
	_, ok := Find(list, id, anilistID)
	return ok
}

// MergeAiring updates a subscription with fresh AniList MediaInfo and returns true if a newer episode is now aired.
func MergeAiring(sub Subscription, info anilist.MediaInfo, now time.Time) (Subscription, bool) {
	prevLatest := sub.LatestAiredEp
	if info.Status != "" {
		sub.Status = info.Status
	}
	if info.Episodes > 0 {
		sub.TotalEpisodes = uint64(info.Episodes)
	}
	if info.Score > 0 {
		sub.Score = uint64(info.Score)
	}
	if info.CoverURL != "" {
		sub.CoverURL = info.CoverURL
	}
	if info.BannerURL != "" {
		sub.BackdropURL = info.BannerURL
	}
	if info.NextAiring != nil {
		sub.NextAiringEp = uint64(max(0, info.NextAiring.Episode))
		sub.NextAiringAt = info.NextAiring.AiringAt
		if info.NextAiring.Episode > 1 {
			aired := uint64(info.NextAiring.Episode - 1)
			if aired > sub.LatestAiredEp {
				sub.LatestAiredEp = aired
			}
		}
	} else {
		// If the previously scheduled episode timestamp has passed, advance latest aired.
		if sub.NextAiringAt > 0 && sub.NextAiringAt <= now.Unix() && sub.NextAiringEp > sub.LatestAiredEp {
			sub.LatestAiredEp = sub.NextAiringEp
		}
		sub.NextAiringEp = 0
		sub.NextAiringAt = 0
		if info.Status == "FINISHED" && info.Episodes > 0 {
			sub.LatestAiredEp = uint64(info.Episodes)
		}
	}
	droppedNew := sub.LatestAiredEp > prevLatest && prevLatest > 0
	return sub, droppedNew
}

// EffectiveLatestAired returns the latest episode known to have aired as of now.
func EffectiveLatestAired(sub Subscription, now time.Time) uint64 {
	latest := sub.LatestAiredEp
	if sub.NextAiringAt > 0 && sub.NextAiringAt <= now.Unix() && sub.NextAiringEp > latest {
		latest = sub.NextAiringEp
	}
	return latest
}

// UnwatchedNewEpisodes computes how many aired episodes remain beyond the user's highest watched episode.
// If the user has never watched the show yet:
//   - If status is NOT_YET_RELEASED or latest aired == 0: returns 0
//   - Otherwise returns 0 unless they have started watching (or 1 if Ep 1 just aired after AddedAt? Wait:
//     if they've watched Ep 5 and Ep 6 aired -> returns 1; if never watched & aired >= 1 -> returns 0 so
//     subscribing to One Piece doesn't flood "+1180 new", UNLESS they subscribed while NOT_YET_RELEASED and Ep 1 dropped!).
func UnwatchedNewEpisodes(sub Subscription, histEntry *history.Entry, now time.Time) int {
	latest := EffectiveLatestAired(sub, now)
	if latest == 0 {
		return 0
	}
	if histEntry == nil {
		// Newly premiered show after user subscribed while unreleased.
		if sub.Status == "RELEASING" && sub.LastNotifiedEp == 0 && latest == 1 && sub.AddedAt > 0 && sub.NextAiringAt > sub.AddedAt {
			return 1
		}
		return 0
	}
	watched := history.HighestWatchedEp(*histEntry)
	if latest > watched {
		return int(latest - watched)
	}
	return 0
}

// NextUnwatchedEpisode returns the next episode number to watch for a subscribed show.
func NextUnwatchedEpisode(sub Subscription, histEntry *history.Entry, now time.Time) string {
	if histEntry == nil {
		return "1"
	}
	// If the currently recorded episode is not finished, resume it.
	if histEntry.DurationSec > 0 && histEntry.PositionSec < histEntry.DurationSec-30 {
		if histEntry.Episode != "" {
			return histEntry.Episode
		}
	}
	watched := history.HighestWatchedEp(*histEntry)
	latest := EffectiveLatestAired(sub, now)
	if latest > watched {
		return strconv.FormatUint(watched+1, 10)
	}
	if histEntry.Episode != "" {
		return histEntry.Episode
	}
	return "1"
}

// FormatCountdown renders a concise human-friendly countdown until airingAt.
func FormatCountdown(airingAt int64, now time.Time) string {
	if airingAt <= 0 {
		return ""
	}
	diff := time.Unix(airingAt, 0).Sub(now)
	if diff <= 0 {
		return "Aired"
	}
	totalMins := int(diff.Minutes())
	if totalMins < 1 {
		return "<1m"
	}
	days := totalMins / (60 * 24)
	hrs := (totalMins % (60 * 24)) / 60
	mins := totalMins % 60
	if days > 0 {
		if hrs > 0 {
			return fmt.Sprintf("%dd %dh", days, hrs)
		}
		return fmt.Sprintf("%dd", days)
	}
	if hrs > 0 {
		if mins > 0 {
			return fmt.Sprintf("%dh %dm", hrs, mins)
		}
		return fmt.Sprintf("%dh", hrs)
	}
	return fmt.Sprintf("%dm", mins)
}

// FormatAirDayTime formats an airing timestamp in local time (e.g. "Sat 9:30 PM").
func FormatAirDayTime(airingAt int64) string {
	if airingAt <= 0 {
		return ""
	}
	t := time.Unix(airingAt, 0).Local()
	return t.Format("Mon 3:04 PM")
}

// ScheduleBucket categorizes an upcoming airing timestamp relative to now's local date.
func ScheduleBucket(airingAt int64, now time.Time) string {
	if airingAt <= 0 {
		return ""
	}
	t := time.Unix(airingAt, 0).In(now.Location())
	if !t.After(now) {
		return "Today"
	}
	nY, nM, nD := now.Date()
	todayStart := time.Date(nY, nM, nD, 0, 0, 0, 0, now.Location())
	tomorrowStart := todayStart.AddDate(0, 0, 1)
	dayAfterStart := todayStart.AddDate(0, 0, 2)
	weekEnd := todayStart.AddDate(0, 0, 7)

	switch {
	case t.Before(tomorrowStart):
		return "Today"
	case t.Before(dayAfterStart):
		return "Tomorrow"
	case t.Before(weekEnd):
		return "This Week"
	default:
		return "Later"
	}
}

// Encode serializes subscriptions to JSON.
func Encode(list []Subscription) string {
	if list == nil {
		list = []Subscription{}
	}
	b, err := json.MarshalIndent(File{Subscriptions: list}, "", "  ")
	if err != nil {
		return `{"subscriptions":[]}`
	}
	return string(b)
}

// Decode deserializes subscriptions from JSON.
func Decode(raw string) []Subscription {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var f File
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return nil
	}
	return f.Subscriptions
}

// FilePath returns $HOME/.local/state/aniwatch/subscriptions.json.
func FilePath() string {
	return filepath.Join(history.DirPath(), "subscriptions.json")
}

// Load reads persisted subscriptions from disk.
func Load() []Subscription {
	b, err := os.ReadFile(FilePath())
	if err != nil {
		return nil
	}
	return Decode(string(b))
}

// Save atomically persists subscriptions to disk.
func Save(list []Subscription) error {
	dir := history.DirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := FilePath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(Encode(list)), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, FilePath())
}
