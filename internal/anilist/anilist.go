package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"aniwatch-mygo/internal/miruro"
)

const DefaultEndpoint = "https://graphql.anilist.co"

// AiringEpisode holds live upcoming episode schedule metadata from AniList.
type AiringEpisode struct {
	Episode         int   `json:"episode"`
	AiringAt        int64 `json:"airingAt"`
	TimeUntilAiring int64 `json:"timeUntilAiring"`
}

// RelationItem represents a prequel/sequel/side-story anime linked on AniList.
type RelationItem struct {
	ID           int
	RelationType string
	Title        string
	Romaji       string
	Format       string
	Year         int
	Score        int
	Episodes     int
	Status       string
	CoverURL     string
	BannerURL    string
}

// MediaInfo holds normalized anime metadata from AniList GraphQL.
type MediaInfo struct {
	ID          int
	Title       string
	Romaji      string
	CoverURL    string
	BannerURL   string
	Format      string
	Status      string
	Year        int
	Score       int
	Episodes    int
	Genres      []string
	Description string
	NextAiring  *AiringEpisode
	Relations   []RelationItem
}

// Catalog groups AniList discovery lists for the Home page.
type Catalog struct {
	Trending []MediaInfo
	Popular  []MediaInfo
	TopRated []MediaInfo
}

// ToAnimeItem converts an AniList MediaInfo into a miruro.AnimeItem with a virtual ID
// until resolved to a playable Miruro show ID.
func (m MediaInfo) ToAnimeItem() miruro.AnimeItem {
	it := miruro.AnimeItem{
		ID:          fmt.Sprintf("anilist:%d", m.ID),
		AnilistID:   strconv.Itoa(m.ID),
		Title:       m.Title,
		Romaji:      m.Romaji,
		Format:      m.Format,
		Status:      m.Status,
		Year:        uint64(max(0, m.Year)),
		Score:       uint64(max(0, m.Score)),
		EpCount:     uint64(max(0, m.Episodes)),
		Description: m.Description,
		CoverURL:    m.CoverURL,
		BackdropURL: m.BannerURL,
		Genres:      append([]string(nil), m.Genres...),
	}
	if m.NextAiring != nil {
		it.NextAiringEp = uint64(max(0, m.NextAiring.Episode))
		it.NextAiringAt = m.NextAiring.AiringAt
		if m.NextAiring.Episode > 1 {
			it.SubCount = uint64(m.NextAiring.Episode - 1)
		}
	} else if m.Episodes > 0 && m.Status == "FINISHED" {
		it.SubCount = uint64(m.Episodes)
	}
	return it
}

// Client queries the public AniList GraphQL API with lightweight in-memory TTL caching.
type Client struct {
	Endpoint   string
	HTTPClient *http.Client

	mu            sync.Mutex
	catalogCache  *Catalog
	catalogExpiry time.Time
	detailCache   map[int]cachedDetail
}

type cachedDetail struct {
	info   MediaInfo
	expiry time.Time
}

