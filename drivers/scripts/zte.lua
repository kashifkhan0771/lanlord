-- ZTE home gateways with the "F" series web UI, such as the F1611A that
-- PTCL ships in Pakistan.
--
-- The web UI talks to the router through one endpoint, "/", routed by query
-- parameters: "_type=loginData" for the session, "_type=menuView" for page
-- HTML and "_type=menuData" for the data a page shows, as XML. This driver
-- sends the same requests in the same order as the router's own pages, as
-- recorded in testdata/fixtures/zte.

meta = {
  id = "zte",
  vendor = "ZTE",
  models = {{
    name = "F1611A",
    firmware = {"V1.0.11P2N10"},
    isps = {"PTCL"},
    status = "experimental",
    last_check = "2026-11-30",
  }},
  caps = {
    devices = { status = "supported" },
  },
}

-- The login form field names and the script names are the strongest clues,
-- since the page title is the model name and differs per model.
detect = {
  { form_fields = {"Frm_Username", "Frm_Password", "_sessionTOKEN"}, score = 0.6 },
  { assets = {"common_lib.js"}, score = 0.2 },
  { assets = {"jsencrypt.min.js", "crypto-js.min.js"}, score = 0.1 },
  { mac_vendor = "zte", score = 0.1 },
}

-- token is the page's _sessionTmpToken, which the router wants back on
-- logout. nil when not logged in.
local token

-- Requests ----------------------------------------------------------------------

-- Every request carries the headers the router's pages send.
local function headers()
  return { headers = { ["X-Requested-With"] = "XMLHttpRequest", ["Referer"] = http.base() .. "/" } }
end

local function get(path) return http.get(path, headers()) end

local function post(path, form)
  local opts = headers()
  opts.headers["Content-Type"] = "application/x-www-form-urlencoded; charset=UTF-8"
  return http.post(path, form, opts)
end

-- buster is jQuery's "_" cache buster: the time in milliseconds.
local function buster() return string.format("%d", time.now_ms()) end

local function trim(s) return (s:gsub("^%s+", ""):gsub("%s+$", "")) end

-- XML -----------------------------------------------------------------------------

