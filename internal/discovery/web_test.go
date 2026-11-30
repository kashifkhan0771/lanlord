package discovery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

const loginPage = `<!doctype html>
<html><head>
<title> Example Router Login </title>
<link rel="stylesheet" href="/css/main.css?v=3">
<link rel="icon" href="/img/logo.ico">
<script src="/js/login.js"></script>
<script src="/js/login.js"></script>
<script>var inline = 1;</script>
</head><body>
<form><input name="Username" id="txt_user"><input type="password" name="Password"></form>
</body></html>`

func TestWeb(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/login.html", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/login.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Server", "ExampleHTTPd/1.0")
		_, _ = w.Write([]byte(loginPage))
	})
	mux.HandleFunc("/img/logo.ico", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("icon-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	info, err := Web(context.Background(), driver.NewClient("127.0.0.1"), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if info.URL != srv.URL+"/login.html" || info.Status != 200 || info.Server != "ExampleHTTPd/1.0" {
		t.Errorf("URL/Status/Server = %q %d %q", info.URL, info.Status, info.Server)
	}
	if info.Title != "Example Router Login" {
		t.Errorf("Title = %q", info.Title)
	}
	if want := []string{"login.js", "main.css"}; !reflect.DeepEqual(info.Assets, want) {
		t.Errorf("Assets = %v, want %v", info.Assets, want)
	}
	if want := []string{"Password", "Username", "txt_user"}; !reflect.DeepEqual(info.FormFields, want) {
		t.Errorf("FormFields = %v, want %v", info.FormFields, want)
	}
	if len(info.FaviconHash) != 16 {
		t.Errorf("FaviconHash = %q, want 16 hex chars", info.FaviconHash)
	}
	if info.TLSSubject != "" {
		t.Errorf("TLSSubject = %q on plain HTTP", info.TLSSubject)
	}
}
