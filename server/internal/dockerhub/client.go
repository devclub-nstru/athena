package dockerhub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
)

const (
	searchEndpoint = "https://hub.docker.com/v2/search/repositories/"
	cacheTTL       = 5 * time.Minute
	maxCacheSize   = 200
)

// ImageResult represents a single Docker Hub repository match.
type ImageResult struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PullCount   int64  `json:"pull_count"`
	StarCount   int    `json:"star_count"`
	IsOfficial  bool   `json:"is_official"`
	IsVerified  bool   `json:"is_verified"`
}

// SearchResponse is returned by GET /api/dockerhub/search.
type SearchResponse struct {
	Results []ImageResult `json:"results"`
}

// ImageTag represents a single tag for a Docker Hub repository.
type ImageTag struct {
	Name        string    `json:"name"`
	FullSize    int64     `json:"full_size"`
	LastUpdated time.Time `json:"last_updated"`
}

// TagsResponse is returned by GET /api/dockerhub/tags.
type TagsResponse struct {
	Image string     `json:"image"`
	Tags  []ImageTag `json:"tags"`
}

type cacheEntry struct {
	results   []ImageResult
	expiresAt time.Time
}

type tagsCacheEntry struct {
	tags      []ImageTag
	expiresAt time.Time
}

// Client searches Docker Hub repositories and tags with a bounded in-memory cache.
type Client struct {
	httpClient *http.Client
	mu         sync.RWMutex
	cache      map[string]cacheEntry
	tagsCache  map[string]tagsCacheEntry
}

// NewClient constructs a Docker Hub search Client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 6 * time.Second},
		cache:      make(map[string]cacheEntry),
		tagsCache:  make(map[string]tagsCacheEntry),
	}
}

// Search queries Docker Hub for repositories matching query.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]ImageResult, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if len(q) < 2 {
		return []ImageResult{}, nil
	}
	if limit <= 0 || limit > 15 {
		limit = 8
	}

	cacheKey := fmt.Sprintf("%s|%d", q, limit)
	c.mu.RLock()
	entry, ok := c.cache[cacheKey]
	c.mu.RUnlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.results, nil
	}

	params := url.Values{}
	params.Set("query", q)
	params.Set("page_size", fmt.Sprintf("%d", limit))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("docker hub request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("docker hub returned status %d", resp.StatusCode)
	}

	var raw struct {
		Results []struct {
			RepoName         string `json:"repo_name"`
			ShortDescription string `json:"short_description"`
			PullCount        int64  `json:"pull_count"`
			StarCount        int    `json:"star_count"`
			IsOfficial       bool   `json:"is_official"`
			IsVerified       bool   `json:"is_verified"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode docker hub response: %w", err)
	}

	results := make([]ImageResult, 0, len(raw.Results))
	for _, item := range raw.Results {
		if item.RepoName == "" {
			continue
		}
		results = append(results, ImageResult{
			Name:        item.RepoName,
			Description: item.ShortDescription,
			PullCount:   item.PullCount,
			StarCount:   item.StarCount,
			IsOfficial:  item.IsOfficial,
			IsVerified:  item.IsVerified,
		})
	}

	c.mu.Lock()
	if len(c.cache) >= maxCacheSize {
		now := time.Now()
		for k, v := range c.cache {
			if now.After(v.expiresAt) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= maxCacheSize {
			for k := range c.cache {
				delete(c.cache, k)
				break
			}
		}
	}
	c.cache[cacheKey] = cacheEntry{
		results:   results,
		expiresAt: time.Now().Add(cacheTTL),
	}
	c.mu.Unlock()

	return results, nil
}

// SearchHandler serves GET /api/dockerhub/search?q=...
func (c *Client) SearchHandler(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) < 2 {
		response.JSON(w, http.StatusOK, SearchResponse{Results: []ImageResult{}})
		return
	}
	results, err := c.Search(r.Context(), query, 8)
	if err != nil {
		response.Error(w, apperror.ServiceUnavailable("dockerhub_unavailable", "failed to search Docker Hub"))
		return
	}
	response.JSON(w, http.StatusOK, SearchResponse{Results: results})
}

// Tags lists recent tags for a Docker Hub repository.
func (c *Client) Tags(ctx context.Context, image string, limit int) ([]ImageTag, error) {
	repo := strings.ToLower(strings.TrimSpace(strings.Split(image, ":")[0]))
	if repo == "" {
		return []ImageTag{}, nil
	}
	if !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}
	if limit <= 0 || limit > 50 {
		limit = 25
	}

	cacheKey := fmt.Sprintf("%s|%d", repo, limit)
	c.mu.RLock()
	entry, ok := c.tagsCache[cacheKey]
	c.mu.RUnlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.tags, nil
	}

	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("invalid image repository %q", image)
	}
	endpoint := fmt.Sprintf("https://hub.docker.com/v2/repositories/%s/%s/tags?page_size=%d&ordering=last_updated",
		url.PathEscape(parts[0]), url.PathEscape(parts[1]), limit)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("docker hub tags request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("docker hub tags returned status %d", resp.StatusCode)
	}

	var raw struct {
		Results []struct {
			Name        string    `json:"name"`
			FullSize    int64     `json:"full_size"`
			LastUpdated time.Time `json:"last_updated"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode docker hub tags response: %w", err)
	}

	tags := make([]ImageTag, 0, len(raw.Results))
	for _, t := range raw.Results {
		if t.Name == "" {
			continue
		}
		tags = append(tags, ImageTag{
			Name:        t.Name,
			FullSize:    t.FullSize,
			LastUpdated: t.LastUpdated,
		})
	}

	c.mu.Lock()
	if len(c.tagsCache) >= maxCacheSize {
		now := time.Now()
		for k, v := range c.tagsCache {
			if now.After(v.expiresAt) {
				delete(c.tagsCache, k)
			}
		}
		if len(c.tagsCache) >= maxCacheSize {
			for k := range c.tagsCache {
				delete(c.tagsCache, k)
				break
			}
		}
	}
	c.tagsCache[cacheKey] = tagsCacheEntry{
		tags:      tags,
		expiresAt: time.Now().Add(cacheTTL),
	}
	c.mu.Unlock()

	return tags, nil
}

// TagsHandler serves GET /api/dockerhub/tags?image=...
func (c *Client) TagsHandler(w http.ResponseWriter, r *http.Request) {
	image := strings.TrimSpace(r.URL.Query().Get("image"))
	if image == "" {
		response.Error(w, apperror.BadRequest("missing_image", "image query parameter is required"))
		return
	}
	tags, err := c.Tags(r.Context(), image, 25)
	if err != nil {
		response.Error(w, apperror.ServiceUnavailable("dockerhub_unavailable", "failed to fetch tags from Docker Hub"))
		return
	}
	response.JSON(w, http.StatusOK, TagsResponse{Image: image, Tags: tags})
}
