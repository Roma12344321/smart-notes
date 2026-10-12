package graphiti

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Client struct {
	httpClient *http.Client
	baseURL    string
}

func New(baseURL string, timeout time.Duration) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
		baseURL:    baseURL,
	}
}

type Fact struct {
	UUID      string   `json:"uuid"`
	Fact      string   `json:"fact"`
	Name      string   `json:"name"`
	ValidAt   *string  `json:"valid_at"`
	ExpiredAt *string  `json:"expired_at"`
	NoteIDs   []string `json:"noteIDs"`
}

type searchResponse struct {
	UserID string `json:"userID"`
	Facts  []Fact `json:"facts"`
}

type AgentResponse struct {
	UserID  string   `json:"userID"`
	Answer  string   `json:"answer"`
	Sources []string `json:"sources"`
}

// Search — POST /users/{userID}/search графити: гибридный поиск фактов юзера.
func (c *Client) Search(ctx context.Context, userID, query string, limit int) ([]Fact, error) {
	ctx, span := otel.Tracer("clients.graphiti").Start(ctx, "Search")
	defer span.End()

	body, err := json.Marshal(map[string]any{"query": query, "limit": limit})
	if err != nil {
		return nil, fmt.Errorf("marshal search request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/users/"+userID+"/search", bytes.NewReader(body))
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("build request: %w", err))
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("graphiti search: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("read response body: %w", err))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf(
			"graphiti search: status %d, body: %s", resp.StatusCode, string(respBody)))
	}

	var sr searchResponse
	if err := json.Unmarshal(respBody, &sr); err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("decode response: %w", err))
	}

	return sr.Facts, nil
}

// Agent — POST /users/{userID}/agent графити: RAG-ответ по графу юзера
// (поиск контекста → LLM → текст со ссылками [n] + noteID источников).
func (c *Client) Agent(ctx context.Context, userID, query string, limit int) (*AgentResponse, error) {
	ctx, span := otel.Tracer("clients.graphiti").Start(ctx, "Agent")
	defer span.End()

	body, err := json.Marshal(map[string]any{"query": query, "limit": limit})
	if err != nil {
		return nil, fmt.Errorf("marshal agent request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/users/"+userID+"/agent", bytes.NewReader(body))
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("build request: %w", err))
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("graphiti agent: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("read response body: %w", err))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf(
			"graphiti agent: status %d, body: %s", resp.StatusCode, string(respBody)))
	}

	var ar AgentResponse
	if err := json.Unmarshal(respBody, &ar); err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("decode response: %w", err))
	}

	return &ar, nil
}
