package attachments

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"
)

// ErrBlockedAddress is returned when a URL resolves to a private or local address.
var ErrBlockedAddress = errors.New("URL points to a private or local address")

// blocked reports whether an IP must never be fetched (SSRF protection).
func blocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	return !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || // carrier-grade NAT
		netip.MustParsePrefix("0.0.0.0/8").Contains(ip) ||
		netip.MustParsePrefix("192.0.0.0/24").Contains(ip) ||
		netip.MustParsePrefix("198.18.0.0/15").Contains(ip) ||
		netip.MustParsePrefix("64:ff9b::/96").Contains(ip)
}

// Fetcher downloads attachments by URL. The dialer checks the address it
// actually connects to, so DNS rebinding and redirects to internal hosts
// are caught too.
type Fetcher struct {
	client *http.Client
	// AllowPrivate disables the address check (tests only).
	AllowPrivate bool
}

func NewFetcher() *Fetcher {
	f := &Fetcher{}
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if f.AllowPrivate {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || blocked(ip) {
				return ErrBlockedAddress
			}
			return nil
		},
	}
	f.client = &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
			DisableKeepAlives:     true, // every request dials fresh, so every hop is checked
			Proxy:                 nil,  // never route through an environment proxy
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("redirect to a non-http URL")
			}
			return nil
		},
	}
	return f
}

type Fetched struct {
	Filename    string
	ContentType string
	Body        io.ReadCloser
}

// Fetch starts a download. The caller must close Body and enforce the size limit
// while reading (Store.Save does).
func (f *Fetcher) Fetch(ctx context.Context, raw string, limit int64) (*Fetched, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("only http and https URLs are allowed")
	}
	if u.User != nil {
		return nil, errors.New("URLs with credentials aren't allowed")
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	req.Header.Set("User-Agent", "raven-attachment-fetch")
	res, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlockedAddress) {
			return nil, ErrBlockedAddress
		}
		return nil, fmt.Errorf("download failed: %v", unwrapURLErr(err))
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("download returned HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		res.Body.Close()
		return nil, ErrTooLarge
	}
	name := ""
	if _, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil {
		name = params["filename"]
	}
	if name == "" {
		name = path.Base(res.Request.URL.Path)
	}
	if name == "" || name == "/" || name == "." {
		name = "attachment"
	}
	ct, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	return &Fetched{Filename: name, ContentType: ct, Body: res.Body}, nil
}

func unwrapURLErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
