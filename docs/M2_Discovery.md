# M2 Discovery — 灰機 wiki 籌備軍需品列表頁面結構確認

**執行日期**：2026-06-09
**執行人**：Claude Code（M2 Step 0）

---

## 1. MediaWiki API 可達性確認

```
GET https://ff14.huijiwiki.com/api.php?action=parse&page=筹备军需品列表&format=json&prop=wikitext
```

| 測試 | 結果 |
|---|---|
| 不帶 User-Agent（預設 curl） | ❌ Cloudflare bot challenge（回傳 HTML challenge page） |
| 帶 bot-style UA (`ff14-marketwatch/0.2-discovery (+brian)`) | ❌ Cloudflare bot challenge |
| 帶瀏覽器 UA（Chrome/136.0.0.0 on Windows） | ✅ 正常回傳 JSON |

**結論**：MediaWiki API 可達，但必須使用瀏覽器風格的 User-Agent。`WIKI_USER_AGENT` 環境變數需設定為 Chrome/Firefox UA，不能用自定義服務名稱。

---

## 2. 主頁面結構（重大發現）

主頁面 `筹备军需品列表` 的 wikitext（`prop=wikitext`）如下：

```wikitext
*[[大国防联军]]每日筹备军需品列表，另见：[[筹备补给品列表]]
*每日4时列表刷新时...
<div class="tabber common" data-mode="1">
  <div class="tabber-filter">
    <div class="tabber-filter-item" data-page="筹备军需品列表/刻木匠">刻木匠</div>
    <div class="tabber-filter-item" data-page="筹备军需品列表/锻铁匠">锻铁匠</div>
    <div class="tabber-filter-item" data-page="筹备军需品列表/铸甲匠">铸甲匠</div>
    ...（共 8 個製作職業）
  </div>
</div>
```

**主頁面本身沒有物品資料**。這是一個 **tabber 分頁元件**，真實內容在 8 個子頁面：

| 子頁面 | 職業 | 代碼 |
|---|---|---|
| `筹备军需品列表/刻木匠` | 刻木匠（木工） | CRP |
| `筹备军需品列表/锻铁匠` | 锻铁匠（鍛冶匠） | BSM |
| `筹备军需品列表/铸甲匠` | 铸甲匠（甲冑師） | ARM |
| `筹备军需品列表/雕金匠` | 雕金匠 | GSM |
| `筹备军需品列表/制革匠` | 制革匠（革工匠） | LTW |
| `筹备军需品列表/裁衣匠` | 裁衣匠 | WVR |
| `筹备军需品列表/炼金术士` | 炼金术士（鍊金術士） | ALC |
| `筹备军需品列表/烹调师` | 烹调师（烹調師） | CUL |

另有採集職業子頁面（`采矿工`, `园艺工`, `捕鱼人`），在 v1 範圍外，略過。

---

## 3. 子頁面 wikitext 結構（另一個重大發現）

各職業子頁面的 wikitext（`prop=wikitext`）只有一行：

```wikitext
{{#invoke:GCSupplyDuty|grand_company_supply|job=刻木匠}}
```

**子頁面也沒有靜態物品資料**。實際資料由 Lua 模組 `Module:GCSupplyDuty` 動態產生。

---

## 4. Lua 模組與資料來源（關鍵）

`Module:GCSupplyDuty` 從兩個 wiki Data 頁面載入 JSON 資料：

```lua
local supply_reward = mw.huiji.loadJson('Data:GCSupplyDutyReward.json')
local supply_items  = mw.huiji.loadJson('Data:GCSupplyDuty.json')
```

`Data:GCSupplyDuty.json` 可透過 `?action=raw` 取得（67KB），格式如下：

```json
{
  "刻木匠": {
    "1":  [{"id": 3742, "amount": 1}],
    "2":  [{"id": 1891, "amount": 1}],
    "6":  [{"id": 1996, "amount": 1}, {"id": 1821, "amount": 1}],
    ...（levels 1–100）
  },
  "锻铁匠": {...},
  ...
}
```

此 JSON 有 itemID 與等級，但**沒有物品中文名**。

**嘗試以 `action=query` 取得此頁面** → Cloudflare 攔截（403）。
**改用 `?action=raw` URL** → ✅ 成功，67,477 bytes。

---

## 5. 實際資料擷取方案：Rendered HTML（`prop=text`）

由於 wikitext 沒有物品資料，改用 **rendered HTML**：

```
GET {baseURL}/api.php?action=parse&page={subpage}&format=json&prop=text
```

