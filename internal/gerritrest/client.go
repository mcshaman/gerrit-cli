// Package gerritrest reads Gerrit's REST API over HTTPS, authenticated with the user's
// HTTP access token. It is the only package that knows about HTTP.
package gerritrest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// xssiPrefix starts every JSON reply, so a browser can't run it as a script.
const xssiPrefix = ")]}'"

// maxBody caps how much of a reply is read.
const maxBody = 16 << 20

// Client implements gerrit.REST.
type Client struct {
	// URL is the server's web address, e.g. https://review.example.com/ or, behind a path,
	// https://example.com/r/.
	URL   string
	User  string
	Token string
	// HTTP sends the requests; nil means a client with a 30 second timeout.
	HTTP *http.Client
}

// Get implements gerrit.REST.
func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	base, err := url.Parse(c.URL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return nil, fmt.Errorf("http_url %q is not a web address like https://review.example.com/", c.URL)
	}
	endpoint := strings.TrimSuffix(base.String(), "/") + "/a/" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", path, err)
	}
	req.SetBasicAuth(c.User, c.Token)
	req.Header.Set("Accept", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The URL holds no credentials, so the error can be shown as it is.
		return nil, fmt.Errorf("GET %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, errors.New("the server refused the HTTP access token for " + c.User +
			": check http_user and http_token (gerrit config show)")
	case resp.StatusCode != http.StatusOK:
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200] + "…"
		}
		return nil, fmt.Errorf("GET %s: %s: %s", path, resp.Status, msg)
	}
	body, ok := bytes.CutPrefix(body, []byte(xssiPrefix))
	if !ok {
		return nil, fmt.Errorf("GET %s: the reply isn't Gerrit's JSON: is http_url right?", path)
	}
	return body, nil
}
