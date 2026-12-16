<div align="center">

# no403

**Claude Code, Gemini and your dev tools from Iran, with one command.**

*Your VPN is on, and you still get 403. no403 tells you exactly why, then fixes it.*

</div>

```
$ no403
✔ VPN client found on 127.0.0.1:12334
✔ WARP is up: Google now sees 2a09:bac5:2809:1c82::2d7:4c (DE, Cloudflare)
✔ system proxy → 127.0.0.1:12335 (browsers, desktop apps)
✔ new terminals, editors, git, gradle → 127.0.0.1:12335

Ready.  Google (Gemini, AI Studio, Play Console...) via WARP, everything else via 127.0.0.1:12334.
Keep this running. Ctrl+C puts everything back.
```

Connect your VPN client, run `no403`, and your browser, terminal, git and Gradle all work. Gemini stops saying "not available in your country". Press Ctrl+C and everything goes back to how it was.

```
$ no403 doctor

Local VPN / proxy clients
 › Hiddify            :12334  http+socks5  →  95.217.1.1  Germany  Hetzner Online GmbH  [datacenter]

Services                  direct                via Hiddify :12334
  npm                     ✔ ok 240ms            ✔ ok 350ms
  Docker Hub              ✘ blocked 403         ✔ ok 720ms
  Google Maven (Android)  ✘ blocked 403         ✔ ok 280ms
  Gemini API              ✘ blocked 403         ✘ blocked 403
  ...

Diagnosis
  ✘ Your VPN works, but only for apps that use the system proxy
    Hiddify is running on port 12334, but terminal tools don't read the system proxy setting.
    → no403 fix

  ✘ Exit IP 95.217.1.1 is a datacenter IP (Hetzner Online GmbH)
    Gemini API refused you. Your exit IP belongs to Hetzner Online GmbH, a hosting company whose
    ranges are on anti-abuse lists. The VPN works, but the IP is flagged.
    → Chain Cloudflare WARP after your server, so services see a Cloudflare IP instead
```
<sub>The example above is simulated: Hiddify on a Hetzner server. Run it to see your own results.</sub>

## The problem

"My VPN is connected, but I still get 403." That one sentence hides several unrelated problems:

| Symptom | Actual cause |
|---|---|
| The browser works, `npm install` and `docker pull` don't | The VPN client is in system-proxy mode, and terminal tools **don't read** the system proxy |
| The VPN works, but Gemini or ChatGPT return 403 | Your server's IP (Hetzner, OVH, DigitalOcean...) is known as a **datacenter** IP |
| It works sometimes, and sometimes it doesn't | **IPv6 leak**: half your traffic leaves from your real IP |
| git works, Android Studio doesn't | Gradle only reads its own proxy settings |
| Docker returns 403 even with a proxy set | The Docker daemon doesn't see your terminal's settings |
| Claude Code returns 403 inside VS Code | The editor was started before the VPN, so it has no proxy |

no403 checks all of these in a few seconds, and tells you the cause and the fix for each one.

## Quick start

**1. Install (once)**

Linux and macOS:
```bash
curl -fsSL https://github.com/AysanZ/no403/raw/main/install.sh | sh
```
Windows (PowerShell):
```powershell
irm https://github.com/AysanZ/no403/raw/main/install.ps1 | iex
```
It's a single binary. It needs no sudo or admin rights, and no npm or Python (which may not work from Iran either). The installer verifies the checksum before installing. With Go: `go install github.com/AysanZ/no403@latest`

**2. Every time you work**
1. Connect your VPN client (Hiddify, v2rayN, NekoRay, Clash...)
2. Run:
   ```bash
   no403
   ```
3. When you see **Ready**, your browser, Gemini, terminal, npm, git and Gradle all work. Close and reopen editors that were already open (VS Code, Cursor).
4. When you're done, press **Ctrl+C** and everything goes back to how it was.

