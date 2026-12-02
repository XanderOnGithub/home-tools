package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// DefaultModel is a small, non-thinking model that calls tools well and
// fits next to Jellyfin on an 8 GB card (decision #74).
const DefaultModel = "qwen3:4b-instruct-2507-q4_K_M"

// Message is one chat message in Ollama's /api/chat format.
type Message struct {
	Role      string     `json:"role"` // system, user, assistant, tool
	Content   string     `json:"content"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	ToolName  string     `json:"tool_name,omitempty"` // role tool: which tool answered
}

// ToolCall is the model asking for a tool. Arguments is a JSON object.
type ToolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

// Spec describes a tool to the model (Ollama's "tools" entries).
type Spec struct {
	Type     string `json:"type"` // always "function"
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"` // JSON schema
	} `json:"function"`
}

// Model is what the chat needs from a language model. An interface so
// tests use a fake and another provider can replace Ollama later.
type Model interface {
	// Chat sends the conversation and streams text to onToken. The
	// returned message holds the full text and any tool calls.
	Chat(ctx context.Context, msgs []Message, tools []Spec, onToken func(string)) (Message, error)
	// Check says whether the model can be used right now.
	Check(ctx context.Context) error
	Name() string
}

// Ollama talks to an Ollama server over its HTTP API.
type Ollama struct {
	base   string
	model  string
	numCtx int
	client *http.Client
}

// NewOllama returns a client for the Ollama server at base
// (e.g. http://192.168.1.5:11434) using model.
func NewOllama(base, model string) *Ollama {
	return &Ollama{base: strings.TrimSuffix(base, "/"), model: model, numCtx: 6144, client: &http.Client{}}
}

func (o *Ollama) Name() string { return o.model }

// errModelDown means Ollama couldn't be reached or doesn't have the model.
var errModelDown = errors.New("the chat model isn't reachable")

// Check asks Ollama which models it has (cheap: loads nothing).
func (o *Ollama) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base+"/api/tags", nil)
	if err != nil {
		return err
	}
	res, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: couldn't reach Ollama at %s", errModelDown, o.base)
	}
	defer res.Body.Close()
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&tags) != nil {
		return fmt.Errorf("%w: Ollama answered %s", errModelDown, res.Status)
	}
	if !slices.ContainsFunc(tags.Models, func(m struct {
		Name string `json:"name"`
	}) bool {
		return m.Name == o.model || m.Name == o.model+":latest"
	}) {
		return fmt.Errorf("%w: Ollama doesn't have %s yet (ollama pull %s)", errModelDown, o.model, o.model)
	}
	return nil
}

// Chat streams one reply. Ollama answers with one JSON object per line;
// text arrives in pieces, tool calls whole.
func (o *Ollama) Chat(ctx context.Context, msgs []Message, tools []Spec, onToken func(string)) (Message, error) {
	body, err := json.Marshal(map[string]any{
		"model":    o.model,
		"messages": msgs,
		"tools":    tools,
		"stream":   true,
		// Low temperature: tool names and arguments stay predictable.
		"options": map[string]any{"temperature": 0.1, "num_ctx": o.numCtx},
	})
	if err != nil {
		return Message{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := o.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Message{}, ctx.Err()
		}
		return Message{}, fmt.Errorf("%w: couldn't reach Ollama", errModelDown)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(res.Body).Decode(&e)
		return Message{}, fmt.Errorf("%w: Ollama: %s", errModelDown, cmp(e.Error, res.Status))
	}

	reply := Message{Role: "assistant"}
	var text strings.Builder
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var chunk struct {
			Message Message `json:"message"`
			Done    bool    `json:"done"`
			Error   string  `json:"error"`
		}
		if err := json.Unmarshal(sc.Bytes(), &chunk); err != nil {
			return Message{}, fmt.Errorf("ollama: bad line: %w", err)
		}
		if chunk.Error != "" {
			return Message{}, fmt.Errorf("ollama: %s", chunk.Error)
		}
		if t := chunk.Message.Content; t != "" {
			text.WriteString(t)
			onToken(t)
		}
		reply.ToolCalls = append(reply.ToolCalls, chunk.Message.ToolCalls...)
		if chunk.Done {
			break
		}
	}
	if err := sc.Err(); err != nil {
		return Message{}, err
	}
	reply.Content = text.String()
	return reply, nil
}

// cmp returns a, or b when a is empty.
func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
