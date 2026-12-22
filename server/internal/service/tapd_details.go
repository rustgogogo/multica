package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/multica-ai/multica/server/internal/fieldlimit"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
)

// tapdDescriptionLead starts every description TAPD sync writes.
const tapdDescriptionLead = "> 从 TAPD 同步的"

// tapdField is one built-in TAPD field shown in the details table. TAPD's own
// UI is Chinese, so the labels match what its users see there.
type tapdField struct {
	key, label string
}

var tapdStoryFields = []tapdField{
	{"owner", "处理人"}, {"developer", "开发人员"}, {"creator", "创建人"}, {"cc", "抄送人"},
	{"begin", "预计开始"}, {"due", "预计结束"}, {"completed", "完成时间"},
	{"effort", "预估工时"}, {"effort_completed", "完成工时"}, {"remain", "剩余工时"}, {"exceed", "超出工时"},
	{"progress", "进度(%)"}, {"size", "规模"}, {"business_value", "业务价值"},
	{"version", "版本"}, {"module", "模块"}, {"source", "来源"}, {"type", "类型"},
	{"label", "标签"}, {"test_focus", "测试重点"},
	{"created", "创建时间"}, {"modified", "最后修改"},
}

var tapdBugFields = []tapdField{
	{"severity", "严重程度"}, {"current_owner", "处理人"}, {"reporter", "创建人"},
	{"de", "开发人员"}, {"te", "测试人员"}, {"fixer", "修复人"}, {"confirmer", "验证人"},
	{"closer", "关闭人"}, {"auditer", "审核人"}, {"participator", "参与人"}, {"cc", "抄送人"},
	{"bugtype", "缺陷类型"}, {"frequency", "重现规律"}, {"originphase", "发现阶段"}, {"sourcephase", "引入阶段"},
	{"resolution", "解决方法"}, {"testtype", "测试类型"}, {"testphase", "测试阶段"}, {"testmode", "测试方式"},
	{"platform", "软件平台"}, {"os", "操作系统"}, {"module", "模块"}, {"feature", "特性"},
	{"version_report", "发现版本"}, {"version_test", "验证版本"}, {"version_fix", "合入版本"}, {"version_close", "关闭版本"},
	{"begin", "预计开始"}, {"due", "预计结束"}, {"deadline", "解决期限"},
	{"effort", "预估工时"}, {"effort_completed", "完成工时"}, {"size", "规模"}, {"label", "标签"},
	{"created", "创建时间"}, {"resolved", "解决时间"}, {"closed", "关闭时间"},
	{"modified", "最后修改"}, {"lastmodify", "最后修改人"},
}

var tapdPriorityNames = map[string]string{
	"urgent": "紧急", "high": "高", "middle": "中", "medium": "中", "low": "低",
	"insignificant": "无关紧要", "nice to have": "无关紧要",
}

var tapdSeverityNames = map[string]string{
	"fatal": "致命", "serious": "严重", "normal": "一般", "prompt": "提示", "advice": "建议",
}

// tapdItemInfo is what sync resolved about an item beyond its own fields.
type tapdItemInfo struct {
	StatusName    string
	IterationName string
	// CustomFieldNames maps "custom_field_*" keys to their display names.
	CustomFieldNames map[string]string
}

// tapdIssueDescription renders the issue description for a TAPD item: a lead
// line linking back to TAPD, a table of every filled-in field (custom fields
// included), and the item's own description converted to Markdown.
func tapdIssueDescription(item tapd.Item, info tapdItemInfo) string {
	kindName := "需求"
	fields := tapdStoryFields
	if item.Kind == tapd.KindBug {
		kindName, fields = "缺陷", tapdBugFields
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s [#%s](%s)。\n\n",
		tapdDescriptionLead, kindName, tapdShortID(item.ID), item.URL())

	rows := [][2]string{}
	add := func(label, value string) {
		if value = tapdFieldValue(value); value != "" {
			rows = append(rows, [2]string{label, value})
		}
	}
	status := info.StatusName
	if status == "" {
		status = item.Status
	}
	add("状态", status)
	add("优先级", tapdTranslate(tapdPriorityNames, firstNonEmpty(item.Fields["priority_label"], item.Priority)))
	add("迭代", info.IterationName)
	for _, f := range fields {
		v := item.Fields[f.key]
		if v == "0" {
			continue
		}
		if f.key == "severity" {
			v = tapdTranslate(tapdSeverityNames, v)
		}
		add(f.label, v)
	}
	for _, key := range sortedCustomFieldKeys(item.Fields) {
		label := info.CustomFieldNames[key]
		if label == "" {
			label = key
		}
		add(label, item.Fields[key])
	}
	b.WriteString("| 字段 | 值 |\n| --- | --- |\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s |\n", tapd.TableCell(r[0]), tapd.TableCell(r[1]))
	}

	body := tapd.HTMLToMarkdown(item.Description)
	if body == "" {
		return b.String()
	}
	b.WriteString("\n---\n\n")
	head := b.String()
	const truncated = "\n\n……（内容过长已截断，完整内容请看 TAPD）"
	room := fieldlimit.IssueDescriptionMaxChars - utf8.RuneCountInString(head)
	if utf8.RuneCountInString(body) > room {
		keep := room - utf8.RuneCountInString(truncated)
		if keep < 0 {
			keep = 0
		}
		body = string([]rune(body)[:keep]) + truncated
	}
	return head + body
}

// tapdShortID is the number TAPD shows people: the last seven digits of the
// long id.
func tapdShortID(id string) string {
	if len(id) > 7 {
		if n, err := strconv.Atoi(id[len(id)-7:]); err == nil {
			return strconv.Itoa(n)
		}
	}
	return id
}

// tapdFieldValue tidies a raw field value: drops TAPD's zero dates and turns
// "alice;bob;" person lists into "alice、bob".
func tapdFieldValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.HasPrefix(v, "0000-00-00") {
		return ""
	}
	if strings.Contains(v, ";") {
		parts := strings.FieldsFunc(v, func(r rune) bool { return r == ';' })
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		v = strings.Join(parts, "、")
	}
	return v
}

func tapdTranslate(names map[string]string, v string) string {
	if name, ok := names[strings.ToLower(strings.TrimSpace(v))]; ok {
		return name
	}
	return v
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

var tapdCustomFieldWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
}

// sortedCustomFieldKeys lists the item's custom field keys in TAPD's order:
// custom_field_one..eight, then custom_field_9, 10, ...
func sortedCustomFieldKeys(fields map[string]string) []string {
	var keys []string
	for k := range fields {
		if strings.HasPrefix(k, "custom_field_") {
			keys = append(keys, k)
		}
	}
	order := func(k string) int {
		suffix := strings.TrimPrefix(k, "custom_field_")
		if n, ok := tapdCustomFieldWords[suffix]; ok {
			return n
		}
		if n, err := strconv.Atoi(suffix); err == nil {
			return n
		}
		return 1 << 30
	}
	sort.Slice(keys, func(i, j int) bool {
		oi, oj := order(keys[i]), order(keys[j])
		if oi != oj {
			return oi < oj
		}
		return keys[i] < keys[j]
	})
	return keys
}
