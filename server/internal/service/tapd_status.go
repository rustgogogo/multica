package service

import (
	"strings"

	"github.com/multica-ai/multica/server/internal/issuestatus"
)

// tapdStatusRule maps TAPD status display names containing any keyword to an
// issue status. TAPD workflows are customised per workspace (for example
// "A0-待评估" or "D4-准备合stage"), so names are matched by keyword. Rules are
// checked in order and the first match wins; the order resolves names that
// contain several keywords, such as "测试完成" (in review, not done) or
// "已解决未上线" (in review, not done).
type tapdStatusRule struct {
	keywords []string
	status   string
}

var tapdStatusRules = []tapdStatusRule{
	{[]string{"拒绝", "重复", "取消", "废弃", "作废", "转需求", "已有需求"}, issuestatus.Cancelled},
	{[]string{"暂不处理", "挂起", "延期", "待评估", "待规划", "规划中"}, issuestatus.Backlog},
	{[]string{"重新打开", "未解决", "待设计", "设计完成", "新建", "待处理", "待开发"}, issuestatus.Todo},
	{[]string{"打回", "有问题", "实现中", "开发", "处理中", "设计中", "进行中", "修复中"}, issuestatus.InProgress},
	{[]string{"未上线", "准备", "灰度", "stage", "审核", "beta", "内测"}, issuestatus.InReview},
	{[]string{"线上", "上线", "发布", "验收", "同步客户", "关闭"}, issuestatus.Done},
	{[]string{"测试", "验证", "已解决", "已实现", "待确认"}, issuestatus.InReview},
	{[]string{"完成", "通过", "确认", "已处理"}, issuestatus.Done},
}

// tapdBuiltinStatuses covers TAPD's built-in status keys, used when a status
// has no display name or its name matches no rule.
var tapdBuiltinStatuses = map[string]string{
	"new":         issuestatus.Todo,
	"planning":    issuestatus.Todo,
	"reopened":    issuestatus.Todo,
	"assigned":    issuestatus.InProgress,
	"in_progress": issuestatus.InProgress,
	"developing":  issuestatus.InProgress,
	"resolved":    issuestatus.InReview,
	"verified":    issuestatus.Done,
	"closed":      issuestatus.Done,
	"done":        issuestatus.Done,
	"rejected":    issuestatus.Cancelled,
	"suspended":   issuestatus.Backlog,
}

// mapTapdStatus maps a TAPD status key and its display name to an issue
// status. Unknown statuses land in backlog.
func mapTapdStatus(key, name string) string {
	lowered := strings.ToLower(strings.TrimSpace(name))
	if lowered != "" {
		for _, rule := range tapdStatusRules {
			for _, kw := range rule.keywords {
				if strings.Contains(lowered, kw) {
					return rule.status
				}
			}
		}
	}
	if s, ok := tapdBuiltinStatuses[strings.ToLower(strings.TrimSpace(key))]; ok {
		return s
	}
	return issuestatus.Backlog
}

// tapdIgnoredStatusKeywords mark TAPD statuses sync leaves alone, such as
// "A1-暂不处理": items in them are not imported, and an imported issue keeps
// its status while its TAPD item sits there.
var tapdIgnoredStatusKeywords = []string{"暂不处理"}

func isTapdIgnoredStatus(name string) bool {
	for _, kw := range tapdIgnoredStatusKeywords {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

// isTapdBugUnresolved reports whether a TAPD bug is still unresolved (i.e.
// neither ignored nor already resolved/closed/cancelled).
func isTapdBugUnresolved(key, name string) bool {
	if isTapdIgnoredStatus(name) {
		return false
	}
	status := mapTapdStatus(key, name)
	return status == issuestatus.Todo || status == issuestatus.InProgress || status == issuestatus.Backlog
}
