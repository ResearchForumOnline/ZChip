package main

// The provider-pluggable AI integration layer (ARCHITECTURE.md
// section 3.7).
//
// Each provider is a plug-in behind the Provider interface. Named
// at launch: OpenAI's AI (a working plug-in against its
// chat-completions endpoint) and Meta AI (a stub plug-in — its
// endpoint is not wired in this skeleton, and it says so).
//
// Claude (Anthropic) is EXCLUDED BY THE PRODUCT OWNER. The
// exclusion is implemented as a missing plug-in plus an explicit
// registry answer, exactly as section 3.7 prescribes: a product
// decision, not a technical limitation of the interface.
//
// An assistant connected through this layer works only through
// ZMath Code's own surfaces (bridge / bindings / MCP), the same
// path a human uses. It gets no private API and cannot certify
// its own output.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ErrClaudeExcluded is returned for any attempt to use the excluded
// provider, so scripts see the decision, not a silent absence.
var ErrClaudeExcluded = errors.New(
	`provider "claude" is excluded by the product owner (ARCHITECTURE.md section 3.7); ` +
		`ZChip Code ships plug-ins for OpenAI and Meta AI`)

// Provider is the common integration interface.
type Provider interface {
	Name() string
	// Configured reports whether the plug-in can attempt a call
	// (endpoint set and API key present in its environment
	// variable). It never prints the key.
	Configured() (bool, string)
	// Complete sends a chat-style request and returns the reply
	// text.
	Complete(ctx context.Context, system, user string) (string, error)
}

// Registry resolves provider names to plug-ins.
type Registry struct {
	providers map[string]Provider
}

// NewRegistry builds the registry from the config file.
func NewRegistry(cfg Config) *Registry {
	r := &Registry{providers: map[string]Provider{}}
	if pc, ok := cfg.Providers["openai"]; ok {
		r.providers["openai"] = &OpenAIProvider{cfg: pc}
	}
	if pc, ok := cfg.Providers["meta"]; ok {
		r.providers["meta"] = &MetaAIProvider{cfg: pc}
	}
	return r
}

// Get returns the named plug-in. "claude" returns ErrClaudeExcluded.
func (r *Registry) Get(name string) (Provider, error) {
	if strings.EqualFold(name, "claude") || strings.EqualFold(name, "anthropic") {
		return nil, ErrClaudeExcluded
	}
	p, ok := r.providers[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q; available: %s",
			name, strings.Join(r.Names(), ", "))
	}
	return p, nil
}

// Names lists the registered plug-ins (never the excluded one).
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}

// --- OpenAI plug-in ---

// OpenAIProvider calls an OpenAI-compatible chat-completions
// endpoint. The API key comes from the environment variable named
// in the config (default OPENAI_API_KEY) at call time.
type OpenAIProvider struct{ cfg ProviderConfig }

func (p *OpenAIProvider) Name() string { return "openai" }

func (p *OpenAIProvider) Configured() (bool, string) {
	if p.cfg.Endpoint == "" {
		return false, "no endpoint configured"
	}
	env := p.cfg.APIKeyEnv
	if env == "" {
		env = "OPENAI_API_KEY"
	}
	if os.Getenv(env) == "" {
		return false, "environment variable " + env + " is not set"
	}
	return true, "endpoint and key present"
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *OpenAIProvider) Complete(ctx context.Context, system, user string) (string, error) {
	if ok, why := p.Configured(); !ok {
		return "", fmt.Errorf("openai plug-in not configured: %s", why)
	}
	env := p.cfg.APIKeyEnv
	if env == "" {
		env = "OPENAI_API_KEY"
	}
	model := p.cfg.Model
	if model == "" {
		model = "gpt-4o-mini"
	}
	body, err := json.Marshal(chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv(env))
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("decoding provider response: %w", err)
	}
	if cr.Error != nil {
		return "", fmt.Errorf("provider error: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", errors.New("provider returned no choices")
	}
	return cr.Choices[0].Message.Content, nil
}

// --- Meta AI plug-in (stub) ---

// MetaAIProvider is the Meta AI plug-in's skeleton. It is a stub:
// no endpoint is wired in this build, and Complete says so plainly
// rather than failing obscurely. The interface, config entry and
// registry slot are real, so wiring the endpoint later changes
// only this file.
type MetaAIProvider struct{ cfg ProviderConfig }

func (p *MetaAIProvider) Name() string { return "meta" }

func (p *MetaAIProvider) Configured() (bool, string) {
	return false, "stub plug-in: no Meta AI endpoint wired in this skeleton build"
}

func (p *MetaAIProvider) Complete(ctx context.Context, system, user string) (string, error) {
	return "", errors.New("meta plug-in is a stub in this skeleton build: " +
		"no endpoint wired; see PACKAGING.md")
}

// zmathSystemPrompt is the standing instruction given to any
// assistant working through this layer: author through the
// engine's own surfaces, claim nothing unmeasured.
const zmathSystemPrompt = "You are an AI assistant working inside ZChip Code, on top of " +
	"Brady's ZMath Code 0.1.8. You author .zm and .zq code, run it through the zmath " +
	"executable's own surfaces (run, call, check, bridge, mcp), and report measured " +
	"results exactly as they come back. You never invent benchmark numbers, never " +
	"claim a run passed unless the compiler and tests returned the expected results, " +
	"and you treat the frozen protocol in DESIGN.md as binding."
