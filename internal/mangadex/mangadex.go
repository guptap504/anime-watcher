package mangadex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultEndpoint = "https://api.mangadex.org"
	userAgent       = "AnimeWatcher/1.0 (https://github.com/guptap504/anime-watcher)"
)

// Manga represents a manga title from MangaDex.
type Manga struct {
	ID            string
	Title         string
	AltTitle      string
	Description   string
	Status        string // ongoing, completed, hiatus, cancelled
	Year          int
	LastChapter   string
	CoverURL      string
	Tags          []string
	LatestChapNum string // latest available EN chapter number if fetched
}

// Chapter represents one readable (or external-link) English chapter on MangaDex.
type Chapter struct {
	ID          string
	Chapter     string // e.g. "1", "12.5"
	Volume      string
	Title       string
	Pages       int
	ExternalURL string
	PublishAt   int64
}

// ChapterPages holds the resolved image URLs for a chapter from /at-home/server/{id}.
type ChapterPages struct {
	ChapterID string
	PageURLs  []string
	DataSaver []string
}

// Catalog holds Home page discovery rows for Manga mode.
type Catalog struct {
	Popular         []Manga
	RecentlyUpdated []Manga
	TopRated        []Manga
}

// Client queries the public MangaDex REST API with lightweight TTL caching.
type Client struct {
	Endpoint   string
	HTTPClient *http.Client

	mu            sync.Mutex
	catalogCache  *Catalog
	catalogExpiry time.Time
}

