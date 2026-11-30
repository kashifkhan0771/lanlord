package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/core"
	"github.com/kashifkhan0771/lanlord/internal/supported"
)

func TestBuildReportRedacts(t *testing.T) {
	fp := driver.Fingerprint{
		GatewayIP:  "192.168.1.1",
		GatewayMAC: "a4:b1:c2:d3:e4:f5",
		Web: driver.WebInfo{
			Title:      "HG8145V5",
			URL:        "http://192.168.1.1/?token=s3cr3t",
			Server:     "wan 203.0.113.9",
			FormFields: []string{"txt_Username", "txt_Password"},
		},
	}
	st := core.Status{State: core.StateGeneric, GatewayIP: "192.168.1.1", HostMAC: "3c:22:fb:10:20:30", DriverID: "generic"}
	rep := buildReport("1.2.3", st, fp, &core.Capture{File: "router-1.redacted.har", Requests: 12, Steps: map[string]int{"login": 5, "devices": 7}})

	for _, leak := range []string{"d3:e4:f5", "203.0.113.9", "s3cr3t", "3c:22:fb"} {
		if strings.Contains(rep.Text, leak) || strings.Contains(rep.IssueURL, url.QueryEscape(leak)) {
			t.Errorf("report leaks %q:\n%s", leak, rep.Text)
		}
	}
	for _, keep := range []string{"Lanlord: 1.2.3", "Driver: none matched", "HG8145V5", "a4:b1:c2:fe:00:01", "txt_Username", "Recording: router-1.redacted.har, 12 requests (devices 7, login 5)"} {
		if !strings.Contains(rep.Text, keep) {
			t.Errorf("report lacks %q:\n%s", keep, rep.Text)
		}
	}
	u, err := url.Parse(rep.IssueURL)
	if err != nil || u.Query().Get("template") != "add-router.yml" || u.Query().Get("report") != rep.Text {
		t.Errorf("issue URL = %s", rep.IssueURL)
	}
}

func TestReportAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	var rep reportBody
	if code := c.call("GET", "/api/v1/report", nil, &rep); code != 200 {
		t.Fatalf("status %d", code)
	}
	if rep.Kind != "works" || !strings.Contains(rep.Text, "devices: supported") || !strings.Contains(rep.IssueURL, "works-on-my-router.yml") {
		t.Errorf("report = %+v", rep)
	}

	// Demo mode describes a fake router, so it refuses.
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "demo", "preset": "full"}, nil); code != 200 {
		t.Fatalf("demo status %d", code)
	}
	var e apiError
	if code := c.call("GET", "/api/v1/report", nil, &e); code != 409 || e.Code != "demo" {
		t.Errorf("demo report = %d %+v", code, e)
	}
}

func TestSupportedAPI(t *testing.T) {
	c := newClient(t, "full")
	var l supported.List
	if code := c.call("GET", "/api/v1/supported", nil, &l); code != 200 || l.Routers == nil {
		t.Fatalf("status %d, %+v", code, l)
	}
	for _, e := range l.Routers {
		if e.Driver == "fake" && !e.Example {
			t.Error("the fake driver may only appear as the marked example")
		}
	}
	if n := len(l.Routers); n == 0 || !l.Routers[n-1].Example {
		t.Errorf("want the demo example last, got %+v", l.Routers)
	}
}

func TestRecordAPIRefusesDemo(t *testing.T) {
	c := newClient(t, "full")
	var rec struct{ Active bool }
	if code := c.call("GET", "/api/v1/record", nil, &rec); code != 200 || rec.Active {
		t.Errorf("idle = %d %+v", code, rec)
	}
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "demo", "preset": "full"}, nil); code != 200 {
		t.Fatalf("demo %d", code)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/record/start", nil, &e); code != 409 || e.Code != "demo" {
		t.Errorf("start in demo = %d %+v", code, e)
	}
	if code := c.call("GET", "/api/v1/captures/router-1.redacted.har", nil, &e); code != 409 {
		t.Errorf("download in demo = %d", code)
	}
}

func TestSchedulesAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	if code := c.call("POST", "/api/v1/groups", map[string]string{"name": "Kids"}, nil); code >= 300 {
		t.Fatalf("add group %d", code)
	}
	var list []struct {
		ID    int64
		Group string
		Days  []int
	}
	body := map[string]any{"group": "Kids", "days": []int{5, 1}, "start": "23:00", "end": "07:00", "enabled": true}
	if code := c.call("POST", "/api/v1/schedules", body, &list); code != 200 || len(list) != 1 || list[0].Days[0] != 1 {
		t.Fatalf("add = %d %+v", code, list)
	}
	id := list[0].ID
	body["days"] = []int{0}
	if code := c.call("PUT", "/api/v1/schedules/"+strconv.FormatInt(id, 10), body, &list); code != 200 || list[0].Days[0] != 0 {
		t.Errorf("update = %d %+v", code, list)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/schedules", map[string]any{"group": "Kids", "days": []int{}, "start": "23:00", "end": "07:00"}, &e); code != http.StatusBadRequest {
		t.Errorf("no days = %d %+v", code, e)
	}
	if code := c.call("DELETE", "/api/v1/schedules/"+strconv.FormatInt(id, 10), nil, &list); code != 200 || len(list) != 0 {
		t.Errorf("delete = %d %+v", code, list)
	}
}
