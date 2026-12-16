<div align="center">

# no403

**Claude Code، Gemini و ابزارهای برنامه‌نویسی از ایران، با یه دستور.**

*Why can't my dev tools reach the internet from Iran? One command tells you exactly why, and fixes it.*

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

**یه دستور.** هیدیفای رو روشن کن، `no403` رو بزن، و مرورگر، ترمینال، git و Gradle همه کار می‌کنن. Gemini هم دیگه «کشورت پشتیبانی نمیشه» نمیده. با Ctrl+C همه‌چیز برمی‌گرده.

```
$ no403 doctor
```

```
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

---

## مشکل

«VPN وصله ولی باز ۴۰۳ می‌گیرم.» این جمله پشتش چند مشکل کاملاً متفاوته:

| علامت | علت واقعی |
|---|---|
| مرورگر کار می‌کنه، `npm install` و `docker pull` نه | هیدیفای روی حالت System Proxy‌ـه و ابزارهای ترمینال تنظیمات پروکسی سیستم رو **نمی‌خونن** |
| VPN وصله ولی Gemini یا ChatGPT ۴۰۳ میده | IP سرورت (Hetzner، OVH، DigitalOcean و غیره) **دیتاسنتری** شناخته شده |
| بعضی وقتا کار می‌کنه، بعضی وقتا نه | **نشتی IPv6**: نصف ترافیکت با IP ایران میره |
| git کار می‌کنه، Android Studio نه | Gradle فقط تنظیمات خودش رو می‌خونه |
| Docker با وجود پروکسی ۴۰۳ میده | Docker daemon تنظیمات ترمینال رو نمی‌بینه |

no403 همه‌ی این‌ها رو **با یه دستور و در چند ثانیه** بررسی می‌کنه و برای هر مشکل علت و راه‌حلش رو میگه.

## چی کار می‌کنه

**`no403 up`: همه‌چیز با یه دستور**
- هیدیفای (یا v2rayN، NekoRay، Clash) رو پیدا می‌کنه
- WARP رو **داخل** اون بالا میاره و همه‌ی سرویس‌های گوگل رو ازش می‌فرسته (Gemini، AI Studio، Play Console، Firebase، Google Maven)
- **پروکسی سیستم** رو برای مرورگر و برنامه‌ها، و ترمینال، git و Gradle رو تنظیم می‌کنه
- اگه هیدیفای پروکسی سیستم رو عوض کنه، برش می‌گردونه
- با Ctrl+C همه‌چیز دقیقاً برمی‌گرده. اگه یهو بسته بشه (قطع برق، کرش)، `no403 down` یا اجرای بعدی `up` برش می‌گردونه، و اگه کلاینت VPN هم بسته شده باشه، پروکسی سیستم رو خاموش می‌کنه که اینترنت قطع نمونه

**`no403 doctor`: تشخیص**
- IP خروجی IPv4 و IPv6 **جداگانه**: کشور، شرکت، دیتاسنتری یا نه، WARP یا نه
- نشتی IPv6 و DNS فیلترشده
- پیدا کردن کلاینت‌های روشن: Hiddify، v2rayN، NekoRay، sing-box، Clash، v2rayA و Tor، با تست واقعی ترافیک
- اینکه کدوم ابزارها (shell، git، Docker، Gradle) از پروکسی استفاده می‌کنن
- تست ۱۲ سرویس، هم **مستقیم** هم **از طریق پروکسی**: GitHub، npm، PyPI، Docker Hub، Go، Google Maven، Gradle، pub.dev، Hugging Face، Gemini، OpenAI و Anthropic
- برای تست کامل Gemini متغیر `GEMINI_API_KEY` رو ست کن

**`no403 fix`: درمان**
- کلاینت VPN رو خودش پیدا می‌کنه و shell (bash، zsh، fish)، git و Gradle رو بهش وصل می‌کنه
- برای Docker دستورهای دقیق رو چاپ می‌کنه، چون به sudo نیاز داره و no403 پشت سرت sudo اجرا نمی‌کنه
- از هر تغییری پشتیبان می‌گیره

**`no403 restore`: برگشت کامل.** همه‌ی فایل‌ها دقیقاً به حالت قبل برمی‌گردن.

**`no403 warp`: برای وقتی که IP سرورت دیتاسنتریه** (Hetzner، OVH و غیره) و Gemini بهت ۴۰۳ میده
```
ابزارها ← no403 warp (:12335) ─┬─ Gemini ← Cloudflare WARP ← از داخل هیدیفای ← اینترنت
                                 └─ بقیه   ← هیدیفای (بدون کندی)
