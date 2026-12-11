package org

// 成员离职（议题 #35）—— 三步：停人、撤权、留档。
//
// 口径（issue 里已定）：
//   常规离职  = 禁用成员 + 撤掉发给他的授权 + **保留历史**（不删目录、不删 timeline）
//   紧急撤权  = 先撤授权（`anc org revoke`），再走同一套禁用
//   bot 限时留岗 = 不禁用，只把 `unwired` 打开（本次不做，见 issue 余项）
//
// 为什么"禁用"不是"删目录"：删了就查不到"他曾经是谁、批过什么"。
// 历史是真相源的一部分，离职只改变"还能不能做事"，不改变"曾经做过什么"。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// OffboardPlan 是离职计划：改哪一行、撤哪几条。
type OffboardPlan struct {
	Member   string   `json:"member"`
	Role     string   `json:"role,omitempty"`
	Disabled bool     `json:"already_disabled,omitempty"`
	Grants   []string `json:"grants_to_revoke,omitempty"` // grants/<slug>.md 的 slug
	Note     string   `json:"note,omitempty"`
}

// PlanOffboard 只算不改册。成员不在 = 错误（不猜）。
func PlanOffboard(vault, member string) (OffboardPlan, error) {
	o, err := Load(vault)
	if err != nil {
		return OffboardPlan{}, err
	}
	var m *Member
	for i := range o.Members {
		if o.Members[i].Name == member {
			m = &o.Members[i]
			break
		}
	}
	if m == nil {
		return OffboardPlan{}, fmt.Errorf("members/ 里没有 %q —— 离职不能对不存在的人做", member)
	}
	p := OffboardPlan{Member: m.Name, Role: m.Role, Disabled: m.Disabled}
	for _, g := range o.Grants {
		if sameActor(g.To, m.Name) {
			p.Grants = append(p.Grants, g.Slug)
		}
	}
	sort.Strings(p.Grants)
	if m.Disabled {
		p.Note = "这个人已经是禁用状态 —— 再跑一次只会复核撤权"
	}
	return p, nil
}

// sameActor 把 `member:alice` / `alice` 视作同一个人（不猜角色/域）。
func sameActor(to, member string) bool {
	t := strings.TrimSpace(to)
	t = strings.TrimPrefix(t, "member:")
	return t == member
}

// ApplyOffboard 落盘：persona 加 `disabled: true`（写前备份），然后逐条撤权。
//
// `by` 是撤权人（必须等于权威源签发人）；为空或没有权威源时**不撤权**，
// 但禁用照做 —— 并把"没撤成"的原因返回给调用方，不许静默。
func ApplyOffboard(vault string, plan OffboardPlan, by string, now time.Time) ([]string, error) {
	if plan.Disabled {
		return nil, fmt.Errorf("%s 已禁用，不重复写", plan.Member)
	}
	p := filepath.Join(vault, "members", plan.Member, "persona.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("读不到 %s：%w", p, err)
	}
	lines := strings.Split(string(b), "\n")
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("%s 没有 frontmatter —— 不动", p)
	}
	replaced := false
	for i := 1; i < end; i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "disabled:") {
			lines[i] = "disabled: true"
			replaced = true
			break
		}
	}
	if !replaced {
		// 插在 role 后面：与 org init 生成的顺序一致
		insert := end
		for i := 1; i < end; i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "role:") {
				insert = i + 1
				break
			}
		}
		lines = append(lines[:insert], append([]string{"disabled: true"}, lines[insert:]...)...)
	}
	if err := os.WriteFile(p+".bak-"+now.Format("20060102-150405"), b, 0o600); err != nil {
		return nil, fmt.Errorf("备份失败，未落盘：%w", err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return nil, err
	}

	var problems []string
	if len(plan.Grants) > 0 {
		if strings.TrimSpace(by) == "" {
			problems = append(problems, "没有给 --by：授权一条都没撤（禁用已生效）—— 撤权必须写清是谁撤的")
		} else {
			for _, slug := range plan.Grants {
				if _, err := Revoke(vault, slug, by); err != nil {
					problems = append(problems, fmt.Sprintf("撤 %s 失败：%v", slug, err))
				}
			}
		}
	}
	return problems, nil
}
