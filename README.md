<p align="center">
  <img src="docs/logo.svg" width="96" height="96" alt="Lanlord logo">
</p>

# Lanlord

**Own your LAN.** One calm dashboard for the router your ISP gave you.

ISP routers hide useful features behind slow, confusing admin pages, and every
brand is different. Lanlord runs on your computer, talks to your router the
way its own admin page does, and gives you one clean dashboard for it.

![Lanlord dashboard in demo mode](docs/screenshot.png)

## What it does

- **Devices:** see who is on your network, name and group devices, get
  alerts for new ones, and block a device for good or for a while.
- **Schedules:** block a group of devices at set times, like the kids'
  phones on school nights.
- **Filters:** MAC filter, website blocking, and family or malware
  blocking through DNS presets.
- **Wi-Fi:** see each network's security, show the password or a QR code to
  join, change the name, password or channel, and turn the guest network on
  or off. A channel scan from your computer finds the quietest channel.
- **Security check:** default admin password, remote management, WPS, weak
  Wi-Fi encryption, an open guest network and UPnP, each with a plain
  explanation and a one-click fix where the router allows it.
- **Network:** speed tests with history, a step by step check that tells you
  whether the problem is your Wi-Fi, your router or your ISP, an outage log
  you can send to your ISP as CSV, and, on routers that answer UPnP, link
  status, traffic and the ports apps have opened.
- **Router:** reboot now or every week, and a flag when the firmware is
  known to be old.
- **Backups:** save and restore the router's config, and roll back any change
  Lanlord made.
- **Guest mode:** no admin password? You can still see devices, run speed
  tests, scan Wi-Fi channels and check your connection.
- **Record my router:** no driver for your router yet? Lanlord records its
  admin page while you click through a short checklist, and saves only a
  cleaned copy you can share so a driver can be built.

What works depends on your router. Lanlord checks each feature on your router
and says plainly what is supported. A demo mode on the start page lets you
try everything on a pretend router.

## Supported routers

See [SUPPORTED_ROUTERS.md](SUPPORTED_ROUTERS.md). The list is short today
because every driver is built from a real capture of that router. If yours is
missing, [help add it](docs/capturing-a-har.md).

## Run it

Lanlord is a single program with no installer. Build it from source with Go
(the version in `go.mod`):

```
git clone https://github.com/kashifkhan0771/lanlord
cd lanlord
make build
./lanlord serve
```

Then open http://127.0.0.1:7171.

No supported router? Click **Demo mode** on the start page to try every
feature on a pretend router. It never touches your real network.

Other commands:

```
./lanlord detect               # find your router and show which driver matches
./lanlord report --har x.har   # clean a browser capture so it is safe to share
./lanlord version
```

## Privacy and safety

- Lanlord only listens on 127.0.0.1, so other devices cannot reach it.
- Your router password is stored in your system keychain, never in a file.
- Lanlord never uploads your data. It only goes online to download the
  public list of device makers (about once a month), to check your connection
  and DNS filters, and to run speed tests (with M-Lab, after you agree).
  Reports to GitHub are only sent if you submit them yourself.
- Lanlord saves a snapshot before every change it makes, so you can roll back.
- It logs in to your router once and never retries a wrong password, so it
  will not lock you out.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Adding a router takes one Lua file
and a capture of its admin page, no Go needed: see
[Writing a driver](docs/writing-a-driver.md).

## Security

Found a security problem in Lanlord? Please report it privately, see
[SECURITY.md](SECURITY.md).

## License

Lanlord is free software under the [GNU General Public License v3.0](LICENSE).
You can use, change and share it. If you share a changed version, including
new drivers, you share its source under the same license.
