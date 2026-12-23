package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestConfigFromOpenRouter(t *testing.T) {
	c := ConfigFrom("openrouter", "", "", "sk-or-v1-test", "")
	if c.Format != llm.FormatOpenAI {
		t.Fatalf("format=%v, want FormatOpenAI", c.Format)
	}
	if c.Provider() != "openrouter" {
		t.Fatalf("Provider()=%q, want openrouter", c.Provider())
	}
	if c.BaseURL != OpenRouterDefaultBaseURL {
		t.Fatalf("base_url=%q, want %q", c.BaseURL, OpenRouterDefaultBaseURL)
	}
	if c.Model != OpenRouterDefaultModel {
		t.Fatalf("model=%q, want %q", c.Model, OpenRouterDefaultModel)
	}
	if !c.Stream {
		t.Fatal("Stream should default true")
	}

	c2 := ConfigFrom("openrouter", "openai/gpt-4o", "https://openrouter.ai/api/v1/chat/completions/", "sk-or-v1-test", "")
	if c2.BaseURL != "https://openrouter.ai/api/v1" {
		t.Fatalf("base_url=%q, want /chat/completions stripped", c2.BaseURL)
	}
	if c2.Model != "openai/gpt-4o" {
		t.Fatalf("model=%q, want openai/gpt-4o", c2.Model)
	}
	if _, err := c2.NewProvider(); err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
}

func TestFromEnvOpenRouter(t *testing.T) {
	t.Setenv("ARTEX_LLM_PROVIDER", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENROUTER_API_KEY", "sk-or-v1-env")
	t.Setenv("ARTEX_LLM_BASE_URL", "")
	t.Setenv("ARTEX_LLM_MODEL", "google/gemini-2.5-pro")

	c, ok := FromEnv()
	if !ok {
		t.Fatal("FromEnv returned ok=false with OPENROUTER_API_KEY set")
	}
	if c.Provider() != "openrouter" {
		t.Fatalf("Provider()=%q, want openrouter", c.Provider())
	}
	if c.BaseURL != OpenRouterDefaultBaseURL {
		t.Fatalf("BaseURL=%q, want %q", c.BaseURL, OpenRouterDefaultBaseURL)
	}
	if c.Model != "google/gemini-2.5-pro" {
		t.Fatalf("Model=%q, want google/gemini-2.5-pro", c.Model)
	}
	if c.APIKey != "sk-or-v1-env" {
		t.Fatalf("APIKey=%q, want sk-or-v1-env", c.APIKey)
	}
}

func TestOpenRouterHeadersInjectedOnWire(t *testing.T) {
	t.Setenv("OPENROUTER_HTTP_REFERER", "https://artex.example.test")
	t.Setenv("OPENROUTER_APP_TITLE", "ARTEX-Test")

	var gotAuth, gotReferer, gotTitle, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotReferer = r.Header.Get("HTTP-Referer")
		gotTitle = r.Header.Get("X-Title")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": OPENROUTER PROCESSING\n\n")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"reasoning":"checking"}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	cfg := ConfigFrom("openrouter", "anthropic/claude-sonnet-4", srv.URL, "sk-or-v1-wire", "")
	prov, err := cfg.NewProvider()
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}

	var gotText, gotThinking string
	for ev, err := range prov.Stream(context.Background(), llm.CompletionRequest{
		Messages: []llm.Message{llm.UserText("ping")},
	}) {
		if err != nil {
			t.Fatalf("Stream error: %v", err)
		}
		switch ev.Type {
		case llm.SETextDelta:
			gotText += ev.Text
		case llm.SEThinkingDelta:
			gotThinking += ev.Text
		}
	}

	if gotPath != "/chat/completions" {
		t.Fatalf("path=%q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer sk-or-v1-wire" {
		t.Fatalf("Authorization=%q, want Bearer sk-or-v1-wire", gotAuth)
	}
	if gotReferer != "https://artex.example.test" {
		t.Fatalf("HTTP-Referer=%q, want https://artex.example.test", gotReferer)
	}
	if gotTitle != "ARTEX-Test" {
		t.Fatalf("X-Title=%q, want ARTEX-Test", gotTitle)
	}
	if gotThinking != "checking" {
		t.Fatalf("thinking=%q, want checking", gotThinking)
	}
	if strings.TrimSpace(gotText) != "OK" {
		t.Fatalf("text=%q, want OK", gotText)
	}
}

func TestOpenRouterQuotaMessage(t *testing.T) {
	msg := `openai: status 402: {"error":{"message":"This request requires more credits, or fewer max_tokens. You can afford up to 1024.","code":402}}`
	if !IsQuotaExhaustedMessage(msg) {
		t.Fatalf("expected OpenRouter 402 credits error to classify as quota exhausted")
	}
}

func TestIsOpenRouterURL(t *testing.T) {
	if !isOpenRouterURL("https://openrouter.ai/api/v1") {
		t.Fatal("expected openrouter.ai to match")
	}
	if !isOpenRouterURL("https://eu.openrouter.ai/api/v1") {
		t.Fatal("expected subdomain of openrouter.ai to match")
	}
	if isOpenRouterURL("https://api.openai.com/v1") {
		t.Fatal("unexpected match for api.openai.com")
	}
	if isOpenRouterURL("https://fakeopenrouter.ai/api/v1") {
		t.Fatal("unexpected match for fakeopenrouter.ai")
	}
}
