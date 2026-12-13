package main

// anc rag assess —— 「该不该上 RAG」的判据执行器。
//
// 它不实现检索增强；它回答一个问题：**wiki 覆盖不了的那部分，是不是"原文里明明有"**。
// 是 → 那才是 RAG 的增量；不是 → 那是知识缺口，补内容，别指望向量检索。

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"anc/internal/org"
	"anc/internal/ragassess"
	"anc/internal/retrieval"
)

const ragUsage = `anc rag assess <vault> --queries <问题清单> [--json]

问题清单：一行一条问题（# 开头跳过）。它会拿每条问题分别查两个面：
  wiki 面   只有整理过的知识目录（10-knowledge / knowledge）
  全库面    wiki + 各业务域 data 目录（= 原文面）

四类判定 → 三个结论：
  wiki 命中             wiki 能答
  原文命中、wiki 没命中   <- RAG 要补的增量
  两处都没有             <- 知识缺口（补内容，不是检索问题）
载入失败（wiki 面几乎答不出）  <- 先补 wiki，别上 RAG

默认阈值：原文单边命中 ≥40% 且 wiki 命中 ≥60% → need-rag；
          wiki 命中 <60% → unknown（先补 wiki）；问题数 <20 → unknown（样本太小）。
阈值是数据，写死在 ragassess.Default()，改它要连着改 docs/RAG-CRITERIA.md。
`

func cmdRag(args []string) int {
	if len(args) == 0 || args[0] != "assess" {
		fmt.Fprint(os.Stderr, ragUsage)
		return 2
	}
	fs := flag.NewFlagSet("rag assess", flag.ContinueOnError)
	queriesFile := fs.String("queries", "", "问题清单文件")
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args[1:], map[string]bool{"json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 1 || *queriesFile == "" {
		fmt.Fprint(os.Stderr, ragUsage)
		return 2
	}
	vault, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	raw, err := os.ReadFile(*queriesFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：读不到问题清单：%v\n", err)
		return 1
	}
	qs := ragassess.ParseQueries(string(raw))
	if len(qs) == 0 {
		fmt.Fprintln(os.Stderr, "错误：清单里没有可用的问题行")
		return 1
	}
	o, err := org.Load(vault)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：真相源加载失败：%v\n", err)
		return 1
	}

	// 两个面：wiki（整理稿）与全库（wiki + 域 data）
	var wikiRoots []string
	for _, d := range []string{"10-knowledge", "knowledge"} {
		if st, err := os.Stat(filepath.Join(vault, d)); err == nil && st.IsDir() {
			wikiRoots = append(wikiRoots, d)
		}
	}
	wikiIdx, _, werr := retrieval.Load(vault, o, retrieval.LoadOptions{Roots: wikiRoots})
	if werr != nil {
		fmt.Fprintf(os.Stderr, "错误：wiki 面载入失败：%v\n", werr)
		return 1
	}
	fullIdx, _, ferr := retrieval.Load(vault, o, retrieval.LoadOptions{})
	if ferr != nil {
		fmt.Fprintf(os.Stderr, "错误：全库面载入失败：%v\n", ferr)
		return 1
	}
	sc := retrieval.Scope{All: true}
	for i := range qs {
		if hits, herr := wikiIdx.Search(qs[i].Text, sc, 1); herr == nil && len(hits) > 0 {
			qs[i].WikiHit = true
			qs[i].Note = "wiki:" + hits[0].Path
			continue
		}
		if hits, herr := fullIdx.Search(qs[i].Text, sc, 1); herr == nil && len(hits) > 0 {
			qs[i].DocHit = true
			qs[i].Note = "原文:" + hits[0].Path
		}
	}
	sig := ragassess.Summarize(qs, wikiIdx.Len(), fullIdx.Len())
	verdict := ragassess.Assess(sig, ragassess.Default())
	if *asJSON {
		printJSON(map[string]any{"schema": "anc.rag-assess/v1", "signals": sig, "verdict": verdict, "queries": qs})
	} else {
		fmt.Printf("anc rag assess —— %d 条问题\n", sig.Queries)
		fmt.Printf("  wiki 命中   %d（覆盖率 %.0f%%）· wiki 页 %d\n", sig.WikiHit, sig.WikiCoverage*100, sig.WikiPages)
		fmt.Printf("  原文单边    %d（%.0f%%）—— 这部分才是 RAG 的增量\n", sig.DocOnlyHit, sig.DocOnlyRatio*100)
		fmt.Printf("  两处都没有  %d —— 知识缺口，不是检索问题\n", sig.MissAll)
		fmt.Printf("  原文篇数    %d\n", sig.CorpusDocs)
		fmt.Printf("\n结论：%s\n", verdict.Decision)
		for _, r := range verdict.Reasons {
			fmt.Printf("  · %s\n", r)
		}
	}
	return 0
}