```
- WireGuard داخل خود no403ه: نه نصب برنامه‌ی دیگه، نه root، نه تغییر تنظیمات شبکه
- ترافیک WARP **داخل** کلاینت VPN‌ات رد میشه، چون WARP از ایران مستقیم فیلتره
- فقط سرویس‌هایی که بلاک می‌کنن از WARP میرن. با `--domain` می‌تونی دامنه اضافه کنی و با `--all` همه‌ی ترافیک رو بفرستی
- یه حساب رایگان WARP می‌سازه و توی پوشه‌ی تنظیمات نگهش می‌داره

## شروع سریع

**۱. نصب (فقط یه بار)**

لینوکس و مک، توی ترمینال:
```bash
curl -fsSL https://github.com/AysanZ/no403/raw/main/install.sh | sh
```
ویندوز، توی PowerShell:
```powershell
irm https://github.com/AysanZ/no403/raw/main/install.ps1 | iex
```
یه فایل تکه که نه sudo یا admin می‌خواد، نه npm یا پایتون (که ممکنه خودشون از ایران کار نکنن). قبل از نصب هم checksum رو چک می‌کنه. با Go هم میشه: `go install github.com/AysanZ/no403@latest`

**۲. هر بار که می‌خوای کار کنی**
1. VPNت رو وصل کن (هیدیفای، v2rayN، NekoRay، Clash...)
2. بزن:
   ```bash
   no403
   ```
3. وقتی **Ready** رو دیدی، مرورگر، Gemini، ترمینال، npm، git و Gradle همه کار می‌کنن. ویرایشگرهایی که از قبل باز بودن (VS Code، Cursor) رو یه بار ببند و دوباره باز کن.
4. کارت که تموم شد **Ctrl+C** بزن تا همه‌چیز به حالت قبل برگرده.

**۳. اگه چیزی کار نکرد**
```bash
no403 doctor
```
دقیق میگه مشکل کجاست و چی کار کنی. اگه باز حل نشد، خروجیش رو توی یه [issue](https://github.com/AysanZ/no403/issues) بذار.

### روی چه سیستم‌هایی کار می‌کنه
| | لینوکس (GNOME، Cinnamon) | ویندوز | مک |
|---|---|---|---|
| ترمینال، git، Gradle | ✅ | ✅ | ✅ |
| مرورگر و برنامه‌ها (پروکسی سیستم) | ✅ | ✅ | ❌ دستی: `127.0.0.1:12335` |
| WARP برای Gemini و گوگل | ✅ | ✅ | ✅ |
| تست‌شده از ایران | ✅ | ⏳ | ⏳ |

لینوکس با KDE هم فعلاً مثل مک‌ـه: پروکسی سیستم رو دستی تنظیم کن.

## همه‌ی دستورها

```bash
no403                        # همه‌چیز رو درست کن (تا Ctrl+C)، همون no403 up
no403 down                   # اگه up درست بسته نشد (کرش، قطع برق)
no403 run code               # VS Code (یا هر برنامه‌ای) رو با پروکسی باز کن
no403 doctor                 # چی خرابه و چرا
no403 doctor --port 7777     # کلاینتت روی پورت غیرمعمولیه
no403 up --via http://127.0.0.1:7777   # کلاینتت رو خودت مشخص کن

