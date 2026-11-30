package fake

import (
	"net/http"
)

// PageTitle is the login page title the fake driver matches on.
const PageTitle = "Lanlord Fake Router"

const loginPage = `<!doctype html>
<html><head>
<title>` + PageTitle + `</title>
<script src="/js/fake-login.js"></script>
</head><body>
<form method="post" action="/login">
<input name="username" id="fake_user">
<input type="password" name="password" id="fake_pass">
</form>
</body></html>`

// Handler serves the fake router's login page, so the real fingerprint code
// can find the fake the same way it finds a real router.
func (r *Router) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Server", "FakeRouterHTTPd/1.0")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(loginPage))
	})
	mux.HandleFunc("GET /js/fake-login.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte("// fake router login script\n"))
	})
	return mux
}
