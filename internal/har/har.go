// Package har reads browser HAR captures of a router's web UI and cleans
// them so they are safe to share and to commit as test fixtures.
//
// Clean keeps only requests to the router, drops images, fonts and styles,
// removes binary bodies (a config export may hold every password on the
// router), masks cookie values and runs everything else through package
// redact. The output is still a HAR file, with only the fields Lanlord uses.
package har

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/kashifkhan0771/lanlord/internal/redact"
)

// HAR is the top level of a HAR file.
type HAR struct {
	Log Log `json:"log"`
}

// Log holds the captured entries.
type Log struct {
	Version string  `json:"version"`
	Creator Creator `json:"creator"`
	Entries []Entry `json:"entries"`
}

// Creator names the tool that wrote the file.
type Creator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Entry is one request and its response.
type Entry struct {
	StartedDateTime string   `json:"startedDateTime,omitempty"`
	Request         Request  `json:"request"`
	Response        Response `json:"response"`
	// Comment is free text. Lanlord's recorder puts the checklist step
	// here, for example "step: devices".
	Comment string `json:"comment,omitempty"`
}

// Request is the request half of an Entry.
type Request struct {
	Method   string    `json:"method"`
	URL      string    `json:"url"`
	Headers  []Header  `json:"headers"`
	PostData *PostData `json:"postData,omitempty"`
}

// Response is the response half of an Entry.
type Response struct {
	Status  int      `json:"status"`
	Headers []Header `json:"headers"`
	Content Content  `json:"content"`
}

// Header is one HTTP header.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// PostData is a request body.
type PostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

