# Capturing your router's web UI

Lanlord talks to a router the same way the router's own admin page does. To
add support for a router, we need a recording of that page in use. Browsers
save these recordings as HAR files.

**The easy way:** open Lanlord, follow "Learn how to add yours" on the start
page, and click **Record my router**. Lanlord opens your router's page with a
checklist and saves only a cleaned recording, so you need none of the steps
below. Use this guide when the router page does not work inside the recorder.

**Warning: a raw HAR file holds your router password and session cookies.**
Never share it. Run `lanlord report` on it first (step 4) and share only the
`.redacted.har` file it writes.

## 1. Open the developer tools

Open the router's admin page (for example `http://192.168.1.1`) but do not log
in yet.

- **Chrome, Edge, Brave:** press F12 (Cmd+Option+I on a Mac) and open the
  **Network** tab. Tick **Preserve log** and **Disable cache**.
- **Firefox:** press F12 (Cmd+Option+I on a Mac) and open the **Network**
  tab. In the gear menu, turn on **Persist Logs**. Tick **Disable Cache**.
- **Safari:** first turn on Settings > Advanced > "Show features for web
  developers". Then press Cmd+Option+I and open the **Network** tab. Tick
  **Preserve Log**.

Leave the tools open for the whole recording.

## 2. Do these steps on the router page

Do each step once, slowly, and wait for the page to finish loading. Skip any
step your router does not have.

1. Log in.
2. Open the page that shows model and firmware (often "Device information"
   or "Status").
3. Open the list of connected devices.
4. Block one device, then unblock it. Pick a device you can spare for a
   moment, not the computer you are using.
5. Open the MAC filter page.
6. Open the URL or website filter page.
7. Open the DNS or LAN settings page.
8. Export or back up the configuration, if there is a button for it.
9. Log out.

## 3. Save the HAR file

- **Chrome, Edge, Brave:** click the download arrow in the Network tab and
  choose the export that includes sensitive data. Newer Chrome versions ask
  you to allow this in the DevTools settings first. Lanlord needs the cookie
  names to replay the login, and `lanlord report` removes the values.
- **Firefox:** right click any request and choose **Save All As HAR**.
- **Safari:** click **Export** in the Network tab.

## 4. Clean it

```
lanlord report --har router.har
```

This writes `router.redacted.har`. It:

- keeps only requests to the router, and drops images, fonts and styles;
- masks passwords, tokens, cookie values, auth headers and public IP
  addresses;
- keeps the first half of each device MAC address (the maker) and replaces
  the rest;
- removes binary bodies such as an encrypted config export, because secrets
  inside them cannot be found.

It also prints a list of every request the page made. Wi-Fi names and device
names are kept, so read through the file before you share it. Then delete
the original `router.har`.

## 5. Send it

Attach `router.redacted.har` to a GitHub issue with your router's brand,
model, firmware version and ISP.

Want to write the driver yourself instead? A driver is one Lua file, and you
do not need to know Go. Keep the cleaned recording and follow
[Writing a driver](writing-a-driver.md).
