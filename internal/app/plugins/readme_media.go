package plugins

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ReadmeURL resolves a destination relative to the README: repository
// files get a GitHub page for links and raw bytes for images.
func ReadmeURL(repo, destination string, image bool) string {
	u, err := url.Parse(strings.TrimSpace(destination))
	if err != nil || u.String() == "" {
		return ""
	}
	if u.Host != "" && u.Scheme == "" {
		u.Scheme = "https"
	} else if !u.IsAbs() {
		owner, name, err := parseGitHubRepo(repo)
		if err != nil {
			return ""
		}
		root := &url.URL{Path: "/"}
		u = root.ResolveReference(u)
		if u.Path == "/" && !image {
			u.Path = "/README.md"
		}
		u.Scheme, u.Host = "https", "github.com"
		prefix := "/" + owner + "/" + name + "/blob/HEAD"
		if image {
			u.Host = "raw.githubusercontent.com"
			prefix = "/" + owner + "/" + name + "/HEAD"
		}
		u.Path, u.RawPath = prefix+u.Path, ""
	}
	if !image && u.Scheme == "mailto" && u.Opaque != "" {
		return u.String()
	}
	if !readmeWebURL(u) {
		return ""
	}
	return u.String()
}

func readmeWebURL(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

const maxReadmeImageBytes = 8 << 20

var (
	readmeImageSlots = make(chan struct{}, 4)
	readmeImageHTTP  = &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			DialContext:            (&net.Dialer{Control: checkReadmeImageAddress}).DialContext,
			IdleConnTimeout:        30 * time.Second,
			MaxIdleConns:           8,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !readmeWebURL(req.URL) || len(via) >= 5 {
				return fmt.Errorf("README image redirect refused")
			}
			return nil
		},
	}
)

// Control checks the resolved address actually being dialed, including on
// redirects, before an untrusted README can reach a local network service.
func checkReadmeImageAddress(_, address string, _ syscall.RawConn) error {
	ip, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	a := ip.Addr().Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(a) ||
		(a.Is6() && (!netip.MustParsePrefix("2000::/3").Contains(a) || netip.MustParsePrefix("2002::/16").Contains(a))) {
		return fmt.Errorf("README image address is not public")
	}
	return nil
}

// FetchReadmeImage loads a bounded asset without credentials or access to
// local files or networks. Only HTTP(S) image destinations are fetched.
func FetchReadmeImage(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || !readmeWebURL(req.URL) {
		return nil, fmt.Errorf("invalid README image URL")
	}
	select {
	case readmeImageSlots <- struct{}{}:
		defer func() { <-readmeImageSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	resp, err := readmeImageHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxReadmeImageBytes {
		return nil, fmt.Errorf("README image unavailable: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReadmeImageBytes+1))
	if len(data) > maxReadmeImageBytes {
		return nil, fmt.Errorf("README image is too large")
	}
	return data, err
}