// Content is a response body. Encoding is "base64" when Text is encoded.
type Content struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
	Encoding string `json:"encoding,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

// BinaryRemoved is the comment left on a body that Clean removed.
const BinaryRemoved = "binary body removed by lanlord report"

// Read parses a HAR file.
func Read(r io.Reader) (*HAR, error) {
	var h HAR
	if err := json.NewDecoder(r).Decode(&h); err != nil {
		return nil, fmt.Errorf("not a HAR file: %w", err)
	}
	return &h, nil
}

// Write writes h as indented JSON.
func Write(w io.Writer, h *HAR) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(h)
}

// Host returns the host that most entries talk to. Browsers also record
// extensions and other tabs, so the busiest host is taken as the router.
func Host(h *HAR) string {
	count := map[string]int{}
	best := ""
	for _, e := range h.Log.Entries {
		u, err := url.Parse(e.Request.URL)
		if err != nil || u.Hostname() == "" {
			continue
		}
		count[u.Hostname()]++
		if count[u.Hostname()] > count[best] {
			best = u.Hostname()
		}
	}
	return best
}

// Clean returns a copy of h with only host's requests, minus static
// assets other than scripts, with every secret it can find masked.
func Clean(h *HAR, host string) *HAR {
	macs := redact.NewMACMasker()
	text := func(s string) string { return macs.Replace(redact.String(s)) }

	out := &HAR{Log: Log{Version: "1.2", Creator: Creator{Name: "lanlord report", Version: "1"}}}
	for _, e := range h.Log.Entries {
		u, err := url.Parse(e.Request.URL)
		if err != nil || u.Hostname() != host || skipAsset(u.Path, e.Response.Content.MimeType) {
			continue
		}
		c := Entry{
			StartedDateTime: e.StartedDateTime,
			Comment:         e.Comment,
			Request: Request{
				Method:  e.Request.Method,
				URL:     text(e.Request.URL),
				Headers: cleanHeaders(e.Request.Headers, text),
			},
			Response: Response{
				Status:  e.Response.Status,
				Headers: cleanHeaders(e.Response.Headers, text),
				Content: cleanContent(e.Response.Content, text),
			},
		}
		if p := e.Request.PostData; p != nil {
			c.Request.PostData = &PostData{MimeType: p.MimeType, Text: text(p.Text)}
		}
		out.Log.Entries = append(out.Log.Entries, c)
	}
	return out
}

// Summary is one line of the report: what the router's page called.
type Summary struct {
	Step   string
	Method string
	Path   string
	Status int
	Type   string
	Size   int
}

// Summarize lists the entries of h in order.
func Summarize(h *HAR) []Summary {
	out := make([]Summary, 0, len(h.Log.Entries))
	for _, e := range h.Log.Entries {
		p := e.Request.URL
		if u, err := url.Parse(p); err == nil {
			p = u.RequestURI()
		}
		t, _, _ := strings.Cut(e.Response.Content.MimeType, ";")
		out = append(out, Summary{
			Step:   strings.TrimPrefix(e.Comment, "step: "),
			Method: e.Request.Method,
			Path:   p,
			Status: e.Response.Status,
			Type:   t,
			Size:   len(e.Response.Content.Text),
		})
	}
	return out
}

// Body returns the decoded response body of e.
func Body(e Entry) ([]byte, error) {
	if e.Response.Content.Encoding == "base64" {
		return base64.StdEncoding.DecodeString(e.Response.Content.Text)
	}
	return []byte(e.Response.Content.Text), nil
}

// skipAsset reports whether a request is an image, font or style sheet.
// Scripts are kept: login pages often hash the password in JavaScript, and
// the driver must copy those steps exactly.
func skipAsset(p, mime string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".ico", ".svg", ".webp", ".bmp",
		".woff", ".woff2", ".ttf", ".otf", ".eot", ".css":
		return true
	}
	m := strings.ToLower(mime)
	return strings.HasPrefix(m, "image/") || strings.HasPrefix(m, "font/") || strings.HasPrefix(m, "text/css")
}

func cleanHeaders(hs []Header, text func(string) string) []Header {
	out := make([]Header, 0, len(hs))
	for _, h := range hs {
		v := h.Value
		switch strings.ToLower(h.Name) {
		case "cookie":
			v = maskCookies(v, false)
		case "set-cookie":
			v = maskCookies(v, true)
		case "authorization", "proxy-authorization":
			v = redact.Mask
		default:
			if redact.IsSecretKey(h.Name) {
				v = redact.Mask
			} else {
				v = text(v)
			}
		}
		out = append(out, Header{Name: h.Name, Value: v})
	}
	return out
}

var cookiePairRe = regexp.MustCompile(`^\s*([^=;\s]+)=`)

// maskCookies masks every cookie value but keeps the names, so a replayed
// session still sends the cookie its driver expects. In a Set-Cookie header
// only the first pair is the cookie, the rest are attributes like Path.
func maskCookies(v string, setCookie bool) string {
	parts := strings.Split(v, ";")
	for i, p := range parts {
		if setCookie && i > 0 {
			break
		}
		if m := cookiePairRe.FindStringSubmatch(p); m != nil {
			parts[i] = strings.Repeat(" ", len(p)-len(strings.TrimLeft(p, " "))) + m[1] + "=" + redact.Mask
		}
	}
	return strings.Join(parts, ";")
}

func cleanContent(c Content, text func(string) string) Content {
	if c.Encoding == "base64" {
		raw, err := base64.StdEncoding.DecodeString(c.Text)
		if err != nil || !isText(c.MimeType, raw) {
			return Content{MimeType: c.MimeType, Comment: BinaryRemoved}
		}
		return Content{MimeType: c.MimeType, Text: text(string(raw))}
	}
	return Content{MimeType: c.MimeType, Text: text(c.Text)}
}

// isText reports whether a body can be redacted as text. Anything else, such
// as an encrypted config export, is dropped because its secrets cannot be
// found.
func isText(mime string, b []byte) bool {
	m := strings.ToLower(mime)
	textual := strings.HasPrefix(m, "text/") || strings.Contains(m, "json") ||
		strings.Contains(m, "javascript") || strings.Contains(m, "xml")
	if !textual {
		return false
	}
	for _, c := range b {
		if c == 0 {
			return false
		}
	}
	return true
}
