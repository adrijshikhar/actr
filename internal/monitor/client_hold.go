package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrHoldUnsupported means that the daemon is older than POST /hold.
var ErrHoldUnsupported = errors.New("daemon cannot hold jobs")

// SetHold stops the daemon from taking new jobs for d and returns its running jobs and waiting polls.
func (c *Client) SetHold(ctx context.Context, d time.Duration) (active, polling int, err error) {
	body, err := json.Marshal(holdRequest{Seconds: int(d / time.Second)})
	if err != nil {
		return 0, 0, fmt.Errorf("encode hold: %w", err)
	}
	var res holdResponse
	if err := c.hold(ctx, http.MethodPost, bytes.NewReader(body), &res); err != nil {
		return 0, 0, err
	}
	return res.Active, res.Polling, nil
}

// ReleaseHold lets the daemon take jobs again.
func (c *Client) ReleaseHold(ctx context.Context) error {
	return c.hold(ctx, http.MethodDelete, nil, nil)
}

func (c *Client) hold(ctx context.Context, method string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://unix/hold", body)
	if err != nil {
		return fmt.Errorf("create hold request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send hold request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrHoldUnsupported
	case resp.StatusCode >= http.StatusMultipleChoices:
		return fmt.Errorf("hold failed with status %d", resp.StatusCode)
	case out == nil:
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode hold answer: %w", err)
	}
	return nil
}
