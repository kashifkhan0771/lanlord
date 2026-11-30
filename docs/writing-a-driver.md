# Writing a driver

A driver teaches Lanlord how to talk to one family of routers. It replays
the HTTP requests the router's own admin page makes. This guide walks through
building one, with the code that exists in the repository today.

Read the ground rules in [CONTRIBUTING.md](../CONTRIBUTING.md) first. The
most important one: **never guess an endpoint.** Every request a driver makes
must come from a real capture of that router.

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
drivers/<family>/            the driver, one package per router family
drivers/<family>/*_test.go   replay tests
drivers/all/all.go           one blank import per driver
testdata/fixtures/<driver>/<model>/<firmware>/   redacted captures
```

Name the package after the family (for example `huawei`), not one model.
One driver usually covers many models that share a web UI.

## 3. The Router interface

Every driver implements `driver.Router` from `driver/driver.go`:

```go
type Router interface {
	Meta() Meta
	Detect(fp Fingerprint) float64
	SetHost(host string)
	Login(ctx context.Context, creds Credentials) error
	Logout(ctx context.Context) error
	Info(ctx context.Context) (RouterInfo, error)
	Probe(ctx context.Context) (map[CapID]Capability, error)
}
```

- **Detect** scores a `driver.Fingerprint` from 0 to 1 and must not send
  anything to the router. The fingerprint has the login page title, script
  and style file names, form field names, favicon hash, TLS subject, UPnP
  model and the gateway MAC vendor. Combine several clues: a title alone is
  weak, a title plus a script name plus a form field is strong. Scores below
  `detect.MinScore` (0.5) do not count as a match.
- **SetHost** gives the driver the router's address, an IP or hostname that
  may carry a port. The core calls it after picking the driver and before
  every login. Create the driver's `driver.Client` here.
- **Login** runs once. Lanlord never retries a failed login, because many
  routers lock the admin account after a few wrong tries. Return an error
  wrapping the cause when the router refuses the password.
- **Info** reads the exact model and firmware after login.
- **Probe** checks each capability live, read-only, and returns what really
  works on this router.

## 4. Capabilities

Features are separate interfaces. Implement only the ones the capture shows
the router can do. The core checks both the interface and the probed status
before it calls one.

| Capability | Interface | Methods |
|---|---|---|
| `devices` | `DeviceLister` | `ListDevices` |
| `block_device` | `DeviceBlocker` | `BlockMAC`, `UnblockMAC` |
| `mac_filter` | `MACFilterer` | `GetMACFilter`, `SetMACFilter` |
| `site_filter` | `SiteFilterer` | `GetSiteFilter`, `SetSiteFilter` |
| `dns` | `DNSConfigurer` | `GetDNS`, `SetDNS` |
| `config_backup` | `ConfigBackuper` | `ExportConfig`, `ImportConfig` |

Report limits in `Capability.Limits` (for example
`{"max_entries": 32}`) and explain a partial status in `Capability.Note`.
Return `driver.ErrListFull` when a list on the router is full.

The fake driver in `drivers/fake` implements all of these and is the best
example to read.

## 5. Talking to the router

Use `driver.NewClient(host)` for every request. It only connects to that
host, follows redirects only within it, accepts the router's self-signed
certificate, keeps cookies, and has timeouts. Never use `http.DefaultClient`.

Build the client in `SetHost`, from the host without its port. The ZTE
driver in `drivers/zte` is a complete real example.

## 6. Replay tests

Copy the redacted capture into `testdata/fixtures/<driver>/<model>/<firmware>/`
and test against it with `driver/drivertest`:

```go
func TestLogin(t *testing.T) {
	srv := drivertest.Replay(t, "../../testdata/fixtures/acme/x100/1.0/login.har")
	// point the driver at srv.URL, then log in and read
}
```

`Replay` answers each request with the recorded response. It ignores
jQuery's `_` cache buster parameter, so a driver can send a fresh timestamp
like the router's pages do. A request that is
not in the capture fails the test, which is how the "never guess" rule is
enforced. Test every capability you implement this way.

## 7. Meta and the supported list

Fill in `Meta()`:

```go
driver.Meta{
	ID:     "acme",
	Vendor: "Acme",
	Models: []driver.Model{{
		Name:      "X100",
		Firmware:  []string{"1.0.3"},
		ISPs:      []string{"Example ISP"},
		Status:    driver.Experimental,
		LastCheck: "2026-11-30",
	}},
	Caps: map[driver.CapID]driver.Capability{
		driver.CapDevices: {Status: driver.Supported},
	},
}
```

Status starts at `Experimental`. A maintainer moves it to `Verified` after
testing on real hardware, and "Works on my router" reports move it to
`CommunityTested`.

## 8. Register and generate

Register the driver in an `init` function:

```go
func init() { driver.Register("acme", func() driver.Router { return New() }) }
```

Add a blank import to `drivers/all/all.go`, then run:

```
go generate ./...
```

This rebuilds `SUPPORTED_ROUTERS.md` and `routers.json`. Commit both. CI
fails when they are out of date. The in-app Supported routers page reads the
same Meta, so it updates on its own.

## 9. Before you open a pull request

- `make lint` and `make test` pass.
- Every request the driver makes is in a fixture.
- No passwords, cookies, serial numbers or full MAC addresses in fixtures.
- `go generate ./...` was run and the generated files are committed.
