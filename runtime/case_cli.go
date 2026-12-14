package main

// anc case trace —— 一件事的全过程（timeline / 会话 / 审计 / git 一条线）。
//
// 只归集，不推断：四路源里有什么摆什么，缺的写进 Gaps。

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"anc/internal/casetrace"
)

const caseUsage = `anc case trace <vault> <case> [--repo <仓库目录>] [--json]

把一件事的全过程拉到一条线上：
  timeline 行（谁开的、谁验的、什么时候）
  会话指针（refs 里的 harness:/session:）
  审计记录（basis/ref/derived_from 里提到这个 case 的）
  git 提交（给 --repo 才查）

口径：只归集、不推断；缺哪一路就在 gaps 里说，不假装完整。
`

func cmdCase(args []string) int {
	if len(args) == 0 || args[0] != "trace" {
		fmt.Fprint(os.Stderr, caseUsage)
		return 2
	}
	fs := flag.NewFlagSet("case trace", flag.ContinueOnError)
	repo := fs.String("repo", "", "仓库目录（查 git 提交用）")
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args[1:], map[string]bool{"json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 2 {
		fmt.Fprint(os.Stderr, caseUsage)
		return 2
	}
	vault, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	tr, err := casetrace.Collect(vault, pos[1], *repo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	if *asJSON {
		printJSON(tr)
		return 0
	}
	fmt.Printf("anc case trace —— %s\n", tr.Case)
	if len(tr.Entries) == 0 {
		fmt.Println("  （timeline 里没有这个 case）")
	}
	for _, e := range tr.Entries {
		fmt.Printf("  %s  [%s/%s]  %s · by %s\n", e.At, e.Kind, e.Status, e.Title, e.By)
		if e.Detail != "" {
			fmt.Printf("      %s\n", oneLineText(e.Detail))
		}
	}
	if len(tr.Authors) > 0 {
		fmt.Printf("  作者    %s\n", strings.Join(tr.Authors, " "))
	}
	if len(tr.Experiences) > 0 {
		fmt.Printf("  经验    %s\n", strings.Join(tr.Experiences, " "))
	}
	if len(tr.Sessions) > 0 {
		fmt.Printf("  会话    %v\n", tr.Sessions)
	}
	if len(tr.Refs) > 0 {
		fmt.Printf("  引用    %v\n", tr.Refs)
	}
	if len(tr.Audits) > 0 {
		fmt.Printf("  审计    %d 条\n", len(tr.Audits))
		for _, a := range tr.Audits {
			fmt.Printf("    %s  %s %s %s → %s\n", a.At, a.Actor, a.Action, a.Object, a.Result)
		}
	}
	if len(tr.Commits) > 0 {
		fmt.Printf("  提交    %d 条\n", len(tr.Commits))
		for _, c := range tr.Commits {
			fmt.Printf("    %s\n", c)
		}
	}
	if len(tr.Gaps) > 0 {
		fmt.Println("  缺口：")
		for _, g := range tr.Gaps {
			fmt.Printf("    · %s\n", g)
		}
	}
	return 0
}

// oneLineText 压成一行显示（不改内容，只换行）
func oneLineText(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\n' {
			r = ' '
		}
		out = append(out, r)
	}
	return string(out)
}
