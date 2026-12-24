package anilist

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockHTTPClient(body string) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    r,
			}, nil
		}),
	}
}

func TestClientFetchByIDsAndCatalog(t *testing.T) {
	c := NewClient()
	c.HTTPClient = mockHTTPClient(`{
		"data": {
			"Page": {
				"media": [{
					"id": 21,
					"title": {"english": "ONE PIECE", "romaji": "ONE PIECE"},
					"coverImage": {"extraLarge": "https://img/op.jpg"},
					"bannerImage": "https://img/op_banner.jpg",
					"format": "TV",
					"status": "RELEASING",
					"seasonYear": 1999,
					"averageScore": 87,
					"episodes": null,
					"genres": ["Action", "Adventure"],
					"description": "<b>Pirates!</b>",
					"nextAiringEpisode": {"episode": 1181, "airingAt": 1798985760, "timeUntilAiring": 3600}
				}]
			},
			"trending": { "media": [{ "id": 154587, "title": {"english": "Frieren", "romaji": "Sousou no Frieren"}, "coverImage": {"extraLarge": "https://img/f.jpg"}, "format": "TV", "status": "FINISHED", "seasonYear": 2023, "averageScore": 91, "episodes": 28 }] },
			"popular":  { "media": [{ "id": 21, "title": {"english": "ONE PIECE"}, "coverImage": {"large": "https://img/op.jpg"}, "format": "TV", "status": "RELEASING", "seasonYear": 1999, "averageScore": 87 }] },
			"topRated": { "media": [] }
		}
	}`)

	byID, err := c.FetchByIDs(context.Background(), []int{21, 21})
	if err != nil {
		t.Fatalf("FetchByIDs failed: %v", err)
	}
	op, ok := byID[21]
	if !ok {
		t.Fatalf("expected ID 21 in map")
	}
	if op.Title != "ONE PIECE" || op.NextAiring == nil || op.NextAiring.Episode != 1181 {
		t.Fatalf("unexpected media info: %+v", op)
	}
	if op.Description != "Pirates!" {
		t.Fatalf("expected stripped description, got %q", op.Description)
	}

	cat, err := c.FetchCatalog(context.Background())
	if err != nil {
		t.Fatalf("FetchCatalog failed: %v", err)
	}
	if len(cat.Trending) != 1 || cat.Trending[0].Title != "Frieren" {
		t.Fatalf("unexpected trending catalog: %+v", cat.Trending)
	}
	if len(cat.Popular) != 1 || cat.Popular[0].ID != 21 {
		t.Fatalf("unexpected popular catalog: %+v", cat.Popular)
	}
	item := cat.Trending[0].ToAnimeItem()
	if item.ID != "anilist:154587" || item.AnilistID != "154587" || item.SubCount != 28 {
		t.Fatalf("unexpected ToAnimeItem: %+v", item)
	}
}

func TestClientFetchMediaDetails(t *testing.T) {
	c := NewClient()
	c.HTTPClient = mockHTTPClient(`{
		"data": {
			"Media": {
				"id": 154587,
				"title": {"english": "Frieren", "romaji": "Sousou no Frieren"},
				"coverImage": {"extraLarge": "https://img/f.jpg"},
				"bannerImage": "https://img/f_banner.jpg",
				"format": "TV",
				"status": "FINISHED",
				"seasonYear": 2023,
				"averageScore": 91,
				"episodes": 28,
				"genres": ["Adventure", "Drama", "Fantasy"],
				"relations": {
					"edges": [
						{"relationType": "SEQUEL", "node": {"id": 182255, "title": {"english": "Frieren Season 2"}, "format": "TV", "seasonYear": 2026, "episodes": 12, "status": "RELEASING"}},
						{"relationType": "ADAPTATION", "node": {"id": 999, "title": {"english": "Manga"}, "format": "MANGA"}}
					]
				}
			}
		}
	}`)

	info, err := c.FetchMediaDetails(context.Background(), 154587)
	if err != nil {
		t.Fatalf("FetchMediaDetails failed: %v", err)
	}
	if len(info.Relations) != 1 || info.Relations[0].ID != 182255 || info.Relations[0].RelationType != "SEQUEL" {
		t.Fatalf("expected 1 sequel anime relation, got %+v", info.Relations)
	}
}