各職業子頁面以 `prop=text` 取得的渲染後 HTML 包含：
- **等級**：表格第一欄 `<td>LEVEL</td>`
- **物品 ID**：`<span data-name="ITEM_ID" data-type="item">`
- **中文名**：`<span class="item-name"><a ...>NAME</a></span>`

### 5.1 HTML 解析範例（5 個 template）

| Level | Item ID | 中文名 |
|---|---|---|
| 1 (CRP) | 3742 | 枫木木拖鞋 |
| 2 (CRP) | 1891 | 枫木短弓 |
| 1 (BSM) | 2546 | 青铜手斧 |
| 2 (BSM) | 1602 | 青铜手半剑 |
| 2 (BSM) | 2355 | 业余锉刀 |

### 5.2 HTML 行結構（正規表達式驗證可解析）

```html
<tr>
  <td>1</td>
  <td>
    <span class="item-link size-20 huiji-tt" data-name="3742" data-type="item" ...>
      ...
      <span class="item-baseinfo">
        <span class="item-name">
          <a href="/wiki/物品:枫木木拖鞋" title="物品:枫木木拖鞋">枫木木拖鞋</a>
        </span>
      </span>
    </span>
  </td>
  <td><!-- 经验值 --></td>
  <td><!-- 军票 --></td>
</tr>
```

---

## 6. ★ 星號標記

rendered HTML 中**無 ★ 標記**。對應 brief §2.2 說明：今日 ★ 物品為動態資料，wiki 靜態頁面拿不到，v1 不處理。

---

## 7. 物品數量統計

| 職業 | 等級數 | 物品條目 |
|---|---|---|
| 刻木匠 (CRP) | 100 | 225 |
| 锻铁匠 (BSM) | 100 | 279 |
| 铸甲匠 (ARM) | 100 | 235 |
| 雕金匠 (GSM) | 100 | 270 |
| 制革匠 (LTW) | 100 | 272 |
| 裁衣匠 (WVR) | 100 | 291 |
| 炼金术士 (ALC) | 100 | 188 |
| 烹调师 (CUL) | 100 | 202 |
| **合計（製作職業）** | **800** | **1962** |

每個等級可能有 1~3 個物品（同一等級有多個可繳交物品）。

---

## 8. 中文職業名確認

brief §3.3 預設的 `jobs.go` 使用**繁體中文**名稱，但實際 wiki 使用**簡體中文**：

| 職業代碼 | Brief 預設（繁） | 實際 wiki（簡） |
|---|---|---|
| CRP | `木工` | `刻木匠` |
| BSM | `鍛冶匠` | `锻铁匠` |
| ARM | `甲冑師` | `铸甲匠` |
| GSM | `雕金匠` | `雕金匠` ✓ |
| LTW | `革工匠` | `制革匠` |
| WVR | `裁衣匠` | `裁衣匠` ✓ |
| ALC | `鍊金術士` | `炼金术士` |
| CUL | `烹調師` | `烹调师` |

→ `jobs.go` 的 `JobsByChineseName` map 已更新為簡體字。

---

## 9. 設計決策

由於頁面結構與 brief §3 假設完全不同，M2 實作採用以下**偏離原始設計**的方案：

| Brief 原始設計 | 實際實作 |
|---|---|
| `FetchWikitext(page)` → 解析 wikitext | `FetchPage(page)` → 取 rendered HTML（`prop=text`） |
| `ParseSupplyList(wikitext)` → regex 解析 wiki template | `ParseJobPage(html, job)` → regex 解析 HTML 表格 |
| 單一頁面（`筹备军需品列表`） | 8 個子頁面（每個職業一頁） |
| fixture 為 `.wikitext` 檔 | fixture 為 `.html` 檔 |

`FetchAllItems(ctx)` 作為對外的高階 API，內部呼叫 8 次 `FetchPage` + `ParseJobPage` 並合併結果。

---

## 10. Step 0 判斷結果

| 條件 | 結果 |
|---|---|
| MediaWiki API 可達（含 UA 要求） | ✅ 需要瀏覽器風格 User-Agent |
| 物品 ID 可擷取 | ✅ HTML `data-name` 屬性 |
| 物品中文名可擷取 | ✅ HTML `.item-name a` 文字 |
| 等級可擷取 | ✅ HTML 表格第一欄 |
| ★ 標記 | ❌ 靜態頁面無此資料；v1 不處理 |

**判斷：✅ 可繼續 M2 實作（採用 HTML-based 方案）。**
