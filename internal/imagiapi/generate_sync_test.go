package imagiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// 2026-12 上游图片请求：透明背景为布尔值，多图批次共享 submissionId 并带
// requestIndex/requestCount，且每张 n=1。
func TestGenerateImageTransparentAndBatchFields(t *testing.T) {
	var got map[string]any
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer done()

	_, err := c.GenerateImage(context.Background(), ImageOptions{
		Prompt:                "a cat",
		Model:                 "nano-banana-2",
		ResolutionTier:        "4k",
		Size:                  "4k",
		Quality:               "high",
		TransparentBackground: true,
		SubmissionID:          "sub-1",
		BatchID:               "batch-1",
		RequestIndex:          2,
		RequestCount:          3,
	})
	if err != nil {
		t.Fatalf("GenerateImage: %v", err)
	}
	if got["transparentBackground"] != true {
		t.Fatalf("transparentBackground missing: %+v", got)
	}
	if got["submissionId"] != "sub-1" || got["batchId"] != "batch-1" {
		t.Fatalf("batch ids missing: %+v", got)
	}
	if got["requestIndex"] != float64(2) || got["requestCount"] != float64(3) {
		t.Fatalf("request index/count missing: %+v", got)
	}
	if got["resolutionTier"] != "4k" || got["quality"] != "high" || got["size"] != "4k" {
		t.Fatalf("tier/size/quality not aligned: %+v", got)
	}
}

// 视频请求默认 responseFormat=url；参考视频元数据使用上游的
// index/extension/declaredMimeType/inputBytes 结构。
func TestGenerateVideoResponseFormatAndReferenceMetadata(t *testing.T) {
	var form map[string][]string
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		form = r.MultipartForm.Value
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer done()

	_, err := c.GenerateVideo(context.Background(), VideoOptions{
		Prompt: "a dog", Model: "fastvidgen", Duration: "5s",
		References: []Reference{{
			Kind: "video", Filename: "clip.MP4", MIME: "video/mp4",
			Data: []byte("fake"), SizeBytes: 4,
		}},
	})
	if err != nil {
		t.Fatalf("GenerateVideo: %v", err)
	}
	if len(form["responseFormat"]) == 0 || form["responseFormat"][0] != "url" {
		t.Fatalf("responseFormat=url missing: %+v", form["responseFormat"])
	}
	raw := form["referenceVideoMetadata"]
	if len(raw) == 0 {
		t.Fatalf("referenceVideoMetadata missing: %+v", form)
	}
	var meta []map[string]any
	if err := json.Unmarshal([]byte(raw[0]), &meta); err != nil {
		t.Fatalf("metadata json: %v (%s)", err, raw[0])
	}
	if len(meta) != 1 {
		t.Fatalf("expected one metadata entry: %s", raw[0])
	}
	if meta[0]["index"] != float64(1) || meta[0]["extension"] != "mp4" ||
		meta[0]["declaredMimeType"] != "video/mp4" || meta[0]["inputBytes"] != float64(4) {
		t.Fatalf("unexpected video metadata: %+v", meta[0])
	}
}
