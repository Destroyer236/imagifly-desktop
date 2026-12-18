package app

import (
	"context"
	"net/http"
	"strings"
)

func (s *Server) handleTurnstileStatus(ctx context.Context, _ *http.Request) (any, error) {
	status, err := s.API.TurnstileStatus(ctx)
	if err != nil {
		return nil, err
	}
	return status, nil
}

func (s *Server) handleTurnstileVerify(ctx context.Context, r *http.Request) (any, error) {
	var in struct {
		Token        string `json:"token"`
		SubmissionID string `json:"submissionId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return nil, err
	}
	in.Token = strings.TrimSpace(in.Token)
	in.SubmissionID = strings.TrimSpace(in.SubmissionID)
	if in.Token == "" {
		return nil, badRequest("缺少人机验证 token")
	}
	if in.SubmissionID == "" {
		return nil, badRequest("缺少提交标识")
	}
	raw, err := s.API.VerifyTurnstile(ctx, in.Token, in.SubmissionID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "upstream": raw}, nil
}
