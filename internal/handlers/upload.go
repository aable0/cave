package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"cave/internal/db"
	"cave/internal/storage"
)

const (
	maxCoverBytes = 10 << 20  // SPEC: cover images up to 10MB
	maxFieldBytes = 256 << 10 // per text field in a multipart form
	formOverhead  = 1 << 20   // text fields + multipart framing

	maxTitleLen = 200
	maxKeyLen   = 32
	maxLabelLen = 500
	maxTextLen  = 100_000 // lyrics, general notes
	maxTagLen   = 50
	maxTags     = 30
	maxPeaks    = 4096
	maxNoteLen  = 2000
)

// uploadedFile is a file part that has been streamed to a temp file.
type uploadedFile struct {
	tmp         *storage.TempFile
	name        string // client's filename: used for its extension and kept as original_name
	contentType string // client's declared Content-Type
}

// upload is a parsed multipart form.
type upload struct {
	store  *storage.Store
	fields map[string]string
	audio  *uploadedFile
	cover  *uploadedFile
}

// cleanup removes temp files that were not committed. Committed files have
// been renamed away, so removing their old temp path is a no-op.
func (u *upload) cleanup() {
	for _, f := range []*uploadedFile{u.audio, u.cover} {
		if f != nil {
			u.store.RemoveTemp(f.tmp)
		}
	}
}

// parseUpload streams a multipart body: file parts go straight to temp files
// under DATA_DIR and text parts into a map. The whole body is capped with
// http.MaxBytesReader and each file part with its own limit. Field presence
// is validated by the caller once every part has been read, since parts can
// arrive in any order. The caller must call cleanup on the result.
func (s *Server) parseUpload(w http.ResponseWriter, r *http.Request, wantAudio, wantCover bool) (*upload, *apiError) {
	limit := int64(formOverhead)
	if wantAudio {
		limit += s.Cfg.MaxUploadBytes()
	}
	if wantCover {
		limit += maxCoverBytes
	}
	tooLarge := &apiError{http.StatusRequestEntityTooLarge, "request body too large"}
	if r.ContentLength > limit {
		return nil, tooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)

	mr, err := r.MultipartReader()
	if err != nil {
		return nil, badRequest("expected a multipart/form-data body")
	}

	u := &upload{store: s.Store, fields: map[string]string{}}
	readErr := func(err error) *apiError {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return tooLarge
		}
		return badRequest("malformed multipart body")
	}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			u.cleanup()
			return nil, readErr(err)
		}
		name := part.FormName()

		// A file input left empty arrives as a part with an empty filename;
		// that falls through to the text branch and is ignored by callers.
		if part.FileName() != "" {
			var (
				slot      **uploadedFile
				partLimit int64
				sizeMsg   string
			)
			switch {
			case name == "audio" && wantAudio:
				slot, partLimit = &u.audio, s.Cfg.MaxUploadBytes()
				sizeMsg = fmt.Sprintf("audio file exceeds the %d MB limit", s.Cfg.MaxUploadMB)
			case name == "cover" && wantCover:
				slot, partLimit = &u.cover, maxCoverBytes
				sizeMsg = "cover image exceeds the 10 MB limit"
			default:
				u.cleanup()
				return nil, badRequest(fmt.Sprintf("unexpected file field %q", name))
			}
			if *slot != nil {
				u.cleanup()
				return nil, badRequest(fmt.Sprintf("field %q was sent more than once", name))
			}
			tmp, err := s.Store.SaveTemp(part, partLimit)
			if err != nil {
				u.cleanup()
				if errors.Is(err, storage.ErrTooLarge) {
					return nil, &apiError{http.StatusRequestEntityTooLarge, sizeMsg}
				}
				var mbe *http.MaxBytesError
				if errors.As(err, &mbe) {
					return nil, tooLarge
				}
				// Either the client aborted or the disk failed; log the detail.
				s.Log.Error("saving upload failed", "field", name, "err", err)
				return nil, badRequest("upload could not be read")
			}
			*slot = &uploadedFile{tmp: tmp, name: part.FileName(), contentType: part.Header.Get("Content-Type")}
			continue
		}

		value, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
		if err != nil {
			u.cleanup()
			return nil, readErr(err)
		}
		if len(value) > maxFieldBytes {
			u.cleanup()
			return nil, &apiError{http.StatusRequestEntityTooLarge, fmt.Sprintf("field %q is too large", name)}
		}
		if !utf8.Valid(value) {
			u.cleanup()
			return nil, badRequest(fmt.Sprintf("field %q is not valid UTF-8", name))
		}
		u.fields[name] = string(value)
	}
	return u, nil
}

