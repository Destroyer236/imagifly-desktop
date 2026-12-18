package imagiapi

import (
	"context"
	"encoding/json"
	"net/http"
)

// TurnstileStatus is the free-generation anti-bot gate returned by
// GET /api/generations/turnstile.
type TurnstileStatus struct {
	Enabled              bool   `json:"enabled"`
	Required             bool   `json:"required"`
	DailyGenerationCount int    `json:"dailyGenerationCount,omitempty"`
	SiteKey              string `json:"siteKey,omitempty"`
}

// TurnstileStatus asks upstream whether the current session must solve a
// Cloudflare Turnstile challenge before submitting a generation.
func (c *Client) TurnstileStatus(ctx context.Context) (*TurnstileStatus, error) {
	raw, err := c.Call(ctx, Request{
		Method: http.MethodGet,
		Path:   "/api/generations/turnstile",
		Auth:   true,
	})
	if err != nil {
		return nil, err
	}
	var out TurnstileStatus
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// VerifyTurnstile submits the token minted in an imagifly.net-origin widget.
// Upstream binds the successful verification to submissionID; the following
// generate request must reuse that same id.
func (c *Client) VerifyTurnstile(ctx context.Context, token, submissionID string) (json.RawMessage, error) {
	return c.Call(ctx, Request{
		Method: http.MethodPost,
		Path:   "/api/generations/turnstile",
		Body: map[string]string{
			"token":        token,
			"submissionId": submissionID,
		},
		Auth: true,
	})
}
