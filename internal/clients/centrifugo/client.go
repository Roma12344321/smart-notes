package centrifugo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/800-lbs/smart-notes/internal/tracing"
)

const (
	apiPath = "/api"

	publishMethod = "publish"
)

type Client struct {
	apiURL     string
	apiKey     string
	httpClient *http.Client
}

func NewClient(apiURL, apiKey string, timeout time.Duration) *Client {
	return &Client{
		apiURL: apiURL + apiPath,
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type apiRequest struct {
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

//nolint:lll
func (c *Client) Publish(ctx context.Context, channel string, data any) error {
	ctx, span := otel.Tracer("clients.centrifugo").Start(ctx, "Publish")
	defer span.End()

	reqBody, err := json.Marshal(apiRequest{
		Method: publishMethod,
		Params: map[string]any{
			"channel": channel,
			"data":    data,
		},
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("marshal publish request: %w", err))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL, bytes.NewReader(reqBody))
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("create request: %w", err))
	}
	req.Header.Set("Authorization", "apikey "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("send publish request: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("read response body: %w", err))
	}

	if resp.StatusCode != http.StatusOK {
		return tracing.AddErrorToSpan(span, fmt.Errorf(
			"centrifugo api error: status %d, body: %s",
			resp.StatusCode,
			string(body),
		))
	}

	var apiResp struct {
		Error *apiError `json:"error"`
	}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("decode response: %w", err))
	}
	if apiResp.Error != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf(
			"centrifugo api error: %d %s",
			apiResp.Error.Code,
			apiResp.Error.Message,
		))
	}

	return nil
}
