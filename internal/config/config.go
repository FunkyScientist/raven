package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL       string
	MasterKey         []byte
	MasterKeyOld      []byte
	APIAddr           string
	DashboardAddr     string
	DashboardURL      *url.URL
	APIURL            *url.URL
	DataDir           string
	TrustedProxies    []netip.Prefix
	DashboardAllowIPs []netip.Prefix
	LogLevel          string
	LogFormat         string
	MaxAttachmentMB   int
	MaxAlertMB        int
	Workers           int
	Metrics           bool
	Dev               bool
}

// Load reads configuration from RAVEN_* environment variables.
func Load() (*Config, error) {
	var errs []error
	c := &Config{
		DatabaseURL:     os.Getenv("RAVEN_DATABASE_URL"),
		APIAddr:         env("RAVEN_API_ADDR", ":8080"),
		DashboardAddr:   env("RAVEN_DASHBOARD_ADDR", ":8081"),
		DataDir:         env("RAVEN_DATA_DIR", "/data"),
		LogLevel:        env("RAVEN_LOG_LEVEL", "info"),
		LogFormat:       env("RAVEN_LOG_FORMAT", "json"),
		MaxAttachmentMB: envInt("RAVEN_MAX_ATTACHMENT_MB", 10, &errs),
		MaxAlertMB:      envInt("RAVEN_MAX_ALERT_MB", 25, &errs),
		Workers:         envInt("RAVEN_WORKERS", 10, &errs),
		Metrics:         envBool("RAVEN_METRICS", true),
		Dev:             envBool("RAVEN_DEV", false),
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("RAVEN_DATABASE_URL is required"))
	}

	var err error
	if c.MasterKey, err = parseKey(os.Getenv("RAVEN_MASTER_KEY")); err != nil {
		errs = append(errs, fmt.Errorf("RAVEN_MASTER_KEY: %w", err))
	}
	if v := os.Getenv("RAVEN_MASTER_KEY_OLD"); v != "" {
		if c.MasterKeyOld, err = parseKey(v); err != nil {
			errs = append(errs, fmt.Errorf("RAVEN_MASTER_KEY_OLD: %w", err))
		}
	}

	c.DashboardURL = envURL("RAVEN_DASHBOARD_URL", &errs)
	c.APIURL = envURL("RAVEN_API_URL", &errs)
	c.TrustedProxies = envCIDRs("RAVEN_TRUSTED_PROXIES", &errs)
	c.DashboardAllowIPs = envCIDRs("RAVEN_DASHBOARD_ALLOWED_IPS", &errs)

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

// LoadDB is a lighter loader for commands that only need the database.
func LoadDB() (string, error) {
	u := os.Getenv("RAVEN_DATABASE_URL")
	if u == "" {
		return "", errors.New("RAVEN_DATABASE_URL is required")
	}
	return u, nil
}

func parseKey(v string) ([]byte, error) {
	if v == "" {
		return nil, errors.New("required (openssl rand -base64 32)")
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(v))
	if err != nil {
		return nil, errors.New("must be base64")
	}
	if len(b) != 32 {
		return nil, fmt.Errorf("must decode to 32 bytes, got %d", len(b))
	}
	return b, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int, errs *[]error) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive integer", k))
		return def
	}
	return n
}

func envBool(k string, def bool) bool {
	v := strings.ToLower(os.Getenv(k))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func envURL(k string, errs *[]error) *url.URL {
	v := os.Getenv(k)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s is required", k))
		return nil
	}
	u, err := url.Parse(strings.TrimRight(v, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		*errs = append(*errs, fmt.Errorf("%s must be an absolute URL", k))
		return nil
	}
	return u
}

func envCIDRs(k string, errs *[]error) []netip.Prefix {
	v := os.Getenv(k)
	if v == "" {
		return nil
	}
	var out []netip.Prefix
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			if a, err := netip.ParseAddr(s); err == nil {
				out = append(out, netip.PrefixFrom(a, a.BitLen()))
				continue
			}
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			*errs = append(*errs, fmt.Errorf("%s: invalid CIDR %q", k, s))
			continue
		}
		out = append(out, p)
	}
	return out
}
