package main

// anc usage —— 按天/按模型看用量与金额（目前接 AntiGravity 的自带账本）。
//
// 为什么单开一条命令而不塞进 trail：trail 的契约是逐轮 jsonl；
// AntiGravity 没有 jsonl，只有账本。把它伪装成 trail 的一家用，会让人以为能逐轮看。

import (
	"flag"
	"fmt"
	"os"

	"anc/internal/antigravity"
)

const usageUsage = `anc usage —— 用量与金额（按天 / 按模型）

  anc usage [--harness antigravity] [--root <记录根>] [--days N] [--by-model] [--json]

口径：
  · 金额是**对方算的**（账本里的 costUSD）；没有金额的调用单列 unpriced，不当 0 元
  · 只做用量，不还原逐轮对话（AntiGravity 不落 jsonl）
  · 根默认 ~/.gemini/antigravity；换机器用 --root
`

func cmdUsage(args []string) int {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	harnessID := fs.String("harness", "antigravity", "哪一家（目前只支持 antigravity）")
	root := fs.String("root", "", "记录根（默认 ~/.gemini/antigravity）")
	days := fs.Int("days", 7, "只看最近 N 天（0 = 全部）")
	byModel := fs.Bool("by-model", false, "按模型汇总，而不是按天")
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args, map[string]bool{"by-model": true, "json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	_ = pos
	if *harnessID != "antigravity" {
		fmt.Fprintf(os.Stderr, "错误：目前只接了 antigravity（收到 %q）\n", *harnessID)
		return 2
	}
	l, err := antigravity.Load(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：读账本失败：%v\n", err)
		return 1
	}
	if len(l.Calls) == 0 {
		fmt.Printf("AntiGravity 账本里没有调用记录：%s\n", l.Path)
		return 0
	}
	var rows []antigravity.Aggregate
	if *byModel {
		rows = l.ByModel()
	} else {
		rows = l.ByDay(*days)
	}
	if *asJSON {
		printJSON(map[string]any{"schema": "anc.usage/v1", "harness": "antigravity",
			"ledger": l.Path, "version": l.Version, "rows": rows, "bad_entries": l.BadLines})
		return 0
	}
	fmt.Printf("anc usage —— AntiGravity（账本 v%s，%s）\n", l.Version, l.Path)
	if l.BadLines > 0 {
		fmt.Printf("  注意：有 %d 条认不出的账（没算进来）\n", l.BadLines)
	}
	if *byModel {
		fmt.Printf("  %-28s %6s %10s %10s %10s %12s\n", "模型", "调用", "输入", "输出", "缓存读", "金额(USD)")
	} else {
		fmt.Printf("  %-12s %6s %10s %10s %10s %12s\n", "日期", "调用", "输入", "输出", "缓存读", "金额(USD)")
	}
	var tot antigravity.Aggregate
	for _, r := range rows {
		label := r.Date
		if r.Unpriced > 0 {
			label += fmt.Sprintf("（%d 条无价）", r.Unpriced)
		}
		fmt.Printf("  %-28s %6d %10d %10d %10d %12.4f\n", label, r.Calls, r.In, r.Out, r.CacheRead, r.CostUSD)
		tot.Calls += r.Calls
		tot.In += r.In
		tot.Out += r.Out
		tot.CacheRead += r.CacheRead
		tot.CostUSD += r.CostUSD
		tot.Unpriced += r.Unpriced
	}
	fmt.Printf("  %-28s %6d %10d %10d %10d %12.4f\n", "合计", tot.Calls, tot.In, tot.Out, tot.CacheRead, tot.CostUSD)
	if tot.Unpriced > 0 {
		fmt.Printf("  其中 %d 条没有金额 —— 是**读不到价格**，不是 0 元\n", tot.Unpriced)
	}
	return 0
}
