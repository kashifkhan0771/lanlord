package luadriver

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
)

// rule is one entry of a script's detect table. Every condition the rule
// sets must hold for it to add its score. Text conditions other than title
// ignore case.
type rule struct {
	Title          string   `json:"title"`          // the login page title, exactly
	TitleContains  string   `json:"title_contains"` // part of the title
	ServerContains string   `json:"server_contains"`
	FormFields     []string `json:"form_fields"` // all must be on the login page
	Assets         []string `json:"assets"`      // all must be on the login page
	MACVendor      string   `json:"mac_vendor"`  // part of the gateway's OUI vendor
	SSDPMaker      string   `json:"ssdp_manufacturer"`
	SSDPModel      string   `json:"ssdp_model"`
	TLSSubject     string   `json:"tls_subject"`
	Score          float64  `json:"score"`
}

func checkRules(rules []rule) error {
	if len(rules) == 0 {
		return errors.New("no rules, so the driver could never match")
	}
	for i, r := range rules {
		if r.Score <= 0 || r.Score > 1 {
			return fmt.Errorf("rule %d: score must be above 0 and at most 1", i+1)
		}
		if r.Title == "" && r.TitleContains == "" && r.ServerContains == "" && len(r.FormFields) == 0 &&
			len(r.Assets) == 0 && r.MACVendor == "" && r.SSDPMaker == "" && r.SSDPModel == "" && r.TLSSubject == "" {
			return fmt.Errorf("rule %d has no condition", i+1)
		}
	}
	return nil
}

// score adds up the scores of the rules fp matches, capped at 1.
func score(rules []rule, fp driver.Fingerprint) float64 {
	total := 0.0
	for _, r := range rules {
		if r.matches(fp) {
			total += r.Score
		}
	}
	return min(total, 1)
}

func (r rule) matches(fp driver.Fingerprint) bool {
	if r.Title != "" && fp.Web.Title != r.Title {
		return false
	}
	for _, c := range []struct{ want, have string }{
		{r.TitleContains, fp.Web.Title},
		{r.ServerContains, fp.Web.Server},
		{r.MACVendor, fp.MACVendor},
		{r.SSDPMaker, fp.SSDP.Manufacturer},
		{r.SSDPModel, fp.SSDP.ModelName},
		{r.TLSSubject, fp.Web.TLSSubject},
	} {
		if c.want != "" && !strings.Contains(strings.ToLower(c.have), strings.ToLower(c.want)) {
			return false
		}
	}
	for _, f := range r.FormFields {
		if !slices.Contains(fp.Web.FormFields, f) {
			return false
		}
	}
	for _, a := range r.Assets {
		if !slices.Contains(fp.Web.Assets, a) {
			return false
		}
	}
	return true
}
