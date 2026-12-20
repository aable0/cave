package storage

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
)

// ErrUnsupportedType is returned when an upload is not an allowed file type.
var ErrUnsupportedType = errors.New("unsupported file type")

// FileType is the validated, canonical type of an upload.
type FileType struct {
	Ext  string // canonical extension with dot, e.g. ".mp3", ".jpg"
	MIME string // canonical content type, e.g. "audio/mpeg"
}

type allowedType struct {
	canonical FileType
	declared  []string // Content-Type values a client may legitimately send
	matches   func(head []byte) bool
}

var audioTypes = map[string]allowedType{
	".mp3": {
		canonical: FileType{".mp3", "audio/mpeg"},
		declared:  []string{"audio/mpeg", "audio/mp3", "audio/mpeg3", "audio/x-mpeg", "audio/x-mp3"},
		matches:   isMP3,
	},
	".wav": {
		canonical: FileType{".wav", "audio/wav"},
		declared:  []string{"audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave"},
		matches:   isWAV,
	},
}

var coverTypes = map[string]allowedType{
	".jpg": {
		canonical: FileType{".jpg", "image/jpeg"},
		declared:  []string{"image/jpeg", "image/jpg", "image/pjpeg"},
		matches:   sniffs("image/jpeg"),
	},
	".jpeg": {
		canonical: FileType{".jpg", "image/jpeg"}, // stored as .jpg
		declared:  []string{"image/jpeg", "image/jpg", "image/pjpeg"},
		matches:   sniffs("image/jpeg"),
	},
	".png": {
		canonical: FileType{".png", "image/png"},
		declared:  []string{"image/png"},
		matches:   sniffs("image/png"),
	},
	".webp": {
		canonical: FileType{".webp", "image/webp"},
		declared:  []string{"image/webp"},
		matches:   sniffs("image/webp"),
	},
}

// DetectAudio validates an audio upload by extension, declared Content-Type
// and leading bytes. originalName is used only to read the extension.
func DetectAudio(originalName, declaredContentType string, head []byte) (FileType, error) {
	return detect(audioTypes, "audio must be .mp3 or .wav", originalName, declaredContentType, head)
}

// DetectCover validates a cover image upload the same way.
func DetectCover(originalName, declaredContentType string, head []byte) (FileType, error) {
	return detect(coverTypes, "cover must be .jpg, .jpeg, .png or .webp", originalName, declaredContentType, head)
}

// CoverMIME returns the content type for a stored cover filename.
func CoverMIME(filename string) string {
	if t, ok := coverTypes[strings.ToLower(filepath.Ext(filename))]; ok {
		return t.canonical.MIME
	}
	return "application/octet-stream"
}

func detect(allowed map[string]allowedType, hint, originalName, declared string, head []byte) (FileType, error) {
	ext := strings.ToLower(filepath.Ext(originalName))
	t, ok := allowed[ext]
	if !ok {
		return FileType{}, fmt.Errorf("%w: %s", ErrUnsupportedType, hint)
	}
	if !declaredOK(declared, t.declared) {
		return FileType{}, fmt.Errorf("%w: Content-Type %q does not match a %s file", ErrUnsupportedType, declared, ext)
	}
	if !t.matches(head) {
		return FileType{}, fmt.Errorf("%w: file contents are not valid %s data", ErrUnsupportedType, ext)
	}
	return t.canonical, nil
}

// declaredOK accepts a missing or generic Content-Type (curl sends
// application/octet-stream for audio) and otherwise requires an allowed one.
func declaredOK(declared string, allowed []string) bool {
	if strings.TrimSpace(declared) == "" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(declared)
	if err != nil {
		return false
	}
	if mediaType == "application/octet-stream" {
		return true
	}
	for _, a := range allowed {
		if mediaType == a {
			return true
		}
	}
	return false
}

// isMP3 accepts an ID3v2 tag or an MPEG audio frame sync at the start.
// (net/http's sniffer only recognises the ID3 form.)
func isMP3(head []byte) bool {
	if bytes.HasPrefix(head, []byte("ID3")) {
		return true
	}
	if len(head) < 2 || head[0] != 0xFF || head[1]&0xE0 != 0xE0 {
		return false
	}
	layer := (head[1] >> 1) & 0x03
	return layer != 0 // 0 is reserved
}

// isWAV accepts a RIFF container whose form type is WAVE.
func isWAV(head []byte) bool {
	return len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WAVE"
}

func sniffs(want string) func([]byte) bool {
	return func(head []byte) bool { return http.DetectContentType(head) == want }
}
