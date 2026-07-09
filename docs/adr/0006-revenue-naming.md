# ADR-0006: "Revenue" Naming Instead of "ROI" (v1 Excludes Craft Cost)

## Status

Accepted

## Context

The `ff14-marketwatch` Dashboard ranks grand company supply duty items to help players decide what to craft and sell. The original plan used the term `roi_score` (return on investment) for the ranking metric, defined as:

```
roi_score = min_price × daily_sale_velocity
```

During M3b implementation, this formula was flagged for two problems:
1. **HQ items** give double experience points when submitted; the formula should weight HQ sales differently
2. More fundamentally: **selling price × daily volume = single-day revenue (turnover), not ROI**. True ROI requires subtracting the craft cost from the revenue, which in turn requires fetching the recipe tree and recursively pricing all ingredients. That is a separate data pipeline (Recipe.csv from datamining, recursive cost computation) estimated at +10–15 hours of additional scope beyond v1.

Calling the metric "ROI" when it does not account for crafting cost would mislead players making economic decisions.

## Decision

We rename the metric to **`revenue`** (specifically `revenue_nq`, `revenue_hq`, `revenue_max`) and add explicit notes in the API response and documentation that this represents **single-day turnover (sell price × daily sale velocity)**, not true return on investment.

The formula (implemented in the Go service layer, not SQL, due to sqlc's unstable NUMERIC type inference):
```
revenue_nq  = min_price_nq × sale_velocity_nq
revenue_hq  = min_price_hq × sale_velocity_hq × 2   // HQ gives 2× XP
revenue_max = max(revenue_nq, revenue_hq)
```

The Dashboard ranks by `revenue_max`. True ROI (deducting craft cost) is documented as a v1.x roadmap item (see `docs/ROADMAP.md` and plan §13.6).

## Consequences

**Benefits:**
- Honest naming: players understand they are looking at market turnover, not net profit
- The formula is implementable entirely from data already fetched (Universalis prices + velocity); no additional data sources or recursive computation required in v1
- The `revenue_max` column with a `notes` field makes the limitation visible at the API boundary

**Trade-offs / costs:**
- "Revenue" is less immediately intuitive to players than "ROI" as a "should I make this?" signal — high revenue does not mean high profit if the item is expensive to craft
- The HQ multiplier of 2× (double XP) is an approximation; actual submission value depends on weekly quota and item tier, but tracking that granularity is out of v1 scope

**Alternatives considered and rejected:**
- **Keep `roi_score` name** — inaccurate; misleads players into treating market turnover as net return. Rejected for correctness.
- **Use a neutral name like `score`** — avoids the ROI/revenue semantic debate but provides no interpretive value. Rejected for clarity.
- **Implement true ROI in v1** — correct but +10–15h scope; requires Recipe datamining pipeline and recursive ingredient cost computation. Deferred to v1.x.

---

## 中文摘要

Dashboard 排行榜原計畫用 `roi_score`，但「售價×銷量」算的是**單日營業額（revenue）**，不是真實 ROI（需扣製作成本、遞迴展開配方）。v1 誠實命名為 `revenue_nq / revenue_hq / revenue_max`，公式含 HQ 雙倍經驗加權（×2），實作在 Go service 層（因 sqlc NUMERIC 計算型別推斷不穩）。真實 ROI 計算（Recipe.csv + 遞迴成本）列為 v1.x roadmap，見 `docs/ROADMAP.md`。保留 `roi_score` 或改「score」中性名因語義不準確或失去解釋力而否決。
