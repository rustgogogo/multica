package service

import "testing"

func TestMapTapdStatus(t *testing.T) {
	cases := []struct {
		key, name, want string
	}{
		// Story workflow names.
		{"status_11", "A0-待评估", "backlog"},
		{"status_31", "B0-待规划", "backlog"},
		{"status_17", "A1-暂不处理", "backlog"},
		{"status_12", "B1-待设计", "todo"},
		{"status_14", "B3-设计完成", "todo"},
		{"status_13", "B2-设计中", "in_progress"},
		{"status_2", "C1-转开发", "in_progress"},
		{"developing", "C2-实现中", "in_progress"},
		{"status_8", "C3-测试打回", "in_progress"},
		{"status_30", "F3.5-线上有问题", "in_progress"},
		{"resolved", "D1-已实现", "in_review"},
		{"status_4", "D2-测试中", "in_review"},
		{"status_5", "D3-测试完成", "in_review"},
		{"status_19", "D4-准备合stage", "in_review"},
		{"status_20", "D6-dba审核", "in_review"},
		{"status_23", "F2-上线灰度", "in_review"},
		{"status_10", "F3-已发布线上", "done"},
		{"status_6", "F4-测试已线上确认", "done"},
		{"status_7", "F5-产品已验收", "done"},
		{"status_24", "F6-已同步客户", "done"},
		{"status_9", "A2-拒绝", "cancelled"},
		{"status_28", "A3-重复需求", "cancelled"},
		// Bug workflow names.
		{"new", "未解决", "todo"},
		{"QA_audited", "C1-重新打开", "todo"},
		{"assigned", "C2-处理中", "in_progress"},
		{"status_4", "已解决未上线", "in_review"},
		{"status_7", "beta验证通过", "in_review"},
		{"status_6", "准备上线", "in_review"},
		{"status_2", "线上验证通过", "done"},
		{"status_1", "已解决&上线", "done"},
		{"closed", "已关闭", "done"},
		{"unconfirmed", "E1-已拒绝", "cancelled"},
		// Built-in keys without a display name.
		{"verified", "", "done"},
		{"rejected", "", "cancelled"},
		{"status_99", "任意跳转中间态", "backlog"},
		{"", "", "backlog"},
	}
	for _, c := range cases {
		if got := mapTapdStatus(c.key, c.name); got != c.want {
			t.Errorf("mapTapdStatus(%q, %q) = %q, want %q", c.key, c.name, got, c.want)
		}
	}
}

func TestIsTapdIgnoredStatus(t *testing.T) {
	for name, want := range map[string]bool{
		"A1-暂不处理": true, "暂不处理": true, "A0-待评估": false, "挂起": false, "": false,
	} {
		if got := isTapdIgnoredStatus(name); got != want {
			t.Errorf("isTapdIgnoredStatus(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIsTapdBugUnresolved(t *testing.T) {
	cases := []struct {
		key, name string
		want      bool
	}{
		{"new", "未解决", true},
		{"QA_audited", "C1-重新打开", true},
		{"assigned", "C2-处理中", true},
		{"in_progress", "", true},
		{"suspended", "挂起", true},
		{"status_17", "A1-暂不处理", false},
		{"resolved", "D1-已解决", false},
		{"status_4", "已解决未上线", false},
		{"closed", "已关闭", false},
		{"verified", "", false},
		{"rejected", "E1-已拒绝", false},
	}
	for _, c := range cases {
		if got := isTapdBugUnresolved(c.key, c.name); got != c.want {
			t.Errorf("isTapdBugUnresolved(%q, %q) = %v, want %v", c.key, c.name, got, c.want)
		}
	}
}
