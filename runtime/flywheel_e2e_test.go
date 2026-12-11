package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anc/internal/casework"
	"anc/internal/ctxpack"
	"anc/internal/effect"
	"anc/internal/exp"
	"anc/internal/org"
)

// 飞轮一圈（议题 #26）：卡点 → 突破 → 蒸馏候选 → 人批准 → 部署成技能 →
// 另一个岗位声明使用 → 它的上下文里拿得到正文 → 效果盘点算得到采纳。
//
// 这条用例的意义：把"四环都有实现"变成"四环接得上"。
func TestFlywheelEndToEnd(t *testing.T) {
	v := t.TempDir()
	src, _ := filepath.Abs(filepath.Join("testdata", "orgs", "domains"))
	if err := os.CopyFS(v, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}

	// ① 落下来：一件办完的事，留下卡点与可复用的突破
	if _, err := casework.AddBlocker(v, casework.Blocker{ID: "b1", Title: "对账口径不一致", Kind: "口径", Domain: "trade", Case: "task-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := casework.AddBreakthrough(v, casework.Breakthrough{ID: "bt1", BlockerID: "b1",
		Method: "以附件三为准逐项核", Reusable: true, Scope: "财务/对账"}); err != nil {
		t.Fatal(err)
	}

	// ② 蒸馏：结账时会自动触发，这里直接调同一个函数
	made, skipped, err := casework.DistillCase(v, "task-1", casework.DistillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 {
		t.Fatalf("该产出 1 条候选，拿到 %d（跳过：%v）", len(made), skipped)
	}
	id := made[0].Experience.ID

	// ③ 人点头 + 生效（固化）
	if _, err := exp.Approve(v, id, "bob", "这个做法可复用"); err != nil {
		t.Fatal(err)
	}
	if _, err := exp.Deploy(v, id, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(v, "skills", id, "SKILL.md")); err != nil {
		t.Fatalf("部署后 skills/%s/SKILL.md 该存在：%v", id, err)
	}

	// ④ 另一个岗位声明使用（回流靠声明，不靠推送）
	rolePath := filepath.Join(v, "roles", "manager", "persona.md")
	rb, err := os.ReadFile(rolePath)
	if err != nil {
		t.Fatal(err)
	}
	patched := strings.Replace(string(rb), "skills: [", "skills: ["+id+", ", 1)
	if patched == string(rb) {
		patched = strings.Replace(string(rb), "skills:", "skills: ["+id+"]", 1)
	}
	if err := os.WriteFile(rolePath, []byte(patched), 0o644); err != nil {
		t.Fatal(err)
	}

	// ⑤ 这个岗位的成员，上下文里要看得到正文（不是"登记了但拿不到"）
	o, err := org.Load(v)
	if err != nil {
		t.Fatalf("装载失败：%v", err)
	}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	out, refused := ctxpack.Assemble(o, v, "alice", "", "", now, ctxpack.TasksIn{Wired: false})
	if refused {
		t.Fatalf("装配不该被拒：%+v", out.Refused)
	}
	found := false
	for _, s := range out.Skills {
		if s.Name == id {
			if s.Missing {
				t.Fatalf("技能登记了但正文拿不到：%+v", s)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("上下文里没有这条技能：%+v", out.Skills)
	}

	// ⑥ 效果盘点：算得到"被一个岗位采纳"
	rep, err := effect.Compute(v)
	if err != nil {
		t.Fatal(err)
	}
	adopted := 0
	for _, s := range rep.Skills {
		if s.ID == id {
			adopted = s.Adopted
		}
	}
	if adopted == 0 {
		t.Fatalf("效果盘点没算到采纳：%+v", rep.Skills)
	}
}
