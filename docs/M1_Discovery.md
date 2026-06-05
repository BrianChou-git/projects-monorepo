# M1 Discovery — Universalis 繁中服資料確認

**執行日期**：2026-06-05
**執行人**：Claude Code（M1 Step 0）

---

## 1. 資料中心查詢

呼叫 `GET https://universalis.app/api/v2/data-centers`，結果包含：

| DC 名稱 | region | world IDs |
|---|---|---|
| **陸行鳥** | **繁中服** | 4028, 4029, 4030, 4031, 4032, 4033, 4034, 4035 |
| 陆行鸟 | 中国（簡中） | 1167, 1081, 1042, 1044, 1060, 1173, 1174, 1175 |

> 注意：「陸行鳥」（繁體字，region=繁中服）與「陆行鸟」（簡體字，region=中国）是不同的 DC。
> 本專案目標是**繁中服**，使用 `陸行鳥`。

---

## 2. Worlds 名稱對照

呼叫 `GET https://universalis.app/api/v2/worlds`，對照繁中服 world ID：

| World ID | World 名稱（繁中） |
|---|---|
| 4028 | 伊弗利特 |
| 4029 | 迦樓羅 |
| 4030 | 利維坦 |
| 4031 | 鳳凰 |
| 4032 | 奧汀 |
| 4033 | 巴哈姆特 |
| 4034 | 拉姆 |
| 4035 | 泰坦 |

---

## 3. 物品試打（5057 = 風之碎晶）

呼叫 `GET https://universalis.app/api/v2/陸行鳥/5057`（URL-encoded: `%E9%99%B8%E8%A1%8C%E9%B3%A5`）

**結論：✅ 有真實資料**

回應欄位摘要（listings 僅示意前幾筆）：

```json
{
  "itemID": 5057,
  "lastUploadTime": 1780652284397,
  "minPrice": 2,
  "minPriceNQ": 2,
  "minPriceHQ": 40,
  "currentAveragePrice": 47.5,
  "regularSaleVelocity": 6.74,
  "nqSaleVelocity": 3.29,
  "hqSaleVelocity": 3.45,
  "unitsForSale": 200,
  "unitsSold": 55,
  "listings": [
    {
      "pricePerUnit": 2,
      "quantity": 1,
      "hq": false,
      "worldName": "伊弗利特",
      "worldID": 4028
    },
    {
      "pricePerUnit": 40,
      "quantity": 1,
      "hq": false,
      "worldName": "巴哈姆特",
      "worldID": 4033
    }
  ]
}
```

listings 中包含繁中文角色名稱（如「諾克特」、「白肉球」、「泰坦」），確認資料來源正確。

---

## 4. Step 0 判斷結果

| 條件 | 結果 |
|---|---|
| 找到繁中服 DC | ✅ `陸行鳥`（region: 繁中服） |
| 物品 5057 有 listings | ✅ 多個 world 均有掛單 |
| minPrice & regularSaleVelocity 有數值 | ✅ minPrice=2, regularSaleVelocity=6.74 |

**判斷：✅ 繼續 M1 實作。**

---

## 5. world.go 填入值

```go
const DataCenterChocobo = "陸行鳥"

var ChocoboWorlds = []string{
    "伊弗利特", // 4028
    "迦樓羅",   // 4029
    "利維坦",   // 4030
    "鳳凰",     // 4031
    "奧汀",     // 4032
    "巴哈姆特", // 4033
    "拉姆",     // 4034
    "泰坦",     // 4035
}
```
