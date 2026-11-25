package docs

import (
	"strings"
	"testing"
)

func TestThemed(t *testing.T) {
	page := []byte("<link href=\"x " + defaultIcon + "\"><style>:root{" + defaultVars + "}</style>")

	if got := themed(page, ""); string(got) != string(page) {
		t.Fatal("empty accent should leave the page alone")
	}
	if got := themed(page, "#C4F04D"); string(got) != string(page) {
		t.Fatal("the default accent should leave the page alone")
	}

	dark := string(themed(page, "#1d4ed8"))
	if !strings.Contains(dark, "--accent: #1d4ed8; --accent-fg: #ffffff;") || !strings.Contains(dark, "fill='%231d4ed8'") {
		t.Fatalf("dark accent not applied: %s", dark)
	}
	light := string(themed(page, "#fbbf24"))
	if strings.Contains(light, "--accent-fg: #ffffff") || !strings.Contains(light, "rgba(251,191,36,.1)") {
		t.Fatalf("light accent should get dark text: %s", light)
	}
	if got := themed(page, "#zzzzzz"); string(got) != string(page) {
		t.Fatal("invalid accent should leave the page alone")
	}
}
