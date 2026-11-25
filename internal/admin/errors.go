package admin

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
)

// hide internal error details from API responses (log them instead), and never echo input values.
func init() {
	huma.DefaultArrayNullable = false
	orig := huma.NewError
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		if status >= 500 {
			for _, e := range errs {
				slog.Error("admin api error", "status", status, "err", e)
			}
			return orig(status, "Something went wrong on our side. Check the server logs.")
		}
		// Don't echo submitted values back: they can be passwords or secrets.
		for _, e := range errs {
			if d, ok := e.(*huma.ErrorDetail); ok {
				d.Value = nil
			}
		}
		return orig(status, msg, errs...)
	}
}
