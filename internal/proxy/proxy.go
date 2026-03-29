package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// Provider maps model prefixes to upstream configs
type Provider struct {
	BaseURL string
	APIKey  string
}

// ModelCost is cost per 1M tokens in USD
type ModelCost struct {
	Input  float64
	Output float64
}

var modelCosts = map[string]ModelCost{
	"deepseek-chat":      {Input: 0.27, Output: 1.10},
	"deepseek-reasoner":  {Input: 0.55, Output: 2.19},
	"qwen-turbo":         {Input: 0.05, Output: 0.20},
	"qwen-plus":          {Input: 0.40, Output: 1.20},
	"qwen-max":           {Input: 1.60, Output: 6.40},
	"qwen-long":          {Input: 0.05, Output: 0.20},
}

func GetProvider(model string) (*Provider, error) {
	if strings.HasPrefix(model, "deepseek") {
		key := os.Getenv("DEEPSEEK_API_KEY")
		if key == "" {
			return nil, fmt.Errorf("DEEPSEEK_API_KEY not set")
		}
		return &Provider{
			BaseURL: "https://api.deepseek.com",
			APIKey:  key,
		}, nil
	}
	if strings.HasPrefix(model, "qwen") {
		key := os.Getenv("QWEN_API_KEY")
		if key == "" {
			return nil, fmt.Errorf("QWEN_API_KEY not set")
		}
		return &Provider{
			BaseURL: "https://dashscope.aliyuncs.com/compatible-mode",
			APIKey:  key,
		}, nil
	}
	return nil, fmt.Errorf("unsupported model: %s", model)
}

func CalcCost(model string, promptTokens, compTokens int) float64 {
	cost, ok := modelCosts[model]
	if !ok {
		// fallback: cheap estimate
		return float64(promptTokens+compTokens) * 0.001 / 1000
	}
	return float64(promptTokens)*cost.Input/1_000_000 +
		float64(compTokens)*cost.Output/1_000_000
}

type Response struct {
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Forward sends the request to upstream and returns the raw response body + usage.
func Forward(provider *Provider, body []byte, stream bool) (*http.Response, error) {
	req, err := http.NewRequest("POST", provider.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+provider.APIKey)

	client := &http.Client{Timeout: 120 * time.Second}
	return client.Do(req)
}

// ParseUsage reads usage from a non-streaming response body (without consuming it).
func ParseUsage(body []byte) (prompt, comp int) {
	var resp Response
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, 0
	}
	return resp.Usage.PromptTokens, resp.Usage.CompletionTokens
}

// StreamUsage reads the last data line of a streaming response to extract usage.
func StreamUsage(body []byte) (prompt, comp int) {
	lines := bytes.Split(body, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if !bytes.HasPrefix(line, []byte("data: ")) {
			continue
		}
		data := bytes.TrimPrefix(line, []byte("data: "))
		if string(data) == "[DONE]" {
			continue
		}
		var chunk struct {
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(data, &chunk); err == nil && chunk.Usage.PromptTokens > 0 {
			return chunk.Usage.PromptTokens, chunk.Usage.CompletionTokens
		}
	}
	return 0, 0
}

