package zte

import (
	"context"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ListDevices implements driver.DeviceLister. The home page lists Wi-Fi and
// wired clients separately. The band of a Wi-Fi client is not in that list,
// so it is joined from three other pages, as the UI itself shows it: the
// DHCP table names the SSID a client is on ("SSID5"), the SSID settings name
// the radio of each SSID ("DEV.WIFI.RD2") and the radio settings name the
// band of each radio ("5GHz").
func (r *Router) ListDevices(ctx context.Context) ([]driver.Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token == "" {
		return nil, ErrNotLoggedIn
	}

	if err := r.view(ctx, "homePage"); err != nil {
		return nil, err
	}
	wlan, err := r.menuData(ctx, "wlan_homepage_lua.lua", "&InstNum=5")
	if err != nil {
		return nil, err
	}
	lan, err := r.menuData(ctx, "accessdev_homepage_lua.lua", "&InstNum=5")
	if err != nil {
		return nil, err
	}
	bands, err := r.clientBands(ctx)
	if err != nil {
		return nil, err
	}

	var out []driver.Device
	add := func(list []map[string]string, conn func(mac string) driver.Conn) {
		for _, d := range list {
			mac := strings.ToLower(d["MACAddress"])
			if mac == "" {
				continue
			}
			out = append(out, driver.Device{
				MAC:      mac,
				IP:       d["IPAddress"],
				Hostname: d["HostName"],
				Conn:     conn(mac),
			})
		}
	}
	add(wlan["OBJ_ACCESSDEV_ID"], func(mac string) driver.Conn { return bands[mac] })
	add(lan["OBJ_ACCESSDEV_ID"], func(string) driver.Conn { return driver.ConnWired })
	return out, nil
}

// clientBands maps a client MAC to the Wi-Fi band it is on. Clients whose
// band cannot be worked out are left out.
func (r *Router) clientBands(ctx context.Context) (map[string]driver.Conn, error) {
	if err := r.view(ctx, "lanMgrIpv4"); err != nil {
		return nil, err
	}
	hosts, err := r.menuData(ctx, "Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua", "")
	if err != nil {
		return nil, err
	}
	if err := r.view(ctx, "wlanBasic"); err != nil {
		return nil, err
	}
	radios, err := r.menuData(ctx, "wlan_wlanbasiconoff_lua.lua", "")
	if err != nil {
		return nil, err
	}
	ssids, err := r.menuData(ctx, "wlan_wlansssidconf_lua.lua", "")
	if err != nil {
		return nil, err
	}

	radioBand := map[string]driver.Conn{} // "DEV.WIFI.RD2" -> 5ghz
	for _, rd := range radios["OBJ_WLANSETTING_ID"] {
		switch rd["Band"] {
		case "2.4GHz":
			radioBand[rd["_InstID"]] = driver.Conn24GHz
		case "5GHz":
			radioBand[rd["_InstID"]] = driver.Conn5GHz
		}
	}
	ssidBand := map[string]driver.Conn{} // "SSID5" -> 5ghz
	for _, ap := range ssids["OBJ_WLANAP_ID"] {
		if band, ok := radioBand[ap["WLANViewName"]]; ok {
			ssidBand[ap["Alias"]] = band
		}
	}
	out := map[string]driver.Conn{}
	for _, h := range hosts["OBJ_DHCPHOSTINFO_ID"] {
		if band, ok := ssidBand[h["PhyPortName"]]; ok {
			out[strings.ToLower(h["MACAddr"])] = band
		}
	}
	return out, nil
}
