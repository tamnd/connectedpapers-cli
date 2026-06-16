// Package connectedpapers is the library behind the cp CLI: the HTTP client,
// request shaping, and the typed data models for Connected Papers
// (connectedpapers.com) and its backing Semantic Scholar API.
//
// Connected Papers has two API surfaces:
//   - Paper search and lookup: the public Semantic Scholar API at
//     https://api.semanticscholar.org/graph/v1/paper/
//   - Similarity graph: the Connected Papers proprietary API at
//     https://api.connectedpapers.com/papers/{s2_id}
//
// Both are JSON REST APIs. All parsing uses encoding/json from the standard
// library. The client paces requests to avoid rate limits and retries
// transient failures.
package connectedpapers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent is the User-Agent sent with every request.
const DefaultUserAgent = "cp/dev (+https://github.com/tamnd/connectedpapers-cli)"

// DefaultBaseURL is the Connected Papers graph API root.
const DefaultBaseURL = "https://api.connectedpapers.com"

// DefaultS2URL is the Semantic Scholar API root.
const DefaultS2URL = "https://api.semanticscholar.org"

// ErrNotFound is returned when a paper or graph is not found.
var ErrNotFound = errors.New("not found")

// ErrBlocked is returned when the API appears blocked (connection refused, etc.).
var ErrBlocked = errors.New("API blocked or unreachable; try from a different network")

// Config holds constructor parameters for a Client.
type Config struct {
	BaseURL   string
	S2URL     string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults. Rate is 2s between requests.
func DefaultConfig() Config {
	return Config{
		BaseURL:   DefaultBaseURL,
		S2URL:     DefaultS2URL,
		UserAgent: DefaultUserAgent,
		Rate:      2 * time.Second,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to Connected Papers and Semantic Scholar.
type Client struct {
	baseURL   string
	s2URL     string
	http      *http.Client
	userAgent string
	rate      time.Duration
	retries   int
	mu        sync.Mutex
	last      time.Time
}

// NewClient returns a Client built from cfg.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.S2URL == "" {
		cfg.S2URL = DefaultS2URL
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &Client{
		baseURL:   strings.TrimRight(cfg.BaseURL, "/"),
		s2URL:     strings.TrimRight(cfg.S2URL, "/"),
		http:      &http.Client{Timeout: cfg.Timeout},
		userAgent: cfg.UserAgent,
		rate:      cfg.Rate,
		retries:   cfg.Retries,
	}
}

// ---- Types ------------------------------------------------------------------

// Paper is a single academic paper record from Semantic Scholar.
type Paper struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors"`
	Year     int      `json:"year"`
	Abstract string   `json:"abstract"`
	DOI      string   `json:"doi"`
	ArXivID  string   `json:"arxiv_id"`
	URL      string   `json:"url"`
}

// Node is a paper in the Connected Papers similarity graph, with a similarity
// score relative to the input paper.
type Node struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Authors    []string `json:"authors"`
	Year       int      `json:"year"`
	Citations  int      `json:"citations"`
	References int      `json:"references"`
	Similarity float64  `json:"similarity"`
	Abstract   string   `json:"abstract"`
	DOI        string   `json:"doi"`
	ArXivID    string   `json:"arxiv_id"`
	URL        string   `json:"url"`
}

// Edge is a pairwise similarity link between two nodes in the graph.
type Edge struct {
	From       string  `json:"from"`
	To         string  `json:"to"`
	Similarity float64 `json:"similarity"`
}

// ---- Semantic Scholar API ---------------------------------------------------

type s2Paper struct {
	PaperID  string `json:"paperId"`
	Title    string `json:"title"`
	Year     int    `json:"year"`
	Abstract string `json:"abstract"`
	ExternalIDs struct {
		DOI   string `json:"DOI"`
		ArXiv string `json:"ArXiv"`
	} `json:"externalIds"`
	Authors []struct {
		Name string `json:"name"`
	} `json:"authors"`
}

func s2PaperToRecord(r s2Paper) Paper {
	authors := make([]string, 0, len(r.Authors))
	for _, a := range r.Authors {
		authors = append(authors, a.Name)
	}
	return Paper{
		ID:       r.PaperID,
		Title:    r.Title,
		Authors:  authors,
		Year:     r.Year,
		Abstract: r.Abstract,
		DOI:      r.ExternalIDs.DOI,
		ArXivID:  r.ExternalIDs.ArXiv,
		URL:      "https://www.semanticscholar.org/paper/" + r.PaperID,
	}
}

const s2Fields = "paperId,title,authors,year,abstract,externalIds"

