package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Internal calls the other tools' HTTP APIs, like the Discord bot does
// (ADR 0012): never their Go packages, so the chat gets the same checks,
// busy locks and audit entries as the web pages, and any tool can be
// removed without touching this one.
type Internal struct {
	base   string // e.g. http://127.0.0.1:8080
	client *http.Client
}

// NewInternal returns a client for this server's own tools at base.
func NewInternal(base string) *Internal {
	return &Internal{base: strings.TrimSuffix(base, "/"), client: &http.Client{}}
}

// APIError is an error answer from a tool; its message is worded for
// people (every tool's API promises that).
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

// Call does one request to tool ("games" → Host games.internal) and
// decodes a 2xx JSON answer into out (when not nil).
func (c *Internal) Call(ctx context.Context, tool, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Host = tool + ".internal"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("couldn't reach the %s tool", tool)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(&e) != nil || e.Error == "" || res.StatusCode == 500 {
			e.Error = fmt.Sprintf("the %s tool answered %s", tool, res.Status)
		}
		return &APIError{Status: res.StatusCode, Message: e.Error}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("the %s tool sent something unexpected: %w", tool, err)
	}
	return nil
}

// notFound reports whether err is a 404 from a tool.
func notFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// Lines reads a Server-Sent Events stream (the games tool's live log) for
// at most wait and returns the data lines it got: the log's tail arrives
// at once, then it would follow forever.
func (c *Internal) Lines(ctx context.Context, tool, path string, wait time.Duration) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Host = tool + ".internal"
	res, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the %s tool", tool)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(&e)
		return nil, &APIError{Status: res.StatusCode, Message: cmp(e.Error, fmt.Sprintf("the %s tool answered %s", tool, res.Status))}
	}
	var lines []string
	event := ""
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data := strings.TrimPrefix(line, "data: ")
			switch event {
			case "":
				lines = append(lines, data)
			case "failure":
				return lines, errors.New(data)
			case "end":
				return lines, nil
			}
		case line == "":
			event = ""
		}
	}
	return lines, nil // the wait ran out: that's how a live stream ends here
}
