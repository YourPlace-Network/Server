package security

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

func PublicHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network string, address string) (net.Conn, error) {
		hostname, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
		if err != nil {
			return nil, err
		}
		if len(addresses) == 0 {
			return nil, errors.New("host has no public addresses")
		}
		for _, address := range addresses {
			if address.Zone != "" || !IsPublicIP(address.IP.String()) {
				return nil, errors.New("non-public address is not allowed")
			}
		}
		dialer := net.Dialer{Timeout: timeout}
		for _, address := range addresses {
			connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(address.IP.String(), port))
			if dialErr == nil {
				return connection, nil
			}
			err = dialErr
		}
		return nil, err
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, previous []*http.Request) error {
			if len(previous) >= 10 || !IsValidURL(request.URL.String()) {
				return errors.New("redirect is not allowed")
			}
			return nil
		},
	}
}
