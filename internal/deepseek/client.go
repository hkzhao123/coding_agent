// Package deepseek implements a raw net/http client for DeepSeek API.
package deepseek

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/bytedance/gopkg/util/logger"
)

const (
	// BaseURL is the DeepSeek API endpoint.
	BaseURL = "https://api.deepseek.com"

	// DefaultModel is the recommended model for general use (V4 Preview, 2026-04-24).
	// DeepSeek V4 Pro: deepseek-v4-pro (full capability, 1M context)
	// DeepSeek V4 Flash: deepseek-v4-flash (faster, 1M context)
	DefaultModel = "deepseek-v4-flash"
)

// Client wraps HTTP calls to DeepSeek API.
type Client struct {
	httpClient *http.Client
	apiKey     string
	baseURL    string
}

// NewClient creates a new DeepSeek client.
// It reads the API key from the DEEPSEEK_API_KEY environment variable.
func NewClient() (*Client, error) {
	return NewClientWithURL(BaseURL)
}

// NewClientWithURL creates a new DeepSeek client with a custom base URL.
func NewClientWithURL(baseURL string) (*Client, error) {
	key := os.Getenv("DEEPSEEK_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("DEEPSEEK_API_KEY environment variable not set")
	}
	logger.Infof("[DeepSeekClient] Using base URL: %s", baseURL)
	return &Client{
		httpClient: &http.Client{Timeout: 60 * time.Second},
		apiKey:     key,
		baseURL:    baseURL,
	}, nil
}

// Chat sends a chat completion request to DeepSeek API.
// It returns the parsed response or an error.
func (c *Client) Chat(req ChatRequest) (*ChatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	logger.Debugf("[DeepSeekClient] request body size=%d bytes", len(body))

	httpReq, err := http.NewRequest(http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Accept", "application/json")
	logger.Debugf("[DeepSeekClient] sending POST %s/chat/completions", c.baseURL)

	logger.Debug("[DeepSeekClient] waiting for response...")
	start := time.Now()
	httpResp, err := c.httpClient.Do(httpReq)
	elapsed := time.Since(start)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()
	logger.Infof("[DeepSeekClient] HTTP %d, elapsed=%v", httpResp.StatusCode, elapsed)

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	logger.Debugf("[DeepSeekClient] response body size=%d bytes", len(respBody))

	if httpResp.StatusCode != http.StatusOK {
		logger.Errorf("[DeepSeekClient] API error: status=%d, body=%s", httpResp.StatusCode, string(respBody))
		return nil, fmt.Errorf("API error (status %d): %s", httpResp.StatusCode, string(respBody))
	}

	var resp ChatResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	logger.Debugf("[DeepSeekClient] parsed response: id=%s, choices=%d", resp.ID, len(resp.Choices))

	return &resp, nil
}
