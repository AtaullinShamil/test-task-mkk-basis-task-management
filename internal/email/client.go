package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	url     string
	client  *http.Client
	breaker *CircuitBreaker
}

func NewClient(url string) *Client {
	return &Client{
		url:     url,
		client:  &http.Client{Timeout: 2 * time.Second},
		breaker: NewCircuitBreaker(3, 30*time.Second),
	}
}

func (c *Client) SendInvite(ctx context.Context, address string, teamID int64) error {
	if c.url == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"email": address, "team_id": teamID})
	if err != nil {
		return err
	}
	return c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= http.StatusMultipleChoices {
			return fmt.Errorf("email service status %d", resp.StatusCode)
		}
		return nil
	})
}
