package diagnostics

import (
	"context"
	"errors"
	"net"
	"syscall"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/discovery"
)

// internetTargets are well-known anycast DNS services on HTTPS. Any one
// answering means the internet is reachable.
var internetTargets = []string{"1.1.1.1:443", "8.8.8.8:443", "9.9.9.9:443"}

// Prober does the network work, so the checks can be tested with a stub.
type Prober interface {
	// Link returns this computer's connection to the gateway.
	Link(ctx context.Context, gatewayIP string) (LinkInfo, error)
	// Reach times a TCP connect to addr. It is our "ping": ICMP needs admin
	// rights on Linux and Windows, a TCP connect does not.
	Reach(ctx context.Context, addr string) (time.Duration, error)
	// Resolve looks a name up with this computer's DNS.
	Resolve(ctx context.Context, name string) error
}

// NetProber is the real Prober.
type NetProber struct{}

// Link implements Prober.
func (NetProber) Link(ctx context.Context, gatewayIP string) (LinkInfo, error) {
	iface, err := discovery.InterfaceFor(gatewayIP)
	if err != nil {
		return LinkInfo{}, err
	}
	return LinkInfo{Interface: iface.Name, Type: linkType(ctx, iface.Name)}, nil
}

// Reach implements Prober. A refused connection still counts: the host
// answered, it just has nothing on that port.
func (NetProber) Reach(ctx context.Context, addr string) (time.Duration, error) {
	d := net.Dialer{Timeout: 2 * time.Second}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	took := time.Since(start)
	if err == nil {
		_ = conn.Close()
		return took, nil
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return took, nil
	}
	return 0, err
}

// Resolve implements Prober.
func (NetProber) Resolve(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := net.DefaultResolver.LookupHost(ctx, name)
	return err
}

// reachRouter tries the ports routers usually serve their admin page on.
func reachRouter(ctx context.Context, p Prober, gatewayIP string) (time.Duration, error) {
	var lastErr error
	for _, port := range []string{"80", "443"} {
		d, err := p.Reach(ctx, net.JoinHostPort(gatewayIP, port))
		if err == nil {
			return d, nil
		}
		lastErr = err
	}
	return 0, lastErr
}

// reachInternet returns the first internet target that answers.
func reachInternet(ctx context.Context, p Prober) (string, time.Duration, error) {
	var lastErr error
	for _, t := range internetTargets {
		d, err := p.Reach(ctx, t)
		if err == nil {
			return t, d, nil
		}
		lastErr = err
	}
	return "", 0, lastErr
}

// FakeProber is a healthy network for the demo. It touches nothing.
type FakeProber struct{}

// Link implements Prober.
func (FakeProber) Link(context.Context, string) (LinkInfo, error) {
	return LinkInfo{Interface: "en0", Type: LinkWiFi}, nil
}

// Reach implements Prober.
func (FakeProber) Reach(_ context.Context, addr string) (time.Duration, error) {
	if host, _, _ := net.SplitHostPort(addr); net.ParseIP(host).IsPrivate() {
		return 3 * time.Millisecond, nil
	}
	return 14 * time.Millisecond, nil
}

// Resolve implements Prober.
func (FakeProber) Resolve(context.Context, string) error { return nil }
