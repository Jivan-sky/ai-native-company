// Package skillguard —— 「skill 不能给自己发权限」这条边界的执行器（议题 #3）。
//
// skill 是**文本**（SKILL.md），agent 读它、照它做事。它能影响行为，
// 但**不许声明或绕过**工具权限 —— 工具 / 审批 / 沙箱由运行时控制（capabilities + grants）。
// 一旦 SKILL.md 里出现 `allowed_tools:` 这类键，读的人会以为"装了它就有这些工具"，
// 那正是把两个权限域混成一个。
package skillguard

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var forbidden = map[string]string{
	"tools":         "工具清单由角色的 allowed_tools / 运行时决定，不由 skill 声明",
	"allowed_tools": "工具清单由角色的 allowed_tools / 运行时决定，不由 skill 声明",
	"permissions":   "权限走 capabilities.md + grants/，skill 不参与判权",
	"sandbox":       "沙箱档由运行时决定（SPEC §6-9），skill 不参与",
	"approval":      "审批策略由运行时决定，skill 不参与",
	"deny":          "拒绝清单属于权限域，skill 不参与",
	"grant":         "授权只能由人签发（grants/），skill 不能带授权",
}

// Finding 是一处越界。
type Finding struct {
	Skill string `json:"skill"`
	Key   string `json:"key"`
	Why   string `json:"why"`
}

// Audit 扫 <vault>/skills/*/SKILL.md。目录不存在 = 没有技能（不是错误）。
func Audit(vault string) ([]Finding, error) {
	base := filepath.Join(vault, "skills")
	ents, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Finding
	for _, e := range ents {
		if !e.IsDir() || skipDir(e.Name()) {
			continue
		}
		name := e.Name()
		b, err := os.ReadFile(filepath.Join(base, name, "SKILL.md"))
		if err != nil {
			continue
		}
		for _, line := range frontmatterLines(string(b)) {
			k, _, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(k))
			if why, bad := forbidden[key]; bad {
				out = append(out, Finding{Skill: name, Key: key, Why: why})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Skill != out[j].Skill {
			return out[i].Skill < out[j].Skill
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

// Format 把结果写成一行一条，给 CLI 用。
func Format(fs []Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s: %s —— %s", f.Skill, f.Key, f.Why))
	}
	return out
}

// skipDir：`skills/_drafts/` 是蒸馏草稿区（`anc distill draft` 的落点），不是技能。
// 它没有 SKILL.md 是**设计如此**，不该被格式契约判成"装不上"。
func skipDir(name string) bool {
	return strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

func frontmatterLines(doc string) []string {
	if !strings.HasPrefix(doc, "---\n") {
		return nil
	}
	body := doc[4:]
	end := strings.Index(body, "\n---\n")
	if end < 0 {
		return nil
	}
	return strings.Split(body[:end], "\n")
}

// OldLayoutIssue 检查"旧骨架留下的 50-skills/ 还在、但新布局 skills/ 没有"。
//
// 骨架 2026-12-11 之前生成的是 `50-skills/`，而装配与经验部署一直读 `skills/` ——
// 两个名字并存会让"技能装了却读不到"。返回一条人话；没有这种情况就返回空串。
func OldLayoutIssue(vault string) string {
	old := filepath.Join(vault, "50-skills")
	new_ := filepath.Join(vault, "skills")
	if _, err := os.Stat(old); err != nil {
		return ""
	}
	if _, err := os.Stat(new_); err == nil {
		return ""
	}
	return "旧骨架的 skills 在 50-skills/，但装配读的是 skills/ —— 把 50-skills 改名为 skills（内容不用动）"
}

// Contract 检查技能文件的**格式契约**（议题 #72）：
//
//	skills/<id>/SKILL.md 必须以 frontmatter 开头
//	里面必须有 name（且等于目录名）与 description（非空）
//
// 宿主发现只能靠这两样：目录名定位、name/description 决定"要不要加载"。
// 缺了它们，文件还在但"装不上"——这正是最难查的一类。
func Contract(vault string) ([]Finding, error) {
	base := filepath.Join(vault, "skills")
	ents, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Finding
	for _, e := range ents {
		if !e.IsDir() || skipDir(e.Name()) {
			continue
		}
		name := e.Name()
		b, err := os.ReadFile(filepath.Join(base, name, "SKILL.md"))
		if err != nil {
			out = append(out, Finding{Skill: name, Key: "SKILL.md", Why: "目录在但没有 SKILL.md —— 宿主按目录名找这个文件，缺了就等于不存在"})
			continue
		}
		lines := frontmatterLines(string(b))
		if lines == nil {
			out = append(out, Finding{Skill: name, Key: "frontmatter", Why: "没有 frontmatter —— 宿主读不到 name/description，装不上"})
			continue
		}
		var gotName, gotDesc string
		for _, line := range lines {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "name":
				gotName = strings.Trim(strings.TrimSpace(v), `"'`)
			case "description":
				gotDesc = strings.TrimSpace(v)
			}
		}
		if gotName == "" {
			out = append(out, Finding{Skill: name, Key: "name", Why: "frontmatter 里没有 name"})
		} else if gotName != name {
			out = append(out, Finding{Skill: name, Key: "name", Why: "name=" + gotName + " 与目录名不一致 —— 宿主按哪个找都会有一边找不到"})
		}
		if gotDesc == "" {
			out = append(out, Finding{Skill: name, Key: "description", Why: "description 为空 —— 宿主靠它决定要不要加载"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Skill != out[j].Skill {
			return out[i].Skill < out[j].Skill
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}
