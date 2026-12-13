// Package antigravity —— 读 AntiGravity 自己的账（`pricing_ledger_v1.json`）。
//
// 为什么不用 trail 的读取器：trail 的契约是**逐轮 jsonl**，而 AntiGravity 不落 jsonl
// （它落 SQLite 摘要 + 这份账本）。所以单独一个适配器：只做「用量与金额」，
// 不假装能还原逐轮对话 —— 近似出来的轨迹会被当成完整证据，比没有更危险。
//
// 账本字段（2026-12-13 实测）：每次调用一条，带 model / inputTokens / outputTokens /
// cacheReadTokens / thinkingTokens / costUSD / isPriced / date。金额是它自己算的，
// 我们不重算（与 trail 的 `priced_by=record` 同一条口径）。
package antigravity

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Call 是一条调用账。
type Call struct {
	Date       string  `json:"date"`
	Model      string  `json:"model"`
	ModelKey   string  `json:"modelKey"`
	Source     string  `json:"source"`
	In         int64   `json:"inputTokens"`
	Out        int64   `json:"outputTokens"`
	CacheRead  int64   `json:"cacheReadTokens"`
	Thinking   int64   `json:"thinkingTokens"`
	Total      int64   `json:"totalTokens"`
	CostUSD    float64 `json:"costUSD"`
	IsPriced   bool    `json:"isPriced"`
	IsEstimate bool    `json:"isEstimated"`
	Status     string  `json:"outcomeStatus"`
}

// Aggregate 是按天汇总的一行。
type Aggregate struct {
	Date      string  `json:"date"`
	Calls     int     `json:"calls"`
	In        int64   `json:"in"`
	Out       int64   `json:"out"`
	CacheRead int64   `json:"cache_read"`
	Thinking  int64   `json:"thinking"`
	CostUSD   float64 `json:"cost_usd"`
	// Unpriced 是「没有金额」的调用次数 —— 这些**不是 0 元**，是读不到价格。
	Unpriced int `json:"unpriced_calls,omitempty"`
}

// Ledger 是一份解析后的账。
type Ledger struct {
	Path     string
	Version  string
	Updated  string
	Calls    []Call
	BadLines int // 认不出的条目数（如实报，不静默丢）
}

// DefaultRoot 是 AntiGravity 的记录根（macOS）。
func DefaultRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity")
}

// LedgerPath 是账本文件的位置。
func LedgerPath(root string) string {
	if strings.TrimSpace(root) == "" {
		root = DefaultRoot()
	}
	return filepath.Join(root, "pricing_ledger_v1.json")
}

// Load 读账本。文件不在 = 这台机器没用过 AntiGravity（不是错误）。
func Load(root string) (Ledger, error) {
	p := LedgerPath(root)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return Ledger{Path: p}, nil
		}
		return Ledger{Path: p}, err
	}
	var f struct {
		Version string                     `json:"version"`
		Updated string                     `json:"updatedAt"`
		Calls   map[string]json.RawMessage `json:"calls"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return Ledger{Path: p}, errors.New("账本不是 JSON：" + err.Error())
	}
	l := Ledger{Path: p, Version: f.Version, Updated: f.Updated}
	keys := make([]string, 0, len(f.Calls))
	for k := range f.Calls {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var c Call
		if err := json.Unmarshal(f.Calls[k], &c); err != nil {
			l.BadLines++
			continue
		}
		if c.Date == "" {
			l.BadLines++
			continue
		}
		l.Calls = append(l.Calls, c)
	}
	sort.SliceStable(l.Calls, func(i, j int) bool {
		if l.Calls[i].Date != l.Calls[j].Date {
			return l.Calls[i].Date < l.Calls[j].Date
		}
		return l.Calls[i].Model < l.Calls[j].Model
	})
	return l, nil
}

// ByDay 按天汇总；days>0 时只保留最后 N 天（按账本里出现过的日期往后数，不是按自然日）。
func (l Ledger) ByDay(days int) []Aggregate {
	idx := map[string]*Aggregate{}
	for _, c := range l.Calls {
		a := idx[c.Date]
		if a == nil {
			a = &Aggregate{Date: c.Date}
			idx[c.Date] = a
		}
		a.Calls++
		a.In += c.In
		a.Out += c.Out
		a.CacheRead += c.CacheRead
		a.Thinking += c.Thinking
		if c.IsPriced {
			a.CostUSD += c.CostUSD
		} else {
			a.Unpriced++
		}
	}
	dates := make([]string, 0, len(idx))
	for d := range idx {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	if days > 0 && len(dates) > days {
		dates = dates[len(dates)-days:]
	}
	out := make([]Aggregate, 0, len(dates))
	for _, d := range dates {
		out = append(out, *idx[d])
	}
	return out
}

// ByModel 按模型汇总（同一天里谁花得多）。
func (l Ledger) ByModel() []Aggregate {
	idx := map[string]*Aggregate{}
	for _, c := range l.Calls {
		key := c.Model
		if key == "" {
			key = "(模型未知)"
		}
		a := idx[key]
		if a == nil {
			a = &Aggregate{Date: key}
			idx[key] = a
		}
		a.Calls++
		a.In += c.In
		a.Out += c.Out
		a.CacheRead += c.CacheRead
		a.Thinking += c.Thinking
		if c.IsPriced {
			a.CostUSD += c.CostUSD
		} else {
			a.Unpriced++
		}
	}
	keys := make([]string, 0, len(idx))
	for k := range idx {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Aggregate, 0, len(keys))
	for _, k := range keys {
		out = append(out, *idx[k])
	}
	return out
}
