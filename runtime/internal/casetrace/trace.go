// Package casetrace —— 一件事的全过程：把 timeline / audit / 会话 / git 拼成一条线。
//
// 为什么单开一个包：查一件事「谁开的、怎么做的、谁验的、改了哪些文件」，
// 现在要在 timeline、trail、audit、git 四个命令之间手动对。这条线要能一条命令拉出来，
// 否则审计和复盘都会退化成"翻几个目录自己拼"。
//
// 它的立场：**只做归集，不做推断**。四路源里有什么就摆什么；对不上的写进 Gaps。
package casetrace

import (
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"anc/internal/audit"
	"anc/internal/prov"
	"anc/internal/timeline"
)

// Trace 是一件事的归集结果。
type Trace struct {
	Case    string           `json:"case"`
	Entries []timeline.Entry `json:"entries"`
	Refs    []string         `json:"refs,omitempty"`
	// Authors 是每条记录的「谁 · harness · 模型」—— 追溯时要能看出这一刀是谁下的。
	Authors  []string       `json:"authors,omitempty"`
	Sessions []string       `json:"sessions,omitempty"`
	Audits   []audit.Record `json:"audits,omitempty"`
	Commits  []string       `json:"commits,omitempty"`
	// Experiences 是这条线用到的已部署经验（refs 里的 exp:<id>）。
	Experiences []string `json:"experiences,omitempty"`
	// Gaps 是"这条线现在缺什么"——必须跟着结果一起给。
	Gaps []string `json:"gaps,omitempty"`
}

var (
	reHarnessRef = regexp.MustCompile(`harness:([A-Za-z0-9._:-]+)`)
	reSessionRef = regexp.MustCompile(`(?:session|会话)[:：]?\s*([A-Za-z0-9][A-Za-z0-9._:-]{5,})`)
)

// Collect 归集一个 case。repo 非空时顺带在 git 里按 case 搜提交。
func Collect(vault, caseID, repo string) (Trace, error) {
	t := Trace{Case: caseID}
	doc, err := timeline.Load(vault)
	if err != nil {
		return t, err
	}
	for _, e := range doc.Entries {
		if e.Case == caseID || e.ID == caseID {
			t.Entries = append(t.Entries, e)
			if sfx := (prov.Info{By: e.By, Harness: e.Harness, Model: e.Model}).Suffix(); sfx != "" {
				t.Authors = append(t.Authors, sfx)
			}
			t.Refs = append(t.Refs, e.Refs...)
			if e.Detail != "" {
				t.Refs = append(t.Refs, extractRefs(e.Detail)...)
			}
		}
	}
	t.Refs = uniq(t.Refs)
	t.Experiences = uniq(t.Experiences)
	for _, r := range t.Refs {
		for _, m := range reHarnessRef.FindAllStringSubmatch(r, -1) {
			t.Sessions = append(t.Sessions, m[1])
		}
		// refs 里直接写 session:<id> 的也要认（派活时 --session 落的就是这个形状）
		if strings.HasPrefix(r, "session:") {
			t.Sessions = append(t.Sessions, strings.TrimPrefix(r, "session:"))
		}
		// 结账时 --commit 落的 `commit:<sha>` 也认：不用 --repo 也能看见"改了哪一次"
		if strings.HasPrefix(r, "commit:") {
			t.Commits = append(t.Commits, strings.TrimPrefix(r, "commit:"))
		}
		// 经验引用：结账时 --experience 落的 `exp:<id>`；追溯时能看出这刀用了哪条经验
		if strings.HasPrefix(r, "exp:") {
			t.Experiences = append(t.Experiences, strings.TrimPrefix(r, "exp:"))
		}
	}
	t.Sessions = uniq(t.Sessions)

	// audit：没有 case 字段，只能靠 basis / ref / derived_from / object 里出现这个 id
	adoc, aerr := audit.Load(vault)
	if aerr != nil {
		t.Gaps = append(t.Gaps, "审计账读不动："+aerr.Error())
	} else {
		for _, r := range adoc.Records {
			if strings.Contains(r.Basis, caseID) || strings.Contains(r.Ref, caseID) ||
				strings.Contains(r.Object, caseID) || contains(r.DerivedFrom, caseID) {
				t.Audits = append(t.Audits, r)
			}
		}
	}

	if repo != "" {
		commits, gerr := gitCommits(repo, caseID)
		if gerr != nil {
			t.Gaps = append(t.Gaps, "git 查不了："+gerr.Error())
		}
		t.Commits = commits
	}

	// 把缺口说清楚：没有就说没有，不假装完整。
	if len(t.Entries) == 0 {
		t.Gaps = append(t.Gaps, "timeline 里没有这个 case —— 要么 id 写错，要么这件事没结账")
	}
	if len(t.Entries) > 0 && len(t.Sessions) == 0 {
		t.Gaps = append(t.Gaps, "没有任何会话指针 —— 派活时没写 --session，事后对不上是哪次对话做的")
	}
	if len(t.Audits) == 0 {
		t.Gaps = append(t.Gaps, "审计里没有这个 case 的记录 —— 要么没行使过，要么行使时 Basis/Ref 没写 case")
	}
	if repo == "" {
		t.Gaps = append(t.Gaps, "没给 --repo，git 改动没查（要看改了什么就加 --repo <仓库目录>）")
	}
	return t, nil
}

// extractRefs 从 detail 里认证据指针（harness:/session:/文件路径）；认不出就不硬认。
func extractRefs(detail string) []string {
	var out []string
	for _, m := range reHarnessRef.FindAllStringSubmatch(detail, -1) {
		out = append(out, "harness:"+m[1])
	}
	for _, m := range reSessionRef.FindAllStringSubmatch(detail, -1) {
		out = append(out, "session:"+m[1])
	}
	return out
}

func gitCommits(repo, caseID string) ([]string, error) {
	cmd := exec.Command("git", "-C", repo, "log", "--all", "--oneline", "--grep="+caseID, "-n", "50")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var commits []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			commits = append(commits, line)
		}
	}
	sort.Strings(commits)
	return commits, nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