-- objects reads a menuData answer:
--
--   <ajax_response_xml_root>
--     <IF_ERRORSTR>SUCC</IF_ERRORSTR>
--     <OBJ_DEVINFO_ID><Instance>
--       <ParaName>ModelName</ParaName><ParaValue>F1611A</ParaValue>
--     </Instance></OBJ_DEVINFO_ID>
--   </ajax_response_xml_root>
--
-- into { OBJ_DEVINFO_ID = { { ModelName = "F1611A" } } }.
local function objects(body, tag)
  local out = {}
  for _, el in ipairs(xml.parse(body).children) do
    if el.name == "IF_ERRORSTR" then
      local e = trim(el.text)
      if e ~= "" and e ~= "SUCC" then error("zte: read " .. tag .. ": router error " .. e) end
    elseif el.name:sub(1, 4) == "OBJ_" then
      local list = out[el.name] or {}
      for _, inst in ipairs(el.children) do
        if inst.name == "Instance" then
          local fields, name = {}, nil
          for _, p in ipairs(inst.children) do
            if p.name == "ParaName" then name = p.text
            elseif p.name == "ParaValue" and name then fields[name] = p.text end
          end
          list[#list + 1] = fields
        end
      end
      out[el.name] = list
    end
  end
  return out
end

-- root_text reads an answer like <ajax_response_xml_root>123</ajax_response_xml_root>.
local function root_text(body)
  local s = trim(xml.parse(body).text)
  if s == "" then error("zte: empty answer") end
  return s
end

-- Session ---------------------------------------------------------------------------

-- take_token keeps the session token a page sets, if it sets one. A page can
-- assign it more than once (the main page sets an initial value in its head
-- and the real one further down), and the browser ends up with the last.
local function take_token(page)
  local all = re.find_all(page, [[_sessionTmpToken\s*=\s*"((?:\\x[0-9a-fA-F]{2})+)"]])
  if #all == 0 then return false end
  token = all[#all][1]:gsub("\\x(%x%x)", function(h) return string.char(tonumber(h, 16)) end)
  return true
end

-- view loads a page's HTML the way the menu does. Every page carries a new
-- session token that replaces the last one, and the router only accepts the
-- newest on logout.
local function view(tag)
  take_token(get("/?_type=menuView&_tag=" .. tag .. "&Menu3Location=0&_=" .. buster()))
end

-- menu_data loads one data request. extra is added to the query before the
-- cache buster, as the pages do.
local function menu_data(tag, extra)
  return objects(get("/?_type=menuData&_tag=" .. tag .. (extra or "") .. "&_=" .. buster()), tag)
end

-- login does what the login page does: load the page for the cookies, read
-- the session and login tokens, and post the password as
-- SHA-256(password + login token).
function login(user, pass)
  token = nil
  get("/")
  local entry = json.decode(get("/?_type=loginData&_tag=login_entry"))
  if (entry.lockingTime or 0) > 0 then
    error(string.format("zte: the router has locked the login for %d seconds after failed attempts", entry.lockingTime))
  end
  local login_token = root_text(get("/?_type=loginData&_tag=login_token&_=" .. buster()))

  -- Same field order as the login page posts them.
  local res = json.decode(post("/?_type=loginData&_tag=login_entry", {
    {"action", "login"},
    {"Password", crypto.sha256_hex(pass .. login_token)},
    {"Username", user},
    {"_sessionTOKEN", entry.sess_token},
  }))
  if not res.login_need_refresh then
    local msg = trim((res.loginErrMsg or "") .. " " .. (res.promptMsg or ""))
    fail("bad_login", msg)
  end

  -- The page reloads after login and carries the token used from then on.
  if not take_token(get("/")) then
    error("zte: logged in, but the page has no session token")
  end
end

function logout()
  if not token then return end
  local form = {{"IF_LogOff", "1"}, {"_sessionTOKEN", token}}
  token = nil
  local res = json.decode(post("/?_type=loginData&_tag=logout_entry", form))
  if res.need_refresh ~= true then
    -- The page says "This page has expired" here: the token was stale.
    error("zte: the router did not confirm the logout (it answered " .. json.encode(res) .. ")")
  end
end

-- info reads Management & Diagnosis > Status.
function info()
  if not token then fail("not_logged_in") end
  view("statusMgr")
  local dev = menu_data("devmgr_statusmgr_lua.lua").OBJ_DEVINFO_ID
  dev = dev and dev[1] or {}
  if (dev.ModelName or "") == "" then error("zte: the status page has no model name") end
  local vendor = dev.ManuFacturer
  if vendor == nil or vendor == "" then vendor = "ZTE" end
  return { vendor = vendor, model = dev.ModelName, hardware = dev.HardwareVer, firmware = dev.SoftwareVer }
end

-- Devices ---------------------------------------------------------------------------

-- client_bands maps a client MAC to the Wi-Fi band it is on. The DHCP table
-- names the SSID a client is on ("SSID5"), the SSID settings name the radio
-- of each SSID ("DEV.WIFI.RD2") and the radio settings name the band of each
-- radio ("5GHz"). Clients whose band cannot be worked out are left out.
local function client_bands()
  view("lanMgrIpv4")
  local hosts = menu_data("Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua").OBJ_DHCPHOSTINFO_ID or {}
  view("wlanBasic")
  local radios = menu_data("wlan_wlanbasiconoff_lua.lua").OBJ_WLANSETTING_ID or {}
  local ssids = menu_data("wlan_wlansssidconf_lua.lua").OBJ_WLANAP_ID or {}

  local radio_band = {} -- "DEV.WIFI.RD2" -> "5ghz"
  for _, rd in ipairs(radios) do
    if rd.Band == "2.4GHz" then radio_band[rd._InstID] = "2.4ghz"
    elseif rd.Band == "5GHz" then radio_band[rd._InstID] = "5ghz" end
  end
  local ssid_band = {} -- "SSID5" -> "5ghz"
  for _, ap in ipairs(ssids) do
    if ap.Alias and radio_band[ap.WLANViewName] then ssid_band[ap.Alias] = radio_band[ap.WLANViewName] end
  end
  local out = {}
  for _, h in ipairs(hosts) do
    if h.MACAddr and ssid_band[h.PhyPortName] then out[h.MACAddr:lower()] = ssid_band[h.PhyPortName] end
  end
  return out
end

-- list_devices reads the home page, which lists Wi-Fi and wired clients
-- separately. The band of a Wi-Fi client is not in that list, so it is
-- joined from three other pages, as the UI itself shows it.
function list_devices()
  if not token then fail("not_logged_in") end
  view("homePage")
  local wlan = menu_data("wlan_homepage_lua.lua", "&InstNum=5").OBJ_ACCESSDEV_ID or {}
  local lan = menu_data("accessdev_homepage_lua.lua", "&InstNum=5").OBJ_ACCESSDEV_ID or {}
  local bands = client_bands()

  local out = {}
  local function add(list, conn)
    for _, d in ipairs(list) do
      local mac = (d.MACAddress or ""):lower()
      if mac ~= "" then
        out[#out + 1] = { mac = mac, ip = d.IPAddress, hostname = d.HostName, conn = conn(mac) }
      end
    end
  end
  add(wlan, function(mac) return bands[mac] end)
  add(lan, function() return "wired" end)
  return out
end

-- probe checks the device list, the only capability recorded so far.
function probe()
  local ok, err = pcall(list_devices)
  if not ok then
    if type(err) == "table" then err = err.message ~= "" and err.message or err.code end
    return { devices = { status = "unsupported", note = tostring(err) } }
  end
  return { devices = { status = "supported" } }
end
