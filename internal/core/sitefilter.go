package core

import (
	"context"
	"fmt"
	"slices"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// SiteFilterView is the router's URL filter grouped by site.
type SiteFilterView struct {
	Sites []filter.Site `json:"sites"`
	Used  int           `json:"used"`
	Max   int           `json:"max"` // 0 when the router gives no limit
}

// SiteFilter reads the router's URL filter.
func (m *Manager) SiteFilter(ctx context.Context) (SiteFilterView, error) {
	var view SiteFilterView
	err := m.withSiteFilter(ctx, func(sf driver.SiteFilterer) error {
		entries, err := sf.GetSiteFilter(ctx)
		if err != nil {
			return err
		}
		view = m.siteView(entries)
		return nil
	})
	return view, err
}

// AddSite blocks a site. It adds the base domain, then the "www." and "m."
// variants while the router's list has room. ErrListFull means not even
// the base domain fits.
func (m *Manager) AddSite(ctx context.Context, input string) (SiteFilterView, error) {
	base, err := filter.NormalizeDomain(input)
	if err != nil {
		return SiteFilterView{}, fmt.Errorf("%w: %q is not a website name", ErrInvalid, input)
	}
	maxEntries := m.limit(driver.CapSiteFilter, "max_entries")

	var view SiteFilterView
	err = m.withSiteFilter(ctx, func(sf driver.SiteFilterer) error {
		cur, err := sf.GetSiteFilter(ctx)
		if err != nil {
			return err
		}
		next := slices.Clone(cur)
		for _, v := range filter.Variants(base) {
			if slices.Contains(next, v) {
				continue
			}
			if maxEntries > 0 && len(next) >= maxEntries {
				break
			}
			next = append(next, v)
		}
		if !slices.Contains(next, base) {
			return driver.ErrListFull
		}
		if len(next) == len(cur) {
			view = m.siteView(cur) // already blocked
			return nil
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapSiteFilter, "block site "+base, cur); err != nil {
			return err
		}
		if err := sf.SetSiteFilter(ctx, next); err != nil {
			return err
		}
		view = m.siteView(next)
		return nil
	})
	return view, err
}

// RemoveSite unblocks a site and all its variants.
func (m *Manager) RemoveSite(ctx context.Context, domain string) (SiteFilterView, error) {
	base, err := filter.NormalizeDomain(domain)
	if err != nil {
		return SiteFilterView{}, fmt.Errorf("%w: %q is not a website name", ErrInvalid, domain)
	}
	var view SiteFilterView
	err = m.withSiteFilter(ctx, func(sf driver.SiteFilterer) error {
		cur, err := sf.GetSiteFilter(ctx)
		if err != nil {
			return err
		}
		var next []string
		for _, s := range filter.Group(cur) {
			if s.Domain != base {
				next = append(next, s.Entries...)
			}
		}
		if len(next) == len(cur) {
			return ErrNotFound
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapSiteFilter, "unblock site "+base, cur); err != nil {
			return err
		}
		if err := sf.SetSiteFilter(ctx, next); err != nil {
			return err
		}
		view = m.siteView(next)
		return nil
	})
	return view, err
}

func (m *Manager) withSiteFilter(ctx context.Context, fn func(driver.SiteFilterer) error) error {
	if !m.can(driver.CapSiteFilter) {
		return ErrUnsupported
	}
	return m.withRouter(ctx, func(r driver.Router) error {
		sf, ok := r.(driver.SiteFilterer)
		if !ok {
			return ErrUnsupported
		}
		return fn(sf)
	})
}

func (m *Manager) siteView(entries []string) SiteFilterView {
	sites := filter.Group(entries)
	if sites == nil {
		sites = []filter.Site{}
	}
	return SiteFilterView{Sites: sites, Used: len(entries), Max: m.limit(driver.CapSiteFilter, "max_entries")}
}
