// Package email holds what the SMTP and Graph providers share.
package email

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

type Target struct {
	To  []string `json:"to"`
	Cc  []string `json:"cc,omitempty"`
	Bcc []string `json:"bcc,omitempty"`
}

func ParseTarget(raw json.RawMessage) (Target, error) {
	var t Target
	if err := json.Unmarshal(raw, &t); err != nil {
		return t, errors.New("invalid email target")
	}
	return t, nil
}

func ValidateTarget(raw json.RawMessage) error {
	t, err := ParseTarget(raw)
	if err != nil {
		return err
	}
	if len(t.To) == 0 {
		return errors.New("add at least one recipient")
	}
	for _, list := range [][]string{t.To, t.Cc, t.Bcc} {
		for _, a := range list {
			if _, err := mail.ParseAddress(strings.TrimSpace(a)); err != nil {
				return fmt.Errorf("%q is not a valid email address", a)
			}
		}
	}
	if len(t.To)+len(t.Cc)+len(t.Bcc) > 50 {
		return errors.New("at most 50 recipients")
	}
	return nil
}
