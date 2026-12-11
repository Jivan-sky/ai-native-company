package org

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func offboardVault(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("..", "..", "testdata", "orgs", "domains"))
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatalf("拷贝夹具失败：%v", err)
	}
	// 给 alice 一条授权，让"撤权"有东西可撤
	// 授权文件是 `grant:` 段（与 DESIGN §7.1.15 一致），不是平铺字段
	g := "---\ngrant:\n  from: manager\n  to: alice\n  action: read\n  object: projects\n  reason: 验收\n---\n\n# 只读\n"
	if err := os.MkdirAll(filepath.Join(dst, "grants"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "grants", "g-alice-read.md"), []byte(g), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// 计划：列出要撤的授权；不存在的人直接报错（不猜）。
func TestPlanOffboard(t *testing.T) {
	v := offboardVault(t)
	p, err := PlanOffboard(v, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Grants) != 1 || p.Grants[0] != "g-alice-read" {
		t.Fatalf("该列出 alice 的授权：%+v", p)
	}
	if _, err := PlanOffboard(v, "ghost"); err == nil {
		t.Fatal("不存在的人该报错")
	}
}

// 落盘：disabled: true + 备份 + 目录还在（历史不删）。
func TestApplyOffboardKeepsHistory(t *testing.T) {
	v := offboardVault(t)
	p, _ := PlanOffboard(v, "alice")
	if _, err := ApplyOffboard(v, p, "", time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("没有 --by 时也应该禁用成功（只是不撤权）：%v", err)
	}
	p2 := filepath.Join(v, "members", "alice", "persona.md")
	b, err := os.ReadFile(p2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "disabled: true") {
		t.Fatalf("没有写上 disabled：\n%s", b)
	}
	// 历史保真：目录与 timeline 都在
	if _, err := os.Stat(filepath.Join(v, "members", "alice")); err != nil {
		t.Fatal("members 目录不该被删")
	}
	ents, _ := os.ReadDir(filepath.Join(v, "members", "alice"))
	found := false
	for _, e := range ents {
		if strings.Contains(e.Name(), ".bak-") {
			found = true
		}
	}
	if !found {
		t.Fatal("写前必须备份")
	}
}

// 已禁用的人再跑一次要拒绝，不重复写。
func TestApplyOffboardRejectsTwice(t *testing.T) {
	v := offboardVault(t)
	p, _ := PlanOffboard(v, "alice")
	if _, err := ApplyOffboard(v, p, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	p2, _ := PlanOffboard(v, "alice")
	if !p2.Disabled {
		t.Fatal("第二次计划该看到已禁用")
	}
	if _, err := ApplyOffboard(v, p2, "", time.Now()); err == nil {
		t.Fatal("已禁用还写，该拒绝")
	}
}

// 停用之后，身份解析要解不出来 —— 否则「离职」只是改了个字段。
func TestDisabledMemberLosesIdentity(t *testing.T) {
	v := offboardVault(t)
	p, _ := PlanOffboard(v, "alice")
	if _, err := ApplyOffboard(v, p, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	o, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := o.Identity("alice"); ok {
		t.Fatal("已停用的成员不该还能解出身份")
	}
	// 历史仍在：成员记录还在 org 里（只是禁用）
	if _, ok := o.Member("alice"); !ok {
		t.Fatal("停用不是删除 —— members/ 记录要保留")
	}
}
