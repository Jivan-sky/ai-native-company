package main

// anc trail rules —— 判据表本身的动作（议题 #40）：看版本、比两版、以及"回滚"。
//
// 回滚不做成命令：判据是文件，回滚 = 换回上一版文件（git checkout 也好、cp 也好），
// 这样"回滚"永远走的同一条路，不需要第二个机制。

import (
	"flag"
	"fmt"
	"os"

	"anc/internal/judge"
)

const trailRulesUsage = `anc trail rules <a.json> [b.json] [--json]

  anc trail rules rules.json              # 看这份判据表的版本 / 作者 / 签名人 / 条数
  anc trail rules old.json new.json       # 比两版：加了什么、删了什么、改了什么（删/改 → 退出码 1）

"回滚"不用单独命令：换回上一版文件即可（回滚走同一条路）。
`

func cmdTrailRules(args []string) int {
	fs := flag.NewFlagSet("trail rules", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args, map[string]bool{"json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) == 0 || len(pos) > 2 {
		fmt.Fprint(os.Stderr, trailRulesUsage)
		return 2
	}
	a, err := judge.LoadFile(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	if len(pos) == 1 {
		if *asJSON {
			printJSON(map[string]any{"schema": a.Schema, "version": a.Version, "author": a.Author,
				"signed_by": a.SignedBy, "rules": len(a.Rules)})
			return 0
		}
		fmt.Printf("判据表 %s\n", pos[0])
		fmt.Printf("  版本    %s\n", ruleMetaOrDash(a.Version))
		fmt.Printf("  作者    %s\n", ruleMetaOrDash(a.Author))
		fmt.Printf("  签名    %s\n", ruleMetaOrDash(a.SignedBy))
		fmt.Printf("  条数    %d\n", len(a.Rules))
		return 0
	}
	b, err := judge.LoadFile(pos[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	d := judge.DiffRules(a, b)
	if *asJSON {
		printJSON(map[string]any{"from": pos[0], "to": pos[1], "diff": d})
	} else {
		fmt.Printf("%s → %s\n", pos[0], pos[1])
		fmt.Printf("  相同 %d 条\n", d.Same)
		for _, id := range d.Added {
			fmt.Printf("  + %s\n", id)
		}
		for _, id := range d.Removed {
			fmt.Printf("  - %s（删掉了 —— 客户以为还在查的那条）\n", id)
		}
		for _, id := range d.Changed {
			fmt.Printf("  ~ %s（结论话术或条件变了）\n", id)
		}
		if d.Empty() {
			fmt.Println("  判据这一层没有变化")
		}
	}
	if len(d.Removed) > 0 || len(d.Changed) > 0 {
		// 删/改是"换判据"里最危险的两种，用退出码让脚本能拦
		return 1
	}
	return 0
}

func ruleMetaOrDash(s string) string {
	if s == "" {
		return "（没标）"
	}
	return s
}
