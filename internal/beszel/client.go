// Package beszel reads host and container history from a Beszel hub, so the
// metrics panels have something to show without a Dozzle Cloud link.
//
// Beszel stores its samples in PocketBase. This client signs in as a regular
// Beszel user (never a superuser) and reads through PocketBase's list API, so
// the hub's own rules decide what Dozzle may see: only the systems that user
// is linked to. No browser credential ever reaches the hub.
package beszel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// A login or refresh runs detached from the request that triggered it, so a
	// slow hub still leaves a token behind for the next request.
	authTimeout = 15 * time.Second
	// Renewed this long before it runs out.
	refreshMargin = 10 * time.Minute
	// Assumed when the token carries no readable expiry.
	fallbackLifetime = time.Hour
	perPage          = 500
	// 500 records a page is already more than a 30 day window of any type holds.
	maxPages = 20
)

// ErrUnauthorized is a hub that refused the configured credentials.
var ErrUnauthorized = errors.New("beszel: unauthorized")

// errNotFound is a collection the hub does not have, as an older hub would.
var errNotFound = errors.New("beszel: not found")

// Client talks to one Beszel hub as one user.
type Client struct {
	base     string
	email    string
	password string
	http     *http.Client
	now      func() time.Time

	mu       sync.Mutex
	token    string
	expires  time.Time
	inflight chan struct{}
	lastErr  error
}

// NewClient validates the hub URL. The credentials are only ever sent to it.
func NewClient(rawURL, email, password string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("beszel: invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("beszel: url must be http(s)://host[:port]")
	}
	if email == "" || password == "" {
		return nil, errors.New("beszel: email and password are required")
	}
	return &Client{
		base:     strings.TrimRight(u.String(), "/"),
		email:    email,
		password: password,
		http:     &http.Client{Timeout: 30 * time.Second},
		now:      time.Now,
	}, nil
}

// Login signs in ahead of the first request, so a wrong password shows up in
// the log at startup rather than as an empty chart.
func (c *Client) Login(ctx context.Context) error {
	_, err := c.authToken(ctx)
	return err
}

// authToken returns a token that is good for a while, signing in or refreshing
// when it is not. Concurrent callers share one round trip.
func (c *Client) authToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.token != "" && c.now().Before(c.expires.Add(-refreshMargin)) {
		token := c.token
		c.mu.Unlock()
		return token, nil
	}
	if c.inflight == nil {
		c.inflight = make(chan struct{})
		go c.renew(c.inflight, c.token, c.expires)
	}
	done := c.inflight
	c.mu.Unlock()

	select {
	case <-done:
	case <-ctx.Done():
		return "", ctx.Err()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == "" {
		if c.lastErr != nil {
			return "", c.lastErr
		}
		return "", ErrUnauthorized
	}
	return c.token, nil
}

func (c *Client) renew(done chan struct{}, current string, expires time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), authTimeout)
	defer cancel()

	var token string
	var err error
	if current != "" && c.now().Before(expires) {
		token, err = c.authRequest(ctx, "auth-refresh", current, nil)
	}
	if token == "" {
		token, err = c.authRequest(ctx, "auth-with-password", "", map[string]string{
			"identity": c.email,
			"password": c.password,
		})
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.token, c.expires, c.lastErr = "", time.Time{}, err
	} else {
		c.token, c.expires, c.lastErr = token, tokenExpiry(token, c.now()), nil
	}
	c.inflight = nil
	close(done)
}

// authRequest posts to the users collection's auth endpoints and returns the
// token from the answer. The body never ends up in an error: it echoes back
// the record, and the request carried the password.
func (c *Client) authRequest(ctx context.Context, action, token string, body any) (string, error) {
	var reader io.Reader = http.NoBody
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/collections/users/"+action, reader)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("beszel: %s: %w", action, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return "", fmt.Errorf("%w: %s answered %d", ErrUnauthorized, action, res.StatusCode)
	}
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return "", fmt.Errorf("beszel: %s answered %d", action, res.StatusCode)
	}
	var answer struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&answer); err != nil {
		return "", fmt.Errorf("beszel: %s: %w", action, err)
	}
	if answer.Token == "" {
		return "", fmt.Errorf("beszel: %s returned no token", action)
	}
	return answer.Token, nil
}