no403 fix                    # فقط ترمینال، git و Gradle، که بعد از بستن هم بمونه
no403 fix --dry-run          # فقط نشون بده چی تغییر می‌کنه
eval "$(no403 env)"          # اعمال روی همین ترمینال (لینوکس و مک)
no403 restore                # برگردوندن fix

no403 warp                   # فقط پروکسی WARP روی :12335، بدون دست زدن به تنظیمات
```

## برنامه‌هایی که پروکسی سیستم رو نمی‌خونن

بعضی برنامه‌ها، مثل **Telegram Desktop** روی لینوکس، پروکسی سیستم رو نمی‌خونن و باید توی تنظیمات خودشون پروکسی بدی. برای Telegram:
**Settings ← Advanced ← Connection type ← Use custom proxy**، نوع **SOCKS5**، سرور `127.0.0.1` و پورت کلاینت VPNت (هیدیفای: `12334`).

## Claude Code از ایران

اگه Claude Code (توی ترمینال یا VS Code) خطای زیر رو میده:
```
API Error: Request blocked before it reached Anthropic's API (HTTP 403)
```
یعنی درخواستت از IP ایران رسیده، معمولاً به این خاطر که VPN روشنه ولی Claude Code ازش استفاده نمی‌کنه. این مراحل رو به ترتیب انجام بده:

**۱.** کلاینت VPN رو وصل کن. مثلاً هیدیفای رو روی حالت **System Proxy** بذار.

**۲.** توی یه ترمینال بزن و صبر کن تا **Ready** رو نشون بده:
```bash
no403 up
```
این ترمینال رو باز نگه دار.

**۳.** VS Code رو **کامل ببند**، یعنی همه‌ی پنجره‌هاش رو. بستن یه پنجره کافی نیست.

**۴.** دوباره بازش کن، مطمئن‌ترین راه اینه:
```bash
no403 run code
```
اگه با Cursor کار می‌کنی، `no403 run cursor` رو بزن. اگه از Claude Code توی ترمینال استفاده می‌کنی، یه ترمینال جدید باز کن و `claude` رو بزن.

**۵.** کارت که تموم شد، ویرایشگر رو ببند و توی ترمینال no403 **Ctrl+C** بزن تا همه‌چیز به حالت قبل برگرده.

**چرا باید ویرایشگر رو ببندی و دوباره باز کنی؟** برنامه‌ها تنظیمات پروکسی رو فقط موقع اجرا شدن می‌گیرن. VS Code‌ای که قبل از `no403 up` باز بوده، پروکسی قبلی (یا هیچ پروکسی‌ای) رو نگه داشته. اون‌وقت Claude Code داخلش مستقیم از IP ایران وصل میشه و ۴۰۳ می‌گیره. `no403 up` اگه ویرایشگری رو ببینه که قبل از خودش باز شده، بهت هشدار میده.

**هنوز ۴۰۳ می‌گیری؟** توی یه ترمینال جدید `no403 doctor` رو بزن و ردیف **Anthropic API** رو نگاه کن. اگه اون‌جا هم بلاک باشه، Anthropic IP سرور VPNت رو قبول نمی‌کنه و باید سرورت رو عوض کنی.

## نقشه‌ی راه

- [x] `no403 warp`: زنجیره‌ی WARP برای IPهای دیتاسنتری
- [x] `no403 up`: یه دستور برای مرورگر، ترمینال، git و Gradle، با برگشت امن
- [x] پروکسی سیستم روی ویندوز
- [ ] پروکسی سیستم روی مک و KDE
- [ ] `no403 up` به‌صورت سرویس پس‌زمینه، که با روشن شدن سیستم خودش اجرا بشه
- [x] هشدار برای ویرایشگرهایی که قبل از no403 باز شدن، و `no403 run`
- [ ] میرورهای داخلی برای Docker، npm، PyPI و Go، با تست زنده و انتخاب سریع‌ترین
- [ ] تنظیم Docker daemon با `--docker` (با اجازه‌ی صریح sudo)
- [x] ویندوز: نصب با PowerShell و متغیرهای محیطی کاربر
- [ ] خروجی `--json` برای اسکریپت‌ها
- [ ] رابط فارسی

## حریم خصوصی

no403 برای شناسایی IP فقط به `cloudflare.com/cdn-cgi/trace` و `ip-api.com` و برای تست، به خود سرویس‌ها درخواست می‌فرسته. هیچ داده‌ای جای دیگه‌ای فرستاده یا ذخیره نمیشه. کلید Gemini فقط برای تست به خود گوگل ارسال میشه.

---

## English

**no403** diagnoses why developer tools fail behind sanctions and censorship (Iran first), then fixes what can be fixed locally.

- `doctor` reports your IPv4 and IPv6 exits separately (country, ASN, datacenter or WARP), IPv6 leaks, DNS filtering, local VPN clients (Hiddify, v2rayN, NekoRay, Clash and others, each verified with real traffic), and which tools use them. It tests 12 developer and AI services both directly and through the proxy, then explains each failure.
- `fix` points your shell, git and Gradle at the detected client, and prints the Docker daemon commands. `restore` undoes all of it exactly.
- `up` (or just `no403`) does it all in one command: WARP for Google, system proxy for browsers (Windows, GNOME/Cinnamon), and shell, git and Gradle. Ctrl+C restores everything. If it's killed, `down` (or the next `up`) restores the saved settings, and turns the system proxy off if the VPN client is gone too, so the machine is never left pointing at a dead port.
- `run CMD` starts any program with the proxy set, e.g. `no403 run code`.
- `warp` runs Cloudflare WARP (userspace WireGuard, no root) *inside* your VPN client through SOCKS5 UDP, and serves a local proxy that sends only blocking services (Gemini by default) through it. A datacenter exit IP stops being a problem.
- It's a single static Go binary with no runtime dependencies.

**Quick start.** Install once:
- Linux / macOS: `curl -fsSL https://github.com/AysanZ/no403/raw/main/install.sh | sh`
- Windows (PowerShell): `irm https://github.com/AysanZ/no403/raw/main/install.ps1 | iex`
- Or: `go install github.com/AysanZ/no403@latest`

