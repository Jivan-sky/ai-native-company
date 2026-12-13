package antigravity

import (
	"os"
	"testing"
)

func writeLedger(t *testing.T, root, body string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LedgerPath(root), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 按天汇总；没有金额的调用单独计数（不是 0 元）。
func TestByDayAndUnpriced(t *testing.T) {
	root := t.TempDir()
	writeLedger(t, root, `{"version":"1.0.0","calls":{
	  "a":{"date":"2026-12-06","model":"Gemini 4","inputTokens":100,"outputTokens":10,"costUSD":0.5,"isPriced":true},
	  "b":{"date":"2026-12-06","model":"Gemini 4","inputTokens":50,"outputTokens":5,"costUSD":0.2,"isPriced":true},
	  "c":{"date":"2026-12-07","model":"Gemini 4","inputTokens":70,"outputTokens":7,"isPriced":false}
	}}`)
	l, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Calls) != 3 {
		t.Fatalf("该读到 3 条，拿到 %d", len(l.Calls))
	}
	days := l.ByDay(0)
	if len(days) != 2 {
		t.Fatalf("该有 2 天，拿到 %+v", days)
	}
	if days[0].Calls != 2 || days[0].CostUSD != 0.7 || days[0].In != 150 {
		t.Fatalf("12-06 汇总不对：%+v", days[0])
	}
	if days[1].Unpriced != 1 || days[1].CostUSD != 0 {
		t.Fatalf("没金额的调用该单列且不计钱：%+v", days[1])
	}
}

// 文件不存在 = 没用过，不是错误。
func TestLoadMissingIsNotError(t *testing.T) {
	l, err := Load(t.TempDir())
	if err != nil || len(l.Calls) != 0 {
		t.Fatalf("空目录该返回空账且不报错：%v %v", l.Calls, err)
	}
}

// 坏条目计数，不静默丢。
func TestLoadCountsBadEntries(t *testing.T) {
	root := t.TempDir()
	writeLedger(t, root, `{"calls":{"ok":{"date":"2026-12-06"},"bad":"not-an-object"}}`)
	l, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Calls) != 1 || l.BadLines != 1 {
		t.Fatalf("该 1 好 1 坏：%+v", l)
	}
}
