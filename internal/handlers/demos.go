package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cave/internal/db"
)

// ---- JSON shapes (documented in SPEC.md section 6) ----

type versionSummaryJSON struct {
	ID            string    `json:"id"`
	DemoID        string    `json:"demo_id"`
	VersionNumber int       `json:"version_number"`
	Label         string    `json:"label"`
	OriginalName  string    `json:"original_name"`
	MimeType      string    `json:"mime_type"`
	SizeBytes     int64     `json:"size_bytes"`
	DurationSec   *float64  `json:"duration_sec"`
	CreatedAt     time.Time `json:"created_at"`
}

type versionJSON struct {
	versionSummaryJSON
	Peaks     json.RawMessage `json:"peaks"` // array of floats, or null
	NoteCount int             `json:"note_count"`
}

type demoSummaryJSON struct {
	ID             string              `json:"id"`
	Title          string              `json:"title"`
	BPM            *int64              `json:"bpm"`
	MusicalKey     *string             `json:"musical_key"`
	Tags           []string            `json:"tags"`
	CoverURL       *string             `json:"cover_url"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
	AudioUpdatedAt time.Time           `json:"audio_updated_at"`
	VersionCount   int                 `json:"version_count"`
	LatestVersion  *versionSummaryJSON `json:"latest_version"`
}

type demoDetailJSON struct {
	demoSummaryJSON
	Lyrics   string        `json:"lyrics"`
	Notes    string        `json:"notes"`
	Versions []versionJSON `json:"versions"`
}

func toVersionSummary(v db.Version) versionSummaryJSON {
	return versionSummaryJSON{
		ID: v.ID, DemoID: v.DemoID, VersionNumber: v.VersionNumber, Label: v.Label,
		OriginalName: v.OriginalName, MimeType: v.MimeType, SizeBytes: v.SizeBytes,
		DurationSec: v.DurationSec, CreatedAt: v.CreatedAt,
	}
}

func toVersion(v db.Version) versionJSON {
	out := versionJSON{versionSummaryJSON: toVersionSummary(v), NoteCount: v.NoteCount}
	if v.PeaksJSON != nil {
		out.Peaks = json.RawMessage(*v.PeaksJSON)
	}
	return out
}

func toDemoSummary(d db.Demo, tags []string, versionCount int, latest *db.Version) demoSummaryJSON {
	out := demoSummaryJSON{
		ID: d.ID, Title: d.Title, BPM: d.BPM, MusicalKey: d.MusicalKey, Tags: tags,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, AudioUpdatedAt: d.AudioUpdatedAt,
		VersionCount: versionCount,
	}
	if d.CoverFilename != nil {
		// The v stamp changes whenever the demo does, so the image itself
		// can be cached as immutable.
		url := fmt.Sprintf("/api/demos/%s/cover?v=%d", d.ID, d.UpdatedAt.UnixMilli())
		out.CoverURL = &url
	}
	if latest != nil {
		summary := toVersionSummary(*latest)
		out.LatestVersion = &summary
	}
	return out
}

// demoDetail loads a demo with tags and versions (newest first).
func (s *Server) demoDetail(ctx context.Context, id string) (demoDetailJSON, error) {
	demo, err := s.DB.GetDemo(ctx, id)
	if err != nil {
		return demoDetailJSON{}, err
	}
	tags, err := s.DB.DemoTags(ctx, id)
	if err != nil {
		return demoDetailJSON{}, err
	}
	versions, err := s.DB.ListVersions(ctx, id)
	if err != nil {
		return demoDetailJSON{}, err
	}
	var latest *db.Version
	if len(versions) > 0 {
		latest = &versions[0]
	}
	out := demoDetailJSON{
		demoSummaryJSON: toDemoSummary(demo, tags, len(versions), latest),
		Lyrics:          demo.Lyrics,
		Notes:           demo.Notes,
		Versions:        make([]versionJSON, 0, len(versions)),
	}
	for _, v := range versions {
		out.Versions = append(out.Versions, toVersion(v))
	}
	return out, nil
}

func (s *Server) respondDemo(w http.ResponseWriter, r *http.Request, status int, id string) {
	detail, err := s.demoDetail(r.Context(), id)
	if err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	writeJSON(w, status, detail)
}

// ---- handlers ----

func (s *Server) listDemos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	params := db.ListParams{Query: q.Get("q"), Sort: "audio_updated_at"}

	if sort := q.Get("sort"); sort != "" {
		if !db.ValidSort(sort) {
			writeError(w, http.StatusBadRequest, "sort must be audio_updated_at or created_at")
			return
		}
		params.Sort = sort
	}
	switch q.Get("order") {
	case "", "desc":
	case "asc":
		params.Asc = true
	default:
		writeError(w, http.StatusBadRequest, "order must be desc or asc")
		return
	}
	for _, raw := range q["tag"] {
		params.Tags = append(params.Tags, strings.Split(raw, ",")...)
	}

	items, err := s.DB.ListDemos(r.Context(), params)
	if err != nil {
		s.fail(w, r, "demos", err)
		return
	}
	out := make([]demoSummaryJSON, 0, len(items))
	for _, it := range items {
		out = append(out, toDemoSummary(it.Demo, it.Tags, it.VersionCount, it.Latest))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getDemo(w http.ResponseWriter, r *http.Request) {
	s.respondDemo(w, r, http.StatusOK, r.PathValue("id"))
}

func (s *Server) createDemo(w http.ResponseWriter, r *http.Request) {
	u, e := s.parseUpload(w, r, true, true)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	defer u.cleanup()

	// Validate everything before touching permanent storage.
	title, e := validTitle(u.fields["title"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	audioType, e := detectAudio(u.audio)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	var coverExt string
	if u.cover != nil {
		coverType, e := detectCover(u.cover)
		if e != nil {
			writeAPIError(w, e)
			return
		}
		coverExt = coverType.Ext
	}
	label, e := validLabel(u.fields["version_label"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	bpm, e := parseBPMField(u.fields["bpm"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	key, e := validKey(u.fields["musical_key"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	lyrics, notes := u.fields["lyrics"], u.fields["notes"]
	if e := validText("lyrics", lyrics); e != nil {
		writeAPIError(w, e)
		return
	}
	if e := validText("notes", notes); e != nil {
		writeAPIError(w, e)
		return
	}
	tags, e := parseTagsField(u.fields["tags"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	duration, e := parseDurationField(u.fields["duration_sec"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	peaks, e := parsePeaksField(u.fields["peaks_json"])
	if e != nil {
		writeAPIError(w, e)
		return
	}

	now := s.Now()
	demoID, versionID := db.NewID(), db.NewID()
	audioName := versionID + audioType.Ext

	// Files first, then the DB; undo the files if a later step fails.
	if err := s.Store.CommitAudio(u.audio.tmp, demoID, audioName); err != nil {
		s.Store.RemoveDemoDir(demoID)
		s.fail(w, r, "demo", err)
		return
	}
	var coverName *string
	if u.cover != nil {
		name := demoID + coverExt
		if err := s.Store.CommitCover(u.cover.tmp, name); err != nil {
			s.Store.RemoveDemoDir(demoID)
			s.fail(w, r, "demo", err)
			return
		}
		coverName = &name
	}

	demo := db.Demo{
		ID: demoID, Title: title, BPM: bpm, MusicalKey: key, Lyrics: lyrics, Notes: notes,
		CoverFilename: coverName, CreatedAt: now, UpdatedAt: now, AudioUpdatedAt: now,
	}
	v1 := db.Version{
		ID: versionID, Label: label, Filename: audioName, OriginalName: originalName(u.audio.name),
		MimeType: audioType.MIME, SizeBytes: u.audio.tmp.Size, DurationSec: duration,
		PeaksJSON: peaks, CreatedAt: now,
	}
	if err := s.DB.CreateDemo(r.Context(), demo, v1, tags); err != nil {
		s.Store.RemoveDemoDir(demoID)
		if coverName != nil {
			s.Store.RemoveCover(*coverName)
		}
		s.fail(w, r, "demo", err)
		return
	}
	s.respondDemo(w, r, http.StatusCreated, demoID)
}

func (s *Server) patchDemo(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if e := decodeJSON(w, r, &body); e != nil {
		writeAPIError(w, e)
		return
	}
	patch, e := parseDemoPatch(body)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	id := r.PathValue("id")
	if err := s.DB.UpdateDemo(r.Context(), id, patch, s.Now()); err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	s.respondDemo(w, r, http.StatusOK, id)
}

// parseDemoPatch turns the PATCH body into a DemoPatch. Working from raw
// fields keeps "absent" (leave alone) distinct from null (clear).
func parseDemoPatch(body map[string]json.RawMessage) (db.DemoPatch, *apiError) {
	var p db.DemoPatch
	if len(body) == 0 {
		return p, badRequest("no fields to update")
	}
	str := func(field string, raw json.RawMessage) (string, *apiError) {
		var v *string
		if err := json.Unmarshal(raw, &v); err != nil || v == nil {
			return "", badRequest(field + " must be a string")
		}
		return *v, nil
	}
	isNull := func(raw json.RawMessage) bool { return strings.TrimSpace(string(raw)) == "null" }

	for field, raw := range body {
		switch field {
		case "title":
			v, e := str(field, raw)
			if e != nil {
				return p, e
			}
			title, e := validTitle(v)
			if e != nil {
				return p, e
			}
			p.Title = &title
		case "bpm":
			p.SetBPM = true
			if isNull(raw) {
				continue
			}
			var n int64
			if err := json.Unmarshal(raw, &n); err != nil {
				return p, badRequest("bpm must be a whole number between 1 and 999, or null")
			}
			if e := validBPM(n); e != nil {
				return p, e
			}
			p.BPM = &n
		case "musical_key":
			p.SetMusicalKey = true
			if isNull(raw) {
				continue
			}
			v, e := str(field, raw)
			if e != nil {
				return p, badRequest("musical_key must be a string or null")
			}
			key, e := validKey(v)
			if e != nil {
				return p, e
			}
			p.MusicalKey = key
		case "lyrics", "notes":
			v, e := str(field, raw)
			if e != nil {
				return p, e
			}
			if e := validText(field, v); e != nil {
				return p, e
			}
			if field == "lyrics" {
				p.Lyrics = &v
			} else {
				p.Notes = &v
			}
		case "tags":
			var list []string
			if err := json.Unmarshal(raw, &list); err != nil || list == nil {
				return p, badRequest("tags must be an array of strings")
			}
			tags, e := validTags(list)
			if e != nil {
				return p, e
			}
			p.Tags = &tags
		default:
			return p, badRequest(fmt.Sprintf("unknown field %q", field))
		}
	}
	return p, nil
}

func (s *Server) deleteDemo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cover, err := s.DB.DeleteDemo(r.Context(), id)
	if err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	// The rows are gone; file removal failures are logged, not returned.
	if err := s.Store.RemoveDemoDir(id); err != nil {
		s.Log.Error("removing demo audio failed", "demo", id, "err", err)
	}
	if cover != nil {
		if err := s.Store.RemoveCover(*cover); err != nil {
			s.Log.Error("removing demo cover failed", "demo", id, "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.DB.ListTags(r.Context())
	if err != nil {
		s.fail(w, r, "tags", err)
		return
	}
	type tagJSON struct {
		Name      string `json:"name"`
		DemoCount int    `json:"demo_count"`
	}
	out := make([]tagJSON, 0, len(tags))
	for _, t := range tags {
		out = append(out, tagJSON{Name: t.Name, DemoCount: t.DemoCount})
	}
	writeJSON(w, http.StatusOK, out)
}
