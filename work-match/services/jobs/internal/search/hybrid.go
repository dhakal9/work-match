// Package search provides hybrid vector + keyword search for job postings.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/workmatch/jobs/internal/domain"
	"github.com/workmatch/jobs/internal/repository"
)

// QdrantClient wraps the Qdrant HTTP REST API for vector search.
type QdrantClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	logger     *zap.Logger
}

func NewQdrantClient(baseURL, apiKey string, logger *zap.Logger) *QdrantClient {
	return &QdrantClient{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// VectorSearchResult is a single result from Qdrant ANN search.
type VectorSearchResult struct {
	ID      string  `json:"id"`
	Score   float64 `json:"score"`
	Payload map[string]interface{} `json:"payload"`
}

// SearchJobs executes a vector similarity search against the "jobs" Qdrant collection.
// filters are applied server-side as Qdrant payload conditions.
func (q *QdrantClient) SearchJobs(ctx context.Context, embedding []float64, filters map[string]interface{}, limit int) ([]VectorSearchResult, error) {
	body := map[string]interface{}{
		"vector":       embedding,
		"limit":        limit,
		"with_payload": true,
		"score_threshold": 0.45,
	}

	// Build Qdrant filter conditions from the filters map
	if len(filters) > 0 {
		must := []map[string]interface{}{}

		if visSponsor, ok := filters["visa_sponsorship"].(bool); ok && visSponsor {
			must = append(must, map[string]interface{}{
				"key":   "visa_sponsorship",
				"match": map[string]interface{}{"value": true},
			})
		}
		if salMin, ok := filters["salary_min"].(int); ok && salMin > 0 {
			must = append(must, map[string]interface{}{
				"key":   "salary_max",
				"range": map[string]interface{}{"gte": salMin},
			})
		}
		if prefecture, ok := filters["prefecture"].(string); ok && prefecture != "" {
			must = append(must, map[string]interface{}{
				"key":   "location_prefecture",
				"match": map[string]interface{}{"value": prefecture},
			})
		}

		if len(must) > 0 {
			body["filter"] = map[string]interface{}{"must": must}
		}
	}

	return q.doSearch(ctx, "jobs", body)
}

// SearchSeekers executes ANN search against the "seekers" collection (for recruiter recommendations).
func (q *QdrantClient) SearchSeekers(ctx context.Context, embedding []float64, filters map[string]interface{}, limit int) ([]VectorSearchResult, error) {
	body := map[string]interface{}{
		"vector":       embedding,
		"limit":        limit,
		"with_payload": true,
		"score_threshold": 0.40,
		"filter": map[string]interface{}{
			"must": []map[string]interface{}{
				{"key": "is_open_to_work", "match": map[string]interface{}{"value": true}},
			},
		},
	}
	return q.doSearch(ctx, "seekers", body)
}

func (q *QdrantClient) doSearch(ctx context.Context, collection string, body map[string]interface{}) ([]VectorSearchResult, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal qdrant request: %w", err)
	}

	url := fmt.Sprintf("%s/collections/%s/points/search", q.baseURL, collection)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if q.apiKey != "" {
		req.Header.Set("api-key", q.apiKey)
	}

	resp, err := q.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("qdrant request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("qdrant returned %d: %s", resp.StatusCode, body)
	}

	var result struct {
		Result []VectorSearchResult `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode qdrant response: %w", err)
	}
	return result.Result, nil
}

// HybridSearchService combines PG full-text search with Qdrant vector search.
type HybridSearchService struct {
	jobRepo             *repository.JobRepository
	qdrant              *QdrantClient
	embeddingServiceURL string
	httpClient          *http.Client
	logger              *zap.Logger
}

func NewHybridSearchService(
	jobRepo *repository.JobRepository,
	qdrant *QdrantClient,
	embeddingServiceURL string,
	logger *zap.Logger,
) *HybridSearchService {
	return &HybridSearchService{
		jobRepo:             jobRepo,
		qdrant:              qdrant,
		embeddingServiceURL: embeddingServiceURL,
		httpClient:          &http.Client{Timeout: 8 * time.Second},
		logger:              logger,
	}
}

// SearchResult wraps a job with its relevance score.
type SearchResult struct {
	Job   *domain.JobPosting
	Score float64
}

// Search executes a hybrid search: vector ANN if a query is present, otherwise PG FTS + filters.
func (s *HybridSearchService) Search(ctx context.Context, params domain.JobSearchParams) ([]*SearchResult, int, error) {
	// If no text query, use pure PostgreSQL filter search (faster)
	if params.Q == "" {
		jobs, total, err := s.jobRepo.FullTextSearch(ctx, params)
		if err != nil {
			return nil, 0, err
		}
		results := make([]*SearchResult, len(jobs))
		for i, j := range jobs {
			results[i] = &SearchResult{Job: j, Score: 0}
		}
		return results, total, nil
	}

	// Vector search path: embed the query, search Qdrant, fetch PG records
	embedding, err := s.embedQuery(ctx, params.Q)
	if err != nil {
		s.logger.Warn("Embedding failed, falling back to FTS", zap.Error(err))
		jobs, total, err := s.jobRepo.FullTextSearch(ctx, params)
		if err != nil {
			return nil, 0, err
		}
		results := make([]*SearchResult, len(jobs))
		for i, j := range jobs {
			results[i] = &SearchResult{Job: j}
		}
		return results, total, nil
	}

	filters := map[string]interface{}{
		"visa_sponsorship": params.VisaSponsorship,
		"salary_min":       params.SalaryMin,
		"prefecture":       params.Prefecture,
	}

	limit := params.PerPage
	if limit <= 0 {
		limit = 20
	}

	vectorResults, err := s.qdrant.SearchJobs(ctx, embedding, filters, limit*3)
	if err != nil {
		s.logger.Error("Qdrant search failed", zap.Error(err))
		// Graceful degradation to FTS
		jobs, total, err := s.jobRepo.FullTextSearch(ctx, params)
		if err != nil {
			return nil, 0, err
		}
		results := make([]*SearchResult, len(jobs))
		for i, j := range jobs {
			results[i] = &SearchResult{Job: j}
		}
		return results, total, nil
	}

	if len(vectorResults) == 0 {
		return nil, 0, nil
	}

	// Extract UUIDs and score map
	ids := make([]uuid.UUID, 0, len(vectorResults))
	scoreMap := make(map[uuid.UUID]float64, len(vectorResults))
	for _, vr := range vectorResults {
		id, err := uuid.Parse(vr.ID)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		scoreMap[id] = vr.Score * 100 // Normalize to 0-100
	}

	// Fetch full job records from PostgreSQL
	jobs, err := s.jobRepo.GetManyByIDs(ctx, ids)
	if err != nil {
		return nil, 0, err
	}

	results := make([]*SearchResult, 0, len(jobs))
	for _, j := range jobs {
		score := scoreMap[j.ID]
		j.MatchScore = &score
		results = append(results, &SearchResult{Job: j, Score: score})
	}

	return results, len(results), nil
}

// embedQuery calls the embedding service to get a query vector.
func (s *HybridSearchService) embedQuery(ctx context.Context, query string) ([]float64, error) {
	body, _ := json.Marshal(map[string]string{"text": query, "type": "query"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.embeddingServiceURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embedding service: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Embedding []float64 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode embedding: %w", err)
	}
	return result.Embedding, nil
}
