package casetrace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"anc/internal/audit"
	"anc/internal/timeline"
)

func seed(t *testing.T, vault string) {
	t.Helper()
	at := "2026-12-13T10:00:00+08:00"
	if _, err := timeline.Append(vault, timeline.Entry{
		ID: "task-T-1", Case: "T-1", At: at, Kind: "execution", Status: "done",
		By: "codexbot", Title: "做了一件事", Detail: "会话 codex-session-01a221e3 完成",
		Refs: []string{"harness:codex-session-01a221e3#turn-3"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := audit.Append(vault, audit.Record{
		ID: "a1", At: at, Actor: "codexbot", Action: "write", Object: "contract.md",
		Result: "ok", Role: "manager", Basis: "task:T-1", DerivedFrom: []string{},
	}); err != nil {
		t.Fatal(err)
	}
}

// 四路源里有什么就摆什么：timeline + 会话指针 + 审计；没给 repo 要如实报缺。
func TestCollectGathersTimelineSessionsAudits(t *testing.T) {
	v := t.TempDir()
	seed(t, v)
	tr, err := Collect(v, "T-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Entries) != 1 {
		t.Fatalf("timeline 该有 1 条：%+v", tr.Entries)
	}
	if len(tr.Sessions) == 0 {
		t.Fatalf("该从 refs/detail 认出会话：%+v", tr.Refs)
	}
	if len(tr.Audits) != 1 {
		t.Fatalf("审计该按 Basis 认出来：%+v", tr.Audits)
	}
	found := false
	for _, g := range tr.Gaps {
		if g == "没给 --repo，git 改动没查（要看改了什么就加 --repo <仓库目录>）" {
			found = true
		}
	}
	if !found {
		t.Fatalf("没给 repo 该报缺：%v", tr.Gaps)
	}
}

// id 写错时要说清"timeline 里没有"，而不是给一份空报告。
func TestCollectMissingCaseExplains(t *testing.T) {
	v := t.TempDir()
	tr, err := Collect(v, "T-不存在", "")
	if err != nil {
		t.Fatal(err)
	}
	hit := false
	for _, g := range tr.Gaps {
		if len(g) > 0 && (g[0:4] == "time") {
			hit = true
		}
	}
	if !hit {
		t.Fatalf("该报 timeline 里没有这个 case：%v", tr.Gaps)
	}
	_ = os.MkdirAll(filepath.Join(v, "x"), 0o755)
	_ = time.Now()
}

// refs 里的 session:/commit: 要能直接认出来（不依赖 --repo）。
func TestCollectReadsSessionAndCommitRefs(t *testing.T) {
	v := t.TempDir()
	if _, err := timeline.Append(v, timeline.Entry{
		ID: "task-T-2", Case: "T-2", At: "2026-12-13T10:00:00+08:00",
		Kind: "execution", Status: "done", By: "a", Title: "t",
		Refs: []string{"session:codex-live-777", "commit:abc1234"},
	}); err != nil {
		t.Fatal(err)
	}
	tr, err := Collect(v, "T-2", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Sessions) != 1 || tr.Sessions[0] != "codex-live-777" {
		t.Fatalf("会话没认出来：%+v", tr.Sessions)
	}
	if len(tr.Commits) != 1 || tr.Commits[0] != "abc1234" {
		t.Fatalf("提交没认出来：%+v", tr.Commits)
	}
}

// refs 里的 exp:<id> 要被认成「用了哪条经验」（与 session:/commit: 同等待遇）。
func TestCollectReadsExperienceRefs(t *testing.T) {
	v := t.TempDir()
	if _, err := timeline.Append(v, timeline.Entry{
		ID: "task-T-3", Case: "T-3", At: "2026-12-14T10:00:00+08:00",
		Kind: "execution", Status: "done", By: "bob", Title: "t",
		Refs: []string{"exp:exp-q3-diff", "session:session-abc"},
	}); err != nil {
		t.Fatal(err)
	}
	tr, err := Collect(v, "T-3", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Experiences) != 1 || tr.Experiences[0] != "exp-q3-diff" {
		t.Fatalf("经验引用没认出来：%+v", tr.Experiences)
	}
}
