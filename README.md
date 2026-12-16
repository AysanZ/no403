<div align="center">

# رهیاب · rahyab

**چرا npm، Docker و Gemini از ایران کار نمی‌کنن؟ رهیاب دقیقاً میگه چرا، و درستش می‌کنه.**

*Why can't my dev tools reach the internet from Iran? One command tells you exactly why, and fixes it.*

</div>

```
$ rahyab doctor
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
    → rahyab fix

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

رهیاب همه‌ی این‌ها رو **با یه دستور و در چند ثانیه** بررسی می‌کنه و برای هر مشکل علت و راه‌حلش رو میگه.

## چی کار می‌کنه

**`rahyab doctor`: تشخیص**
- IP خروجی IPv4 و IPv6 **جداگانه**: کشور، شرکت، دیتاسنتری یا نه، WARP یا نه
- نشتی IPv6 و DNS فیلترشده
- پیدا کردن کلاینت‌های روشن: Hiddify، v2rayN، NekoRay، sing-box، Clash، v2rayA و Tor، با تست واقعی ترافیک
- اینکه کدوم ابزارها (shell، git، Docker، Gradle) از پروکسی استفاده می‌کنن
- تست ۱۲ سرویس، هم **مستقیم** هم **از طریق پروکسی**: GitHub، npm، PyPI، Docker Hub، Go، Google Maven، Gradle، pub.dev، Hugging Face، Gemini، OpenAI و Anthropic
- برای تست کامل Gemini متغیر `GEMINI_API_KEY` رو ست کن

**`rahyab fix`: درمان**
- کلاینت VPN رو خودش پیدا می‌کنه و shell (bash، zsh، fish)، git و Gradle رو بهش وصل می‌کنه
- برای Docker دستورهای دقیق رو چاپ می‌کنه، چون به sudo نیاز داره و رهیاب پشت سرت sudo اجرا نمی‌کنه
- از هر تغییری پشتیبان می‌گیره

**`rahyab restore`: برگشت کامل.** همه‌ی فایل‌ها دقیقاً به حالت قبل برمی‌گردن.

**`rahyab warp`: برای وقتی که IP سرورت دیتاسنتریه** (Hetzner، OVH و غیره) و Gemini بهت ۴۰۳ میده
```
ابزارها ← rahyab warp (:12335) ─┬─ Gemini ← Cloudflare WARP ← از داخل هیدیفای ← اینترنت
                                 └─ بقیه   ← هیدیفای (بدون کندی)
```
- WireGuard داخل خود رهیابه: نه نصب برنامه‌ی دیگه، نه root، نه تغییر تنظیمات شبکه
- ترافیک WARP **داخل** کلاینت VPN‌ات رد میشه، چون WARP از ایران مستقیم فیلتره
- فقط سرویس‌هایی که بلاک می‌کنن از WARP میرن. با `--domain` می‌تونی دامنه اضافه کنی و با `--all` همه‌ی ترافیک رو بفرستی
- یه حساب رایگان WARP می‌سازه و توی پوشه‌ی تنظیمات نگهش می‌داره

## نصب

```bash
go install github.com/AysanZ/rahyab@latest
```
یا فایل آماده رو از [Releases](https://github.com/AysanZ/rahyab/releases) دانلود کن. یه فایل تکه و به npm یا پایتون وابسته نیست، چون ممکنه خودشون کار نکنن.

## استفاده

```bash
rahyab doctor                 # چی خرابه و چرا
rahyab doctor --port 7777     # کلاینتت روی پورت غیرمعمولیه
rahyab fix                    # درستش کن
rahyab fix --dry-run          # فقط نشون بده چی تغییر می‌کنه
eval "$(rahyab env)"          # اعمال روی همین ترمینال
rahyab restore                # برگرد به حالت قبل

rahyab warp                   # Gemini از طریق WARP (تا Ctrl+C روشنه)
rahyab fix --proxy http://127.0.0.1:12335   # ابزارها رو به WARP وصل کن
```

## نقشه‌ی راه

- [x] `rahyab warp`: زنجیره‌ی WARP برای IPهای دیتاسنتری
- [ ] `rahyab warp` به‌صورت سرویس پس‌زمینه، که با روشن شدن سیستم خودش اجرا بشه
- [ ] توضیح اینکه ترمینال‌هایی که قبل از وصل شدن VPN باز شدن، پروکسی رو نمی‌بینن (رفتار GNOME)
- [ ] میرورهای داخلی برای Docker، npm، PyPI و Go، با تست زنده و انتخاب سریع‌ترین
- [ ] تنظیم Docker daemon با `--docker` (با اجازه‌ی صریح sudo)
- [ ] پشتیبانی کامل از ویندوز (PowerShell و متغیرهای کاربر)
- [ ] خروجی `--json` برای اسکریپت‌ها
- [ ] رابط فارسی

## حریم خصوصی

رهیاب برای شناسایی IP فقط به `cloudflare.com/cdn-cgi/trace` و `ip-api.com` و برای تست، به خود سرویس‌ها درخواست می‌فرسته. هیچ داده‌ای جای دیگه‌ای فرستاده یا ذخیره نمیشه. کلید Gemini فقط برای تست به خود گوگل ارسال میشه.

---

## English

**rahyab** diagnoses why developer tools fail behind sanctions and censorship (Iran first), then fixes what can be fixed locally.

- `doctor` reports your IPv4 and IPv6 exits separately (country, ASN, datacenter or WARP), IPv6 leaks, DNS filtering, local VPN clients (Hiddify, v2rayN, NekoRay, Clash and others, each verified with real traffic), and which tools use them. It tests 12 developer and AI services both directly and through the proxy, then explains each failure.
- `fix` points your shell, git and Gradle at the detected client, and prints the Docker daemon commands. `restore` undoes all of it exactly.
- `warp` runs Cloudflare WARP (userspace WireGuard, no root) *inside* your VPN client through SOCKS5 UDP, and serves a local proxy that sends only blocking services (Gemini by default) through it. A datacenter exit IP stops being a problem.
- It's a single static Go binary with no runtime dependencies.

MIT licensed. PRs welcome, especially new services, client ports and mirrors.