// NewClient creates a ready-to-use AniList GraphQL client.
func NewClient() *Client {
	return &Client{
		Endpoint: DefaultEndpoint,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		detailCache: make(map[int]cachedDetail),
	}
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type rawTitle struct {
	English string `json:"english"`
	Romaji  string `json:"romaji"`
}

type rawCover struct {
	ExtraLarge string `json:"extraLarge"`
	Large      string `json:"large"`
}

type rawRelEdge struct {
	RelationType string    `json:"relationType"`
	Node         *rawMedia `json:"node"`
}

type rawRelations struct {
	Edges []rawRelEdge `json:"edges"`
}

type rawMedia struct {
	ID                int            `json:"id"`
	Title             rawTitle       `json:"title"`
	CoverImage        rawCover       `json:"coverImage"`
	BannerImage       string         `json:"bannerImage"`
	Format            string         `json:"format"`
	Status            string         `json:"status"`
	SeasonYear        int            `json:"seasonYear"`
	AverageScore      int            `json:"averageScore"`
	Episodes          int            `json:"episodes"`
	Genres            []string       `json:"genres"`
	Description       string         `json:"description"`
	NextAiringEpisode *AiringEpisode `json:"nextAiringEpisode"`
	Relations         *rawRelations  `json:"relations"`
}

func (r rawMedia) toMediaInfo() MediaInfo {
	title := strings.TrimSpace(r.Title.English)
	if title == "" {
		title = strings.TrimSpace(r.Title.Romaji)
	}
	cover := r.CoverImage.ExtraLarge
	if cover == "" {
		cover = r.CoverImage.Large
	}
	m := MediaInfo{
		ID:          r.ID,
		Title:       title,
		Romaji:      strings.TrimSpace(r.Title.Romaji),
		CoverURL:    cover,
		BannerURL:   r.BannerImage,
		Format:      r.Format,
		Status:      r.Status,
		Year:        r.SeasonYear,
		Score:       r.AverageScore,
		Episodes:    r.Episodes,
		Genres:      r.Genres,
		Description: stripHTML(r.Description),
		NextAiring:  r.NextAiringEpisode,
	}
	if r.Relations != nil {
		for _, edge := range r.Relations.Edges {
			if edge.Node == nil {
				continue
			}
			rt := edge.RelationType
			if rt != "PREQUEL" && rt != "SEQUEL" && rt != "SIDE_STORY" && rt != "PARENT" {
				continue
			}
			if edge.Node.Format != "TV" && edge.Node.Format != "MOVIE" && edge.Node.Format != "OVA" && edge.Node.Format != "ONA" && edge.Node.Format != "TV_SHORT" {
				continue
			}
			nt := strings.TrimSpace(edge.Node.Title.English)
			if nt == "" {
				nt = strings.TrimSpace(edge.Node.Title.Romaji)
			}
			nc := edge.Node.CoverImage.ExtraLarge
			if nc == "" {
				nc = edge.Node.CoverImage.Large
			}
			m.Relations = append(m.Relations, RelationItem{
				ID:           edge.Node.ID,
				RelationType: rt,
				Title:        nt,
				Romaji:       strings.TrimSpace(edge.Node.Title.Romaji),
				Format:       edge.Node.Format,
				Year:         edge.Node.SeasonYear,
				Score:        edge.Node.AverageScore,
				Episodes:     edge.Node.Episodes,
				Status:       edge.Node.Status,
				CoverURL:     nc,
				BannerURL:    edge.Node.BannerImage,
			})
		}
	}
	return m
}

func (c *Client) post(ctx context.Context, query string, vars map[string]any, out any) error {
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}

	payload, err := json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("anilist HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

const mediaFields = `
id
title { english romaji }
coverImage { extraLarge large }
bannerImage
format
status
seasonYear
averageScore
episodes
genres
description(asHtml: false)
nextAiringEpisode { episode airingAt timeUntilAiring }
`

// FetchCatalog fetches Trending, Popular, and Top Rated anime lists in a single GraphQL call.
func (c *Client) FetchCatalog(ctx context.Context) (Catalog, error) {
	c.mu.Lock()
	if c.catalogCache != nil && time.Now().Before(c.catalogExpiry) {
		cat := *c.catalogCache
		c.mu.Unlock()
		return cat, nil
	}
	c.mu.Unlock()

	query := fmt.Sprintf(`query {
		trending: Page(page: 1, perPage: 20) {
			media(type: ANIME, sort: TRENDING_DESC, isAdult: false) { %s }
		}
		popular: Page(page: 1, perPage: 20) {
			media(type: ANIME, sort: POPULARITY_DESC, isAdult: false) { %s }
		}
		topRated: Page(page: 1, perPage: 20) {
			media(type: ANIME, sort: SCORE_DESC, isAdult: false) { %s }
		}
	}`, mediaFields, mediaFields, mediaFields)

	var resp struct {
		Data struct {
			Trending struct{ Media []rawMedia } `json:"trending"`
			Popular  struct{ Media []rawMedia } `json:"popular"`
			TopRated struct{ Media []rawMedia } `json:"topRated"`
		} `json:"data"`
	}
	if err := c.post(ctx, query, nil, &resp); err != nil {
		return Catalog{}, err
	}
	cat := Catalog{
		Trending: convertSlice(resp.Data.Trending.Media),
		Popular:  convertSlice(resp.Data.Popular.Media),
		TopRated: convertSlice(resp.Data.TopRated.Media),
	}

	c.mu.Lock()
	c.catalogCache = &cat
	c.catalogExpiry = time.Now().Add(15 * time.Minute)
	c.mu.Unlock()
	return cat, nil
}

// FetchByIDs batch-fetches live airing and status metadata for up to 50 AniList IDs in one call.
func (c *Client) FetchByIDs(ctx context.Context, ids []int) (map[int]MediaInfo, error) {
	uniq := make([]int, 0, len(ids))
	seen := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id > 0 {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				uniq = append(uniq, id)
			}
		}
	}
	out := make(map[int]MediaInfo, len(uniq))
	if len(uniq) == 0 {
		return out, nil
	}

	const batchSize = 50
	query := fmt.Sprintf(`query ($ids: [Int]) {
		Page(page: 1, perPage: 50) {
			media(type: ANIME, id_in: $ids) { %s }
		}
	}`, mediaFields)

	for start := 0; start < len(uniq); start += batchSize {
		end := min(start+batchSize, len(uniq))
		var resp struct {
			Data struct {
				Page struct {
					Media []rawMedia `json:"media"`
				} `json:"Page"`
			} `json:"data"`
		}
		if err := c.post(ctx, query, map[string]any{"ids": uniq[start:end]}, &resp); err != nil {
			return out, err
		}
		for _, m := range resp.Data.Page.Media {
			info := m.toMediaInfo()
			out[info.ID] = info
		}
	}
	return out, nil
}

