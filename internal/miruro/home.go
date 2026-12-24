package miruro

import (
	"strconv"
	"strings"
)

// HomeURL returns the miruro.cx home page URL containing hero spotlight, airing, and upcoming sections.
func HomeURL() string {
	return "https://miruro.cx/"
}

// HeroItem is a featured spotlight anime on the miruro.cx home page.
type HeroItem struct {
	AnimeItem
	LatestEpisode uint64
	Audio         string
}

// HomeFeed holds the parsed home sections from miruro.cx/.
type HomeFeed struct {
	Hero     []HeroItem
	Airing   []AnimeItem
	Upcoming []AnimeItem
}

// ParseHome parses the hero spotlight, currently airing, and upcoming arrays from miruro.cx/ HTML.
func ParseHome(html string) HomeFeed {
	var feed HomeFeed
	if html == "" {
		return feed
	}

	if heroBlock := extractJSBracketBlock(html, "hero"); heroBlock != "" {
		feed.Hero = parseHeroArrayBlock(heroBlock)
	}
	if airingBlock := extractJSBracketBlock(html, "airing"); airingBlock != "" {
		feed.Airing = parseSnakeAnimeArrayBlock(airingBlock)
	}
	if upcomingBlock := extractJSBracketBlock(html, "upcoming"); upcomingBlock != "" {
		feed.Upcoming = parseSnakeAnimeArrayBlock(upcomingBlock)
	}

	return feed
}

func parseHeroArrayBlock(block string) []HeroItem {
	var out []HeroItem
	const needle = `{id:"`
	pos := 0
	for {
		start := findFrom(block, needle, pos)
		if start < 0 {
			break
		}
		nextPos := len(block)
		if nx := findFrom(block, `},{id:"`, start+len(needle)); nx >= 0 {
			nextPos = nx + 1
		}
		chunk := block[start:nextPos]
		id := extractJSStr(chunk, "id")
		if id != "" {
			ext := extractJSBraceBlock(chunk, "externalIds")
			titleBlk := extractJSBraceBlock(chunk, "title")
			english := extractJSStr(titleBlk, "english")
			romaji := extractJSStr(titleBlk, "romaji")
			displayTitle := english
			if displayTitle == "" {
				displayTitle = romaji
			}
			if displayTitle != "" {
				epCount := extractJSU64(chunk, "episodeCount")
				latestEp := extractJSU64(chunk, "episode")
				subCount := latestEp
				if subCount == 0 {
					subCount = epCount
				}
				out = append(out, HeroItem{
					AnimeItem: AnimeItem{
						ID:          id,
						AnilistID:   extractJSFirstArrStr(ext, "anilist"),
						MalID:       extractJSFirstArrStr(ext, "mal"),
						Title:       displayTitle,
						Romaji:      romaji,
						Format:      extractJSStr(chunk, "format"),
						Status:      extractJSStr(chunk, "status"),
						Year:        extractJSU64(chunk, "seasonYear"),
						Score:       extractJSU64(chunk, "averageScore"),
						EpCount:     epCount,
						SubCount:    subCount,
						Description: cleanDescription(extractJSStr(chunk, "description")),
						CoverURL:    extractJSStr(chunk, "coverUrl"),
						BackdropURL: extractJSStr(chunk, "backdropUrl"),
						LogoURL:     extractJSStr(chunk, "logoUrl"),
					},
					LatestEpisode: latestEp,
					Audio:         extractJSStr(chunk, "audio"),
				})
			}
		}
		if nextPos >= len(block) {
			break
		}
		pos = nextPos
	}
	return out
}

func parseSnakeAnimeArrayBlock(block string) []AnimeItem {
	var out []AnimeItem
	const needle = `{id:"`
	pos := 0
	for {
		start := findFrom(block, needle, pos)
		if start < 0 {
			break
		}
		nextPos := len(block)
		if nx := findFrom(block, `},{id:"`, start+len(needle)); nx >= 0 {
			nextPos = nx + 1
		}
		chunk := block[start:nextPos]
		id := extractJSStr(chunk, "id")
		if id != "" {
			ext := extractJSBraceBlock(chunk, "external_ids")
			titleBlk := extractJSBraceBlock(chunk, "title")
			countsBlk := extractJSBraceBlock(chunk, "episode_counts")
			nextAirBlk := extractJSBraceBlock(chunk, "next_airing")
			english := extractJSStr(titleBlk, "english")
			romaji := extractJSStr(titleBlk, "romaji")
			displayTitle := english
			if displayTitle == "" {
				displayTitle = romaji
			}
			if displayTitle != "" {
				var nextEp uint64
				var nextAt int64
				if nextAirBlk != "" {
					nextEp = extractJSU64(nextAirBlk, "episode")
					if at := extractJSU64(nextAirBlk, "airing_at"); at > 0 {
						nextAt = int64(at)
					} else if at := extractJSU64(nextAirBlk, "airingAt"); at > 0 {
						nextAt = int64(at)
					}
				}
				out = append(out, AnimeItem{
					ID:           id,
					AnilistID:    extractJSFirstArrStr(ext, "anilist"),
					MalID:        extractJSFirstArrStr(ext, "mal"),
					Title:        displayTitle,
					Romaji:       romaji,
					Format:       extractJSStr(chunk, "format"),
					Status:       extractJSStr(chunk, "status"),
					Year:         extractJSU64(chunk, "season_year"),
					Score:        extractJSU64(chunk, "average_score"),
					EpCount:      extractJSU64(chunk, "episode_count"),
					SubCount:     extractJSU64(countsBlk, "sub"),
					DubCount:     extractJSU64(countsBlk, "dub"),
					Description:  cleanDescription(extractJSStr(chunk, "description")),
					CoverURL:     extractJSStr(chunk, "cover_url"),
					BackdropURL:  extractJSStr(chunk, "banner_url"),
					NextAiringEp: nextEp,
					NextAiringAt: nextAt,
				})
			}
		}
		if nextPos >= len(block) {
			break
		}
		pos = nextPos
	}
	return out
}

// IsVirtualID returns true if the item ID is a placeholder AniList ID not yet mapped to Miruro.
func IsVirtualID(id string) bool {
	return id == "" || strings.HasPrefix(id, "anilist:")
}

// ParseAnilistID converts a string AniList ID to a positive integer.
func ParseAnilistID(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// MatchByAnilistOrTitle picks the best Miruro search result matching anilistID or title.
func MatchByAnilistOrTitle(items []AnimeItem, anilistID, title string) (AnimeItem, bool) {
	if anilistID != "" {
		for _, it := range items {
			if it.AnilistID == anilistID {
				return it, true
			}
		}
	}
	want := strings.ToLower(strings.TrimSpace(title))
	if want != "" {
		for _, it := range items {
			if strings.ToLower(strings.TrimSpace(it.Title)) == want ||
				strings.ToLower(strings.TrimSpace(it.Romaji)) == want {
				return it, true
			}
		}
	}
	if len(items) > 0 {
		return items[0], true
	}
	return AnimeItem{}, false
}
