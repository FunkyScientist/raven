// Package resolver decides which destinations an alert goes to.
package resolver

import (
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/core"
)

type Destination struct {
	ID                 uuid.UUID
	Slug               string
	Kind               core.Kind
	IsDefault          bool
	MinLevel           core.Level
	Enabled            bool
	ConnectionDisabled bool
}

type Rule struct {
	Priority     int
	MatchLevels  []core.Level
	MatchTags    []string
	Stop         bool
	Enabled      bool
	Destinations []uuid.UUID
}

type Request struct {
	Level        core.Level
	Tags         []string
	Channels     []string // "email", "discord", "whatsapp"
	Destinations []string // explicit slugs
}

type Result struct {
	Destinations []Destination
	UnknownSlugs []string // explicit slugs that don't exist or are disabled
}

// Resolve implements the routing algorithm:
// explicit → rules → defaults, then channel filter, level floor, enabled checks, dedupe.
func Resolve(req Request, dests []Destination, rules []Rule) Result {
	byID := make(map[uuid.UUID]Destination, len(dests))
	bySlug := make(map[string]Destination, len(dests))
	for _, d := range dests {
		byID[d.ID] = d
		bySlug[d.Slug] = d
	}

	var picked []Destination
	explicit := len(req.Destinations) > 0
	var res Result

	switch {
	case explicit:
		for _, s := range req.Destinations {
			d, ok := bySlug[s]
			if !ok || !d.Enabled {
				res.UnknownSlugs = append(res.UnknownSlugs, s)
				continue
			}
			picked = append(picked, d)
		}
		if len(res.UnknownSlugs) > 0 {
			return res
		}
	default:
		matchedAny := false
		sorted := slices.Clone(rules)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Priority < sorted[j].Priority })
		for _, r := range sorted {
			if !r.Enabled || !ruleMatches(r, req) {
				continue
			}
			matchedAny = true
			for _, id := range r.Destinations {
				if d, ok := byID[id]; ok && d.Enabled {
					picked = append(picked, d)
				}
			}
			if r.Stop {
				break
			}
		}
		if !matchedAny {
			for _, d := range dests {
				if d.IsDefault && d.Enabled {
					picked = append(picked, d)
				}
			}
		}
	}

	seen := map[uuid.UUID]bool{}
	for _, d := range picked {
		if seen[d.ID] {
			continue
		}
		if len(req.Channels) > 0 && !slices.Contains(req.Channels, d.Kind.Channel()) && !slices.Contains(req.Channels, string(d.Kind)) {
			continue
		}
		if !explicit && req.Level.Rank() < d.MinLevel.Rank() {
			continue
		}
		if d.ConnectionDisabled {
			continue
		}
		seen[d.ID] = true
		res.Destinations = append(res.Destinations, d)
	}
	return res
}

func ruleMatches(r Rule, req Request) bool {
	if len(r.MatchLevels) > 0 && !slices.Contains(r.MatchLevels, req.Level) {
		return false
	}
	if len(r.MatchTags) > 0 {
		for _, t := range req.Tags {
			if slices.Contains(r.MatchTags, t) {
				return true
			}
		}
		return false
	}
	return true
}
