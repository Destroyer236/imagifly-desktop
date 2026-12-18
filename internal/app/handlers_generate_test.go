package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadImageOptionsBatchAndTransparent(t *testing.T) {
	body := `{
		"prompt":"cat","model":"nano-banana-2","resolutionTier":"2k","quality":"high",
		"transparentBackground":true,
		"submissionId":"sub-9","batchId":"batch-9","requestIndex":1,"requestCount":2
	}`
	req := httptest.NewRequest(http.MethodPost, "/local/images/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	o, err := readImageOptions(req)
	if err != nil {
		t.Fatalf("readImageOptions: %v", err)
	}
	if !o.TransparentBackground {
		t.Fatalf("transparentBackground not parsed: %+v", o)
	}
	if o.SubmissionID != "sub-9" || o.BatchID != "batch-9" || o.RequestIndex != 1 || o.RequestCount != 2 {
		t.Fatalf("batch fields not parsed: %+v", o)
	}
	if o.Quality != "high" || o.ResolutionTier != "2k" {
		t.Fatalf("quality/tier not parsed: %+v", o)
	}
}

func TestReadVideoOptionsResponseFormat(t *testing.T) {
	body := `{"prompt":"dog","model":"fastvidgen","responseFormat":"url","variant":"2.5"}`
	req := httptest.NewRequest(http.MethodPost, "/local/videos/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	o, err := readVideoOptions(req)
	if err != nil {
		t.Fatalf("readVideoOptions: %v", err)
	}
	if o.ResponseFormat != "url" || o.Variant != "2.5" {
		t.Fatalf("unexpected options: %+v", o)
	}
}
