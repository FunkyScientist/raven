package admin

import (
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

func TestErrorsDontEchoValues(t *testing.T) {
	err := huma.NewError(422, "validation failed", &huma.ErrorDetail{
		Message: "expected length >= 12", Location: "body.password", Value: "hunter2",
	})
	m := err.(*huma.ErrorModel)
	if len(m.Errors) != 1 || m.Errors[0].Value != nil {
		t.Fatalf("value echoed back: %+v", m.Errors)
	}
	if m.Errors[0].Location != "body.password" {
		t.Fatalf("location lost: %+v", m.Errors[0])
	}
}
