package imagiapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// Reference is one uploaded reference asset.
type Reference struct {
	Kind      string // image | video | audio | firstFrame | lastFrame
	Filename  string
	MIME      string
	Data      []byte
	Width     int
	Height    int
	SizeBytes int64
}

// ImageOptions maps 1:1 to POST /api/images/generate (spec §5.1).
type ImageOptions struct {
	Prompt                string
	NegativePrompt        string
	Model                 string
	N                     int
	Size                  string
	ResolutionTier        string
	Steps                 string
	Quality               string
	Ratio                 string
	OutputFormat          string
	ResponseFormat        string
	CommunityVisibility   string
	TransparentBackground bool

	// Extra carries parameters the upstream model catalog declares but this
	// build has no typed field for (for example a newly added cameraMotion).
	// It is validated by CleanExtra and merged into the request body/form.
	Extra map[string]string

	SubmissionID string
	BatchID      string
	RequestIndex int
	RequestCount int

	References []Reference
}

// VideoOptions maps 1:1 to POST /api/videos/generate (spec §5.2).
type VideoOptions struct {
	Prompt         string
	NegativePrompt string
	Model          string
	Variant        string
	WorkflowFormat string
	Duration       string
	FPS            int
	Size           string
	Ratio          string
	Quality        string
	Seed           int64
	ResponseFormat string

	// Extra carries model-catalog parameters this build has no typed field for.
	Extra map[string]string

	SubmissionID string
	BatchID      string
	RequestIndex int
	RequestCount int

	References []Reference
}

