package driver

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"sync"
	"time"
)

// Client is an HTTP client locked to one router. It only connects to that
// router's host, follows redirects only within it, and accepts the router's
// self-signed TLS certificate. Drivers should use it for all router requests.
type Client struct {
	*http.Client

	mu          sync.Mutex
	certSubject string
	certHash    string
}

// NewClient returns a Client for the router at host (an IP or hostname,
// without port). Any port on that host is allowed, since routers serve on
// 80, 443 and sometimes 8080.
func NewClient(host string) *Client {
	c := &Client{}
	dialer := &net.Dialer{Timeout: 5 * time.Second}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			h, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if h != host {
				return nil, fmt.Errorf("router client refuses to connect to %s, only %s is allowed", h, host)
			}
			return dialer.DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{
			// Routers use self-signed certs. This is safe only because
			// DialContext above never connects anywhere but the router.
			InsecureSkipVerify: true, //nolint:gosec // see comment above
			VerifyConnection:   c.recordCert,
		},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          4,
	}

	jar, _ := cookiejar.New(nil) // only fails with a non-nil options arg
	c.Client = &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Hostname() != host {
				return fmt.Errorf("redirect to other host %s refused", req.URL.Hostname())
			}
			return nil
		},
	}
	return c
}

// Cert returns the subject and SHA-256 hash of the last TLS certificate the
// router presented. Both are empty if no TLS connection was made.
func (c *Client) Cert() (subject, hash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.certSubject, c.certHash
}

func (c *Client) recordCert(cs tls.ConnectionState) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("router sent no TLS certificate")
	}
	cert := cs.PeerCertificates[0]
	sum := sha256.Sum256(cert.Raw)
	c.mu.Lock()
	c.certSubject = cert.Subject.String()
	c.certHash = hex.EncodeToString(sum[:])
	c.mu.Unlock()
	return nil
}
