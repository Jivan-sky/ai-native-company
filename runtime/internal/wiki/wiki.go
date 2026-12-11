// Package wiki —— LLM wiki 的页面契约、体检、压缩与索引（三级循环的第一层工具）。
//
// 一条 wiki 页面 = 一个主题的一份 markdown，放在知识根（10-knowledge / knowledge）里。
// 三级 agent 的**写权限**不同，这里只提供机制：
//
//	janitor（子 agent）   → Scan：只出问题清单与建议，不写
//	curator（高一级）     → Compact：把「模型压好的正文」落盘，旧版进 .history
//	synthesizer（主 agent）→ Index：把各页收成一张 _index.md，供分配时读
//
// 代码只做**确定性判断**（多长算长、多久算旧、有没有来源）；「怎么压」由模型写，
// 写进来的正文必须仍带来源 —— 这一条是硬约束，压缩不能把可追溯性压没。
package wiki

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 默认阈值：客户可在页面的 frontmatter 里逐页覆盖。
const (
	DefaultMaxBytes  = 16 * 1024 // 超过 16KB 的页面，人已经不会读完
	DefaultStaleDays = 90        // 90 天没复核 = 可能已经过时
	HistoryDir       = ".history"
	IndexFile        = "_index.md"
)

// Page 是一页 wiki 的读数。
type Page struct {
	Path       string // vault 相对路径（POSIX）
	Title      string
	Sources    []string
	ReviewedAt time.Time
	HasRev     bool
	StaleDays  int
	Version    int
	Bytes      int
	Body       string
}

// Issue 是一条体检发现。
type Issue struct {
	Kind   string `json:"kind"` // too_long / no_source / stale / duplicate / bad_frontmatter
	Page   string `json:"page"`
	Detail string `json:"detail"`
}