// detectAudio validates the audio part's type; nil file means it is missing.
func detectAudio(f *uploadedFile) (storage.FileType, *apiError) {
	if f == nil {
		return storage.FileType{}, badRequest("audio file is required")
	}
	if f.tmp.Size == 0 {
		return storage.FileType{}, badRequest("audio file is empty")
	}
	ft, err := storage.DetectAudio(f.name, f.contentType, f.tmp.Head)
	if err != nil {
		return storage.FileType{}, &apiError{http.StatusUnsupportedMediaType, err.Error()}
	}
	return ft, nil
}

func detectCover(f *uploadedFile) (storage.FileType, *apiError) {
	if f == nil {
		return storage.FileType{}, badRequest("cover image is required")
	}
	if f.tmp.Size == 0 {
		return storage.FileType{}, badRequest("cover image is empty")
	}
	ft, err := storage.DetectCover(f.name, f.contentType, f.tmp.Head)
	if err != nil {
		return storage.FileType{}, &apiError{http.StatusUnsupportedMediaType, err.Error()}
	}
	return ft, nil
}

// ---- field validation shared by multipart and JSON handlers ----

func validTitle(title string) (string, *apiError) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", badRequest("title is required")
	}
	if utf8.RuneCountInString(title) > maxTitleLen {
		return "", badRequest(fmt.Sprintf("title must be at most %d characters", maxTitleLen))
	}
	return title, nil
}

func validBPM(n int64) *apiError {
	if n < 1 || n > 999 {
		return badRequest("bpm must be a whole number between 1 and 999")
	}
	return nil
}

// validKey trims a musical key; an empty key means "not set".
func validKey(key string) (*string, *apiError) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(key) > maxKeyLen {
		return nil, badRequest(fmt.Sprintf("musical_key must be at most %d characters", maxKeyLen))
	}
	return &key, nil
}

func validLabel(label string) (string, *apiError) {
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > maxLabelLen {
		return "", badRequest(fmt.Sprintf("label must be at most %d characters", maxLabelLen))
	}
	return label, nil
}

func validText(field, text string) *apiError {
	if utf8.RuneCountInString(text) > maxTextLen {
		return badRequest(fmt.Sprintf("%s must be at most %d characters", field, maxTextLen))
	}
	return nil
}

func validTags(tags []string) ([]string, *apiError) {
	tags = db.NormalizeTags(tags)
	if len(tags) > maxTags {
		return nil, badRequest(fmt.Sprintf("at most %d tags are allowed", maxTags))
	}
	for _, t := range tags {
		if utf8.RuneCountInString(t) > maxTagLen {
			return nil, badRequest(fmt.Sprintf("tags must be at most %d characters", maxTagLen))
		}
		if strings.ContainsAny(t, ",\n\r\t") {
			return nil, badRequest("tags cannot contain commas or line breaks")
		}
	}
	return tags, nil
}

// parseTagsField accepts a JSON array of strings or a comma-separated list.
func parseTagsField(raw string) ([]string, *apiError) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var tags []string
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &tags); err != nil {
			return nil, badRequest("tags must be a comma-separated list or a JSON array of strings")
		}
	} else {
		tags = strings.Split(raw, ",")
	}
	return validTags(tags)
}

func parseBPMField(raw string) (*int64, *apiError) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, badRequest("bpm must be a whole number between 1 and 999")
	}
	if e := validBPM(n); e != nil {
		return nil, e
	}
	return &n, nil
}

func parseDurationField(raw string) (*float64, *apiError) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return nil, badRequest("duration_sec must be a non-negative number")
	}
	return &f, nil
}

// parsePeaksField validates peaks_json (a JSON array of numbers in 0..1)
// and returns it re-encoded compactly. Empty, "null" and [] mean no peaks.
func parsePeaksField(raw string) (*string, *apiError) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	invalid := badRequest("peaks_json must be a JSON array of numbers between 0 and 1")
	var peaks []float64
	if err := json.Unmarshal([]byte(raw), &peaks); err != nil {
		return nil, invalid
	}
	if len(peaks) == 0 {
		return nil, nil
	}
	if len(peaks) > maxPeaks {
		return nil, badRequest(fmt.Sprintf("peaks_json may hold at most %d values", maxPeaks))
	}
	for _, p := range peaks {
		if p < 0 || p > 1 {
			return nil, invalid
		}
	}
	out, err := json.Marshal(peaks)
	if err != nil {
		return nil, invalid
	}
	text := string(out)
	return &text, nil
}
