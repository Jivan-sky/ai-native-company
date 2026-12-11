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
		if !e.IsDir() {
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