// GenerateImage submits one image request. The Idempotency-Key is derived from
// submissionId:requestIndex exactly as the site requires.
func (c *Client) GenerateImage(ctx context.Context, o ImageOptions) (json.RawMessage, error) {
	if strings.TrimSpace(o.Prompt) == "" {
		return nil, &Error{Status: http.StatusBadRequest, Code: "EMPTY_PROMPT", Message: "提示词不能为空"}
	}
	normalizeBatch(&o.SubmissionID, &o.BatchID, &o.RequestIndex, &o.RequestCount)
	if o.N <= 0 {
		o.N = 1
	}
	idem := fmt.Sprintf("%s:%d", o.SubmissionID, o.RequestIndex)

	fields := map[string]any{
		"prompt":       o.Prompt,
		"model":        o.Model,
		"n":            o.N,
		"requestIndex": o.RequestIndex,
		"requestCount": o.RequestCount,
		"submissionId": o.SubmissionID,
	}
	// Optional fields are only sent when they have a value: the upstream
	// validators treat an empty string differently from an absent field.
	for key, value := range map[string]string{
		"negativePrompt":      o.NegativePrompt,
		"size":                o.Size,
		"resolutionTier":      o.ResolutionTier,
		"steps":               o.Steps,
		"quality":             o.Quality,
		"ratio":               o.Ratio,
		"outputFormat":        o.OutputFormat,
		"responseFormat":      o.ResponseFormat,
		"communityVisibility": o.CommunityVisibility,
		"batchId":             o.BatchID,
	} {
		if strings.TrimSpace(value) != "" {
			fields[key] = value
		}
	}
	if o.TransparentBackground {
		fields["transparentBackground"] = true
	}
	mergeExtra(fields, o.Extra)

	images := filterRefs(o.References, "image")
	if len(images) == 0 {
		return c.Call(ctx, Request{Method: http.MethodPost, Path: "/api/images/generate", Body: fields, Auth: true, Idempotency: idem})
	}

	form := NewForm()
	for k, v := range fields {
		switch value := v.(type) {
		case string:
			form.Set(k, value)
		case int:
			form.Set(k, fmt.Sprintf("%d", value))
		case bool:
			form.Set(k, strconv.FormatBool(value))
		}
	}
	meta := make([]map[string]any, 0, len(images))
	for _, ref := range images {
		form.Files = append(form.Files, FileField{Field: "referenceImages", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
		meta = append(meta, map[string]any{
			"name": ref.Filename, "mimeType": ref.MIME, "width": ref.Width, "height": ref.Height,
		})
	}
	if b, err := json.Marshal(meta); err == nil {
		form.Set("referenceImageMetadata", string(b))
	}
	return c.Call(ctx, Request{Method: http.MethodPost, Path: "/api/images/generate", Form: form, Auth: true, Idempotency: idem, Timeout: 180 * time.Second})
}

// GenerateVideo submits one video request.
func (c *Client) GenerateVideo(ctx context.Context, o VideoOptions) (json.RawMessage, error) {
	if strings.TrimSpace(o.Prompt) == "" {
		return nil, &Error{Status: http.StatusBadRequest, Code: "EMPTY_PROMPT", Message: "提示词不能为空"}
	}
	normalizeBatch(&o.SubmissionID, &o.BatchID, &o.RequestIndex, &o.RequestCount)
	if strings.TrimSpace(o.ResponseFormat) == "" {
		o.ResponseFormat = "url"
	}
	idem := fmt.Sprintf("%s:%d", o.SubmissionID, o.RequestIndex)

	fields := map[string]any{
		"prompt":       o.Prompt,
		"model":        o.Model,
		"requestIndex": o.RequestIndex,
		"requestCount": o.RequestCount,
		"submissionId": o.SubmissionID,
	}
	// Optional fields are only sent when they have a value. Models differ in
	// which parameters they accept (for example 奶龙-sana has no workflow at
	// all), so an absent field is safer than an empty one.
	for key, value := range map[string]string{
		"negativePrompt": o.NegativePrompt,
		"variant":        o.Variant,
		"workflowFormat": o.WorkflowFormat,
		"duration":       o.Duration,
		"size":           o.Size,
		"ratio":          o.Ratio,
		"quality":        o.Quality,
		"responseFormat": o.ResponseFormat,
		"batchId":        o.BatchID,
	} {
		if strings.TrimSpace(value) != "" {
			fields[key] = value
		}
	}
	if o.FPS != 0 {
		fields["fps"] = o.FPS
	}
	if o.Seed != 0 {
		fields["seed"] = o.Seed
	}
	mergeExtra(fields, o.Extra)

	refs := o.References
	if len(refs) == 0 {
		return c.Call(ctx, Request{Method: http.MethodPost, Path: "/api/videos/generate", Body: fields, Auth: true, Idempotency: idem})
	}

	form := NewForm()
	for k, v := range fields {
		switch value := v.(type) {
		case string:
			form.Set(k, value)
		case int:
			form.Set(k, fmt.Sprintf("%d", value))
		case int64:
			form.Set(k, fmt.Sprintf("%d", value))
		}
	}
	imageMeta := make([]map[string]any, 0)
	videoMeta := make([]map[string]any, 0)
	videoIndex := 0
	for _, ref := range refs {
		switch ref.Kind {
		case "image":
			form.Files = append(form.Files, FileField{Field: "referenceImages", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
			imageMeta = append(imageMeta, map[string]any{"name": ref.Filename, "mimeType": ref.MIME, "width": ref.Width, "height": ref.Height})
		case "video":
			videoIndex++
			form.Files = append(form.Files, FileField{Field: "referenceVideos", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
			meta := map[string]any{
				"index":            videoIndex,
				"extension":        mediaExtension(ref.Filename),
				"declaredMimeType": strings.ToLower(ref.MIME),
				"inputBytes":       ref.SizeBytes,
			}
			if ref.SizeBytes == 0 {
				meta["inputBytes"] = len(ref.Data)
			}
			if ref.Width > 0 && ref.Height > 0 {
				meta["width"] = ref.Width
				meta["height"] = ref.Height
			}
			videoMeta = append(videoMeta, meta)
		case "audio":
			form.Files = append(form.Files, FileField{Field: "referenceAudios", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
		case "firstFrame":
			form.Files = append(form.Files, FileField{Field: "firstFrame", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
		case "lastFrame":
			form.Files = append(form.Files, FileField{Field: "lastFrame", Filename: ref.Filename, ContentType: ref.MIME, Data: ref.Data})
		}
	}
	if len(imageMeta) > 0 {
		if b, err := json.Marshal(imageMeta); err == nil {
			form.Set("referenceImageMetadata", string(b))
		}
	}
	if len(videoMeta) > 0 {
		if b, err := json.Marshal(videoMeta); err == nil {
			form.Set("referenceVideoMetadata", string(b))
		}
	}
	return c.Call(ctx, Request{Method: http.MethodPost, Path: "/api/videos/generate", Form: form, Auth: true, Idempotency: idem})
}

func normalizeBatch(submission, batch *string, index, count *int) {
	if *submission == "" {
		*submission = UUID()
	}
	if *batch == "" {
		*batch = UUID()
	}
	if *index <= 0 {
		*index = 1
	}
	if *count <= 0 {
		*count = *index
	}
}

func filterRefs(refs []Reference, kind string) []Reference {
	out := make([]Reference, 0, len(refs))
	for _, ref := range refs {
		if ref.Kind == kind || (kind == "image" && ref.Kind == "") {
			out = append(out, ref)
		}
	}
	return out
}

// DecodeImageSize reads pixel dimensions for reference metadata. Unknown
// formats return 0,0 and are still uploaded.
func DecodeImageSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// mediaExtension mirrors the site's metadata normalization: lower-cased file
// extension with every non [a-z0-9] character removed.
func mediaExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	var b strings.Builder
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// --- extra (model-catalog driven) parameters --------------------------------

// reservedFormFields are handled by the typed option structs above. Extra keys
// may never shadow them, otherwise the web layer could override prompt/model.
var reservedFormFields = map[string]bool{
	"prompt": true, "negativeprompt": true, "model": true, "n": true, "variant": true,
	"workflowformat": true, "duration": true, "fps": true, "size": true, "ratio": true,
	"quality": true, "seed": true, "resolutiontier": true, "steps": true,
	"outputformat": true, "responseformat": true, "communityvisibility": true,
	"transparentbackground": true,
	"batchid":               true, "submissionid": true, "requestindex": true, "requestcount": true,
	"referenceimages": true, "referenceimagemetadata": true, "referencevideos": true,
	"referencevideometadata": true, "referencevideoranges": true, "referenceaudioranges": true,
	"referenceaudios": true, "firstframe": true, "lastframe": true,
	"ref_image": true, "ref_video": true, "ref_audio": true, "ref_first": true, "ref_last": true,
}

func extraKeyOK(key string) bool {
	if len(key) == 0 || len(key) > 40 {
		return false
	}
	for i, c := range key {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9', c == '_':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// CleanExtra keeps only scalar, well-shaped key/value pairs. The values come
// from the upstream model catalog, so they are short tokens rather than free
// text; anything longer is dropped instead of being forwarded.
func CleanExtra(raw map[string]string) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for key, value := range raw {
		if !extraKeyOK(key) || reservedFormFields[strings.ToLower(key)] {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeExtra(fields map[string]any, extra map[string]string) {
	for key, value := range CleanExtra(extra) {
		fields[key] = value
	}
}
