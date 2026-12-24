// Package gerritrest calls Gerrit's REST API over HTTPS, authenticated with the user's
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

	"github.com/mcshaman/gerrit-cli/internal/sshexec"
)

// xssiPrefix starts every JSON reply, so a browser can't run it as a script.
const xssiPrefix = ")]}'"

// maxBody caps how much of a reply is read.
const maxBody = 16 << 20

// How long a request may take. A write gets longer, as it can work on many changes and
// giving up on it leaves the user not knowing whether it was done.
const (
	getTimeout  = 30 * time.Second
	postTimeout = 5 * time.Minute
)

// Client implements gerrit.REST.
type Client struct {
	// URL is the server's web address, e.g. https://review.example.com/ or, behind a path,
	// https://example.com/r/.
	URL   string
	User  string
	Token string
	// HTTP sends the requests; nil means a client with a timeout (getTimeout, postTimeout).
	HTTP *http.Client
}

// Get implements gerrit.REST.
func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	return c.send(ctx, http.MethodGet, path, getTimeout)
}

// Post implements gerrit.REST.
func (c *Client) Post(ctx context.Context, path string) ([]byte, error) {
	return c.send(ctx, http.MethodPost, path, postTimeout)
}

// PostCommand implements gerrit.REST.
func (c *Client) PostCommand(path string) (string, error) {
	endpoint, err := c.endpoint(path)
	if err != nil {
		return "", err
	}
	return "curl --request POST --user " + sshexec.Quote(c.User) + " " + sshexec.Quote(endpoint), nil
}

// endpoint is the address of path under the authenticated API root.
func (c *Client) endpoint(path string) (string, error) {
	base, err := url.Parse(c.URL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return "", fmt.Errorf("http_url %q is not a web address like https://review.example.com/", c.URL)
	}
	return strings.TrimSuffix(base.String(), "/") + "/a/" + path, nil
}

func (c *Client) send(ctx context.Context, method, path string, timeout time.Duration) ([]byte, error) {
	endpoint, err := c.endpoint(path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.SetBasicAuth(c.User, c.Token)
	req.Header.Set("Accept", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The URL holds no credentials, so the error can be shown as it is.
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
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
		return nil, fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, msg)
	}
	body, ok := bytes.CutPrefix(body, []byte(xssiPrefix))
	if !ok {
		return nil, fmt.Errorf("%s %s: the reply isn't Gerrit's JSON: is http_url right?", method, path)
	}
	return body, nil
}
