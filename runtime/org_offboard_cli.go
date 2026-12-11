package main

// anc org offboard —— 成员离职：停人、撤权、留档（议题 #35）。
//
// 默认 dry-run：只说计划。--apply 才写（写前备份）。撤权需要 --by（谁来撤），
// 没有 --by 就只禁用、不撤权，并明说原因 —— 不静默。

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	orgpkg "anc/internal/org"
)

const orgOffboardUsage = `anc org offboard <vault> <成员> [--by <签发人>] [--apply] [--json]

离职三步：禁用成员 → 撤掉发给他的授权 → 保留历史（不删目录、不删 timeline）。

  --by <签发人>   撤权人；必须与权威源 issuer 一致。不给就只禁用、不撤权，并说明
  --apply         真落盘（默认只打印计划）；写前备份 persona.md
`

func cmdOrgOffboard(args []string) int {
	fs := flag.NewFlagSet("org offboard", flag.ContinueOnError)
	by := fs.String("by", "", "撤权人（必须与权威源一致）")
	apply := fs.Bool("apply", false, "真落盘")
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args, map[string]bool{"apply": true, "json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 2 {
		fmt.Fprint(os.Stderr, orgOffboardUsage)
		return 2
	}
	vault, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	plan, err := orgpkg.PlanOffboard(vault, pos[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	var problems []string
	if *apply {
		problems, err = orgpkg.ApplyOffboard(vault, plan, *by, time.Now())
		if err != nil {
			fmt.Fprintf(os.Stderr, "错误：%v\n", err)
			return 1
		}
	}
	if *asJSON {
		printJSON(map[string]any{"plan": plan, "apply": *apply, "problems": problems})
		if len(problems) > 0 {
			return 1
		}
		return 0
	}
	mode := "dry-run（只打印计划）"
	if *apply {
		mode = "已落盘"
	}
	fmt.Printf("anc org offboard —— %s\n", mode)
	fmt.Printf("  成员    %s（岗位 %s）\n", plan.Member, plan.Role)
	if plan.Disabled {
		fmt.Printf("  状态    已经是禁用\n")
	} else {
		fmt.Printf("  动作    persona 加 disabled: true（写前备份）\n")
	}
	if len(plan.Grants) == 0 {
		fmt.Printf("  撤权    没有发给他的授权\n")
	} else {
		fmt.Printf("  撤权    %d 条：%v\n", len(plan.Grants), plan.Grants)
	}
	fmt.Printf("  历史    保留（members/ 目录与 timeline 一条不动）\n")
	for _, p := range problems {
		fmt.Printf("  ⚠️ %s\n", p)
	}
	if !*apply {
		fmt.Println("\n（dry-run，未落盘；要写加 --apply）")
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}
