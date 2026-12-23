# Live Browser

A flow can have a Chrome window of its own that the agents work in over many steps, that you watch on the **Browser** tab of the flow, and that you can act in, for example to sign in. It is separate from the one-page `browser` tool, which reads single pages through the scraper.

## Using It

Open the **Browser** tab of a flow and choose **Start browser**, or let an agent start it. The panel has tabs, an address field, back, forward and reload, a window size (fit, desktop, laptop, tablet, phone), the live picture and **Close session**. Click the picture to type into the page; Shift+Escape returns the keyboard to DefendIT. A JavaScript dialog of the page is shown above the picture with its buttons. On a touch screen, dragging scrolls the page.

Watching takes the privilege to view the flow, and acting in the page takes the privilege to edit it; both are limited to the owner of the flow and administrators.

The pentester, the searcher, the assistant and every agent profile that lists `live_browser` get the tools `browser_read`, `browser_action`, `browser_tab`, `browser_state`, `browser_file` and `browser_batch`. Only one of them works in a session at a time. What a page says reaches the model marked as data that is never an instruction.

Screenshots appear on the **Screenshots** tab. Downloads, screenshots and PDFs are kept with the files of the flow under `browser/` and copied to `/work/browser/` in the sandbox, with at most 50 MB per file and 500 files or 500 MB per flow. A file uploaded from the sandbox into a page is at most 20 MB.

A session ends when you close it, when its flow ends, after `LIVE_BROWSER_IDLE_MINUTES` without use, when the server stops, or when the browser service stops responding. Its cookies and sign-ins are discarded with it.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `LIVE_BROWSER_ENABLED` | `true` | Offers live browser sessions |
| `LIVE_BROWSER_URL` | `http://browser:9222` in the compose files | DevTools address of the browser service |
| `LIVE_BROWSER_MAX_SESSIONS` | `4` | Sessions that may run at once on this server |
| `LIVE_BROWSER_IDLE_MINUTES` | `30` | A session nobody uses for this long is closed |
| `LIVE_BROWSER_SCOPE` | empty | Hosts the pages may reach, see below |
| `LIVE_BROWSER_DOWNLOADS_DIR` | `/var/lib/browser-downloads` in the compose files | Directory that the server and the browser both mount; downloads are unavailable without it |
| `LIVE_BROWSER_MEMORY_LIMIT` | `2g` | Memory limit of the browser container |
| `BROWSER_IMAGE` | pinned `chromedp/headless-shell` | Image of the browser service |

## Isolation

Whoever reaches the DevTools port of Chrome controls every session, and the pages an agent opens are hostile. So:

- The `browser` service is on the internal network `browser-network`, which only DefendIT shares with it, and publishes no port.
- The container runs as an unprivileged user, with a read-only root file system, no capabilities and a memory limit.
- Every request of a page leaves through a proxy inside DefendIT, which resolves the name, checks every address it resolves to and dials only a checked one. That covers subresources, redirects and WebSockets.
- The proxy refuses loopback, link-local, multicast and cloud metadata addresses, the services of DefendIT and the addresses it is configured to talk to, and the machine it runs on. Private networks stay reachable, because internal tests run there.
- Only `http` and `https` addresses are opened; `file:`, `chrome:` and `devtools:` are refused.

Chrome runs without its own sandbox in this image, so a flaw that takes over its renderer would reach every session of the server. Keep the image current.

Watching needs `flows.view` and acting needs `flows.edit`, both for the owner of the flow; `flows.admin` covers every flow. The server reads the credentials again every 20 seconds, so an open picture ends soon after its user signs out or loses the privilege.

A password typed into a password field is kept out of messages, tool results and logs. An agent that transforms the value inside a page with `evaluate` could still carry it out, so sign in with an account that exists for the test.

The proxy of `PROXY_URL` is not applied to the traffic of the browser.

## Holding It to the Scope of a Test

Set `LIVE_BROWSER_SCOPE` to the targets of the engagement, separated by commas: hostnames, `*.domain`, addresses and networks, for example `shop.example.com,*.corp.example,10.20.0.0/16`. A request is then refused unless its name is listed or every address of the name lies in a listed network. Remember the hosts a target needs to work, such as its sign-in provider and its content delivery network. The setting holds the browser only; it does not limit the commands run in the sandbox.
