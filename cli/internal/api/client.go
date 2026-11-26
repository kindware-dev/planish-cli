// Package api talks to the Planish server: JSON over HTTPS with a Bearer credential.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error is a request Planish answered with a refusal; Code and Detail are the server's own.
type Error struct {
	Status int
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("Planish answered %d: %s", e.Status, e.Detail)
	}
	return fmt.Sprintf("Planish answered %d %s: %s", e.Status, e.Code, e.Detail)
}

// Client sends requests to one server with one credential. Network errors and 5xx answers are
// retried; the credential never appears in an error.
type Client struct {
	base     string
	token    string
	http     *http.Client
	Attempts int
	Sleep    func(time.Duration)
}

// New checks the server URL; an empty one is refused, there is no default server.
func New(server, token string) (*Client, error) {
	if server == "" {
		return nil, errors.New("no server: give --server or set PLANISH_URL")
	}
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("server %q is not an http(s) URL", server)
	}
	if token == "" {
		return nil, errors.New("no credential in the environment")
	}
	return &Client{base: strings.TrimRight(server, "/"), token: token, http: &http.Client{Timeout: 30 * time.Second}, Attempts: 3, Sleep: time.Sleep}, nil
}

// Do sends body as JSON (nil for none) and decodes the answer into out (nil to ignore it).
func (c *Client) Do(method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	var last error
	for attempt := 1; attempt <= c.Attempts; attempt++ {
		if attempt > 1 {
			c.Sleep(time.Duration(attempt-1) * time.Second)
		}
		status, data, err := c.once(method, path, payload)
		if err != nil {
			last = err
			continue
		}
		if status >= 500 {
			last = refusal(status, data)
			continue
		}
		if status >= 400 {
			return refusal(status, data)
		}
		if out == nil || len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("Planish answered %d with a body that is not the expected JSON", status)
		}
		return nil
	}
	return last
}

func (c *Client) once(method, path string, payload []byte) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			return 0, nil, fmt.Errorf("cannot reach %s: %v", c.base, u.Err)
		}
		return 0, nil, fmt.Errorf("cannot reach %s", c.base)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return resp.StatusCode, data, err
}

func refusal(status int, data []byte) *Error {
	var e struct{ Code, Detail string }
	if json.Unmarshal(data, &e) == nil && (e.Code != "" || e.Detail != "") {
		return &Error{Status: status, Code: e.Code, Detail: e.Detail}
	}
	text := strings.TrimSpace(string(data))
	if len(text) > 200 {
		text = text[:200] + "…"
	}
	return &Error{Status: status, Detail: text}
}