No sudo or admin, and the checksum is verified. Then connect your VPN client, run `no403`, wait for **Ready**, and press Ctrl+C when you're done. If something still fails, `no403 doctor` says why.

The system proxy is set automatically on Windows and on Linux with GNOME or Cinnamon. On macOS and KDE, point it at `127.0.0.1:12335` by hand. Terminal tools, git, Gradle and WARP work everywhere. On Windows, `fix` also sets `HTTP_PROXY`/`HTTPS_PROXY` in the user environment, so new terminals and editors pick it up, and restores the old values afterwards.

### Claude Code from Iran

If Claude Code says `Request blocked before it reached Anthropic's API (HTTP 403)`, your VPN is probably on but Claude Code isn't using it. Do these in order:

1. Connect your VPN client (for example Hiddify in System Proxy mode).
2. Run `no403 up` in a terminal, wait for **Ready**, and leave that terminal open.
3. Quit VS Code completely, all windows.
4. Start it again with `no403 run code` (or `no403 run cursor`). For the CLI, open a new terminal and run `claude`.
5. When you're done, close the editor and press Ctrl+C in the no403 terminal.

Apps read proxy settings only when they start. An editor that was open before `no403 up` keeps the old proxy (or none), so Claude Code inside it connects from your Iranian IP and gets 403. `no403 up` warns you when it finds an editor that started before it did. Still getting 403? Run `no403 doctor` in a new terminal and check the Anthropic API row: if it's blocked there too, Anthropic refuses your VPN server's IP and you need a different server.

MIT licensed. PRs welcome, especially new services, client ports and mirrors.
