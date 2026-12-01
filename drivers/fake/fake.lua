-- The fake router: a pretend router for demo mode and tests. It keeps all
-- its state in this script and never sends anything over the network.
--
-- It is also the reference driver: it implements every capability, so it
-- shows how each function is called and what it returns. Real drivers do
-- the same work with http.get and http.post.
--
-- config is set by drivers/fake/fake.go:
--   config.declared  capabilities the meta declares
--   config.probed    capabilities probe() finds live
--   config.host_mac  the MAC of "this computer"

meta = {
  id = "fake",
  vendor = "Lanlord",
  models = {{ name = "Fake Router FR-1", firmware = {"1.0.0"}, status = "experimental" }},
  caps = config.declared,
}

detect = {
  { title = "Lanlord Fake Router", score = 1 },
}

-- State ---------------------------------------------------------------------

local logged_in = false
local login_attempts = 0
local boots = 0

local devices = {
  { mac = config.host_mac,    ip = "192.168.1.10", hostname = "my-laptop",   conn = "5ghz" },
  { mac = "a4:83:e7:11:22:33", ip = "192.168.1.11", hostname = "iPhone",      conn = "5ghz" },
  { mac = "da:a1:19:44:55:66", ip = "192.168.1.12", hostname = "Pixel-8",     conn = "5ghz" },
  { mac = "fc:a6:67:01:02:03", ip = "192.168.1.13", hostname = "echo-dot",    conn = "2.4ghz" },
  { mac = "b8:27:eb:aa:bb:cc", ip = "192.168.1.14", hostname = "raspberrypi", conn = "wired" },
  { mac = "00:1a:11:de:ad:01", ip = "192.168.1.15", hostname = "chromecast",  conn = "2.4ghz" },
  { mac = "4c:cc:6a:12:34:56", ip = "192.168.1.16", hostname = "desktop-pc",  conn = "wired" },
  { mac = "6e:0b:5f:77:88:99", ip = "192.168.1.17", hostname = "",            conn = "2.4ghz" },
}

local filter = { mode = "off", entries = {} }
local sites = {}

-- What the fake ISP hands out, from the documentation IP range.
local function isp_dns() return { mode = "auto", servers = {"203.0.113.53", "203.0.113.54"} } end
local dns = isp_dns()

local wifi = {
  { id = "main-2g", band = "2.4ghz", ssid = "FakeNet",       password = "fakenet-secret", security = "wpa/wpa2", channel = 6,  enabled = true },
  { id = "main-5g", band = "5ghz",   ssid = "FakeNet-5G",    password = "fakenet-secret", security = "wpa2",     channel = 36, enabled = true },
  { id = "guest",   band = "2.4ghz", ssid = "FakeNet-Guest", password = "",               security = "open",     channel = 6,  enabled = false, guest = true },
}

-- The fake starts with the risky settings many ISP routers ship with.
local security = { wps = true, remote_admin = false, upnp = true, default_password = true }

-- Helpers -------------------------------------------------------------------

local function contains(list, v)
  for _, e in ipairs(list) do if e == v then return true end end
  return false
end

