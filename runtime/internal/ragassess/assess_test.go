package ragassess

import "testing"

// 覆盖不足但原文有 → 该上 RAG。
func TestNeedRAG(t *testing.T) {
	qs := []Query{}
	for i := 0; i < 20; i++ {
		qs = append(qs, Query{WikiHit: i < 12, DocHit: i >= 12})
	}
	s := Summarize(qs, 100, 500)
	v := Assess(s, Default())
	if v.Decision != "need-rag" {
		t.Fatalf("12/20 wiki 命中、8 条原文有 → 该 need-rag：%+v", v)
	}
}

// wiki 连常见问题都答不出 → 先补 wiki，不给 need-rag。
func TestWikiTooWeak(t *testing.T) {
	qs := []Query{}
	for i := 0; i < 20; i++ {
		qs = append(qs, Query{WikiHit: i < 5, DocHit: true})
	}
	s := Summarize(qs, 10, 500)
	v := Assess(s, Default())
	if v.Decision != "unknown" {
		t.Fatalf("wiki 命中 5/20 时应当先补 wiki：%+v", v)
	}
}

// 原文单边命中很少 → wiki 够用，别上 RAG。
func TestWikiEnough(t *testing.T) {
	qs := []Query{}
	for i := 0; i < 20; i++ {
		qs = append(qs, Query{WikiHit: i < 18, DocHit: i >= 18 && i < 20})
	}
	s := Summarize(qs, 100, 500)
	v := Assess(s, Default())
	if v.Decision != "wiki-enough" {
		t.Fatalf("原文单边命中 2/20，不该上 RAG：%+v", v)
	}
}

// 样本太小 → unknown，不许用 3 条问题拍板。
func TestTooFewQueries(t *testing.T) {
	s := Summarize([]Query{{DocHit: true}, {DocHit: true}}, 100, 100)
	if v := Assess(s, Default()); v.Decision != "unknown" {
		t.Fatalf("样本 2 条该 unknown：%+v", v)
	}
}

// 两处都没有 = 知识缺口，要能在理由里说出来。
func TestMissAllIsKnowledgeGap(t *testing.T) {
	qs := []Query{}
	for i := 0; i < 20; i++ {
		qs = append(qs, Query{WikiHit: true})
	}
	qs[0] = Query{} // 一条两处都没有
	s := Summarize(qs, 100, 500)
	v := Assess(s, Default())
	if v.Decision != "wiki-enough" || len(v.Reasons) < 2 {
		t.Fatalf("该判 wiki-enough 并说明缺口：%+v", v)
	}
}
