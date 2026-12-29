// Package ai turns a Git context into a commit message with a chat endpoint.
// The protocol is chosen by name, the way a provider describes its API: an
// OpenAI-compatible server speaks chat completions, an Anthropic-compatible one
// speaks messages. It has no internal dependencies, so it stays testable and
// cannot reach the rest of the program.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Protocol names the wire format of the endpoint.
type Protocol string

const (
	// ProtocolOpenAI is POST {base}/chat/completions with a Bearer token. It is
	// the default, so an older settings file with no protocol keeps working.
	ProtocolOpenAI Protocol = "openai-completions"
	// ProtocolAnthropic is POST {base}/v1/messages with an x-api-key header and
	// the system prompt as its own field.
	ProtocolAnthropic Protocol = "anthropic-messages"
	// ProtocolResponses is POST {base}/responses, the newer OpenAI surface: the
	// system prompt is "instructions" and the answer is a list of output items.
	ProtocolResponses Protocol = "openai-responses"
)

// ParseProtocol maps a stored protocol name to one, falling back to OpenAI
// because that is what the first version of this feature spoke.
func ParseProtocol(name string) Protocol {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "anthropic", "anthropic-messages", "messages":
		return ProtocolAnthropic
	case "openai-responses", "responses":
		return ProtocolResponses
	}
	return ProtocolOpenAI
}

// Config names where to send the request and how to talk to it. Endpoint is a
// base URL such as https://api.openai.com/v1 or https://api.anthropic.com;
// the protocol appends its own path. Rules is the user's own commit message
// rules text; empty means the built-in Conventional Commits rules.
type Config struct {
	Protocol Protocol
	Endpoint string
	APIKey   string
	Model    string
	Language string
	Rules    string
}

// Ready reports whether the config has what a request needs.
func (c Config) Ready() bool {
	return strings.TrimSpace(c.Endpoint) != "" && strings.TrimSpace(c.Model) != ""
}

// Client sends the request. A nil HTTP keeps a default client with a timeout.
type Client struct {
	HTTP *http.Client
}

const requestTimeout = 45 * time.Second

// PRDraft holds a generated pull request title and Markdown body.
type PRDraft struct {
	Title string
	Body  string
}

// CommitMessage asks the endpoint for a message for user, the assembled Git
// context, and returns it cleaned for pasting into the commit box.
func (c *Client) CommitMessage(ctx context.Context, cfg Config, user string) (string, error) {
	raw, err := c.completeRaw(ctx, cfg, SystemPrompt(cfg.Rules, cfg.Language), user, 1024)
	if err != nil {
		return "", err
	}
	return finish(raw)
}

// PRDescription asks the endpoint for a pull request title and Markdown body
// summarizing the commits and diffs on a branch.
func (c *Client) PRDescription(ctx context.Context, cfg Config, user string) (PRDraft, error) {
	raw, err := c.completeRaw(ctx, cfg, PRSystemPrompt(cfg.Language), user, 1536)
	if err != nil {
		return PRDraft{}, err
	}
	cleaned := cleanMarkdownResponse(raw)
	if cleaned == "" {
		return PRDraft{}, fmt.Errorf("ai: the endpoint returned an empty message")
	}
	return ParsePRDraft(cleaned), nil
}

// SpotCheck asks the endpoint for a concise, non-blocking pre-commit review of
// the assembled diff context.
func (c *Client) SpotCheck(ctx context.Context, cfg Config, user string) (string, error) {
	raw, err := c.completeRaw(ctx, cfg, SpotCheckSystemPrompt(cfg.Language), user, 1024)
	if err != nil {
		return "", err
	}
	cleaned := cleanMarkdownResponse(raw)
	if cleaned == "" {
		return "", fmt.Errorf("ai: the endpoint returned an empty message")
	}
	return cleaned, nil
}

func (c *Client) completeRaw(ctx context.Context, cfg Config, system, user string, maxTokens int) (string, error) {
	if !cfg.Ready() {
		return "", fmt.Errorf("ai: endpoint and model are required")
	}
	switch cfg.Protocol {
	case ProtocolAnthropic:
		return c.anthropicMessage(ctx, cfg, system, user, maxTokens)
	case ProtocolResponses:
		return c.responsesMessage(ctx, cfg, system, user)
	}
	return c.openAIMessage(ctx, cfg, system, user)
}

