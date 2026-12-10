package admin

import (
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/httpx"
)

// attachment serves a stored alert file. Safe types open inline unless
// ?download=1 is set; anything else is always sent as a download.
func (s *Server) attachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, 404, "not_found", "Attachment not found")
		return
	}
	at, err := s.q.GetAttachment(r.Context(), id)
	if err != nil {
		httpx.Error(w, 404, "not_found", "Attachment not found")
		return
	}
	if at.PurgedAt != nil || s.Svc == nil || s.Svc.Store == nil {
		httpx.Error(w, 410, "gone", "This attachment has been purged")
		return
	}
	f, err := os.Open(s.Svc.Store.Abs(at.StoragePath))
	if err != nil {
		httpx.Error(w, 410, "gone", "This attachment is no longer on disk")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		httpx.Error(w, 500, "internal", "Couldn't read attachment")
		return
	}

	ct, inline := inlineType(at.ContentType)
	disp := "attachment"
	if inline && r.URL.Query().Get("download") == "" {
		disp = "inline"
	}
	if v := mime.FormatMediaType(disp, map[string]string{"filename": at.Filename}); v != "" {
		disp = v
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", disp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	h.Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// inlineType returns the content type to send and whether the browser can
// show it safely. HTML, SVG and other active types are downloads only.
func inlineType(ct string) (string, bool) {
	base, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return "application/octet-stream", false
	}
	switch {
	case base == "image/svg+xml":
		return base, false
	case strings.HasPrefix(base, "image/"), strings.HasPrefix(base, "audio/"), strings.HasPrefix(base, "video/"), base == "application/pdf":
		return base, true
	case base == "application/json", base == "text/plain", base == "text/csv", base == "text/markdown":
		return "text/plain; charset=utf-8", true
	}
	return ct, false
}
