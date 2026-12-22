package service

import (
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/integrations/tapd"
)

func TestTapdIssueDescriptionStory(t *testing.T) {
	item := tapd.Item{
		Kind: tapd.KindStory, ID: "1100000001000000123", WorkspaceID: "10000001", Status: "status_6",
		Description: "<p>Do <b>this</b></p>",
		Fields: map[string]string{
			"priority_label": "Middle", "owner": "alice;", "developer": "bob;carol;",
			"effort": "16", "remain": "0", "begin": "2026-12-02", "completed": "0000-00-00 00:00:00",
			"iteration_id": "77", "custom_field_two": "dave", "custom_field_14": "x|y", "custom_field_one": "erin",
		},
	}
	got := tapdIssueDescription(item, tapdItemInfo{
		StatusName: "已完成", IterationName: "Sprint 3",
		CustomFieldNames: map[string]string{"custom_field_one": "测试人员", "custom_field_two": "实施"},
	})
	if !strings.HasPrefix(got, tapdDescriptionLead+"需求") {
		t.Fatalf("description should start with the TAPD lead:\n%s", got)
	}
	for _, want := range []string{
		"[#123](" + item.URL() + ")",
		"| 状态 | 已完成 |", "| 优先级 | 中 |", "| 迭代 | Sprint 3 |",
		"| 处理人 | alice |", "| 开发人员 | bob、carol |", "| 预估工时 | 16 |", "| 预计开始 | 2026-12-02 |",
		"| 测试人员 | erin |", "| 实施 | dave |", "| custom_field_14 | x\\|y |",
		"---\n\nDo **this**",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"剩余工时", "完成时间"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("empty field %q should be omitted:\n%s", unwanted, got)
		}
	}
	// Custom fields follow TAPD's order: one, two, then numbered.
	if !(strings.Index(got, "测试人员") < strings.Index(got, "实施") && strings.Index(got, "实施") < strings.Index(got, "custom_field_14")) {
		t.Errorf("custom fields out of order:\n%s", got)
	}
}

func TestTapdIssueDescriptionBugTranslatesSeverity(t *testing.T) {
	got := tapdIssueDescription(tapd.Item{
		Kind: tapd.KindBug, ID: "42", WorkspaceID: "1", Status: "new", Priority: "high",
		Fields: map[string]string{"severity": "serious", "current_owner": "alice"},
	}, tapdItemInfo{})
	for _, want := range []string{"缺陷 [#42]", "| 状态 | new |", "| 优先级 | 高 |", "| 严重程度 | 严重 |", "| 处理人 | alice |"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\n---\n") {
		t.Errorf("no body separator expected without a description:\n%s", got)
	}
}

func TestTapdShortID(t *testing.T) {
	for in, want := range map[string]string{"1100000001001054751": "1054751", "1100000001000000123": "123", "42": "42"} {
		if got := tapdShortID(in); got != want {
			t.Errorf("tapdShortID(%q) = %q, want %q", in, got, want)
		}
	}
}
