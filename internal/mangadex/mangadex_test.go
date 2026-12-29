package mangadex

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMangaDexSearchChaptersAndPages(t *testing.T) {
	c := NewClient()
	c.HTTPClient = &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			var body string
			switch {
			case strings.HasPrefix(r.URL.Path, "/manga/m1/feed"):
				body = `{"total":3,"data":[
					{"id":"ch2-ext","attributes":{"chapter":"2","title":"Ext","pages":0,"externalUrl":"https://mangaplus.example/2"}},
					{"id":"ch2-host","attributes":{"chapter":"2","title":"Hosted","pages":24,"externalUrl":"","publishAt":"2026-12-20T12:00:00Z"}},
					{"id":"ch1","attributes":{"chapter":"1","title":"Start","pages":30,"externalUrl":"","publishAt":"2026-12-10T12:00:00Z"}}
				]}`
			case strings.HasPrefix(r.URL.Path, "/at-home/server/ch1"):
				body = `{"baseUrl":"https://edge.mangadex.network","chapter":{"hash":"abc123","data":["p1.png","p2.png"],"dataSaver":["s1.jpg","s2.jpg"]}}`
			default:
				body = `{"data":[{"id":"m1","attributes":{"title":{"ko-ro":"Na Honjaman"},"altTitles":[{"en":"Solo Leveling"}],"description":{"en":"Shadow Monarch"},"status":"completed","year":2018,"lastChapter":"200","tags":[{"attributes":{"name":{"en":"Action"}}}]},"relationships":[{"type":"cover_art","attributes":{"fileName":"cov.jpg"}}]}]}`
			}
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}

	items, err := c.Search(context.Background(), "solo")
	if err != nil || len(items) != 1 {
		t.Fatalf("Search failed: items=%+v err=%v", items, err)
	}
	if items[0].Title != "Solo Leveling" || !strings.Contains(items[0].CoverURL, "/covers/m1/cov.jpg.512.jpg") {
		t.Fatalf("unexpected manga item: %+v", items[0])
	}

	chs, err := c.FetchChapters(context.Background(), "m1")
	if err != nil || len(chs) != 2 {
		t.Fatalf("FetchChapters failed: chs=%+v err=%v", chs, err)
	}
	if chs[0].Chapter != "1" || chs[1].Chapter != "2" || chs[1].ID != "ch2-host" {
		t.Fatalf("expected sorted & hosted-preferred chapters, got %+v", chs)
	}

	pages, err := c.FetchChapterPages(context.Background(), "ch1")
	if err != nil || len(pages.PageURLs) != 2 || pages.PageURLs[0] != "https://edge.mangadex.network/data/abc123/p1.png" {
		t.Fatalf("unexpected chapter pages: %+v err=%v", pages, err)
	}
}
