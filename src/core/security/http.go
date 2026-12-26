package security

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

var ErrInvalidPublicURL = errors.New("invalid public URL")

var publicTransport = &http.Transport{
	DialContext:         dialPublic,
	ForceAttemptHTTP2:   true,
	IdleConnTimeout:     90 * time.Second,
	MaxIdleConns:        100,
	TLSHandshakeTimeout: 10 * time.Second,
}

func GetPublicURL(ctx context.Context, target string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || !validPublicURL(req.URL) || timeout <= 0 {
		return nil, ErrInvalidPublicURL
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: publicTransport,
		CheckRedirect: func(next *http.Request, previous []*http.Request) error {
			if len(previous) >= 10 || !validPublicURL(next.URL) {
				return ErrInvalidPublicURL
			}
			if previous[len(previous)-1].URL.Scheme == "https" && next.URL.Scheme != "https" {
				return ErrInvalidPublicURL
			}
			return nil
		},
	}
	return client.Do(req)
}

func dialPublic(ctx context.Context, network string, address string) (net.Conn, error) {
	// The HTTP transport can keep a pending dial alive after a request ends.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	hostname, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, ErrInvalidPublicURL
	}
	// Check every answer, then dial the numeric address without a second lookup.
	for _, addr := range addresses {
		if addr.Zone != "" || !IsPublicIP(addr.IP.String()) {
			return nil, ErrInvalidPublicURL
		}
	}
	var dialer net.Dialer
	for _, addr := range addresses {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		err = dialErr
	}
	return nil, err
}

func validPublicURL(target *url.URL) bool {
	return target != nil && target.User == nil && target.Hostname() != "" && (target.Scheme == "https" || target.Scheme == "http")
}