// openAIMessage posts to an OpenAI-compatible chat completions endpoint.
func (c *Client) openAIMessage(ctx context.Context, cfg Config, system, user string) (string, error) {
	body := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature": 0.3,
		"stream":      false,
	}
	headers := map[string]string{}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		headers["Authorization"] = "Bearer " + key
	}
	url := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/") + "/chat/completions"
	data, err := c.post(ctx, url, headers, body)
	if err != nil {
		return "", err
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("ai: cannot read the answer: %w", err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return "", fmt.Errorf("ai: %s", decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return "", fmt.Errorf("ai: the endpoint returned no choices")
	}
	return decoded.Choices[0].Message.Content, nil
}

// anthropicMessage posts to an Anthropic-compatible messages endpoint, where
// the system prompt is a field of its own and the key travels in a header.
func (c *Client) anthropicMessage(ctx context.Context, cfg Config, system, user string, maxTokens int) (string, error) {
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	body := map[string]any{
		"model":       cfg.Model,
		"max_tokens":  maxTokens,
		"temperature": 0.3,
		"system":      system,
		"messages": []map[string]string{
			{"role": "user", "content": user},
		},
	}
	headers := map[string]string{
		"anthropic-version": "2023-06-01",
	}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		headers["x-api-key"] = key
	}
	url := messagesURL(strings.TrimSpace(cfg.Endpoint))
	data, err := c.post(ctx, url, headers, body)
	if err != nil {
		return "", err
	}
	var decoded struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("ai: cannot read the answer: %w", err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return "", fmt.Errorf("ai: %s", decoded.Error.Message)
	}
	var text strings.Builder
	for _, part := range decoded.Content {
		if part.Type == "" || part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	return text.String(), nil
}

// messagesURL keeps a base URL that already ends in /v1 from growing a second
// one.
func messagesURL(endpoint string) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if strings.HasSuffix(endpoint, "/v1") {
		return endpoint + "/messages"
	}
	return endpoint + "/v1/messages"
}

// responsesMessage posts to an OpenAI-compatible responses endpoint, where the
// system prompt is "instructions" and the answer is a list of output items.
func (c *Client) responsesMessage(ctx context.Context, cfg Config, system, user string) (string, error) {
	body := map[string]any{
		"model":        cfg.Model,
		"instructions": system,
		"input": []map[string]string{
			{"role": "user", "content": user},
		},
		"temperature": 0.3,
	}
	headers := map[string]string{}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		headers["Authorization"] = "Bearer " + key
	}
	url := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/") + "/responses"
	data, err := c.post(ctx, url, headers, body)
	if err != nil {
		return "", err
	}
	var decoded struct {
		Output []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("ai: cannot read the answer: %w", err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return "", fmt.Errorf("ai: %s", decoded.Error.Message)
	}
	var text strings.Builder
	for _, item := range decoded.Output {
		for _, part := range item.Content {
			if part.Type == "" || part.Type == "output_text" || part.Type == "text" {
				text.WriteString(part.Text)
			}
		}
	}
	return text.String(), nil
}

