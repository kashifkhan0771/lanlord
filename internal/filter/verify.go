package filter

import (
	"context"
	"errors"
	"net"
	"slices"
	"time"

	"github.com/miekg/dns"
)

// unfiltered is a resolver that blocks nothing, used to tell a blocked
// answer from a normal one.
const unfiltered = "1.1.1.1"

// Outcome of a Category Blocker check.
type Outcome string

// Verification outcomes.
const (
	// Active: this computer gets the filtered answer.
	Active Outcome = "active"
	// NotReaching: this computer gets the normal answer, so its DNS does not
	// go through the filter. The ISP may intercept DNS, or this computer
	// has its own DNS servers set.
	NotReaching Outcome = "not_reaching"
	// Unverified: we could not tell either way.
	Unverified Outcome = "unverified"
)

// Verification is the result of Verify.
type Verification struct {
	Outcome Outcome `json:"outcome"`
	Detail  string  `json:"detail"`
}

// Lookup returns the sorted A records for domain from server, or from this
// computer's normal DNS when server is empty.
type Lookup func(ctx context.Context, server, domain string) ([]string, error)

// Verify checks that preset p is filtering this computer's DNS. It looks up
// p's test domain three ways: from p's resolver (the blocked answer), from
// an unfiltered resolver (the normal answer) and from this computer's own
// DNS. We do not need to know what a "blocked" answer looks like for each
// provider, only which of the two answers this computer gets.
func Verify(ctx context.Context, p Preset, lookup Lookup) Verification {
	if p.TestDomain == "" {
		return Verification{Unverified, "Applied to the router. This preset has no test site, so Lanlord cannot check it automatically."}
	}
	blocked, err1 := lookup(ctx, p.Servers[0], p.TestDomain)
	normal, err2 := lookup(ctx, unfiltered, p.TestDomain)
	local, err3 := lookup(ctx, "", p.TestDomain)
	if err := errors.Join(err1, err2, err3); err != nil {
		return Verification{Unverified, "Could not run the check: " + err.Error()}
	}
	switch {
	case slices.Equal(blocked, normal):
		return Verification{Unverified, "The test site is not blocked by this preset, so Lanlord cannot tell if it works."}
	case slices.Equal(local, blocked):
		return Verification{Active, "This computer gets the filtered answer."}
	case slices.Equal(local, normal):
		return Verification{NotReaching, "This computer still gets unfiltered answers. Your ISP may be intercepting DNS, " +
			"the change may take a minute, or this computer has its own DNS servers set."}
	}
	return Verification{Unverified, "This computer got an answer that matches neither the filter nor normal DNS."}
}

// DNSLookup is the real Lookup.
func DNSLookup(ctx context.Context, server, domain string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var ips []string
	if server == "" {
		addrs, err := net.DefaultResolver.LookupIP(ctx, "ip4", domain)
		if err != nil {
			var dnsErr *net.DNSError
			if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
				return []string{}, nil // a blocked name may not resolve at all
			}
			return nil, err
		}
		for _, a := range addrs {
			ips = append(ips, a.String())
		}
	} else {
		m := new(dns.Msg)
		m.SetQuestion(dns.Fqdn(domain), dns.TypeA)
		c := &dns.Client{Timeout: 3 * time.Second}
		r, _, err := c.ExchangeContext(ctx, m, net.JoinHostPort(server, "53"))
		if err != nil {
			return nil, err
		}
		for _, rr := range r.Answer {
			if a, ok := rr.(*dns.A); ok {
				ips = append(ips, a.A.String())
			}
		}
	}
	slices.Sort(ips)
	if ips == nil {
		ips = []string{}
	}
	return ips, nil
}
