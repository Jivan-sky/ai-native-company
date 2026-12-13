// Package ragassess —— 「什么时候才该上 RAG」的判据执行器。
//
// 立场：RAG 不是升级件，是**补丁**。wiki 能回答的问题不该走向量检索：
// 向量召回不可解释、每次烧推理，而 wiki 的结论可 diff、可回滚、可人审。
//
// 所以判据不是"数据量大不大"，而是**wiki 覆盖不了的比例有多高**：
//
//	wiki 答不出的问题里，有多少「原文里明明有」→ 这部分才是 RAG 要补的
//	原文里也没有 → RAG 也补不了，那是知识缺口，不是检索问题
//
// 四个信号 + 一个结论，阈值都是**数据**（可在调用时覆盖），不是代码里的 if。
package ragassess

import (
	"fmt"
	"sort"
	"strings"
)

// Query 是一条待评估的问题。
type Query struct {
	Text string `json:"text"`
	// WikiHit / DocHit 由调用方用小规模检索填（wiki 面 vs 全库面）
	WikiHit bool `json:"wiki_hit"`
	DocHit  bool `json:"doc_hit"`
	// Note 记录"为什么这么判"（命中路径 / 分数），给复核者看
	Note string `json:"note,omitempty"`
}

// Signals 是四个可核的信号。
type Signals struct {
	Queries      int     `json:"queries"`
	WikiHit      int     `json:"wiki_hit"`
	DocOnlyHit   int     `json:"doc_only_hit"`   // wiki 没答出、原文有
	MissAll      int     `json:"miss_all"`       // 两处都没有
	WikiPages    int     `json:"wiki_pages"`     // wiki 页数
	CorpusDocs   int     `json:"corpus_docs"`    // 可索引原文数
	WikiCoverage float64 `json:"wiki_coverage"`  // wiki 命中 / 问题数
	DocOnlyRatio float64 `json:"doc_only_ratio"` // 原文有但 wiki 没答 / 问题数
}

// Verdict 是结论。三档，不给"分数"。
type Verdict struct {
	Decision string   `json:"decision"` // wiki-enough | need-rag | unknown
	Reasons  []string `json:"reasons"`
	// Thresholds 把这次用的阈值原样带出来 —— 换阈值再跑，结论可能不同。
	Thresholds map[string]float64 `json:"thresholds"`
}

// Thresholds 是默认阈值（数据，不是代码里的硬编码结论）。
type Thresholds struct {
	// DocOnlyRatio 超过它 = wiki 覆盖不足，原文里却有 → 该上 RAG
	DocOnlyRatio float64
	// WikiCoverage 低于它 = wiki 连"常见问题"都答不出 → 先补 wiki，别上 RAG
	WikiCoverage float64
	// MinQueries 少于它 = 样本太小，不给结论
	MinQueries int
}

// Default 是出厂阈值。改它们要连着改判据文档。
func Default() Thresholds {
	return Thresholds{DocOnlyRatio: 0.40, WikiCoverage: 0.60, MinQueries: 20}
}

// Assess 按信号给结论。纯函数，可重放。
func Assess(s Signals, t Thresholds) Verdict {
	v := Verdict{Thresholds: map[string]float64{
		"doc_only_ratio": t.DocOnlyRatio, "wiki_coverage": t.WikiCoverage, "min_queries": float64(t.MinQueries),
	}}
	if s.Queries < t.MinQueries {
		v.Decision = "unknown"
		v.Reasons = append(v.Reasons, fmt.Sprintf("样本只有 %d 条（少于 %d）—— 不给结论，先攒问题", s.Queries, t.MinQueries))
		return v
	}
	if s.CorpusDocs == 0 {
		v.Decision = "unknown"
		v.Reasons = append(v.Reasons, "可索引原文是 0 篇 —— 没有原料，谈检索没有意义")
		return v
	}
	if s.WikiCoverage < t.WikiCoverage {
		v.Decision = "wiki-enough" // 名义上"够"但其实是"先补 wiki"，下面理由会写清
		v.Decision = "unknown"
		v.Reasons = append(v.Reasons, fmt.Sprintf(
			"wiki 命中率只有 %.0f%%（低于 %.0f%%）—— 连常见问题都答不出，先补 wiki，别急着上 RAG",
			s.WikiCoverage*100, t.WikiCoverage*100))
		return v
	}
	if s.DocOnlyRatio >= t.DocOnlyRatio {
		v.Decision = "need-rag"
		v.Reasons = append(v.Reasons,
			fmt.Sprintf("%.0f%% 的问题（%d/%d）wiki 答不出、但原文里明明有 —— 这部分正是 RAG 要补的",
				s.DocOnlyRatio*100, s.DocOnlyHit, s.Queries),
			fmt.Sprintf("wiki 命中率 %.0f%%、共 %d 页 / %d 篇原文 —— 覆盖面已经不薄，缺的是「找原文」",
				s.WikiCoverage*100, s.WikiPages, s.CorpusDocs))
		return v
	}
	v.Decision = "wiki-enough"
	v.Reasons = append(v.Reasons,
		fmt.Sprintf("原文单边命中率只有 %.0f%%（低于 %.0f%% 阈值）—— RAG 能补的增量不足以抵掉它的不可解释与成本",
			s.DocOnlyRatio*100, t.DocOnlyRatio*100),
		fmt.Sprintf("wiki 命中率 %.0f%%（%d/%d 条）", s.WikiCoverage*100, s.WikiHit, s.Queries))
	if s.MissAll > 0 {
		v.Reasons = append(v.Reasons, fmt.Sprintf(
			"另有 %d 条两处都没有 —— 那是知识缺口，不是检索问题；补内容，不要指望 RAG", s.MissAll))
	}
	return v
}

// Summarize 把每条问题的判定折成 Signals。
func Summarize(qs []Query, wikiPages, corpusDocs int) Signals {
	s := Signals{Queries: len(qs), WikiPages: wikiPages, CorpusDocs: corpusDocs}
	for _, q := range qs {
		switch {
		case q.WikiHit:
			s.WikiHit++
		case q.DocHit:
			s.DocOnlyHit++
		default:
			s.MissAll++
		}
	}
	if s.Queries > 0 {
		s.WikiCoverage = float64(s.WikiHit) / float64(s.Queries)
		s.DocOnlyRatio = float64(s.DocOnlyHit) / float64(s.Queries)
	}
	return s
}

// ParseQueries 读一份问题清单：一行一条，`#` 开头跳过。
func ParseQueries(text string) []Query {
	var out []Query
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		out = append(out, Query{Text: t})
	}
	return out
}

// SortByText 让输出可重放（同一份清单每次顺序一致）。
func SortByText(qs []Query) {
	sort.SliceStable(qs, func(i, j int) bool { return qs[i].Text < qs[j].Text })
}
