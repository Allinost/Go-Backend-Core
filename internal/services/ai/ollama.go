package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// OllamaProvider Ollama 本地 LLM 提供者。
// 直接通过标准库调用 Ollama HTTP API，避免引入完整服务端 SDK 依赖。
type OllamaProvider struct {
	client  *http.Client
	baseURL string // Ollama 服务根地址，如 http://127.0.0.1:11434
	host    string // 原始配置地址
	mu      sync.RWMutex
	models  []ModelInfo // 缓存的模型列表
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaChatResponse struct {
	Model           string        `json:"model"`
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

type ollamaEmbedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type ollamaEmbedResponse struct {
	Model      string      `json:"model"`
	Embeddings [][]float64 `json:"embeddings"`
}

type ollamaTagsResponse struct {
	Models []struct {
		Name  string `json:"name"`
		Model string `json:"model"`
	} `json:"models"`
}

// NewOllamaProvider 创建 Ollama 提供者
func NewOllamaProvider(host string) (*OllamaProvider, error) {
	trimmed := strings.TrimSpace(host)
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("ai: invalid ollama host %s", host)
	}
	return &OllamaProvider{
		client:  &http.Client{},
		baseURL: strings.TrimRight(u.String(), "/"),
		host:    host,
	}, nil
}

// Name 返回提供者名称
func (p *OllamaProvider) Name() string {
	return "ollama"
}

func (p *OllamaProvider) doJSON(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama http %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return err
	}
	return nil
}

func ollamaMessages(req ChatRequest) []ollamaMessage {
	msgs := make([]ollamaMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, ollamaMessage{Role: string(m.Role), Content: m.Content})
	}
	return msgs
}

// Chat 执行非流式对话请求
func (p *OllamaProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	model := req.Model
	if model == "" {
		model = "llama3"
	}
	body := ollamaChatRequest{
		Model:    model,
		Messages: ollamaMessages(req),
		Stream:   false,
		Options:  req.Options,
	}
	var resp ollamaChatResponse
	if err := p.doJSON(ctx, http.MethodPost, "/api/chat", body, &resp); err != nil {
		return nil, fmt.Errorf("ai: ollama chat failed: %w", err)
	}
	return &ChatResponse{
		Message: Message{Role: RoleAssistant, Content: resp.Message.Content},
		Model:   model,
		Usage: Usage{
			PromptTokens:     resp.PromptEvalCount,
			CompletionTokens: resp.EvalCount,
			TotalTokens:      resp.PromptEvalCount + resp.EvalCount,
		},
	}, nil
}

// ChatStream 执行流式对话请求
func (p *OllamaProvider) ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatStreamChunk, error) {
	model := req.Model
	if model == "" {
		model = "llama3"
	}
	payload, err := json.Marshal(ollamaChatRequest{
		Model:    model,
		Messages: ollamaMessages(req),
		Stream:   true,
		Options:  req.Options,
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	ch := make(chan ChatStreamChunk, 64)
	go func() {
		defer close(ch)
		send := func(chunk ChatStreamChunk) bool {
			select {
			case ch <- chunk:
				return true
			case <-ctx.Done():
				return false
			}
		}
		resp, doErr := p.client.Do(httpReq)
		if doErr != nil {
			if ctx.Err() == nil {
				send(ChatStreamChunk{Content: fmt.Sprintf("error: %v", doErr), Done: true})
			}
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			send(ChatStreamChunk{
				Content: fmt.Sprintf("error: ollama http %d: %s", resp.StatusCode, strings.TrimSpace(string(msg))),
				Done:    true,
			})
			return
		}
		dec := json.NewDecoder(resp.Body)
		for {
			var item ollamaChatResponse
			if err := dec.Decode(&item); err != nil {
				if !errors.Is(err, io.EOF) && ctx.Err() == nil {
					send(ChatStreamChunk{Content: fmt.Sprintf("error: %v", err), Done: true})
				}
				return
			}
			if item.Done {
				usage := Usage{
					PromptTokens:     item.PromptEvalCount,
					CompletionTokens: item.EvalCount,
					TotalTokens:      item.PromptEvalCount + item.EvalCount,
				}
				send(ChatStreamChunk{Content: item.Message.Content, Done: true, Usage: usage})
				return
			}
			if !send(ChatStreamChunk{Content: item.Message.Content, Done: false}) {
				return
			}
		}
	}()
	return ch, nil
}

// Embed 获取文本嵌入向量
func (p *OllamaProvider) Embed(ctx context.Context, req EmbedRequest) (*EmbedResponse, error) {
	model := req.Model
	if model == "" {
		model = "nomic-embed-text"
	}
	var allEmbeddings [][]float64
	for _, input := range req.Inputs {
		var resp ollamaEmbedResponse
		body := ollamaEmbedRequest{Model: model, Input: input}
		if err := p.doJSON(ctx, http.MethodPost, "/api/embed", body, &resp); err != nil {
			return nil, fmt.Errorf("ai: ollama embed failed: %w", err)
		}
		for _, emb := range resp.Embeddings {
			vec := make([]float64, len(emb))
			copy(vec, emb)
			allEmbeddings = append(allEmbeddings, vec)
		}
	}
	return &EmbedResponse{Embeddings: allEmbeddings, Model: model}, nil
}

// Models 获取可用模型列表
func (p *OllamaProvider) Models(ctx context.Context) ([]ModelInfo, error) {
	p.mu.RLock()
	if p.models != nil {
		defer p.mu.RUnlock()
		return p.models, nil
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.models != nil {
		return p.models, nil
	}
	var resp ollamaTagsResponse
	if err := p.doJSON(ctx, http.MethodGet, "/api/tags", nil, &resp); err != nil {
		return nil, fmt.Errorf("ai: ollama list models failed: %w", err)
	}
	models := make([]ModelInfo, 0, len(resp.Models))
	for _, m := range resp.Models {
		name := m.Name
		if name == "" {
			name = m.Model
		}
		if name == "" {
			continue
		}
		modelType := "chat"
		if containsEmbedModel(name) {
			modelType = "embedding"
		}
		models = append(models, ModelInfo{Name: name, Provider: "ollama", Type: modelType})
	}
	p.models = models
	return models, nil
}

// Close 关闭 Ollama 提供者
func (p *OllamaProvider) Close() error {
	return nil
}

// containsEmbedModel 检查模型名是否包含嵌入相关关键字
func containsEmbedModel(name string) bool {
	embedModels := []string{"embed", "nomic", "ada"}
	for _, s := range embedModels {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}
