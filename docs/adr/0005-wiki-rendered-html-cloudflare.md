# ADR-0005: Wiki Rendered HTML + Cloudflare Workaround (vs Wikitext API)

## Status

Accepted

## Context

The item catalog for `ff14-marketwatch` comes from the FF14 community wiki at `ff14.huijiwiki.com`. The wiki lists ~1,960 grand company supply duty items across 8 job sub-pages. We needed a reliable way to extract item IDs, Chinese names, and item levels from this source.

The MediaWiki software exposes two approaches:
1. **Wikitext / raw data API** (`?action=raw`, `Data:GCSupplyDuty.json`) — machine-readable but requires parsing Lua templates (`{{#invoke:GCSupplyDuty}}`) that embed the real data
2. **Rendered HTML API** (`?action=parse&prop=text`) — returns the fully rendered HTML that a browser would display, with structured `<span data-name="ID" data-type="item">` attributes

Additionally, `ff14.huijiwiki.com` sits behind Cloudflare, which filters bot traffic.

## Decision

We use the **MediaWiki rendered HTML API** (`?action=parse&page={page}&prop=text`) and parse the resulting HTML for `<span data-name="ID" data-type="item">` (item ID), `.item-name a` (Chinese name), and the first `<td>` in each row (item level).

To bypass Cloudflare's bot filtering, two measures are applied:
1. **`DisableHTTP2: true`** on the wiki HTTP client — forces HTTP/1.1, avoiding the Go default TLS fingerprint (which advertises `h2` ALPN and differs from browser fingerprints that Cloudflare expects)
2. **Browser-style `User-Agent`** (`WIKI_USER_AGENT` env var) — a Chrome/Firefox UA string avoids the JS challenge that Cloudflare triggers for bot-like UAs

Both settings are encapsulated in `packages/httpclient.Config` and documented in CLAUDE.md.

## Consequences

**Benefits:**
- The rendered HTML approach is robust against Lua template changes — Cloudflare's challenge and the HTML DOM structure change independently; our parser targets stable HTML semantics (`data-name`, `data-type` attributes)
- No Lua parser required; HTML parsing via Go's `golang.org/x/net/html` is straightforward
- Discovered and confirmed 1,960 unique items across 8 job pages; scrape is admin-triggered (not a cron) so frequency is low

**Trade-offs / costs:**
- **This workaround is fragile.** Cloudflare's detection algorithms may change; the Go HTTP client's TLS fingerprint may shift in future Go versions; Render's cloud IP ranges are likely flagged, meaning wiki scraping from production will fail. In practice, wiki scraping must be triggered from a residential IP (local dev). See CLAUDE.md for the fallback priority list.
- The wiki source uses Simplified Chinese names (e.g., "软糊怪的肉"), not Traditional Chinese as used in-game by the Taiwan/HK region (e.g., "布丁的肉"). A second datamining source (`thewakingsands/ffxiv-datamining-tc` CSV) provides the official TC translations; these are stored in a separate `name_tc` column.

**Alternatives considered and rejected:**
- **`Data:GCSupplyDuty.json` raw data** (`?action=raw`) — does not go through Cloudflare's rendered-page flow, potentially lower friction. However, the data is embedded in Lua template invocations requiring a Lua-aware parser. The parsed structure is also less stable than the rendered HTML's explicit data attributes. Rejected for parsing complexity.
- **Headless browser (chromedp / rod)** — performs a real browser TLS handshake, the most robust Cloudflare bypass. Adds a Chrome/Chromium runtime dependency to the Docker image (~200 MB+) and significant operational complexity. Listed as a fallback option if the current workaround breaks.
- **Contacting the wiki maintainers for an API key / IP whitelist** — the most sustainable long-term solution, but dependent on a third-party response. Listed as fallback option.

---

## 中文摘要

物品清單來源是 `ff14.huijiwiki.com`，主頁資料藏在 Lua 模板內；選用 **MediaWiki rendered HTML API**（`?action=parse&prop=text`）解析 DOM 中的 `data-name/data-type` attribute 取得 item ID 與名稱。站台在 Cloudflare 後面，以 **`DisableHTTP2=true`**（避開 Go 預設 HTTP/2 TLS fingerprint）+ **瀏覽器風格 UA** 繞過過濾。主要代價是此方案脆弱——Cloudflare 偵測邏輯隨時可能變、Render 雲端 IP 大概率已被擋，實務上 wiki scrape 須從住宅 IP 觸發。備用方案依序：`Data:GCSupplyDuty.json` raw + XIVAPI 補名稱、headless browser、向 wiki 維護者申請白名單。
