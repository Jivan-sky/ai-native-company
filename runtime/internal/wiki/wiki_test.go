package wiki

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writePage(t *testing.T, vault, rel, body string) {
	t.Helper()
	p := filepath.Join(vault, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

var now = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// 四类问题各抓一条：过长 / 无来源 / 陈旧 / 重复。
func TestScanFindsFourKinds(t *testing.T) {
	v := t.TempDir()
	long := strings.Repeat("x", DefaultMaxBytes+10)
	writePage(t, v, "10-knowledge/long.md", "---\ntitle: 太长\nsource: [a]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n"+long)
	writePage(t, v, "10-knowledge/nosrc.md", "---\ntitle: 没来源\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n正文\n")
	writePage(t, v, "10-knowledge/old.md", "---\ntitle: 旧\nsource: [b]\nreviewed_at: 2026-01-01T00:00:00Z\n---\n\n正文\n")
	writePage(t, v, "10-knowledge/a.md", "---\ntitle: 同题\nsource: [c]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n同一段话\n")
	writePage(t, v, "10-knowledge/b.md", "---\ntitle: 同题\nsource: [d]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n同一段话\n")

	issues, pages, err := Scan(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 5 {
		t.Fatalf("该读到 5 页，拿到 %d", len(pages))
	}
	kinds := map[string]bool{}
	for _, is := range issues {
		kinds[is.Kind] = true
	}
	for _, want := range []string{"too_long", "no_source", "stale", "duplicate"} {
		if !kinds[want] {
			t.Errorf("该报 %s，拿到 %+v", want, issues)
		}
	}
}

// 压缩：旧版进 .history，版本 +1，复核日期更新；来源丢了就拒绝。
func TestCompactArchivesAndRequiresSource(t *testing.T) {
	v := t.TempDir()
	writePage(t, v, "10-knowledge/t.md", "---\ntitle: 主题\nsource: [doc:1]\nversion: 2\nreviewed_at: 2026-01-01T00:00:00Z\n---\n\n旧正文\n")
	if _, err := Compact(v, "10-knowledge/t.md", "新正文（只有结论，无出处）", "bob", now); err == nil {
		t.Fatal("新正文丢来源该拒绝 —— 压缩不能把可追溯性压没")
	}
	pg, err := Compact(v, "10-knowledge/t.md", "新正文\n\n来源：doc:1", "bob", now)
	if err != nil {
		t.Fatal(err)
	}
	if pg.Version != 3 {
		t.Fatalf("版本该 +1：%+v", pg)
	}
	if !pg.HasRev || pg.ReviewedAt.Sub(now).Seconds() != 0 {
		t.Fatalf("复核日期该更新：%+v", pg)
	}
	if _, err := os.Stat(filepath.Join(v, "10-knowledge", HistoryDir, "t", "v2.md")); err != nil {
		t.Fatalf("旧版该进 .history/v2.md：%v", err)
	}
}

// 索引：一张表，含来源数与复核日期；_index.md 本身不参与体检。
func TestIndexListsPages(t *testing.T) {
	v := t.TempDir()
	writePage(t, v, "10-knowledge/a.md", "---\ntitle: 甲\nsource: [s1, s2]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n一句话\n")
	content, err := Index(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "[甲](10-knowledge/a.md)") || !strings.Contains(content, "| 2 |") {
		t.Fatalf("索引内容不对：\n%s", content)
	}
	if _, err := WriteIndex(v, now); err != nil {
		t.Fatal(err)
	}
	issues, _, _ := Scan(v, now)
	for _, is := range issues {
		if strings.HasSuffix(is.Page, IndexFile) {
			t.Fatalf("_index.md 不该被当成待检页面：%+v", is)
		}
	}
}

// 目录说明文件不是 wiki 页：CLAUDE.md / README.md 不进体检、不进索引。
func TestScanSkipsMetaFiles(t *testing.T) {
	v := t.TempDir()
	writePage(t, v, "10-knowledge/CLAUDE.md", "# 这个目录住什么\n\n路由说明\n")
	writePage(t, v, "10-knowledge/a.md", "---\ntitle: 甲\nsource: [s]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n正文\n")
	issues, pages, err := Scan(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "10-knowledge/a.md" {
		t.Fatalf("只该读到 a.md：%+v", pages)
	}
	if len(issues) != 0 {
		t.Fatalf("不该报任何问题：%+v", issues)
	}
}

// `_` 开头的导航文件（_MOC / _索引）不是 wiki 页。
func TestScanSkipsUnderscoreNav(t *testing.T) {
	v := t.TempDir()
	writePage(t, v, "10-knowledge/_MOC.md", "# 导航\n\n- 条目\n")
	writePage(t, v, "10-knowledge/a.md", "---\ntitle: 甲\nsource: [s]\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n正文\n")
	_, pages, err := Scan(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("导航文件不该算页：%+v", pages)
	}
}

// 来源是 wikilink（`"[[2026-10-03]]"`）时必须原样保住，不能写成 `[[[...]]]`。
func TestCompactPreservesWikilinkSource(t *testing.T) {
	v := t.TempDir()
	writePage(t, v, "10-knowledge/w.md", "---\ntitle: 主题\nsource: \"[[2026-10-03]]\"\nreviewed_at: 2026-12-01T00:00:00Z\n---\n\n正文\n")
	pg, err := Compact(v, "10-knowledge/w.md", "结论\n\n来源：[[2026-10-03]]", "bob", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Sources) != 1 || pg.Sources[0] != "[[2026-10-03]]" {
		t.Fatalf("来源被改坏了：%+v", pg.Sources)
	}
	raw, _ := os.ReadFile(filepath.Join(v, "10-knowledge/w.md"))
	if strings.Contains(string(raw), "[[[") {
		t.Fatalf("回写出了三重括号：\n%s", raw)
	}
}