local function without(list, v)
  local out = {}
  for _, e in ipairs(list) do if e ~= v then out[#out + 1] = e end end
  return out
end

local function copy(list)
  local out = {}
  for i, e in ipairs(list) do out[i] = e end
  return out
end

-- cap returns the live state of a capability: probed wins over declared.
local function cap(id)
  return (config.probed and config.probed[id]) or (config.declared and config.declared[id]) or {}
end

-- check fails when not logged in or when the preset does not support id.
local function check(id)
  if not logged_in then fail("not_logged_in") end
  local s = cap(id).status
  if s ~= "supported" and s ~= "partial" then fail("unsupported") end
end

local function max_entries(id)
  local limits = cap(id).limits
  return limits and limits.max_entries or 0
end

local function add_entry(mac)
  if contains(filter.entries, mac) then return end
  local limit = max_entries("mac_filter")
  if limit > 0 and #filter.entries >= limit then fail("list_full") end
  filter.entries[#filter.entries + 1] = mac
end

local function allowed(mac)
  if filter.mode == "blocklist" then return not contains(filter.entries, mac) end
  if filter.mode == "allowlist" then return contains(filter.entries, mac) end
  return true
end

local function is_ipv4(s)
  local a, b, c, d = s:match("^(%d+)%.(%d+)%.(%d+)%.(%d+)$")
  if not a then return false end
  for _, n in ipairs({a, b, c, d}) do
    if #n > 1 and n:sub(1, 1) == "0" then return false end
    if tonumber(n) > 255 then return false end
  end
  return true
end

-- Session -------------------------------------------------------------------

function login(user, pass)
  login_attempts = login_attempts + 1
  if user ~= "admin" or pass ~= "lanlord" then fail("bad_login") end
  logged_in = true
end

function logout()
  logged_in = false
end

function info()
  if not logged_in then fail("not_logged_in") end
  return { vendor = "Lanlord", model = "Fake Router FR-1", hardware = "rev A", firmware = "1.0.0", isp = "Example ISP" }
end

function probe()
  if not logged_in then fail("not_logged_in") end
  return config.probed or {}
end

-- Devices and MAC filter ------------------------------------------------------

-- Like most routers, it only lists connected devices, so blocked ones disappear.
function list_devices()
  check("devices")
  local out = {}
  for _, d in ipairs(devices) do
    if allowed(d.mac) then out[#out + 1] = d end
  end
  return out
end

-- Blocking is a MAC filter entry, the way ISP routers usually do it.
function block_mac(mac)
  check("block_device")
  mac = mac:lower()
  if filter.mode == "allowlist" then
    filter.entries = without(filter.entries, mac)
    return
  end
  if filter.mode == "off" then filter = { mode = "blocklist", entries = {} } end
  add_entry(mac)
end

function unblock_mac(mac)
  check("block_device")
  mac = mac:lower()
  if filter.mode == "blocklist" then
    filter.entries = without(filter.entries, mac)
  elseif filter.mode == "allowlist" then
    add_entry(mac)
  end
end

function get_mac_filter()
  check("mac_filter")
  return { mode = filter.mode, entries = copy(filter.entries) }
end

-- It enforces the preset's modes and entry limit like a real router would.
function set_mac_filter(f)
  check("mac_filter")
  local entries = f.entries or {}
  local modes = cap("mac_filter").limits and cap("mac_filter").limits.modes or {}
  if f.mode ~= "off" and not contains(modes, f.mode) then
    error("fake: mode " .. tostring(f.mode) .. " not supported")
  end
  local limit = max_entries("mac_filter")
  if limit > 0 and #entries > limit then fail("list_full") end
  local lower = {}
  for i, e in ipairs(entries) do lower[i] = e:lower() end
  filter = { mode = f.mode, entries = lower }
end

-- Site filter and DNS -------------------------------------------------------

function get_site_filter()
  check("site_filter")
  return copy(sites)
end

function set_site_filter(domains)
  check("site_filter")
  domains = domains or {}
  local limit = max_entries("site_filter")
  if limit > 0 and #domains > limit then fail("list_full") end
  local out = {}
  for i, d in ipairs(domains) do out[i] = d:lower() end
  sites = out
end

function get_dns()
  check("dns")
  return { mode = dns.mode, servers = copy(dns.servers) }
end

-- Like most routers it takes one or two IPv4 servers in manual mode.
function set_dns(c)
  check("dns")
  if c.mode == "auto" then
    dns = isp_dns()
    return
  end
  if c.mode ~= "manual" then error("fake: unknown DNS mode " .. tostring(c.mode)) end
  local servers = c.servers or {}
  if #servers == 0 or #servers > 2 then
    error("fake: need 1 or 2 DNS servers, got " .. #servers)
  end
  for _, s in ipairs(servers) do
    if not is_ipv4(s) then error("fake: " .. s .. " is not an IPv4 address") end
  end
  dns = { mode = "manual", servers = copy(servers) }
end

-- Config backup ----------------------------------------------------------------

-- Every fake config file starts with this, like real firmware headers do.
local CONFIG_MAGIC = "FAKECFG1"

-- The body is base64, so it looks as opaque as a real encrypted ISP config.
function export_config()
  check("config_backup")
  local body = json.encode({ filter = filter, sites = sites, dns = dns })
  return CONFIG_MAGIC .. base64.encode(body)
end

function import_config(data)
  check("config_backup")
  if data:sub(1, #CONFIG_MAGIC) ~= CONFIG_MAGIC then
    error("fake: not a config file for this router")
  end
  local ok, c = pcall(function() return json.decode(base64.decode(data:sub(#CONFIG_MAGIC + 1))) end)
  if not ok or type(c) ~= "table" then error("fake: config file is damaged") end
  filter = c.filter or { mode = "off", entries = {} }
  filter.entries = filter.entries or {}
  sites = c.sites or {}
  dns = c.dns or isp_dns()
end

-- Reboot ---------------------------------------------------------------------

-- Like a real router, a reboot ends the session.
function reboot()
  check("reboot")
  boots = boots + 1
  logged_in = false
end

-- Wi-Fi ------------------------------------------------------------------------

function get_wifi()
  check("wifi")
  return wifi
end

function set_wifi(n)
  check("wifi")
  for i, w in ipairs(wifi) do
    if w.id == n.id then
      if w.guest then check("guest_wifi") end
      -- The band and guest flag are fixed by the hardware.
      n.band, n.guest = w.band, w.guest
      wifi[i] = n
      return
    end
  end
  error("fake: no such Wi-Fi network")
end

-- Security ---------------------------------------------------------------------

function get_security()
  check("security")
  return security
end

-- Only the settings given change, and never default_password.
function set_security(s)
  check("security")
  for _, k in ipairs({"wps", "remote_admin", "upnp"}) do
    if s[k] ~= nil then security[k] = s[k] end
  end
end

-- Test hooks, called by drivers/fake/fake.go. A real driver has none. ------------

function test_login_attempts() return login_attempts end
function test_boots() return boots end
function test_wifi_state() return wifi end
function test_security_state() return security end
function test_join(d) devices[#devices + 1] = d end