**3. If something still fails**
```bash
no403 doctor
```
It tells you exactly what's wrong and what to do. If that doesn't solve it, paste its output into an [issue](https://github.com/AysanZ/no403/issues).

### Supported systems
| | Linux (GNOME, Cinnamon) | Windows | macOS |
|---|---|---|---|
| Terminal, git, Gradle | ✅ | ✅ | ✅ |
| Browsers and apps (system proxy) | ✅ | ✅ | ❌ set `127.0.0.1:12335` by hand |
| WARP for Gemini and Google | ✅ | ✅ | ✅ |
| Tested from Iran | ✅ | ⏳ | ⏳ |

Linux with KDE works like macOS for now: set the system proxy by hand.

## What it does

**`no403` (or `no403 up`): everything in one command**
- Finds your VPN client: Hiddify, v2rayN, NekoRay, sing-box, Clash, v2rayA and others
- Starts Cloudflare WARP *inside* it and sends all Google services through it (Gemini, AI Studio, Play Console, Firebase, Google Maven)
- Points the system proxy (browsers, desktop apps), new terminals, git and Gradle at it
- If your VPN client resets the system proxy, no403 sets it back
- Ctrl+C restores everything exactly. If it's killed (crash, power cut), `no403 down` or the next `no403` restores the saved settings. If the VPN client is gone too, it turns the system proxy off, so your internet isn't left pointing at a dead port.
- Warns you about editors that were open before it started, since they won't see the proxy

**`no403 doctor`: diagnosis**
- Your IPv4 and IPv6 exits **separately**: country, provider, datacenter or not, WARP or not
- IPv6 leaks and filtered DNS
- Running VPN clients, each verified with real traffic
- Which tools (shell, git, Docker, Gradle) actually use the proxy
- Tests 12 services both **directly** and **through the proxy**: GitHub, npm, PyPI, Docker Hub, Go modules, Google Maven, Gradle, pub.dev, Hugging Face, Gemini, OpenAI and Anthropic
- Set `GEMINI_API_KEY` or `OPENAI_API_KEY` for a definitive test of those APIs

**`no403 fix`: a permanent setup for terminal tools**
- Points your shell (bash, zsh, fish), git and Gradle at the detected client. On Windows, it sets `HTTP_PROXY`/`HTTPS_PROXY` in the user environment.
- Prints the exact Docker daemon commands, because they need sudo and no403 never runs sudo behind your back
- Records every change. `no403 restore` undoes all of it exactly.

**`no403 warp`: for when your server's IP is a datacenter IP**
```
tools → no403 warp (:12335) ─┬─ Google → Cloudflare WARP → through your VPN client → internet
                             └─ the rest → your VPN client (no slowdown)
```
- WireGuard runs inside no403: no extra install, no root, no network changes
- WARP traffic goes *inside* your VPN client, because WARP itself is filtered in Iran
- Only services that block datacenter IPs go through WARP. Add domains with `--domain`, or send everything with `--all`.
- Registers a free WARP device once and keeps it in your config folder

## All commands

```bash
no403                        # set everything up until Ctrl+C (same as no403 up)
no403 down                   # restore if up didn't exit cleanly (crash, power cut)
no403 run code               # start VS Code (or any program) with the proxy set
no403 doctor                 # what's broken, and why
no403 doctor --port 7777     # your client uses an unusual port
no403 up --via http://127.0.0.1:7777   # name your client's proxy yourself

no403 fix                    # terminal, git and Gradle only; stays after you close it
no403 fix --dry-run          # show what would change
eval "$(no403 env)"          # apply to the current terminal (Linux and macOS)
no403 restore                # undo fix

no403 warp                   # only the WARP proxy on :12335, without touching any settings
```

## Claude Code from Iran

If Claude Code (in the terminal or in VS Code) says:
```
API Error: Request blocked before it reached Anthropic's API (HTTP 403)
```
your request arrived from an Iranian IP. Usually your VPN is on, but Claude Code isn't using it. Do these in order:

1. Connect your VPN client, for example Hiddify in **System Proxy** mode.
2. Run `no403` in a terminal, wait for **Ready**, and leave that terminal open.
3. Quit VS Code **completely**, all windows. Closing one window isn't enough.
4. Start it again with:
   ```bash
   no403 run code
   ```
   For Cursor, run `no403 run cursor`. For the Claude Code CLI, open a new terminal and run `claude`.
5. When you're done, close the editor and press Ctrl+C in the no403 terminal.

**Why restart the editor?** Apps read proxy settings only when they start. A VS Code window that was open before no403 keeps the old proxy (or none), so Claude Code inside it connects from your Iranian IP and gets 403. no403 warns you when it finds such an editor.

**Still getting 403?** Run `no403 doctor` in a new terminal and look at the **Anthropic API** row. If it's blocked there too, Anthropic refuses your VPN server's IP, and you need a different server.

## Apps that ignore the system proxy

Some apps, such as **Telegram Desktop** on Linux, don't read the system proxy, so you set it in the app itself. For Telegram: **Settings → Advanced → Connection type → Use custom proxy**, type **SOCKS5**, server `127.0.0.1`, and your VPN client's port (Hiddify: `12334`).

## Roadmap

- [x] `no403 warp`: WARP chained inside your VPN client, for datacenter IPs
- [x] `no403 up`: one command for browser, terminal, git and Gradle, with a safe restore
- [x] Windows: system proxy, user environment, PowerShell installer
- [x] Warnings for editors started before no403, and `no403 run`
- [ ] System proxy on macOS and KDE
- [ ] `no403 up` as a background service that starts with the system
- [ ] Iranian mirrors for Docker, npm, PyPI and Go, live-tested, fastest picked
- [ ] Docker daemon setup with `--docker` (with explicit sudo consent)
- [ ] `--json` output for scripts

## Privacy

To identify your IP, no403 only contacts `cloudflare.com/cdn-cgi/trace` and `ip-api.com`. For tests, it contacts the services themselves. Nothing is sent or stored anywhere else. API keys are sent only to their own service, for the test.

## License

MIT. PRs welcome, especially new services, client ports and mirrors.
