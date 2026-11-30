package filter

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestNormalizeDomain(t *testing.T) {
	good := map[string]string{
		"tiktok.com":                     "tiktok.com",
		"  TikTok.COM ":                  "tiktok.com",
		"https://WWW.TikTok.com/foo?x=1": "tiktok.com",
		"http://m.youtube.com:8080/":     "youtube.com",
		"www.bbc.co.uk":                  "bbc.co.uk",
		"*.example.com":                  "example.com",
		"example.com.":                   "example.com",
		"bücher.de":                      "xn--bcher-kva.de",
		"www.com":                        "www.com", // "www." is only stripped when a domain is left
	}
	for in, want := range good {
		got, err := NormalizeDomain(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "localhost", "192.168.1.1", "exa mple.com", "-bad.com", "a..com", "http://"} {
		if got, err := NormalizeDomain(bad); !errors.Is(err, ErrBadDomain) {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want ErrBadDomain", bad, got, err)
		}
	}
}

func TestGroup(t *testing.T) {
	got := Group([]string{"tiktok.com", "www.tiktok.com", "bbc.co.uk", "m.tiktok.com"})
	want := []Site{
		{Domain: "tiktok.com", Entries: []string{"tiktok.com", "www.tiktok.com", "m.tiktok.com"}},
		{Domain: "bbc.co.uk", Entries: []string{"bbc.co.uk"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Group = %+v", got)
	}
}

func TestMatchPreset(t *testing.T) {
	if p, ok := MatchPreset([]string{"1.0.0.3", "1.1.1.3"}); !ok || p.ID != "adult" {
		t.Errorf("MatchPreset = %v, %v", p.ID, ok)
	}
	if _, ok := MatchPreset([]string{"1.1.1.3"}); ok {
		t.Error("partial server list matched a preset")
	}
}

func TestVerify(t *testing.T) {
	p, _ := PresetByID("adult")
	answers := func(local []string) Lookup {
		return func(_ context.Context, server, _ string) ([]string, error) {
			switch server {
			case p.Servers[0]:
				return []string{"0.0.0.0"}, nil
			case unfiltered:
				return []string{"66.254.114.41"}, nil
			}
			return local, nil
		}
	}
	tests := []struct {
		local []string
		want  Outcome
	}{
		{[]string{"0.0.0.0"}, Active},
		{[]string{"66.254.114.41"}, NotReaching},
		{[]string{"10.0.0.1"}, Unverified},
	}
	for _, tt := range tests {
		if got := Verify(context.Background(), p, answers(tt.local)); got.Outcome != tt.want {
			t.Errorf("local %v: %s, want %s", tt.local, got.Outcome, tt.want)
		}
	}

	same := func(context.Context, string, string) ([]string, error) { return []string{"1.2.3.4"}, nil }
	if got := Verify(context.Background(), p, same); got.Outcome != Unverified {
		t.Errorf("unblocked test domain: %s", got.Outcome)
	}
	failing := func(context.Context, string, string) ([]string, error) { return nil, errors.New("timeout") }
	if got := Verify(context.Background(), p, failing); got.Outcome != Unverified {
		t.Errorf("failing lookup: %s", got.Outcome)
	}
	malware, _ := PresetByID("malware")
	if got := Verify(context.Background(), malware, same); got.Outcome != Unverified {
		t.Errorf("no test domain: %s", got.Outcome)
	}
}
