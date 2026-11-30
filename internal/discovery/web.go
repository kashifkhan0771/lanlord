package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/kashifkhan0771/lanlord/driver"
)

// maxPage caps how much of a page we read. Login pages are small.
const maxPage = 2 << 20

// Web fetches the router's login page at base (for example
// "http://192.168.1.1") and records clues a driver can match on.
func Web(ctx context.Context, client *driver.Client, base string) (driver.WebInfo, error) {
	var info driver.WebInfo
	resp, err := get(ctx, client, base+"/")
	if err != nil {
		return info, err
	}
	defer func() { _ = resp.Body.Close() }()

	info.URL = resp.Request.URL.String()
	info.Status = resp.StatusCode
	info.Server = resp.Header.Get("Server")
	info.TLSSubject, info.TLSCertHash = client.Cert()

	doc, err := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return info, fmt.Errorf("parse login page: %w", err)
	}
	info.Title = strings.TrimSpace(doc.Find("title").First().Text())
	info.Assets = assetNames(doc)
	info.FormFields = formFields(doc)

	// A missing favicon is normal, so its error is not reported.
	favicon := "/favicon.ico"
	if href, ok := doc.Find(`link[rel~="icon"]`).First().Attr("href"); ok && href != "" {
		favicon = href
	}
	if u, err := resp.Request.URL.Parse(favicon); err == nil {
		info.FaviconHash = hashURL(ctx, client, u.String())
	}
	return info, nil
}

func get(ctx context.Context, client *driver.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

// assetNames returns the base names of script and stylesheet files, which
// often carry vendor or product names ("hwlogin.js", "tplink.css").
func assetNames(doc *goquery.Document) []string {
	var names []string
	add := func(ref string) {
		u, err := url.Parse(ref)
		if err != nil || u.Path == "" {
			return
		}
		names = append(names, path.Base(u.Path))
	}
	doc.Find("script[src]").Each(func(_ int, s *goquery.Selection) { add(s.AttrOr("src", "")) })
	doc.Find(`link[rel="stylesheet"][href]`).Each(func(_ int, s *goquery.Selection) { add(s.AttrOr("href", "")) })
	return uniqueSorted(names)
}

// formFields returns the names and ids of inputs, which are often unique per
// vendor ("txt_Username", "pcPassword").
func formFields(doc *goquery.Document) []string {
	var fields []string
	doc.Find("input, select").Each(func(_ int, s *goquery.Selection) {
		if v := s.AttrOr("name", ""); v != "" {
			fields = append(fields, v)
		}
		if v := s.AttrOr("id", ""); v != "" {
			fields = append(fields, v)
		}
	})
	return uniqueSorted(fields)
}

// hashURL returns the first 16 hex chars of the SHA-256 of the body at u,
// or "" if it cannot be fetched.
func hashURL(ctx context.Context, client *driver.Client, u string) string {
	resp, err := get(ctx, client, u)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(resp.Body, maxPage)); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
