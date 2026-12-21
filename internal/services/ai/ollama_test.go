package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOllamaProviderHTTPAPI(t *testing.T) {
	var gotChatPath, gotEmbedPath, gotTagsPath string
	var gotChatBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			gotChatPath = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&gotChatBody)
			if stream, _ := gotChatBody["stream"].(bool); stream {
				w.Header().Set("Content-Type", "application/x-ndjson")
				fmt.Fprintln(w, `{"model":"m1","message":{"role":"assistant","content":"你"},"done":false}`)
				fmt.Fprintln(w, `{"model":"m1","message":{"role":"assistant","content":"好"},"done":true,"prompt_eval_count":3,"eval_count":2}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"model":"m1","message":{"role":"assistant","content":"hello"},"done":true,"prompt_eval_count":5,"eval_count":4}`)
		case "/api/embed":
			gotEmbedPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"model":"nomic-embed-text","embeddings":[[0.1,0.2,0.3]]}`)
		case "/api/tags":
			gotTagsPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"models":[{"name":"llama3:latest"},{"name":"nomic-embed-text:latest"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p, err := NewOllamaProvider(srv.URL + "/")
	require.NoError(t, err)
	require.Equal(t, "ollama", p.Name())

	// 非流式 Chat
	chat, err := p.Chat(context.Background(), ChatRequest{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	require.NoError(t, err)
	require.Equal(t, gotChatPath, "/api/chat")
	require.Equal(t, "hello", chat.Message.Content)
	require.Equal(t, "llama3", chat.Model)
	require.Equal(t, 5, chat.Usage.PromptTokens)
	require.Equal(t, 4, chat.Usage.CompletionTokens)
	require.Equal(t, 9, chat.Usage.TotalTokens)

	// 流式 ChatStream
	stream, err := p.ChatStream(context.Background(), ChatRequest{Model: "m1", Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	require.NoError(t, err)
	var content string
	var gotDone bool
	var streamUsage Usage
	for chunk := range stream {
		content += chunk.Content
		if chunk.Done {
			gotDone = true
			streamUsage = chunk.Usage
		}
	}
	require.Equal(t, "你好", content)
	require.True(t, gotDone)
	require.Equal(t, 5, streamUsage.TotalTokens)
	require.Equal(t, "m1", gotChatBody["model"])

	// Embed
	emb, err := p.Embed(context.Background(), EmbedRequest{Inputs: []string{"a"}})
	require.NoError(t, err)
	require.Equal(t, gotEmbedPath, "/api/embed")
	require.Equal(t, "nomic-embed-text", emb.Model)
	require.Len(t, emb.Embeddings, 1)
	require.InDeltaSlice(t, []float64{0.1, 0.2, 0.3}, emb.Embeddings[0], 1e-9)

	// Models（含缓存）
	models, err := p.Models(context.Background())
	require.NoError(t, err)
	require.Equal(t, gotTagsPath, "/api/tags")
	require.Len(t, models, 2)
	require.Equal(t, "chat", models[0].Type)
	require.Equal(t, "embedding", models[1].Type)
	_, err = p.Models(context.Background())
	require.NoError(t, err)
}

func TestOllamaProviderHTTPErrorsAndValidation(t *testing.T) {
	_, err := NewOllamaProvider("://bad")
	require.Error(t, err)
	_, err = NewOllamaProvider("localhost:11434")
	require.Error(t, err)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	}))
	defer srv.Close()
	p, err := NewOllamaProvider(srv.URL)
	require.NoError(t, err)
	_, err = p.Chat(context.Background(), ChatRequest{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "ai: ollama chat failed")
	_, err = p.Embed(context.Background(), EmbedRequest{Inputs: []string{"a"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "ai: ollama embed failed")
	_, err = p.Models(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "ai: ollama list models failed")
	require.NoError(t, p.Close())
}
