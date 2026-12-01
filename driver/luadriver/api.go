package luadriver

import (
	"bytes"
	"crypto/md5" //nolint:gosec // routers use MD5 for login, it is not our choice
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// installAPI adds the modules a driver script can use. They are the only
// way a script reaches anything outside itself.
func installAPI(L *lua.LState, r *Router) {
	L.SetGlobal("fail", L.NewFunction(fail))
	mod := func(name string, funcs map[string]lua.LGFunction) {
		L.SetGlobal(name, L.SetFuncs(L.NewTable(), funcs))
	}
	mod("http", map[string]lua.LGFunction{
		"get":  r.httpGet,
		"post": r.httpPost,
		"base": r.httpBase,
	})
	mod("json", map[string]lua.LGFunction{"decode": jsonDecode, "encode": jsonEncode})
	mod("xml", map[string]lua.LGFunction{"parse": xmlParse})
	mod("re", map[string]lua.LGFunction{"match": reMatch, "find_all": reFindAll})
	mod("crypto", map[string]lua.LGFunction{
		"sha256_hex": func(L *lua.LState) int {
			sum := sha256.Sum256([]byte(L.CheckString(1)))
			L.Push(lua.LString(hex.EncodeToString(sum[:])))
			return 1
		},
		"md5_hex": func(L *lua.LState) int {
			sum := md5.Sum([]byte(L.CheckString(1))) //nolint:gosec // see import
			L.Push(lua.LString(hex.EncodeToString(sum[:])))
			return 1
		},
	})
	mod("base64", map[string]lua.LGFunction{
		"encode": func(L *lua.LState) int {
			L.Push(lua.LString(base64.StdEncoding.EncodeToString([]byte(L.CheckString(1)))))
			return 1
		},
		"decode": func(L *lua.LState) int {
			b, err := base64.StdEncoding.DecodeString(L.CheckString(1))
			if err != nil {
				L.RaiseError("base64.decode: %v", err)
			}
			L.Push(lua.LString(b))
			return 1
		},
	})
	mod("hex", map[string]lua.LGFunction{
		"encode": func(L *lua.LState) int {
			L.Push(lua.LString(hex.EncodeToString([]byte(L.CheckString(1)))))
			return 1
		},
		"decode": func(L *lua.LState) int {
			b, err := hex.DecodeString(L.CheckString(1))
			if err != nil {
				L.RaiseError("hex.decode: %v", err)
			}
			L.Push(lua.LString(b))
			return 1
		},
	})
	mod("url", map[string]lua.LGFunction{
		"encode": func(L *lua.LState) int {
			L.Push(lua.LString(url.QueryEscape(L.CheckString(1))))
			return 1
		},
	})
	mod("time", map[string]lua.LGFunction{
		"now_ms": func(L *lua.LState) int {
			L.Push(lua.LNumber(r.now().UnixMilli()))
			return 1
		},
	})
	mod("log", map[string]lua.LGFunction{"debug": r.logDebug})
}

// httpBase returns the router's base URL, for example "http://192.168.1.1",
// for headers such as Referer.
func (r *Router) httpBase(L *lua.LState) int {
	L.Push(lua.LString(r.base))
	return 1
}

// httpGet is http.get(path [, {headers = {...}}]). It returns the body and
// raises an error for any status other than 2xx.
func (r *Router) httpGet(L *lua.LState) int {
	path := L.CheckString(1)
	L.Push(lua.LString(r.send(L, http.MethodGet, path, nil, "", L.OptTable(2, nil))))
	return 1
}

// httpPost is http.post(path, body [, {headers = {...}}]). body is a list of
// {name, value} pairs (a form, sent in that order), a table of name = value
// (a form, sorted by name) or a string (sent as it is).
func (r *Router) httpPost(L *lua.LState) int {
	path := L.CheckString(1)
	var body, ctype string
	switch b := L.Get(2).(type) {
	case lua.LString:
		body = string(b)
	case *lua.LTable:
		body, ctype = encodeForm(L, b), "application/x-www-form-urlencoded"
	default:
		L.ArgError(2, "want a form table or a string")
	}
	L.Push(lua.LString(r.send(L, http.MethodPost, path, strings.NewReader(body), ctype, L.OptTable(3, nil))))
	return 1
}

func encodeForm(L *lua.LState, t *lua.LTable) string {
	var pairs [][2]string
	if t.MaxN() > 0 {
		for i := 1; i <= t.MaxN(); i++ {
			p, ok := t.RawGetInt(i).(*lua.LTable)
			if !ok || p.MaxN() != 2 {
				L.ArgError(2, "a form list needs {name, value} pairs")
			}
			pairs = append(pairs, [2]string{p.RawGetInt(1).String(), p.RawGetInt(2).String()})
		}
	} else {
		t.ForEach(func(k, v lua.LValue) { pairs = append(pairs, [2]string{k.String(), v.String()}) })
		sort.Slice(pairs, func(i, j int) bool { return pairs[i][0] < pairs[j][0] })
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = url.QueryEscape(p[0]) + "=" + url.QueryEscape(p[1])
	}
	return strings.Join(parts, "&")
}

func (r *Router) send(L *lua.LState, method, path string, body io.Reader, ctype string, opts *lua.LTable) string {
	if r.ctx == nil {
		L.RaiseError("http: only allowed inside driver functions")
	}
	if r.client == nil {
		L.RaiseError("http: no router address set")
	}
	if !strings.HasPrefix(path, "/") {
		L.RaiseError("http: path must start with /, got %q", path)
	}
	req, err := http.NewRequestWithContext(r.ctx, method, r.base+path, body)
	if err != nil {
		L.RaiseError("http: %v", err)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if opts != nil {
		if h, ok := opts.RawGetString("headers").(*lua.LTable); ok {
			h.ForEach(func(k, v lua.LValue) { req.Header.Set(k.String(), v.String()) })
		}
	}
	resp, err := r.client.Do(req)
	if err != nil {
		L.RaiseError("http: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxString+1))
	if err != nil {
		L.RaiseError("http: %v", err)
	}
	if len(data) > maxString {
		L.RaiseError("http: %s %s: answer larger than %d bytes", method, path, maxString)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		L.RaiseError("http: %s %s: status %d", method, path, resp.StatusCode)
	}
	return string(data)
}

func jsonDecode(L *lua.LState) int {
	var v any
	if err := json.Unmarshal([]byte(L.CheckString(1)), &v); err != nil {
		L.RaiseError("json.decode: %v", err)
	}
	L.Push(plainToLua(L, v))
	return 1
}

func jsonEncode(L *lua.LState) int {
	v, err := luaToPlain(L.Get(1), 0)
	if err != nil {
		L.RaiseError("json.encode: %v", err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		L.RaiseError("json.encode: %v", err)
	}
	L.Push(lua.LString(data))
	return 1
}

// xmlParse is xml.parse(s). It returns the root element as
// {name = ..., attrs = {...}, text = ..., children = {...}}, where text is
// the element's own character data, not that of its children.
func xmlParse(L *lua.LState) int {
	dec := xml.NewDecoder(bytes.NewReader([]byte(L.CheckString(1))))
	var stack []*lua.LTable
	var texts []*strings.Builder
	var root *lua.LTable
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			L.RaiseError("xml.parse: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := L.NewTable()
			node.RawSetString("name", lua.LString(t.Name.Local))
			attrs := L.NewTable()
			for _, a := range t.Attr {
				attrs.RawSetString(a.Name.Local, lua.LString(a.Value))
			}
			node.RawSetString("attrs", attrs)
			node.RawSetString("children", L.NewTable())
			if len(stack) > 0 {
				stack[len(stack)-1].RawGetString("children").(*lua.LTable).Append(node)
			} else if root == nil {
				root = node
			}
			stack = append(stack, node)
			texts = append(texts, &strings.Builder{})
		case xml.CharData:
			if len(texts) > 0 {
				_, _ = texts[len(texts)-1].Write(t)
			}
		case xml.EndElement:
			stack[len(stack)-1].RawSetString("text", lua.LString(texts[len(texts)-1].String()))
			stack, texts = stack[:len(stack)-1], texts[:len(texts)-1]
		}
	}
	if root == nil || len(stack) != 0 {
		L.RaiseError("xml.parse: no complete root element")
	}
	L.Push(root)
	return 1
}

func compile(L *lua.LState, fn string) *regexp.Regexp {
	re, err := regexp.Compile(L.CheckString(2))
	if err != nil {
		L.RaiseError("%s: %v", fn, err)
	}
	return re
}

// captures returns the groups of one match, or the whole match when the
// pattern has no groups.
func captures(L *lua.LState, m []string) *lua.LTable {
	t := L.NewTable()
	if len(m) == 1 {
		t.Append(lua.LString(m[0]))
		return t
	}
	for _, g := range m[1:] {
		t.Append(lua.LString(g))
	}
	return t
}

// reMatch is re.match(s, pattern): the first match's captures, or nil.
// Patterns use Go's RE2 syntax, which never backtracks.
func reMatch(L *lua.LState) int {
	m := compile(L, "re.match").FindStringSubmatch(L.CheckString(1))
	if m == nil {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(captures(L, m))
	return 1
}

// reFindAll is re.find_all(s, pattern): a list with the captures of every
// match.
func reFindAll(L *lua.LState) int {
	out := L.NewTable()
	for _, m := range compile(L, "re.find_all").FindAllStringSubmatch(L.CheckString(1), -1) {
		out.Append(captures(L, m))
	}
	L.Push(out)
	return 1
}
