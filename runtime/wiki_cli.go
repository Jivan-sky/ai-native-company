package main

// anc wiki —— LLM wiki 的体检 / 压缩 / 索引（三级 agent 的机制层）。
//
// 三条边界写死在命令里：
//
//	scan   只读：出问题清单，不写
//	compact 落盘：旧版进 .history，来源不许丢；正文由模型给
//	index  只写一张 _index.md，不碰页面

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"anc/internal/wiki"
)

const wikiUsage = `anc wiki —— LLM wiki（体检 / 压缩 / 索引）

  anc wiki scan <vault> [--json]                 # 只读：过长 / 无来源 / 陈旧 / 重复
  anc wiki compact <vault> <页> --body-file <f> [--by 谁] [--dry-run]
                                                 # 落盘：旧版进 .history/<名>/v<N>.md
  anc wiki index <vault>                         # 生成 <知识根>/_index.md

口径：
  · 页面契约：frontmatter 里 title / source / reviewed_at / version（客户可加 stale_after_days）
  · 阈值：单页 16KB、90 天没复核 —— 都可在页面里逐页覆盖
  · 压缩只压正文，**来源留在 frontmatter**；正文里也不许把"来源"整段删掉
`

func cmdWiki(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, wikiUsage)
		return 2
	}
	switch args[0] {
	case "scan":
		return cmdWikiScan(args[1:])
	case "compact":
		return cmdWikiCompact(args[1:])
	case "index":
		return cmdWikiIndex(args[1:])
	}
	fmt.Fprintf(os.Stderr, "错误：不认识子命令 %q\n\n", args[0])
	fmt.Fprint(os.Stderr, wikiUsage)
	return 2
}

func cmdWikiScan(args []string) int {
	fs := flag.NewFlagSet("wiki scan", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args, map[string]bool{"json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprint(os.Stderr, wikiUsage)
		return 2
	}
	vault, _ := filepath.Abs(pos[0])
	issues, pages, err := wiki.Scan(vault, time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	if *asJSON {
		printJSON(map[string]any{"pages": len(pages), "issues": issues})
	} else {
		fmt.Printf("anc wiki scan —— %d 页\n", len(pages))
		if len(issues) == 0 {
			fmt.Println("  ✅ 没有发现：长度、来源、复核日期、重复四项都过")
		}
		for _, is := range issues {
			fmt.Printf("  %-14s %s\n      %s\n", is.Kind, is.Page, is.Detail)
		}
	}
	// 有问题不代表命令失败：体检结果本来就是给人看的清单
	return 0
}

func cmdWikiCompact(args []string) int {
	fs := flag.NewFlagSet("wiki compact", flag.ContinueOnError)
	bodyFile := fs.String("body-file", "", "压好的正文（模型给的）")
	by := fs.String("by", "", "谁压的")
	dry := fs.Bool("dry-run", false, "只打印将要做什么")
	fa, pos := splitArgs(args, map[string]bool{"dry-run": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 2 || *bodyFile == "" {
		fmt.Fprint(os.Stderr, wikiUsage)
		return 2
	}
	vault, _ := filepath.Abs(pos[0])
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：读不到正文文件：%v\n", err)
		return 1
	}
	if *dry {
		fmt.Printf("（dry-run）会把 %s 的旧版归档到 .history，正文换成 %d 字节\n", pos[1], len(body))
		return 0
	}
	pg, err := wiki.Compact(vault, pos[1], string(body), *by, time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	fmt.Printf("✅ 已压 %s → v%d（%d 字节，来源 %d 条）\n", pg.Path, pg.Version, pg.Bytes, len(pg.Sources))
	return 0
}

func cmdWikiIndex(args []string) int {
	fs := flag.NewFlagSet("wiki index", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if len(args) != 1 {
		fmt.Fprint(os.Stderr, wikiUsage)
		return 2
	}
	vault, _ := filepath.Abs(args[0])
	p, err := wiki.WriteIndex(vault, time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	fmt.Printf("✅ 索引已写：%s\n", p)
	return 0
}
