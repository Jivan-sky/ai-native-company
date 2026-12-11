package org

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// memberVault 拷一份真夹具再改 alice 的 open_id —— 手搓最小 vault 会一路红档，
// 而 BackfillPlan 走的是 org.Load（要合规才读）。
func memberVault(t *testing.T, openID string) string {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("..", "..", "testdata", "orgs", "domains"))
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatalf("拷贝夹具失败：%v", err)
	}
	p := filepath.Join(dst, "members", "alice", "persona.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	// 把夹具里的 open_id 换成给定值
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "open_id:") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			lines[i] = indent + "open_id: " + openID
		}
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// 约束 1：只动占位符；真人填过的不碰。
func TestPlaceholderOpenID(t *testing.T) {
	cases := []struct {
		open, member string
		want         bool
	}{
		{"", "alice", true},
		{"ou_alice", "alice", true},
		{"ou_real_open_id", "alice", false},
	}
	for _, c := range cases {
		if got := PlaceholderOpenID(c.open, c.member); got != c.want {
			t.Errorf("PlaceholderOpenID(%q,%q)=%v，期望 %v", c.open, c.member, got, c.want)
		}
	}
}

// 计划：占位符要回填；真值跳过；缺 app_id 跳过。
func TestBackfillPlan(t *testing.T) {
	v := memberVault(t, "ou_alice")
	plan, err := BackfillPlan(v)
	if err != nil {
		t.Fatal(err)
	}
	find := func(ps []BackfillItem, name string) BackfillItem {
		for _, it := range ps {
			if it.Member == name {
				return it
			}
		}
		t.Fatalf("计划里没有 %s：%+v", name, ps)
		return BackfillItem{}
	}
	a := find(plan, "alice")
	if a.Skip != "" || a.AppID == "" {
		t.Fatalf("占位符该进计划：%+v", a)
	}
	// 夹具里别人填的是真值 → 必须跳过（不碰）
	if b := find(plan, "bob"); !strings.Contains(b.Skip, "已是真值") {
		t.Fatalf("真人填过的该跳过：%+v", b)
	}
}

// 约束 3：落盘前备份、只改 open_id 行、并留一行说明（约束 2）。
func TestApplyOpenIDWritesBackupAndNote(t *testing.T) {
	v := memberVault(t, "ou_alice")
	if err := ApplyOpenID(v, BackfillItem{Member: "alice", NewOpen: "ou_real_owner"}, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(v, "members", "alice", "persona.md")
	b, _ := os.ReadFile(p)
	text := string(b)
	if !strings.Contains(text, "open_id: ou_real_owner") {
		t.Fatalf("open_id 没写进去：\n%s", text)
	}
	if strings.Contains(text, "open_id: ou_alice") {
		t.Fatalf("旧占位符还在：\n%s", text)
	}
	if !strings.Contains(text, "应用 owner") {
		t.Fatalf("必须留一行说明这是 owner 兜底：\n%s", text)
	}
	// 备份存在
	ents, _ := os.ReadDir(filepath.Join(v, "members", "alice"))
	found := false
	for _, e := range ents {
		if strings.Contains(e.Name(), ".bak-") {
			found = true
		}
	}
	if !found {
		t.Fatal("落盘前必须备份 persona.md")
	}
}

// 约束 1 的第二半：文件已被改成真值时，即便计划让写也拒绝（防覆盖）。
func TestApplyOpenIDRefusesWhenAlreadyReal(t *testing.T) {
	v := memberVault(t, "ou_real_value")
	if err := ApplyOpenID(v, BackfillItem{Member: "alice", NewOpen: "ou_other"}, time.Now()); err == nil {
		t.Fatal("已是真值还写，会让真人填的值被覆盖 —— 该拒绝")
	}
}

// 约束 4：新值为空 = 不落占位符。
func TestApplyOpenIDRefusesEmpty(t *testing.T) {
	v := memberVault(t, "ou_alice")
	if err := ApplyOpenID(v, BackfillItem{Member: "alice", NewOpen: "  "}, time.Now()); err == nil {
		t.Fatal("空值不该落盘")
	}
}
