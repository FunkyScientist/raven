package admin

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
)

// hide internal error details from API responses; log them instead.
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
		return orig(status, msg, errs...)
	}
}
