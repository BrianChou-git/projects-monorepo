package wiki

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

// craftingJobs lists all v1 crafting job codes in a stable order.
var craftingJobs = []string{
	JobCRP, JobBSM, JobARM, JobGSM, JobLTW, JobWVR, JobALC, JobCUL,
}
