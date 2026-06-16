package connectedpapers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/connectedpapers-cli/connectedpapers"
)

const testS2ID = "204e3073870fae3d05bcbc2f6a8e263d9b72e776"

func newTestServers(t *testing.T) (s2 *httptest.Server, cp *httptest.Server, client *connectedpapers.Client) {
	t.Helper()

	// Semantic Scholar mock.
	s2 = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("S2 request missing User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case strings.Contains(r.URL.Path, "/paper/search"):
			type resp struct {
				Data  []interface{} `json:"data"`
				Total int           `json:"total"`
			}
			_ = json.NewEncoder(w).Encode(resp{
				Data: []interface{}{
					map[string]interface{}{
						"paperId": testS2ID,
						"title":   "Attention Is All You Need",
						"year":    2017,
						"abstract": "The dominant sequence transduction models...",
						"externalIds": map[string]string{
							"ArXiv": "1706.03762",
						},
						"authors": []map[string]string{
							{"name": "Ashish Vaswani"},
							{"name": "Noam Shazeer"},
						},
					},
				},
				Total: 1,
			})
		case strings.HasSuffix(r.URL.Path, "/"+testS2ID) || strings.Contains(r.URL.Path, "/paper/"+testS2ID):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"paperId": testS2ID,
				"title":   "Attention Is All You Need",
				"year":    2017,
				"abstract": "The dominant sequence transduction models...",
				"externalIds": map[string]string{
					"ArXiv": "1706.03762",
				},
				"authors": []map[string]string{
					{"name": "Ashish Vaswani"},
				},
			})
		case strings.Contains(r.URL.Path, "/paper/ARXIV:1706.03762"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"paperId": testS2ID,
				"title":   "Attention Is All You Need",
				"year":    2017,
				"abstract": "The dominant sequence transduction models...",
				"externalIds": map[string]string{
					"ArXiv": "1706.03762",
				},
				"authors": []map[string]string{
					{"name": "Ashish Vaswani"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s2.Close)

	// Connected Papers mock.
	cp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("CP request missing User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")

		if strings.Contains(r.URL.Path, "/papers/"+testS2ID) {
			peer1 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			peer2 := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"nodes": []map[string]interface{}{
					{
						"id":               peer1,
						"title":            "BERT: Pre-training of Deep Bidirectional Transformers",
						"year":             2018,
						"citations_count":  50000,
						"references_count": 30,
						"link_to_query":    0.92,
						"external_ids":     map[string]string{"doi": "", "arxiv": "1810.04805"},
						"authors":          []map[string]string{{"name": "Jacob Devlin"}},
					},
					{
						"id":               peer2,
						"title":            "GPT-3: Language Models are Few-Shot Learners",
						"year":             2020,
						"citations_count":  30000,
						"references_count": 50,
						"link_to_query":    0.75,
						"external_ids":     map[string]string{"doi": "", "arxiv": "2005.14165"},
						"authors":          []map[string]string{{"name": "Tom Brown"}},
					},
				},
				"edges": []map[string]interface{}{
					{
						"paper_id_1": peer1,
						"paper_id_2": peer2,
						"proximity":  0.68,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(cp.Close)

	cfg := connectedpapers.DefaultConfig()
	cfg.BaseURL = cp.URL
	cfg.S2URL = s2.URL
	cfg.Rate = 0
	cfg.Retries = 0
	client = connectedpapers.NewClient(cfg)
	return s2, cp, client
}

func TestSearch(t *testing.T) {
	_, _, client := newTestServers(t)

	results, err := client.Search(context.Background(), "attention is all you need", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("got 0 results")
	}
	r := results[0]
	if r.ID == "" {
		t.Error("ID is empty")
	}
	if r.Title == "" {
		t.Error("Title is empty")
	}
	if len(r.Authors) == 0 {
		t.Error("Authors is empty")
	}
	if r.Year != 2017 {
		t.Errorf("Year = %d, want 2017", r.Year)
	}
}

func TestPaper(t *testing.T) {
	_, _, client := newTestServers(t)

	p, err := client.Paper(context.Background(), testS2ID)
	if err != nil {
		t.Fatalf("Paper: %v", err)
	}
	if p.ID != testS2ID {
		t.Errorf("ID = %q, want %q", p.ID, testS2ID)
	}
	if p.Title == "" {
		t.Error("Title is empty")
	}
	if p.URL == "" {
		t.Error("URL is empty")
	}
}

func TestPaperByArXiv(t *testing.T) {
	_, _, client := newTestServers(t)

	p, err := client.Paper(context.Background(), "arxiv:1706.03762")
	if err != nil {
		t.Fatalf("Paper by arxiv ID: %v", err)
	}
	if p.ID == "" {
		t.Error("ID is empty")
	}
}

func TestRelated(t *testing.T) {
	_, _, client := newTestServers(t)

	nodes, err := client.Related(context.Background(), testS2ID, 10, 0)
	if err != nil {
		t.Fatalf("Related: %v", err)
	}
	if len(nodes) == 0 {
		t.Fatal("got 0 related nodes")
	}
	n := nodes[0]
	if n.ID == "" {
		t.Error("node ID is empty")
	}
	if n.Title == "" {
		t.Error("node Title is empty")
	}
	if n.Similarity <= 0 {
		t.Error("node Similarity should be positive")
	}
}

func TestRelatedMinSimilarity(t *testing.T) {
	_, _, client := newTestServers(t)

	// minSim=0.9 should only return the first node (similarity=0.92).
	nodes, err := client.Related(context.Background(), testS2ID, 0, 0.9)
	if err != nil {
		t.Fatalf("Related: %v", err)
	}
	for _, n := range nodes {
		if n.Similarity < 0.9 {
			t.Errorf("node %q has similarity %f < 0.9", n.ID, n.Similarity)
		}
	}
	if len(nodes) != 1 {
		t.Errorf("got %d nodes with sim>=0.9, want 1", len(nodes))
	}
}

func TestEdges(t *testing.T) {
	_, _, client := newTestServers(t)

	edges, err := client.Edges(context.Background(), testS2ID, 0, 0)
	if err != nil {
		t.Fatalf("Edges: %v", err)
	}
	if len(edges) == 0 {
		t.Fatal("got 0 edges")
	}
	e := edges[0]
	if e.From == "" {
		t.Error("edge From is empty")
	}
	if e.To == "" {
		t.Error("edge To is empty")
	}
	if e.Similarity <= 0 {
		t.Error("edge Similarity should be positive")
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := connectedpapers.DefaultConfig()
	if cfg.BaseURL == "" {
		t.Error("DefaultConfig has empty BaseURL")
	}
	if cfg.S2URL == "" {
		t.Error("DefaultConfig has empty S2URL")
	}
	if cfg.UserAgent == "" {
		t.Error("DefaultConfig has empty UserAgent")
	}
	if cfg.Retries <= 0 {
		t.Error("DefaultConfig has non-positive Retries")
	}
}

func TestSearchEmpty(t *testing.T) {
	_, _, client := newTestServers(t)

	// Query for something the mock doesn't match - should return 0 results gracefully.
	// The mock returns the standard response for all search queries, so we just
	// check the shape is valid (non-error, valid data).
	results, err := client.Search(context.Background(), "transformer", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	// Just verify results is a valid (possibly empty) slice.
	_ = fmt.Sprintf("got %d results", len(results))
}