// tokenExpiry reads the exp claim without verifying the signature: the hub
// already did, and this only decides when to ask it again.
func tokenExpiry(token string, now time.Time) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) == 3 {
		if payload, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			var claims struct {
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(payload, &claims) == nil && claims.Exp > 0 {
				return time.Unix(claims.Exp, 0)
			}
		}
	}
	return now.Add(fallbackLifetime)
}

func (c *Client) forget(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == token {
		c.token, c.expires = "", time.Time{}
	}
}

// list reads every record of a collection that matches filter, page by page,
// handing each one to visit. A token the hub no longer takes is dropped and
// the read tried once more with a fresh one.
func (c *Client) list(ctx context.Context, collection, filter, fields, sort string, visit func(json.RawMessage) error) error {
	for attempt := 0; ; attempt++ {
		token, err := c.authToken(ctx)
		if err != nil {
			return err
		}
		err = c.listWith(ctx, token, collection, filter, fields, sort, visit)
		if errors.Is(err, ErrUnauthorized) && attempt == 0 {
			c.forget(token)
			continue
		}
		return err
	}
}

// systems maps the name of every system the user may read to its id.
//
// PocketBase reads a token it no longer accepts (the hub's secret changed, the
// user was re-created) as a guest rather than refusing it, and a guest sees no
// systems. So an empty answer is asked once more with a fresh token.
func (c *Client) systems(ctx context.Context) (map[string]string, error) {
	for attempt := 0; ; attempt++ {
		token, err := c.authToken(ctx)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		err = c.listWith(ctx, token, "systems", "", "id,name", "name", func(raw json.RawMessage) error {
			var s struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if err := json.Unmarshal(raw, &s); err != nil {
				return err
			}
			if s.ID != "" {
				out[s.Name] = s.ID
			}
			return nil
		})
		if attempt == 0 && (errors.Is(err, ErrUnauthorized) || (err == nil && len(out) == 0)) {
			c.forget(token)
			continue
		}
		return out, err
	}
}

// send makes one write to the hub's API, retried once with a fresh token when
// the hub no longer takes the current one. The answer body is dropped.
func (c *Client) send(ctx context.Context, method, path string, body any) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		token, err := c.authToken(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(buf))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", token)
		res, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("beszel: %s %s: %w", method, path, err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		switch {
		case res.StatusCode == http.StatusUnauthorized && attempt == 0:
			c.forget(token)
			continue
		case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
			return fmt.Errorf("%w: %s %s answered %d", ErrUnauthorized, method, path, res.StatusCode)
		case res.StatusCode >= 300:
			return fmt.Errorf("beszel: %s %s answered %d", method, path, res.StatusCode)
		}
		return nil
	}
}

func (c *Client) listWith(ctx context.Context, token, collection, filter, fields, sort string, visit func(json.RawMessage) error) error {
	for page := 1; page <= maxPages; page++ {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("perPage", strconv.Itoa(perPage))
		q.Set("skipTotal", "1")
		if filter != "" {
			q.Set("filter", filter)
		}
		if fields != "" {
			q.Set("fields", fields)
		}
		if sort != "" {
			q.Set("sort", sort)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/collections/"+collection+"/records?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", token)
		res, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("beszel: list %s: %w", collection, err)
		}
		var body struct {
			Items []json.RawMessage `json:"items"`
		}
		status := res.StatusCode
		if status == http.StatusOK {
			err = json.NewDecoder(res.Body).Decode(&body)
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		}
		res.Body.Close()
		switch {
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return fmt.Errorf("%w: list %s answered %d", ErrUnauthorized, collection, status)
		case status == http.StatusNotFound:
			return fmt.Errorf("%w: list %s", errNotFound, collection)
		case status != http.StatusOK:
			return fmt.Errorf("beszel: list %s answered %d", collection, status)
		case err != nil:
			return fmt.Errorf("beszel: list %s: %w", collection, err)
		}
		for _, item := range body.Items {
			if err := visit(item); err != nil {
				return err
			}
		}
		if len(body.Items) < perPage {
			return nil
		}
	}
	return nil
}
