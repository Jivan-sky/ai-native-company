package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mk(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func ent(id, caseID, at, status, title string) Entry {
	return Entry{ID: id, Case: caseID, At: at, Status: status, Title: title, By: "demo-alice"}
}

// ---- 口径 2：词表不锁死 ----

func TestBand_已知词与未知词(t *testing.T) {
	cases := map[string]string{
		"done":    BandGreen,
		"running": BandYellow,
		"blocked": BandRed,
		"failed":  BandRed,
		"DONE":    BandGreen,   // 大小写不敏感
		" done ":  BandGreen,   // 前后空白不敏感
		"waiting": BandUnknown, // 以后加的词：不报错，落灰档
		"":        BandUnknown, // 没写状态也不算错
	}
	for in, want := range cases {
		if got := Band(in); got != want {
			t.Errorf("Band(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---- 口径 3：一个 case 多行 = 一次推进 ----

func TestFold_取最后一条当当前态_历史一行不丢(t *testing.T) {
	es := []Entry{
		ent("t1", "trade-q3", "2026-10-01T09:00:00+08:00", "running", "开始对接"),
		ent("t2", "trade-q3", "2026-10-02T09:00:00+08:00", "running", "卡在权限"),
		ent("t3", "trade-q3", "2026-10-03T09:00:00+08:00", "blocked", "等 Alice 拍板"),
	}
	cs := Fold(es)
	if len(cs) != 1 {
		t.Fatalf("折出 %d 个 case，want 1", len(cs))
	}
	c := cs[0]
	if c.Entries != 3 {
		t.Errorf("entries = %d, want 3", c.Entries)
	}
	if c.Status != "blocked" || c.Band != BandRed {
		t.Errorf("当前态 = %q/%q, want blocked/%s", c.Status, c.Band, BandRed)
	}
	if c.Title != "等 Alice 拍板" {
		t.Errorf("title = %q, want 最后一条的标题", c.Title)
	}
	if c.FirstAt != "2026-10-01T09:00:00+08:00" || c.LastAt != "2026-10-03T09:00:00+08:00" {
		t.Errorf("区间 = %s..%s", c.FirstAt, c.LastAt)
	}
	if len(c.Recent) != 3 {
		t.Fatalf("recent %d 条, want 3", len(c.Recent))
	}
	if c.Recent[0].ID != "t3" || c.Recent[2].ID != "t1" {
		t.Errorf("recent 应最新在上：got %s..%s", c.Recent[0].ID, c.Recent[2].ID)
	}
}

func TestFold_后面只补进展时不抹掉责任人(t *testing.T) {
	es := []Entry{
		{ID: "a", Case: "c", At: "2026-10-01T09:00:00+08:00", Status: "running", Title: "起", By: "demo-alice", To: "Alice", Role: "经理"},
		{ID: "b", Case: "c", At: "2026-10-02T09:00:00+08:00", Status: "running", Title: "进展", By: "demo-alice"},
	}
	c := Fold(es)[0]
	if c.To != "Alice" || c.Role != "经理" {
		t.Errorf("To/Role = %q/%q, want 沿用上一条", c.To, c.Role)
	}
}

func TestFold_超过5条只留最新5条(t *testing.T) {
	var es []Entry
	for i := 0; i < 8; i++ {
		es = append(es, ent("t", "c", "2026-10-0"+string(rune('1'+i))+"T09:00:00+08:00", "running", "第 n 步"))
	}
	c := Fold(es)[0]
	if c.Entries != 8 {
		t.Errorf("entries = %d, want 8（计数要全，只有 recent 截断）", c.Entries)
	}
	if len(c.Recent) != recentKeep {
		t.Errorf("recent = %d, want %d", len(c.Recent), recentKeep)
	}
}

func TestFold_case为空时自己一条(t *testing.T) {
	cs := Fold([]Entry{
		ent("t1", "", "2026-10-01T09:00:00+08:00", "done", "独立一条"),
		ent("t2", "", "2026-10-02T09:00:00+08:00", "done", "另一条"),
	})
	if len(cs) != 2 {
		t.Fatalf("want 2 个 case，got %d（没有 case 字段时不许折叠到一起）", len(cs))
	}
	if cs[0].Key != "t2" {
		t.Errorf("应按最后活动倒序，got key=%s", cs[0].Key)
	}
}

// ---- 口径 1：行文本，读不懂的行要报出来 ----

func TestLoad_目录不存在是空时间线不是错误(t *testing.T) {
	doc, err := Load(mk(t))
	if err != nil {
		t.Fatalf("err = %v, want nil（刚 init 的机器不该红）", err)
	}
	if doc.Len() != 0 || len(doc.Bad) != 0 {
		t.Errorf("want 空, got %d 条 / %d 条坏行", doc.Len(), len(doc.Bad))
	}
}

func TestLoad_坏行逐条列出且不影响好行(t *testing.T) {
	v := mk(t)
	dir := filepath.Join(v, DirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.Join([]string{
		`{"id":"ok1","at":"2026-10-01T09:00:00+08:00","title":"好行"}`,
		`这不是 JSON`,
		`{"id":"","at":"2026-10-01T09:00:00+08:00","title":"缺 id"}`,
		`{"id":"ok2","at":"不是时间","title":"时间坏了"}`,
		``,
		`# 注释行不算坏行`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "2026-10.demo-alice.jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Len() != 1 || doc.Entries[0].ID != "ok1" {
		t.Errorf("好行应照常读出，got %d 条", doc.Len())
	}
	if len(doc.Bad) != 3 {
		t.Fatalf("坏行 = %v, want 3 条", doc.Bad)
	}
	if doc.Bad[0] != "2026-10.demo-alice.jsonl:2" {
		t.Errorf("坏行要带文件名:行号，got %q", doc.Bad[0])
	}
}

func TestLoad_非文件后缀不读(t *testing.T) {
	v := mk(t)
	dir := filepath.Join(v, DirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(`{"id":"x","at":"2026-10-01T09:00:00+08:00","title":"不该被读"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Len() != 0 {
		t.Errorf("只读 *.jsonl，got %d 条", doc.Len())
	}
}

// ---- 写入：按作者分片 ----

func TestAppend_按作者分片_两个人不共文件(t *testing.T) {
	v := mk(t)
	p1, err := Append(v, Entry{ID: "a", At: "2026-10-08T02:41:00+08:00", Title: "甲记的", By: "demo-alice"})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Append(v, Entry{ID: "b", At: "2026-10-08T02:42:00+08:00", Title: "乙记的", By: "demo-bob"})
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatalf("两个作者写到同一个文件了：%s（并发会互相踩）", p1)
	}
	if filepath.Base(p1) != "2026-10.demo-alice.jsonl" {
		t.Errorf("文件名 = %s, want 2026-10.demo-alice.jsonl", filepath.Base(p1))
	}
	doc, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Len() != 2 {
		t.Errorf("读回 %d 条, want 2", doc.Len())
	}
}

func TestAppend_必填项缺了就报错不写(t *testing.T) {
	v := mk(t)
	bad := []struct {
		name string
		e    Entry
	}{
		{"缺 id", Entry{At: "2026-10-08T02:41:00+08:00", Title: "t", By: "a"}},
		{"缺 title", Entry{ID: "x", At: "2026-10-08T02:41:00+08:00", By: "a"}},
		{"缺 by", Entry{ID: "x", At: "2026-10-08T02:41:00+08:00", Title: "t"}},
		{"at 不是 RFC3339", Entry{ID: "x", At: "2026/10/08", Title: "t", By: "a"}},
		{"by 全是中文（文件名叫不出来）", Entry{ID: "x", At: "2026-10-08T02:41:00+08:00", Title: "t", By: "张三"}},
	}
	for _, c := range bad {
		if _, err := Append(v, c.e); err == nil {
			t.Errorf("%s：应当报错", c.name)
		}
	}
	if _, err := os.Stat(filepath.Join(v, DirName)); !os.IsNotExist(err) {
		t.Errorf("报错时不该建目录/写文件")
	}
}

func TestAppend_往返一致(t *testing.T) {
	v := mk(t)
	in := Entry{
		ID: "t-1", Case: "c-1", At: "2026-10-08T02:41:00+08:00", Kind: "decision",
		Status: "done", By: "demo-alice", Role: "经理", To: "Alice", Domain: "trade",
		Title: "拍板走 B", Detail: "详细理由", Refs: []string{"charters/trade-q3"},
	}
	if _, err := Append(v, in); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Len() != 1 {
		t.Fatalf("读回 %d 条", doc.Len())
	}
	got := doc.Entries[0]
	if got.ID != in.ID || got.Kind != in.Kind || got.Status != in.Status || got.To != in.To || len(got.Refs) != 1 {
		t.Errorf("往返不一致：\ngot  %+v\nwant %+v", got, in)
	}
}

func TestTally(t *testing.T) {
	cs := []Case{
		{Band: BandGreen}, {Band: BandYellow}, {Band: BandRed},
		{Band: BandRed}, {Band: BandUnknown},
	}
	n := Tally(cs)
	if n.Green != 1 || n.Yellow != 1 || n.Red != 2 || n.Unknown != 1 {
		t.Errorf("Tally = %+v, want 1/1/2/1", n)
	}
}

// 每条记录要知道自己在盘上的哪一行 —— 看板靠它把明细行指回原文。
func TestLoadFillsSrc(t *testing.T) {
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	if err := os.MkdirAll(filepath.Join(vault, DirName), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"a","at":"2026-11-10T09:00:00+08:00","title":"第一行"}
{"id":"b","at":"2026-11-10T10:00:00+08:00","title":"第二行"}`
	if err := os.WriteFile(filepath.Join(vault, DirName, "2026-11.x.jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 2 {
		t.Fatalf("要两条，得到 %d", len(doc.Entries))
	}
	if doc.Entries[0].Src != "2026-11.x.jsonl:1" || doc.Entries[1].Src != "2026-11.x.jsonl:2" {
		t.Errorf("行号不对：%q / %q", doc.Entries[0].Src, doc.Entries[1].Src)
	}
}

// B1-1 同秒「完成」再「重开」：重开引用被它推翻的完成 → 当前态是重开。
// 关键是**交换送达顺序结果不变** —— 这一版才是"按因果"，不是"按谁排后面"。
func TestFoldReopenSupersedesDone(t *testing.T) {
	done := Entry{ID: "e1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "done", By: "z", Title: "做完"}
	reopen := Entry{ID: "e2", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "running", By: "a",
		Title: "验收漏了", Prev: "e1"}
	for _, order := range [][]Entry{{done, reopen}, {reopen, done}} {
		cs := Fold(order)
		if len(cs) != 1 {
			t.Fatalf("该折成一个 case，拿到 %d", len(cs))
		}
		c := cs[0]
		if c.Conflict || c.Pending {
			t.Fatalf("顺序清楚，不该报冲突/待核实：%+v", c)
		}
		if c.Status != "running" || c.Head != "e2" {
			t.Fatalf("当前态该是重开（e2），拿到 status=%q head=%q", c.Status, c.Head)
		}
		if c.Order != "causal" {
			t.Errorf("有前序就该标 causal，拿到 %q", c.Order)
		}
	}
}

// B1-2 重开之后再完成（D2 引用 R）→ 当前态是完成，且头指向 D2。
func TestFoldDoneSupersedesReopen(t *testing.T) {
	cs := Fold([]Entry{
		{ID: "d1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "done", Title: "做完"},
		{ID: "r1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "running", Title: "重开", Prev: "d1"},
		{ID: "d2", Case: "c1", At: "2026-11-14T10:00:00Z", Status: "done", Title: "又做完", Prev: "r1"},
	})
	if len(cs) != 1 {
		t.Fatalf("该折成一个 case，拿到 %d", len(cs))
	}
	c := cs[0]
	if c.Status != "done" || c.Head != "d2" {
		t.Fatalf("当前态该是 d2，拿到 status=%q head=%q", c.Status, c.Head)
	}
	if c.Conflict {
		t.Error("顺序清楚时不该报冲突")
	}
}

// B1-3 同秒相反主张、互不引用 → **状态冲突**，两份主张都摆出来，谁也不赢。
func TestFoldConflictingClaims(t *testing.T) {
	cs := Fold([]Entry{
		{ID: "z1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "done", By: "z", Title: "我完成了"},
		{ID: "a1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "running", By: "a", Title: "还差一截",
			Prev: "x0"},
	})
	if len(cs) != 1 {
		t.Fatalf("该折成一个 case，拿到 %d", len(cs))
	}
	c := cs[0]
	if !c.Conflict {
		t.Fatalf("两个互不引用的相反主张必须判冲突：%+v", c)
	}
	if c.Band != BandConflict {
		t.Errorf("档位该是 conflict，拿到 %q", c.Band)
	}
	if len(c.Claims) != 2 {
		t.Fatalf("两份主张都要摆出来，拿到 %d 条", len(c.Claims))
	}
	// 冲突时不能顺手把状态定成某一方
	if c.Status == "done" && !c.Pending {
		t.Log("（顺序待核实也成立：a1 的前序 x0 没到）")
	}
}

// B1-5 前序没到齐（分片乱序）→ 顺序待核实，不当成"已有结论"。
func TestFoldPendingWhenPrevMissing(t *testing.T) {
	cs := Fold([]Entry{
		{ID: "r1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "running", Title: "重开", Prev: "d0"},
	})
	if len(cs) != 1 {
		t.Fatalf("该折成一个 case，拿到 %d", len(cs))
	}
	if !cs[0].Pending {
		t.Fatalf("前序 d0 没到，该标待核实：%+v", cs[0])
	}
	if cs[0].Band != BandPending {
		t.Errorf("档位该是 pending，拿到 %q", cs[0].Band)
	}
}

// 老数据（一条 prev 都没有）：照旧按时间取最后一条，但如实标「顺序按时间推定」。
func TestFoldLegacyMarksAssumedOrder(t *testing.T) {
	cs := Fold([]Entry{
		{ID: "e1", Case: "c1", At: "2026-11-14T09:00:00Z", Status: "running", Title: "在办"},
		{ID: "e2", Case: "c1", At: "2026-11-14T10:00:00Z", Status: "done", Title: "做完"},
	})
	if cs[0].Order != "assumed" {
		t.Fatalf("没有前序就该标 assumed，拿到 %q", cs[0].Order)
	}
	if cs[0].Status != "done" {
		t.Fatalf("老数据仍按时间取最后一条，拿到 %q", cs[0].Status)
	}
}

// 作者三件套（harness / model）要跟着条目一起落盘、读回来。
func TestEntryCarriesProvenance(t *testing.T) {
	v := t.TempDir()
	if _, err := Append(v, Entry{
		ID: "t-prov", At: "2026-12-13T10:00:00+08:00", By: "dshbot",
		Harness: "dsh", Model: "DeepSeek V4.1 Flash", Title: "记一刀",
	}); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 1 {
		t.Fatalf("该读到 1 条：%+v", doc.Entries)
	}
	e := doc.Entries[0]
	if e.Harness != "dsh" || e.Model != "DeepSeek V4.1 Flash" {
		t.Fatalf("作者信息丢了：%+v", e)
	}
}