// FetchMediaDetails fetches full metadata + prequel/sequel season relations for a single anime.
func (c *Client) FetchMediaDetails(ctx context.Context, anilistID int) (MediaInfo, error) {
	if anilistID <= 0 {
		return MediaInfo{}, fmt.Errorf("invalid anilist id: %d", anilistID)
	}
	c.mu.Lock()
	if cached, ok := c.detailCache[anilistID]; ok && time.Now().Before(cached.expiry) {
		c.mu.Unlock()
		return cached.info, nil
	}
	c.mu.Unlock()

	query := fmt.Sprintf(`query ($id: Int) {
		Media(id: $id, type: ANIME) {
			%s
			relations {
				edges {
					relationType
					node {
						id
						title { english romaji }
						coverImage { extraLarge large }
						bannerImage
						format
						status
						seasonYear
						averageScore
						episodes
					}
				}
			}
		}
	}`, mediaFields)

	var resp struct {
		Data struct {
			Media *rawMedia `json:"Media"`
		} `json:"data"`
	}
	if err := c.post(ctx, query, map[string]any{"id": anilistID}, &resp); err != nil {
		return MediaInfo{}, err
	}
	if resp.Data.Media == nil {
		return MediaInfo{}, fmt.Errorf("anilist media %d not found", anilistID)
	}
	info := resp.Data.Media.toMediaInfo()

	c.mu.Lock()
	if c.detailCache == nil {
		c.detailCache = make(map[int]cachedDetail)
	}
	c.detailCache[anilistID] = cachedDetail{info: info, expiry: time.Now().Add(15 * time.Minute)}
	c.mu.Unlock()
	return info, nil
}

func convertSlice(in []rawMedia) []MediaInfo {
	out := make([]MediaInfo, 0, len(in))
	for _, r := range in {
		info := r.toMediaInfo()
		if info.Title != "" {
			out = append(out, info)
		}
	}
	return out
}

func stripHTML(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	inTag := false
	prevSpace := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '<' {
			inTag = true
			continue
		}
		if ch == '>' {
			inTag = false
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if !inTag {
			if ch == '\n' || ch == '\r' || ch == '\t' || ch == ' ' {
				if !prevSpace && b.Len() > 0 {
					b.WriteByte(' ')
					prevSpace = true
				}
			} else {
				b.WriteByte(ch)
				prevSpace = false
			}
		}
	}
	return strings.TrimSpace(b.String())
}
