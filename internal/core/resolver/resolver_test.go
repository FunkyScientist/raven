package resolver

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/core"
)

func d(slug string, kind core.Kind, def bool, min core.Level) Destination {
	return Destination{ID: uuid.New(), Slug: slug, Kind: kind, IsDefault: def, MinLevel: min, Enabled: true}
}

func slugs(r Result) []string {
	var out []string
	for _, d := range r.Destinations {
		out = append(out, d.Slug)
	}
	slices.Sort(out)
	return out
}

func TestResolve(t *testing.T) {
	wa := d("wa", core.WhatsApp, true, core.Info)
	mail := d("mail", core.SMTP, true, core.Warning)
	disc := d("disc", core.Discord, false, core.Info)
	off := d("off", core.Discord, true, core.Info)
	off.Enabled = false
	dead := d("dead", core.Discord, true, core.Info)
	dead.ConnectionDisabled = true
	all := []Destination{wa, mail, disc, off, dead}

	critRule := Rule{Priority: 10, MatchLevels: []core.Level{core.Critical}, Enabled: true, Destinations: []uuid.UUID{wa.ID, mail.ID}}
	payRule := Rule{Priority: 20, MatchTags: []string{"payments"}, Enabled: true, Stop: true, Destinations: []uuid.UUID{disc.ID}}
	neverRule := Rule{Priority: 30, Enabled: true, Destinations: []uuid.UUID{wa.ID}}

	cases := []struct {
		name  string
		req   Request
		rules []Rule
		want  []string
		bad   []string
	}{
		{"defaults with level floor", Request{Level: core.Info}, nil, []string{"wa"}, nil},
		{"defaults warning", Request{Level: core.Warning}, nil, []string{"mail", "wa"}, nil},
		{"explicit ignores floor", Request{Level: core.Info, Destinations: []string{"mail"}}, nil, []string{"mail"}, nil},
		{"explicit unknown", Request{Destinations: []string{"mail", "nope", "off"}}, nil, nil, []string{"nope", "off"}},
		{"channel filter email", Request{Level: core.Critical, Channels: []string{"email"}}, nil, []string{"mail"}, nil},
		{"rule union", Request{Level: core.Critical, Tags: []string{"payments"}}, []Rule{critRule, payRule, neverRule}, []string{"disc", "mail", "wa"}, nil},
		{"rule stop", Request{Level: core.Info, Tags: []string{"payments"}}, []Rule{payRule, neverRule}, []string{"disc"}, nil},
		{"no rule match falls back", Request{Level: core.Warning}, []Rule{critRule, payRule}, []string{"mail", "wa"}, nil},
		{"disabled rule skipped", Request{Level: core.Critical}, []Rule{{Priority: 1, Enabled: false, Destinations: []uuid.UUID{disc.ID}}}, []string{"mail", "wa"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := Resolve(c.req, all, c.rules)
			if got := slugs(r); !slices.Equal(got, c.want) {
				t.Errorf("destinations = %v, want %v", got, c.want)
			}
			if !slices.Equal(r.UnknownSlugs, c.bad) {
				t.Errorf("unknown = %v, want %v", r.UnknownSlugs, c.bad)
			}
		})
	}
}