// NewClient constructs a ready-to-use MangaDex API client.
func NewClient() *Client {
	return &Client{
		Endpoint: DefaultEndpoint,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) getJSON(ctx context.Context, pathAndQuery string, out any) error {
	base := c.Endpoint
	if base == "" {
		base = DefaultEndpoint
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+pathAndQuery, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mangadex HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

type rawMangaList struct {
	Data []rawManga `json:"data"`
}

type rawManga struct {
	ID         string `json:"id"`
	Attributes struct {
		Title       map[string]string   `json:"title"`
		AltTitles   []map[string]string `json:"altTitles"`
		Description map[string]string   `json:"description"`
		Status      string              `json:"status"`
		Year        int                 `json:"year"`
		LastChapter string              `json:"lastChapter"`
		Tags        []struct {
			Attributes struct {
				Name map[string]string `json:"name"`
			} `json:"attributes"`
		} `json:"tags"`
	} `json:"attributes"`
	Relationships []struct {
		Type       string `json:"type"`
		Attributes struct {
			FileName string `json:"fileName"`
		} `json:"attributes"`
	} `json:"relationships"`
}

func (r rawManga) toManga() Manga {
	title := pickLocalizedTitle(r.Attributes.Title, r.Attributes.AltTitles)
	alt := ""
	for _, v := range r.Attributes.Title {
		if v != "" && v != title {
			alt = v
			break
		}
	}
	desc := r.Attributes.Description["en"]
	if desc == "" {
		for _, v := range r.Attributes.Description {
			if v != "" {
				desc = v
				break
			}
		}
	}
	coverURL := ""
	for _, rel := range r.Relationships {
		if rel.Type == "cover_art" && rel.Attributes.FileName != "" {
			coverURL = fmt.Sprintf("https://uploads.mangadex.org/covers/%s/%s.512.jpg", r.ID, rel.Attributes.FileName)
			break
		}
	}
	var tags []string
	for _, tg := range r.Attributes.Tags {
		if name := tg.Attributes.Name["en"]; name != "" {
			tags = append(tags, name)
		}
		if len(tags) >= 6 {
			break
		}
	}
	return Manga{
		ID:          r.ID,
		Title:       title,
		AltTitle:    alt,
		Description: strings.TrimSpace(desc),
		Status:      r.Attributes.Status,
		Year:        r.Attributes.Year,
		LastChapter: strings.TrimSpace(r.Attributes.LastChapter),
		CoverURL:    coverURL,
		Tags:        tags,
	}
}

func pickLocalizedTitle(primary map[string]string, alts []map[string]string) string {
	if t := strings.TrimSpace(primary["en"]); t != "" {
		return t
	}
	for _, m := range alts {
		if t := strings.TrimSpace(m["en"]); t != "" {
			return t
		}
	}
	for _, k := range []string{"ja-ro", "ko-ro", "zh-ro", "ja"} {
		if t := strings.TrimSpace(primary[k]); t != "" {
			return t
		}
	}
	for _, v := range primary {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return "Untitled Manga"
}

func baseMangaParams() url.Values {
	q := url.Values{}
	q.Add("availableTranslatedLanguage[]", "en")
	q.Add("hasAvailableChapters", "true")
	q.Add("includes[]", "cover_art")
	q.Add("contentRating[]", "safe")
	q.Add("contentRating[]", "suggestive")
	return q
}

// FetchCatalog retrieves Popular, Recently Updated, and Top Rated manga rows in parallel.
func (c *Client) FetchCatalog(ctx context.Context) (Catalog, error) {
	c.mu.Lock()
	if c.catalogCache != nil && time.Now().Before(c.catalogExpiry) {
		cat := *c.catalogCache
		c.mu.Unlock()
		return cat, nil
	}
	c.mu.Unlock()

	fetchOrder := func(orderKey string, limit int) ([]Manga, error) {
		q := baseMangaParams()
		q.Set("limit", strconv.Itoa(limit))
		q.Set("order["+orderKey+"]", "desc")
		var resp rawMangaList
		if err := c.getJSON(ctx, "/manga?"+q.Encode(), &resp); err != nil {
			return nil, err
		}
		out := make([]Manga, 0, len(resp.Data))
		for _, r := range resp.Data {
			out = append(out, r.toManga())
		}
		return out, nil
	}

	var (
		cat     Catalog
		errPop  error
		errUpd  error
		errRate error
		wg      sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		cat.Popular, errPop = fetchOrder("followedCount", 20)
	}()
	go func() {
		defer wg.Done()
		cat.RecentlyUpdated, errUpd = fetchOrder("latestUploadedChapter", 20)
	}()
	go func() {
		defer wg.Done()
		cat.TopRated, errRate = fetchOrder("rating", 20)
	}()
	wg.Wait()

	if len(cat.Popular) == 0 && len(cat.RecentlyUpdated) == 0 && len(cat.TopRated) == 0 {
		if errPop != nil {
			return Catalog{}, errPop
		}
		if errUpd != nil {
			return Catalog{}, errUpd
		}
		return Catalog{}, errRate
	}

	c.mu.Lock()
	c.catalogCache = &cat
	c.catalogExpiry = time.Now().Add(15 * time.Minute)
	c.mu.Unlock()
	return cat, nil
}

// Search searches MangaDex for manga titles matching query.
func (c *Client) Search(ctx context.Context, query string) ([]Manga, error) {
	q := url.Values{}
	q.Set("title", strings.TrimSpace(query))
	q.Set("limit", "24")
	q.Add("includes[]", "cover_art")
	q.Add("contentRating[]", "safe")
	q.Add("contentRating[]", "suggestive")
	q.Set("order[relevance]", "desc")

	var resp rawMangaList
	if err := c.getJSON(ctx, "/manga?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	out := make([]Manga, 0, len(resp.Data))
	for _, r := range resp.Data {
		out = append(out, r.toManga())
	}
	return out, nil
}

type rawChapterList struct {
	Data []struct {
		ID         string `json:"id"`
		Attributes struct {
			Volume      string `json:"volume"`
			Chapter     string `json:"chapter"`
			Title       string `json:"title"`
			Pages       int    `json:"pages"`
			ExternalURL string `json:"externalUrl"`
			PublishAt   string `json:"publishAt"`
		} `json:"attributes"`
	} `json:"data"`
	Total int `json:"total"`
}

// FetchChapters fetches and deduplicates English chapters for mangaID, sorted numerically ascending.
func (c *Client) FetchChapters(ctx context.Context, mangaID string) ([]Chapter, error) {
	if mangaID == "" {
		return nil, fmt.Errorf("empty manga id")
	}

	var all []Chapter
	const pageSize = 500
	for offset := 0; offset < 2000; offset += pageSize {
		q := url.Values{}
		q.Add("translatedLanguage[]", "en")
		q.Set("order[chapter]", "asc")
		q.Set("limit", strconv.Itoa(pageSize))
		q.Set("offset", strconv.Itoa(offset))
		q.Set("includeEmptyPages", "0")
		q.Add("contentRating[]", "safe")
		q.Add("contentRating[]", "suggestive")
		q.Add("contentRating[]", "erotica")

		var resp rawChapterList
		if err := c.getJSON(ctx, "/manga/"+url.PathEscape(mangaID)+"/feed?"+q.Encode(), &resp); err != nil {
			if len(all) > 0 {
				break
			}
			return nil, err
		}
		for _, item := range resp.Data {
			chNum := strings.TrimSpace(item.Attributes.Chapter)
			if chNum == "" {
				chNum = "0"
			}
			if item.Attributes.Pages == 0 && item.Attributes.ExternalURL == "" {
				continue
			}
			var pub int64
			if t, err := time.Parse(time.RFC3339, item.Attributes.PublishAt); err == nil {
				pub = t.Unix()
			}
			all = append(all, Chapter{
				ID:          item.ID,
				Chapter:     chNum,
				Volume:      strings.TrimSpace(item.Attributes.Volume),
				Title:       strings.TrimSpace(item.Attributes.Title),
				Pages:       item.Attributes.Pages,
				ExternalURL: strings.TrimSpace(item.Attributes.ExternalURL),
				PublishAt:   pub,
			})
		}
		if len(resp.Data) < pageSize || offset+pageSize >= resp.Total {
			break
		}
	}

	return DeduplicateChapters(all), nil
}

// FetchLatestChapter returns the latest English chapter number & publish timestamp for mangaID.
func (c *Client) FetchLatestChapter(ctx context.Context, mangaID string) (Chapter, bool, error) {
	q := url.Values{}
	q.Add("translatedLanguage[]", "en")
	q.Set("order[chapter]", "desc")
	q.Set("limit", "5")
	q.Set("includeEmptyPages", "0")
	q.Add("contentRating[]", "safe")
	q.Add("contentRating[]", "suggestive")
	q.Add("contentRating[]", "erotica")

	var resp rawChapterList
	if err := c.getJSON(ctx, "/manga/"+url.PathEscape(mangaID)+"/feed?"+q.Encode(), &resp); err != nil {
		return Chapter{}, false, err
	}
	var best Chapter
	found := false
	for _, item := range resp.Data {
		if item.Attributes.Pages == 0 && item.Attributes.ExternalURL == "" {
			continue
		}
		chNum := strings.TrimSpace(item.Attributes.Chapter)
		if chNum == "" {
			chNum = "0"
		}
		var pub int64
		if t, err := time.Parse(time.RFC3339, item.Attributes.PublishAt); err == nil {
			pub = t.Unix()
		}
		cand := Chapter{
			ID:          item.ID,
			Chapter:     chNum,
			Volume:      strings.TrimSpace(item.Attributes.Volume),
			Title:       strings.TrimSpace(item.Attributes.Title),
			Pages:       item.Attributes.Pages,
			ExternalURL: strings.TrimSpace(item.Attributes.ExternalURL),
			PublishAt:   pub,
		}
		if !found || CompareChapNum(cand.Chapter, best.Chapter) > 0 || (CompareChapNum(cand.Chapter, best.Chapter) == 0 && best.ExternalURL != "" && cand.ExternalURL == "") {
			best = cand
			found = true
		}
	}
	return best, found, nil
}

// FetchChapterPages resolves page image URLs for chapterID via MangaDex@Home.
func (c *Client) FetchChapterPages(ctx context.Context, chapterID string) (ChapterPages, error) {
	if chapterID == "" {
		return ChapterPages{}, fmt.Errorf("empty chapter id")
	}
	var resp struct {
		BaseURL string `json:"baseUrl"`
		Chapter struct {
			Hash      string   `json:"hash"`
			Data      []string `json:"data"`
			DataSaver []string `json:"dataSaver"`
		} `json:"chapter"`
	}
	if err := c.getJSON(ctx, "/at-home/server/"+url.PathEscape(chapterID), &resp); err != nil {
		return ChapterPages{}, err
	}
	base := strings.TrimRight(resp.BaseURL, "/")
	hash := resp.Chapter.Hash
	if base == "" || hash == "" {
		return ChapterPages{}, fmt.Errorf("missing at-home server response for chapter %s", chapterID)
	}
	pages := make([]string, 0, len(resp.Chapter.Data))
	for _, f := range resp.Chapter.Data {
		pages = append(pages, fmt.Sprintf("%s/data/%s/%s", base, hash, f))
	}
	saver := make([]string, 0, len(resp.Chapter.DataSaver))
	for _, f := range resp.Chapter.DataSaver {
		saver = append(saver, fmt.Sprintf("%s/data-saver/%s/%s", base, hash, f))
	}
	return ChapterPages{
		ChapterID: chapterID,
		PageURLs:  pages,
		DataSaver: saver,
	}, nil
}

// DeduplicateChapters keeps one best entry per chapter number (preferring hosted readable pages over external links)
// and sorts ascending by numeric chapter number.
func DeduplicateChapters(in []Chapter) []Chapter {
	byNum := make(map[string]Chapter, len(in))
	for _, ch := range in {
		cur, exists := byNum[ch.Chapter]
		if !exists {
			byNum[ch.Chapter] = ch
			continue
		}
		// Prefer directly hosted MangaDex pages over external URLs; break ties by higher page count.
		curHosted := cur.ExternalURL == "" && cur.Pages > 0
		newHosted := ch.ExternalURL == "" && ch.Pages > 0
		if newHosted && !curHosted {
			byNum[ch.Chapter] = ch
		} else if newHosted == curHosted && ch.Pages > cur.Pages {
			byNum[ch.Chapter] = ch
		}
	}
	out := make([]Chapter, 0, len(byNum))
	for _, ch := range byNum {
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool {
		return CompareChapNum(out[i].Chapter, out[j].Chapter) < 0
	})
	return out
}

// CompareChapNum compares chapter strings numerically ("2" < "10", "12" < "12.5").
func CompareChapNum(a, b string) int {
	fa, errA := strconv.ParseFloat(strings.TrimSpace(a), 64)
	fb, errB := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if errA == nil && errB == nil {
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	}
	return strings.Compare(a, b)
}