// Search queries Semantic Scholar for papers matching query.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Paper, error) {
	if limit <= 0 {
		limit = 10
	}
	params := url.Values{}
	params.Set("query", query)
	params.Set("fields", s2Fields)
	params.Set("limit", fmt.Sprintf("%d", limit))

	body, err := c.get(ctx, c.s2URL+"/graph/v1/paper/search", params)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data  []s2Paper `json:"data"`
		Total int       `json:"total"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse search response: %w", err)
	}

	out := make([]Paper, 0, len(resp.Data))
	for _, r := range resp.Data {
		out = append(out, s2PaperToRecord(r))
	}
	return out, nil
}

// Paper fetches a single paper by Semantic Scholar ID, arXiv ID, or DOI.
// Prefixes: arxiv:, doi: (case-insensitive). Bare 40-char hex = S2 ID.
func (c *Client) Paper(ctx context.Context, id string) (*Paper, error) {
	s2ID := normalizeID(id)
	params := url.Values{}
	params.Set("fields", s2Fields)

	body, err := c.get(ctx, c.s2URL+"/graph/v1/paper/"+url.PathEscape(s2ID), params)
	if err != nil {
		return nil, err
	}

	var r s2Paper
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("parse paper response: %w", err)
	}
	if r.PaperID == "" {
		return nil, ErrNotFound
	}
	p := s2PaperToRecord(r)
	return &p, nil
}

// ResolveToS2ID converts any supported ID format to a Semantic Scholar paper ID.
func (c *Client) ResolveToS2ID(ctx context.Context, id string) (string, error) {
	norm := normalizeID(id)
	if isS2ID(norm) {
		return norm, nil
	}
	p, err := c.Paper(ctx, norm)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// ---- Connected Papers graph API --------------------------------------------

type cpNode struct {
	PaperID    string  `json:"id"`
	Title      string  `json:"title"`
	Year       int     `json:"year"`
	Abstract   string  `json:"abstract"`
	Citations  int     `json:"citations_count"`
	References int     `json:"references_count"`
	Similarity float64 `json:"link_to_query"`
	ExternalIDs struct {
		DOI   string `json:"doi"`
		ArXiv string `json:"arxiv"`
	} `json:"external_ids"`
	Authors []struct {
		Name string `json:"name"`
	} `json:"authors"`
}

type cpEdge struct {
	PaperID1   string  `json:"paper_id_1"`
	PaperID2   string  `json:"paper_id_2"`
	Similarity float64 `json:"proximity"`
}

// Related fetches the Connected Papers similarity graph and returns related
// papers ranked by similarity. minSim filters nodes below the threshold.
func (c *Client) Related(ctx context.Context, id string, limit int, minSim float64) ([]Node, error) {
	g, err := c.graph(ctx, id)
	if err != nil {
		return nil, err
	}

	nodes := filterNodes(g.Nodes, minSim)
	if limit > 0 && limit < len(nodes) {
		nodes = nodes[:limit]
	}
	return nodes, nil
}

// Edges fetches the pairwise similarity edges from the Connected Papers graph.
func (c *Client) Edges(ctx context.Context, id string, limit int, minSim float64) ([]Edge, error) {
	g, err := c.graph(ctx, id)
	if err != nil {
		return nil, err
	}

	edges := filterEdges(g.Edges, minSim)
	if limit > 0 && limit < len(edges) {
		edges = edges[:limit]
	}
	return edges, nil
}

func (c *Client) graph(ctx context.Context, id string) (*struct {
	Nodes []Node
	Edges []Edge
}, error) {
	s2ID, err := c.ResolveToS2ID(ctx, id)
	if err != nil {
		return nil, err
	}

	body, err := c.get(ctx, c.baseURL+"/papers/"+url.PathEscape(s2ID), nil)
	if err != nil {
		return nil, err
	}

	var raw struct {
		Nodes  []cpNode `json:"nodes"`
		Edges  []cpEdge `json:"edges"`
		Status string   `json:"status"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse graph response: %w", err)
	}

	if raw.Status != "" && raw.Status != "ok" && len(raw.Nodes) == 0 {
		return nil, ErrNotFound
	}

	nodes := make([]Node, 0, len(raw.Nodes))
	for _, n := range raw.Nodes {
		authors := make([]string, 0, len(n.Authors))
		for _, a := range n.Authors {
			authors = append(authors, a.Name)
		}
		nodes = append(nodes, Node{
			ID:         n.PaperID,
			Title:      n.Title,
			Authors:    authors,
			Year:       n.Year,
			Citations:  n.Citations,
			References: n.References,
			Similarity: n.Similarity,
			Abstract:   n.Abstract,
			DOI:        n.ExternalIDs.DOI,
			ArXivID:    n.ExternalIDs.ArXiv,
			URL:        "https://www.semanticscholar.org/paper/" + n.PaperID,
		})
	}

	edges := make([]Edge, 0, len(raw.Edges))
	for _, e := range raw.Edges {
		edges = append(edges, Edge{
			From:       e.PaperID1,
			To:         e.PaperID2,
			Similarity: e.Similarity,
		})
	}

	return &struct {
		Nodes []Node
		Edges []Edge
	}{Nodes: nodes, Edges: edges}, nil
}

// ---- helpers ----------------------------------------------------------------

func normalizeID(id string) string {
	s := strings.TrimSpace(id)
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "arxiv:") {
		return "ARXIV:" + s[6:]
	}
	if strings.HasPrefix(lower, "doi:") {
		return "DOI:" + s[4:]
	}
	return s
}

func isS2ID(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func filterNodes(nodes []Node, minSim float64) []Node {
	if minSim <= 0 {
		return nodes
	}
	out := make([]Node, 0)
	for _, n := range nodes {
		if n.Similarity >= minSim {
			out = append(out, n)
		}
	}
	return out
}

func filterEdges(edges []Edge, minSim float64) []Edge {
	if minSim <= 0 {
		return edges
	}
	out := make([]Edge, 0)
	for _, e := range edges {
		if e.Similarity >= minSim {
			out = append(out, e)
		}
	}
	return out
}

// ---- HTTP -------------------------------------------------------------------

func (c *Client) get(ctx context.Context, rawURL string, params url.Values) ([]byte, error) {
	if len(params) > 0 {
		u, err := url.Parse(rawURL)
		if err != nil {
			return nil, fmt.Errorf("parse url: %w", err)
		}
		u.RawQuery = params.Encode()
		rawURL = u.String()
	}

	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", ErrBlocked, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
