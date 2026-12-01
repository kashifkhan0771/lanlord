# Writing a driver

A driver teaches Lanlord how to talk to one family of routers. It replays
the HTTP requests the router's own admin page makes. A driver is **one Lua
file**. You do not need to know Go: Lanlord's Go code loads the file, runs it
in a sandbox and does everything else.

Read the ground rules in [CONTRIBUTING.md](../CONTRIBUTING.md) first. The
most important one: **never guess an endpoint.** Every request a driver makes
must come from a real capture of that router.

The two drivers in the repository are the best examples:

- [`drivers/scripts/zte.lua`](../drivers/scripts/zte.lua) talks to a real
  router: login with a hashed password, a session token, XML pages.
- [`drivers/fake/fake.lua`](../drivers/fake/fake.lua) is the demo router. It
  keeps its state in memory instead of using HTTP, but it implements every
  capability, so it shows each function's arguments and return values.

## 1. Get a capture

You need a recording of the router's web UI in use. The easiest way is
**Record my router** in Lanlord: it saves a cleaned capture where every
request carries a `comment` like `"step: devices"`, so you can see which
requests belong to which feature. Otherwise follow
[Capturing your router's web UI](capturing-a-har.md), then clean it:

```
lanlord report --har router.har
```

This writes `router.redacted.har` and prints every request the page made.
That list is your map of the router's API.

## 2. Where things go

```
drivers/scripts/<family>.lua                       the driver
testdata/fixtures/<id>/<model>/<firmware>/*.har    redacted captures
testdata/fixtures/<id>/<model>/<firmware>/*.expected.json
                                                   what the driver reads from each capture
```

Name the file after the router family (for example `huawei.lua`), not one
model. One driver usually covers many models that share a web UI. Every
`.lua` file in `drivers/scripts` is built into Lanlord and registered on its
own, so there is nothing else to edit.

## 3. The shape of a driver

```lua
meta = {
  id = "acme",                     -- lower case letters, digits and dashes
  vendor = "Acme",
  models = {{
    name = "X100",
    firmware = {"1.0.3"},
    isps = {"Example ISP"},
    status = "experimental",
    last_check = "2026-11-30",     -- YYYY-MM-DD
  }},
  caps = {
    devices = { status = "supported" },
  },
}

detect = {
  { form_fields = {"acme_user", "acme_pass"}, score = 0.6 },
  { assets = {"acme-login.js"}, score = 0.3 },
  { mac_vendor = "acme", score = 0.1 },
}

-- scheme = "https"                -- only if the admin page is HTTPS only

local token                        -- file level locals keep the session

function login(user, pass) ... end
function logout() ... end
function info() ... end
function list_devices() ... end
```

### meta

`meta` lists the models the driver knows. It is the source of the supported
routers list. Model `status` is one of `experimental`, `community_tested`,
`verified` or `detected_only`. New drivers start at `experimental`. A
maintainer moves a model to `verified` after testing on real hardware, and
"Works on my router" reports move it to `community_tested`. Add
`old_firmware = {...}` to flag versions known to be outdated.

`caps` declares each capability as `supported`, `partial` or `unsupported`.
Add `limits` (for example `limits = { max_entries = 32 }`) and a `note` that
explains a partial or unsupported status to the user.

Lanlord checks the file when it loads: a capability declared `supported` or
`partial` must have its functions (see section 5), or the build fails.

### detect

`detect` scores the router's login page without logging in or sending
anything. Each rule adds its `score` when **all** of its conditions match,
and the total is capped at 1. Scores below 0.5 do not count as a match.

| Condition | Matches when |
|---|---|
| `title` | the login page title is exactly this |
| `title_contains` | the title contains this (any case) |
| `server_contains` | the HTTP `Server` header contains this (any case) |
| `form_fields` | every listed input name or id is on the login page |
| `assets` | every listed script or style file name is on the login page |
| `mac_vendor` | the gateway's MAC vendor contains this (any case) |
| `ssdp_manufacturer`, `ssdp_model` | the UPnP description contains this (any case) |
| `tls_subject` | the certificate subject contains this (any case) |

`lanlord detect --json` prints all of these for your router. Combine
several clues: a title alone is weak, a form field plus a script name is
strong.

## 4. Required functions

- **`login(user, pass)`** runs once. Lanlord never retries a failed login,
  because many routers lock the admin account after a few wrong tries. When
  the router refuses the password, call `fail("bad_login", message)`.
- **`logout()`** ends the session.
- **`info()`** returns `{ vendor, model, hardware, firmware, isp }` read from
  the router. Leave out what the router does not show.
- **`probe()`** (optional) checks capabilities live, read only, and returns a
  table like `caps` in `meta`. What it returns wins over `meta`. Without it,
  `meta` is used as it is.

Functions that need a login should start with
`if not token then fail("not_logged_in") end`.

## 5. Capabilities

Define only the functions the capture shows the router can do. A function
you leave out tells Lanlord the feature is not supported.

| Capability | Functions | Arguments and return values |
|---|---|---|
| `devices` | `list_devices()` | returns a list of `{ mac, ip, hostname, conn }`. `conn` is `"wired"`, `"2.4ghz"`, `"5ghz"`, `"6ghz"` or nil |
| `block_device` | `block_mac(mac)`, `unblock_mac(mac)` | |
| `mac_filter` | `get_mac_filter()`, `set_mac_filter(f)` | `{ mode, entries }`. `mode` is `"off"`, `"blocklist"` or `"allowlist"` |
| `site_filter` | `get_site_filter()`, `set_site_filter(domains)` | a list of domains |
| `dns` | `get_dns()`, `set_dns(c)` | `{ mode, servers }`. `mode` is `"auto"` or `"manual"` |
| `config_backup` | `export_config()`, `import_config(data)` | the router's config file as a string |
| `reboot` | `reboot()` | |
| `wifi`, `guest_wifi` | `get_wifi()`, `set_wifi(n)` | `{ id, band, ssid, password, security, channel, enabled, hidden, guest }`. `security` is one of `open`, `wep`, `wpa`, `wpa/wpa2`, `wpa2`, `wpa2/wpa3`, `wpa3` |
| `security` | `get_security()`, `set_security(s)` | `{ wps, remote_admin, upnp, default_password }`, each true, false or nil when unknown. `set_security` changes only the fields that are set |

Field names are the same as in Lanlord's API. A field Lanlord does not know
is an error, so a typo fails loudly. Lanlord also checks the values:
MAC addresses (returned in any case and with `:` or `-`, Lanlord stores
them in lower case with colons), IP addresses, modes and bands.

When a list on the router is full, call `fail("list_full", message)`.

## 6. What a script can use

Scripts run in a sandbox. The Lua 5.1 basics (`string`, `table`, `math`,
`pairs`, `pcall`, ...) are there. Files, the operating system, `require`,
`load` and the `debug` library are not. A call that runs longer than two
minutes is stopped.

| Function | What it does |
|---|---|
| `http.get(path [, opts])` | GET a path on the router, like `"/status.cgi?x=1"`. Returns the body. Any status other than 2xx raises an error |
| `http.post(path, body [, opts])` | POST. `body` is a list of `{name, value}` pairs (a form, sent in that order), a table of `name = value` (a form, sorted by name) or a string |
| `opts` | `{ headers = { ["X-Requested-With"] = "XMLHttpRequest" } }` |
| `http.base()` | the router's base URL, like `"http://192.168.1.1"`, for headers such as `Referer` |
| `json.decode(s)`, `json.encode(v)` | JSON |
| `xml.parse(s)` | the root element as `{ name, attrs, text, children }`. `text` is the element's own text |
| `re.match(s, pattern)` | the first match's groups as a list (or the whole match when there are no groups), or nil. Patterns use [Go's syntax](https://pkg.go.dev/regexp/syntax) |
| `re.find_all(s, pattern)` | a list with the groups of every match |
| `crypto.sha256_hex(s)`, `crypto.md5_hex(s)` | hashes, as lower case hex |
| `base64.encode(s)`, `base64.decode(s)` | base64 |
| `hex.encode(s)`, `hex.decode(s)` | hex |
| `url.encode(s)` | escape a value for a query string |
| `time.now_ms()` | the time in milliseconds, for cache busters |
| `log.debug(...)`, `print(...)` | debug log. Secrets are masked, but do not log passwords anyway |
| `fail(code [, message])` | raise one of `bad_login`, `not_logged_in`, `unsupported`, `list_full` |
| `error(message)` | any other error. The file and line are added for you |

The `http` functions only reach the router. They follow redirects only on
the router, accept its self-signed certificate and keep its cookies. They
cannot be used while the file loads, only inside the functions above.

Keep state, such as a session token, in `local` variables at the top of the
file. Each router Lanlord talks to gets its own copy of the script.

## 7. Test it against the capture

Copy the redacted capture to
`testdata/fixtures/<id>/<model>/<firmware>/session.har`, then run:

```
go test ./drivers/scripts -run TestCaptures -update
```

This replays the capture, calls `login`, `info`, `probe` and the read
function of every supported capability, then `logout`, and writes what the
driver read to `session.expected.json` next to the capture. Check that file
by hand: it is what users will see. From then on, `make test` fails if the
driver reads anything different.

The replay answers each request with the recorded response. It ignores
jQuery's `_` cache buster parameter, so a driver can send a fresh timestamp
like the router's pages do. A request that is not in the capture fails the
test, which is how the "never guess" rule is enforced. A driver without a
capture is skipped by this test, so a reviewer will ask for one.

Write functions (`set_*`, `block_mac`, `reboot`, ...) are not called by this
test. Record them in the capture too, so a reviewer can check the driver
sends what the router's own page sends.

To test something the capture cannot show, write a Go test next to
`drivers/scripts/zte_test.go`. It can append test functions to the file,
which can then call the file's `local` functions.

## 8. Generate the supported list

```
go generate ./...
```

This rebuilds `SUPPORTED_ROUTERS.md` and `routers.json` from `meta`. Commit
both. CI fails when they are out of date. The in-app Supported routers page
reads the same `meta`, so it updates on its own.

## 9. Before you open a pull request

- `make lint` and `make test` pass.
- Every request the driver makes is in a capture.
- No passwords, cookies, serial numbers or full MAC addresses in captures.
- `session.expected.json` was checked by hand.
- `go generate ./...` was run and the generated files are committed.
