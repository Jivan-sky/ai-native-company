package exp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newVault(t *testing.T) string { t.Helper(); return t.TempDir() }

func candidate(t *testing.T, v string) Experience {
	t.Helper()
	e, err := Add(v, Experience{ID: "e1", Title: "口径以附件三为准", Claim: "对账先看附件三",
		Scope: "财务/对账", From: []string{"timeline:ev-1"}, By: "alice"})
	if err != nil {
		t.Fatalf("建候选失败：%v", err)
	}
	return e
}

// 判据 7：未经人工确认，**不许**部署。
func TestDeployWithoutApprovalIsRefused(t *testing.T) {
	v := newVault(t)
	candidate(t, v)
	if _, err := Deploy(v, "e1", "bob"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("该被 ErrNotApproved 拒，拿到 %v", err)
	}
	if got, _ := Get(v, "e1"); got.Status != StatusCandidate {
		t.Fatalf("被拒后状态不该变，拿到 %s", got.Status)
	}
}

// 判据 8：部署要留版本与 digest，台账可查。
func TestDeployWritesVersionAndDigestToLedger(t *testing.T) {
	v := newVault(t)
	candidate(t, v)
	if _, err := Approve(v, "e1", "bob", "证据够"); err != nil {
		t.Fatalf("approve 失败：%v", err)
	}
	e, err := Deploy(v, "e1", "bob")
	if err != nil {
		t.Fatalf("deploy 失败：%v", err)
	}
	if e.Version != 1 {
		t.Fatalf("首次部署版本该是 1，拿到 %d", e.Version)
	}
	led, _ := LedgerOf(v)
	if len(led) != 3 {
		t.Fatalf("台账该有 3 行（add/approve/deploy），拿到 %d", len(led))
	}
	last := led[len(led)-1]
	if last.Action != "deploy" || last.Digest == "" || last.Version != 1 {
		t.Fatalf("部署行要带 digest 与 version，拿到 %+v", last)
	}
}

// 判据 12：否决要留理由，且状态可查（垃圾池不是黑洞）。
func TestRejectRequiresWhyAndIsQueryable(t *testing.T) {
	v := newVault(t)
	candidate(t, v)
	if _, err := Reject(v, "e1", "bob", ""); err == nil {
		t.Fatal("不写理由的否决该被拒")
	}
	e, err := Reject(v, "e1", "bob", "只是巧合，不是可复用经验")
	if err != nil {
		t.Fatalf("reject 失败：%v", err)
	}
	if e.Status != StatusRejected {
		t.Fatalf("状态该是 rejected，拿到 %s", e.Status)
	}
	all, _ := List(v)
	if len(all) != 1 || all[0].Status != StatusRejected {
		t.Fatalf("被否决的条目要能查到，拿到 %+v", all)
	}
}

// 没有出处的"经验"不许入库（判据 1）。
func TestAddRequiresFrom(t *testing.T) {
	v := newVault(t)
	if _, err := Add(v, Experience{ID: "e2", Claim: "一句没有出处的结论"}); err == nil {
		t.Fatal("没有 from 的经验该被拒")
	}
}

// 废止要理由，且留下台账。
func TestRetireRequiresWhy(t *testing.T) {
	v := newVault(t)
	candidate(t, v)
	if _, err := Approve(v, "e1", "bob", "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := Deploy(v, "e1", "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := Retire(v, "e1", "bob", ""); err == nil {
		t.Fatal("不写理由的废止该被拒")
	}
	e, err := Retire(v, "e1", "bob", "口径改了")
	if err != nil {
		t.Fatalf("retire 失败：%v", err)
	}
	if e.Status != StatusRetired {
		t.Fatalf("状态该是 retired，拿到 %s", e.Status)
	}
}

// 六格「判断序列」要能往返：存进去、读回来、渲染进 SKILL.md。
func TestExperienceSixFieldsRoundTrip(t *testing.T) {
	v := t.TempDir()
	e, err := Add(v, Experience{
		ID: "exp-six", Title: "销售异议处理", Claim: "先复述再报价",
		Scope: "销售/报价", From: []string{"case:T-1"}, By: "alice",
		Situation: "客户嫌贵", Signals: "连问三次折扣", Decision: "先确认预算口径",
		Action: "复述预算再给区间", Counterexample: "客户已明确砍价到底价时不必再问",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(v, e.ID, "bob", "可复用"); err != nil {
		t.Fatal(err)
	}
	if _, err := Deploy(v, e.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(v, "skills", e.ID, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"## 情境", "## 信号", "## 判断", "## 动作", "## 反例", "先确认预算口径"} {
		if !strings.Contains(text, want) {
			t.Errorf("SKILL.md 缺 %q：\n%s", want, text)
		}
	}
	// 读回来六格还在
	got, err := Get(v, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Signals != "连问三次折扣" || got.Counterexample == "" {
		t.Fatalf("读回来六格丢了：%+v", got)
	}
}

// 经验要记下「谁在什么模型上抽出来的」；探测不到就留空，不猜。
func TestExperienceCarriesProvenance(t *testing.T) {
	v := t.TempDir()
	t.Setenv("DSH_SESSION_ID", "")
	t.Setenv("CODEX_HOME", "/nonexistent")
	t.Setenv("ANTHROPIC_MODEL", "claude-opus-5-5")
	e, err := Add(v, Experience{ID: "exp-prov", Title: "t", Claim: "c", Scope: "s",
		From: []string{"case:x"}, By: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if e.Harness != "claude" || e.Model != "Claude Opus 5.5" {
		t.Fatalf("作者三件套没记上：%+v", e)
	}
	got, err := Get(v, "exp-prov")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "Claude Opus 5.5" {
		t.Fatalf("读回来丢了：%+v", got)
	}
}

// 只有已部署的经验能被记为「被用过」；同一 (id, task, by) 重复记只留一条（settle 会重投）。
func TestRecordUseRequiresDeployedAndDedupes(t *testing.T) {
	v := t.TempDir()
	t.Setenv("DSH_SESSION_ID", "")
	t.Setenv("CODEX_HOME", "/nonexistent")
	t.Setenv("ANTHROPIC_MODEL", "claude-opus-5-5")
	e, err := Add(v, Experience{ID: "exp-u", Title: "t", Claim: "c", Scope: "s", From: []string{"case:x"}, By: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordUse(v, Use{ID: e.ID, By: "bob", Task: "T-1"}); err == nil {
		t.Fatal("candidate 还没部署，不该记成被用过")
	}
	if _, err := Approve(v, e.ID, "alice", "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := Deploy(v, e.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	u1, err := RecordUse(v, Use{ID: e.ID, By: "bob", Task: "T-1"})
	if err != nil {
		t.Fatal(err)
	}
	if u1.Model != "Claude Opus 5.5" {
		t.Fatalf("使用记录要带模型：%+v", u1)
	}
	if _, err := RecordUse(v, Use{ID: e.ID, By: "bob", Task: "T-1"}); err != nil {
		t.Fatal(err)
	}
	uses, err := Uses(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) != 1 {
		t.Fatalf("重复记同一 (id,task,by) 该只留一条，拿到 %d 条", len(uses))
	}
}