// Roots 是知识根：`10-knowledge`（骨架名）与 `knowledge`（存量库常见叫法）。
func Roots(vault string) []string {
	var out []string
	for _, d := range []string{"10-knowledge", "knowledge"} {
		if info, err := os.Stat(filepath.Join(vault, d)); err == nil && info.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// Scan 体检一遍。只读。
func Scan(vault string, now time.Time) ([]Issue, []Page, error) {
	var pages []Page
	for _, root := range Roots(vault) {
		err := filepath.WalkDir(filepath.Join(vault, root), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == HistoryDir {
					return fsSkipDir(d)
				}
				return nil
			}
			// 目录说明文件不是 wiki 页：CLAUDE.md 是路由表、README 是给人看的口
			// 以下不算 wiki 页：索引、目录说明、以及 `_` 开头的导航文件（_MOC / _索引…）
			if !strings.HasSuffix(d.Name(), ".md") || d.Name() == IndexFile ||
				d.Name() == "CLAUDE.md" || d.Name() == "README.md" || strings.HasPrefix(d.Name(), "_") {
				return nil
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return nil
			}
			rel, _ := filepath.Rel(vault, p)
			pages = append(pages, parse(filepath.ToSlash(rel), string(raw)))
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Path < pages[j].Path })

	var out []Issue
	seen := map[string]string{} // 指纹 → 第一页路径
	for _, pg := range pages {
		fp := fingerprint(pg)
		if first, dup := seen[fp]; dup {
			out = append(out, Issue{Kind: "duplicate", Page: pg.Path,
				Detail: "与 " + first + " 的标题+首段指纹相同 —— 合并成一份，别让两处各说一遍"})
		} else {
			seen[fp] = pg.Path
		}
		if pg.Bytes > maxBytesOf(pg) {
			out = append(out, Issue{Kind: "too_long", Page: pg.Path,
				Detail: fmt.Sprintf("%d 字节，超过阈值 %d —— 该压了（压完旧版进 .history）", pg.Bytes, maxBytesOf(pg))})
		}
		if len(pg.Sources) == 0 {
			out = append(out, Issue{Kind: "no_source", Page: pg.Path,
				Detail: "没有 source —— 压完之后没人能回指原件，这一页不该进 wiki"})
		}
		if !pg.HasRev {
			out = append(out, Issue{Kind: "stale", Page: pg.Path,
				Detail: "没有 reviewed_at —— 无法判断新旧，按最旧算；补一行复核日期"})
		} else if days := int(now.Sub(pg.ReviewedAt).Hours() / 24); days > staleDaysOf(pg) {
			out = append(out, Issue{Kind: "stale", Page: pg.Path,
				Detail: fmt.Sprintf("上次复核在 %d 天前（阈值 %d）—— 要么复核，要么降级", days, staleDaysOf(pg))})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Page != out[j].Page {
			return out[i].Page < out[j].Page
		}
		return out[i].Kind < out[j].Kind
	})
	return out, pages, nil
}

// Compact 把**压好的正文**落盘：旧版进 .history/<name>/v<N>.md，版本 +1，复核日期更新。
//
// 它不负责压缩本身 —— 压是模型干的活（D20：中枢不替业务判断）。
// 它负责的是：正文里仍要带 frontmatter、source 不能丢、旧版可回退。
func Compact(vault, pagePath, newBody, by string, now time.Time) (Page, error) {
	full := filepath.Join(vault, filepath.FromSlash(pagePath))
	raw, err := os.ReadFile(full)
	if err != nil {
		return Page{}, fmt.Errorf("读不到 %s：%w", pagePath, err)
	}
	old := parse(pagePath, string(raw))
	if len(old.Sources) == 0 {
		return Page{}, fmt.Errorf("%s 没有 source —— 压缩前先补来源，否则压完就查不到原件了", pagePath)
	}
	if strings.TrimSpace(newBody) == "" {
		return Page{}, fmt.Errorf("新正文为空")
	}
	// 新正文不许把来源丢掉：模型容易只写"结论"，把回指压没了。
	if !strings.Contains(newBody, "source") && !strings.Contains(newBody, "来源") {
		return Page{}, fmt.Errorf("新正文里没有 source/来源 —— 压缩不能把可追溯性压没；请在正文里保留来源段")
	}
	history := filepath.Join(filepath.Dir(full), HistoryDir, strings.TrimSuffix(filepath.Base(full), ".md"))
	if err := os.MkdirAll(history, 0o755); err != nil {
		return Page{}, err
	}
	archived := filepath.Join(history, fmt.Sprintf("v%d.md", old.Version))
	if err := os.WriteFile(archived, raw, 0o644); err != nil {
		return Page{}, err
	}
	fm := renderFrontmatter(old, by, now)
	content := fm + "\n" + strings.TrimLeft(newBody, "\n")
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return Page{}, err
	}
	return parse(pagePath, content), nil
}