// ListModels asks the endpoint for the model names it serves. Only
// OpenAI-compatible endpoints answer this; an Anthropic-compatible one refuses,
// and the caller keeps the field editable.
func (c *Client) ListModels(ctx context.Context, cfg Config) ([]string, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if endpoint == "" {
		return nil, fmt.Errorf("ai: endpoint is required")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/models", nil)
	if err != nil {
		return nil, err
	}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		message := strings.TrimSpace(string(data))
		if len(message) > 200 {
			message = message[:200] + "…"
		}
		return nil, fmt.Errorf("ai: endpoint answered %s: %s", response.Status, message)
	}
	var decoded struct {
		// OpenAI and its clones answer with data[].id.
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		// Ollama's native endpoint answers with models[].name.
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("ai: cannot read the model list: %w", err)
	}
	seen := map[string]bool{}
	var names []string
	for _, entry := range decoded.Data {
		if entry.ID == "" || seen[entry.ID] {
			continue
		}
		seen[entry.ID] = true
		names = append(names, entry.ID)
	}
	for _, entry := range decoded.Models {
		if entry.Name == "" || seen[entry.Name] {
			continue
		}
		seen[entry.Name] = true
		names = append(names, entry.Name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("ai: the endpoint listed no models")
	}
	sort.Strings(names)
	return names, nil
}

// post sends one JSON request and returns the body of a successful answer.
func (c *Client) post(ctx context.Context, url string, headers map[string]string, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		message := strings.TrimSpace(string(data))
		if len(message) > 300 {
			message = message[:300] + "…"
		}
		return nil, fmt.Errorf("ai: endpoint answered %s: %s", response.Status, message)
	}
	return data, nil
}

// finish cleans the answer and rejects an empty one.
func finish(raw string) (string, error) {
	message := Clean(raw)
	if message == "" {
		return "", fmt.Errorf("ai: the endpoint returned an empty message")
	}
	return message, nil
}

// Clean trims a model answer down to the message itself: surrounding space,
// markdown code fences and wrapping quotes are dropped.
func Clean(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
		s = strings.TrimSpace(s)
	}
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

func leadingBackticks(line string) int {
	n := 0
	for n < len(line) && line[n] == '`' {
		n++
	}
	return n
}

func isAllowedOuterFenceTag(tag string) bool {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "", "markdown", "md", "text", "plaintext":
		return true
	default:
		return false
	}
}

// cleanMarkdownResponse trims whitespace and unwraps a single outer Markdown
// code fence only when that fence wraps the entire answer, preserving any inner
// fenced code blocks inside the Markdown body.
func cleanMarkdownResponse(s string) string {
	s = strings.TrimSpace(s)
	lines := strings.Split(s, "\n")
	if len(lines) < 3 {
		return s
	}
	first := strings.TrimSpace(lines[0])
	openTicks := leadingBackticks(first)
	if openTicks < 3 || !isAllowedOuterFenceTag(first[openTicks:]) {
		return s
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	closeTicks := leadingBackticks(last)
	if closeTicks < openTicks || strings.TrimSpace(last[closeTicks:]) != "" {
		return s
	}
	inInner := 0
	for _, rawLine := range lines[1 : len(lines)-1] {
		line := strings.TrimSpace(rawLine)
		ticks := leadingBackticks(line)
		if ticks < 3 {
			continue
		}
		rest := strings.TrimSpace(line[ticks:])
		if inInner == 0 {
			if rest == "" && ticks >= openTicks {
				return s
			}
			inInner = ticks
		} else if rest == "" && ticks >= inInner {
			inInner = 0
		}
	}
	if inInner != 0 {
		return s
	}
	return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
}

// ParsePRDraft splits a model response into a PR title and Markdown body.
func ParsePRDraft(raw string) PRDraft {
	s := cleanMarkdownResponse(raw)
	if s == "" {
		return PRDraft{}
	}
	lines := strings.Split(s, "\n")
	first := strings.TrimSpace(lines[0])
	switch {
	case len(first) >= 6 && strings.EqualFold(first[:6], "title:"):
		title := Clean(strings.TrimSpace(first[6:]))
		body := strings.TrimSpace(strings.Join(lines[1:], "\n"))
		return PRDraft{Title: title, Body: body}
	case strings.HasPrefix(first, "# ") && !strings.HasPrefix(first, "## "):
		title := Clean(strings.TrimSpace(strings.TrimPrefix(first, "# ")))
		body := strings.TrimSpace(strings.Join(lines[1:], "\n"))
		return PRDraft{Title: title, Body: body}
	case len(lines) >= 3 && strings.TrimSpace(lines[1]) == "" && !strings.HasPrefix(first, "#"):
		return PRDraft{
			Title: Clean(first),
			Body:  strings.TrimSpace(strings.Join(lines[2:], "\n")),
		}
	default:
		return PRDraft{Body: s}
	}
}
