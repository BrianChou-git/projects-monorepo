package wiki

// Item is a crafting supply item parsed from the wiki.
// M3 will use this struct to upsert into the items table.
type Item struct {
	ItemID   int    `json:"itemID"`
	NameZH   string `json:"nameZH"`
	Level    int    `json:"level"`
	Job      string `json:"job"`      // see job constants below
	Category string `json:"category"` // v1: always CategoryCrafted
}

// FFXIV official job abbreviations for crafting disciplines.
const (
	JobCRP = "CRP" // 刻木匠
	JobBSM = "BSM" // 锻铁匠
	JobARM = "ARM" // 铸甲匠
	JobGSM = "GSM" // 雕金匠
	JobLTW = "LTW" // 制革匠
	JobWVR = "WVR" // 裁衣匠
	JobALC = "ALC" // 炼金术士
	JobCUL = "CUL" // 烹调师
)

// CategoryCrafted is the only category scraped in v1.
const CategoryCrafted = "軍需品"