// Index 生成 `_index.md`：每个知识根一张表 —— 页 / 一句话 / 来源数 / 上次复核。
func Index(vault string, now time.Time) (string, error) {
	var b strings.Builder
	b.WriteString("# Wiki 索引\n\n")
	b.WriteString("> 由 `anc wiki index` 生成，别手改。按主题分发时先看这张表。\n\n")
	for _, root := range Roots(vault) {
		_, pages, err := Scan(vault, now)
		if err != nil {
			return "", err
		}
		var mine []Page
		for _, p := range pages {
			if strings.HasPrefix(p.Path, root+"/") {
				mine = append(mine, p)
			}
		}
		if len(mine) == 0 {
			continue
		}
		b.WriteString("## " + root + "\n\n")
		b.WriteString("| 页 | 一句话 | 来源 | 上次复核 |\n|---|---|---|---|\n")
		for _, p := range mine {
			one := firstLine(p.Body)
			if len([]rune(one)) > 40 {
				one = string([]rune(one)[:40]) + "…"
			}
			rev := "（没写）"
			if p.HasRev {
				rev = p.ReviewedAt.Format("2006-01-02")
			}
			fmt.Fprintf(&b, "| [%s](%s) | %s | %d | %s |\n", p.Title, p.Path, one, len(p.Sources), rev)
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

// WriteIndex 把索引写进知识根（多个根时写第一份，避免两份各自漂移）。
func WriteIndex(vault string, now time.Time) (string, error) {
	roots := Roots(vault)
	if len(roots) == 0 {
		return "", fmt.Errorf("没有知识根（10-knowledge / knowledge 都不存在）—— 先建一个")
	}
	content, err := Index(vault, now)
	if err != nil {
		return "", err
	}
	p := filepath.Join(vault, roots[0], IndexFile)
	return filepath.ToSlash(p), os.WriteFile(p, []byte(content), 0o644)
}

// ---- 解析 ----

func parse(path, raw string) Page {
	p := Page{Path: path, Bytes: len(raw), Body: raw}
	if strings.HasPrefix(raw, "---\n") {
		body := raw[4:]
		if i := strings.Index(body, "\n---\n"); i >= 0 {
			fm := body[:i]
			p.Body = body[i+5:]
			for _, line := range strings.Split(fm, "\n") {
				k, v, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				key := strings.ToLower(strings.TrimSpace(k))
				val := strings.TrimSpace(v)
				switch key {
				case "title":
					p.Title = strings.Trim(val, `"'`)
				case "source":
					p.Sources = parseList(val)
				case "sources":
					p.Sources = append(p.Sources, parseList(val)...)
				case "reviewed_at":
					if t, err := time.Parse(time.RFC3339, strings.Trim(val, `"'`)); err == nil {
						p.ReviewedAt, p.HasRev = t, true
					}
				case "stale_after_days":
					if n, err := strconv.Atoi(val); err == nil {
						p.StaleDays = n
					}
				case "version":
					if n, err := strconv.Atoi(val); err == nil {
						p.Version = n
					}
				}
			}
		}
	}
	if p.Title == "" {
		p.Title = firstLine(p.Body)
	}
	if p.Title == "" {
		p.Title = strings.TrimSuffix(filepath.Base(path), ".md")
	}
	return p
}

// parseList 认 `[a, b]`、`"a"`、`"[[a]]"` 三种写法。
//
// 顺序很要紧：先剥引号再剥方括号 —— 反过来的话 `"[[2026-10-03]]"` 因为以引号开头，
// 方括号剥不掉，回写时就变成 `[[[2026-10-03]]]`（真踩过）。
func parseList(v string) []string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, `"`) || strings.HasPrefix(v, "'") {
		v = strings.Trim(v, `"'`)
		return nonEmpty([]string{v})
	}
	v = strings.Trim(v, "[]")
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.Trim(strings.TrimSpace(s), `"'`); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func maxBytesOf(p Page) int {
	if p.StaleDays > 0 {
		return DefaultMaxBytes
	}
	return DefaultMaxBytes
}

func staleDaysOf(p Page) int {
	if p.StaleDays > 0 {
		return p.StaleDays
	}
	return DefaultStaleDays
}

// fingerprint 是「标题 + 首段」的指纹：同一主题写两遍会被抓出来。
func fingerprint(p Page) string {
	first := firstLine(p.Body)
	sum := sha256.Sum256([]byte(strings.TrimSpace(p.Title) + "\x00" + strings.TrimSpace(first)))
	return hex.EncodeToString(sum[:8])
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return t
	}
	return ""
}

func renderFrontmatter(p Page, by string, now time.Time) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + p.Title + "\n")
	if len(p.Sources) > 0 {
		// 每个来源都加引号：wikilink 里有 `[]`，不加引号回写会把 YAML 弄坏
		quoted := make([]string, 0, len(p.Sources))
		for _, s := range p.Sources {
			quoted = append(quoted, `"`+s+`"`)
		}
		b.WriteString("source: [" + strings.Join(quoted, ", ") + "]\n")
	}
	b.WriteString("version: " + strconv.Itoa(p.Version+1) + "\n")
	b.WriteString("reviewed_at: " + now.Format(time.RFC3339) + "\n")
	if by != "" {
		b.WriteString("compacted_by: " + by + "\n")
	}
	b.WriteString("---\n")
	return b.String()
}
