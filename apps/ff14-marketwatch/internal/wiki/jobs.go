package wiki

// JobLocales holds the display names for a single crafting job in three locales.
// CN is simplified Chinese (wiki parsing), TC is traditional Chinese (game client on TC servers),
// EN is the official English name aligned with Universalis and XIVAPI.
type JobLocales struct {
	NameCN string
	NameTC string
	NameEN string
}

// JobLocalesByCode provides locale display names for all 8 crafting jobs.
// TC names have been confirmed by a TC-server player; do not derive them from CN via conversion.
var JobLocalesByCode = map[string]JobLocales{
	JobCRP: {NameCN: "刻木匠", NameTC: "木工師", NameEN: "Carpenter"},
	JobBSM: {NameCN: "锻铁匠", NameTC: "鍛造師", NameEN: "Blacksmith"},
	JobARM: {NameCN: "铸甲匠", NameTC: "甲冑師", NameEN: "Armorer"},
	JobGSM: {NameCN: "雕金匠", NameTC: "金工師", NameEN: "Goldsmith"},
	JobLTW: {NameCN: "制革匠", NameTC: "皮革師", NameEN: "Leatherworker"},
	JobWVR: {NameCN: "裁衣匠", NameTC: "裁縫師", NameEN: "Weaver"},
	JobALC: {NameCN: "炼金术士", NameTC: "鍊金術師", NameEN: "Alchemist"},
	JobCUL: {NameCN: "烹调师", NameTC: "烹調師", NameEN: "Culinarian"},
}

// JobNameTC returns the traditional Chinese display name for a job code,
// falling back to the code itself if not found.
func JobNameTC(code string) string {
	if jl, ok := JobLocalesByCode[code]; ok && jl.NameTC != "" {
		return jl.NameTC
	}
	return code
}

// JobsByChineseName maps the simplified-Chinese job names used on ff14.huijiwiki.com
// to FFXIV job codes.
//
// Discovery note: the wiki uses simplified Chinese (e.g. "刻木匠", "炼金术士"),
// which differs from the traditional Chinese names the game uses on traditional-Chinese
// servers (e.g. "木工", "鍊金術士").
var JobsByChineseName = map[string]string{
	"刻木匠":  JobCRP,
	"锻铁匠":  JobBSM,
	"铸甲匠":  JobARM,
	"雕金匠":  JobGSM,
	"制革匠":  JobLTW,
	"裁衣匠":  JobWVR,
	"炼金术士": JobALC,
	"烹调师":  JobCUL,
}

// subPageByJob maps job codes to the MediaWiki sub-page that contains the supply list.
// The main page 筹备军需品列表 is a tabber that dispatches to these sub-pages.
var subPageByJob = map[string]string{
	JobCRP: "筹备军需品列表/刻木匠",
	JobBSM: "筹备军需品列表/锻铁匠",
	JobARM: "筹备军需品列表/铸甲匠",
	JobGSM: "筹备军需品列表/雕金匠",
	JobLTW: "筹备军需品列表/制革匠",
	JobWVR: "筹备军需品列表/裁衣匠",
	JobALC: "筹备军需品列表/炼金术士",
	JobCUL: "筹备军需品列表/烹调师",
}

// CraftingJobsOrdered lists all 8 crafting job codes in canonical display order
// (matches the in-game supply duty tab order). Use this as the single source of
// truth for job ordering in queries and UI.
var CraftingJobsOrdered = []string{
	JobCRP, JobBSM, JobARM, JobGSM, JobLTW, JobWVR, JobALC, JobCUL,
}

// craftingJobs lists all v1 crafting job codes in a stable order.
var craftingJobs = CraftingJobsOrdered
