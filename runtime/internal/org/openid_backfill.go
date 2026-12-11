package org

// owner open_id 回填（议题 #69）—— 只做**计划**与**落盘**，网络调用在 internal/feishu。
//
// 五条硬约束（issue 里写死的，这里逐条对上）：
//  1 只动占位符：open_id 为空、或等于 `ou_<成员名>`；真人填过的一个字都不改
//  2 这是"owner 兜底"，不是"归属判定"：落盘时在 persona 里留一行说明
//  3 默认不落盘：先给计划，--apply 才写；写前备份
//  4 取不到就如实说：不落占位符、不静默跳过
//  5 不新增门禁：这只是 onboarding 的便利动作

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PlaceholderOpenID 判这个值是不是占位符。
func PlaceholderOpenID(openID, member string) bool {
	v := strings.TrimSpace(openID)
	if v == "" {
		return true
	}
	return v == "ou_"+strings.TrimSpace(member)
}

// BackfillItem 是一个成员的回填计划。
type BackfillItem struct {
	Member  string
	AppID   string
	OldOpen string
	NewOpen string
	AppName string
	Skip    string // 非空 = 这条不做，理由是它
	Applied bool
}

// BackfillPlan 列出"谁需要回填、需要调哪个 app"。
//
// 它**不联网**：把 app_id / 现有 open_id 取出来，缺 app_id 的记原因。
func BackfillPlan(vault string) ([]BackfillItem, error) {
	o, err := Load(vault)
	if err != nil {
		return nil, err
	}
	var out []BackfillItem
	for _, m := range o.Members {
		appID := strings.TrimSpace(m.Feishu.AppID)
		item := BackfillItem{Member: m.Name, AppID: appID, OldOpen: m.Feishu.OpenID}
		switch {
		case appID == "":
			item.Skip = "没有 feishu.app_id —— 不知道该问哪个应用"
		case !PlaceholderOpenID(m.Feishu.OpenID, m.Name):
			item.Skip = "open_id 已是真值（不是占位符）—— 不动"
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Member < out[j].Member })
	return out, nil
}

// ApplyOpenID 把一条计划写进 members/<名>/persona.md。
//
// 落盘前备份到 `members/<名>/persona.md.bak-<时间>`；只替换那个 open_id 行。
// 仍然复核"是不是占位符"—— 计划拿来之后文件被改过，就不写（防覆盖真人填的值）。
func ApplyOpenID(vault string, item BackfillItem, now time.Time) error {
	if strings.TrimSpace(item.NewOpen) == "" {
		return fmt.Errorf("新 open_id 为空 —— 不落占位符")
	}
	p := filepath.Join(vault, "members", item.Member, "persona.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("读不到 %s：%w", p, err)
	}
	lines := strings.Split(string(b), "\n")
	changed := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "open_id:") {
			continue
		}
		cur := strings.TrimSpace(strings.TrimPrefix(t, "open_id:"))
		if !PlaceholderOpenID(cur, item.Member) {
			return fmt.Errorf("文件里的 open_id 已经不是占位符了（%q）—— 不动", cur)
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		lines[i] = indent + "open_id: " + item.NewOpen
		// 说明这一行是哪来的（约束 2）：写在 open_id 上一行，人能看见
		note := indent + "# 由 anc org backfill-openid 回填：这是**应用 owner** 的 open_id，" +
			"不一定等于这个 bot 的服务对象（" + now.Format("2006-01-02") + "）"
		lines = append(lines[:i], append([]string{note}, lines[i:]...)...)
		changed = true
		break
	}
	if !changed {
		return fmt.Errorf("persona 里没有 open_id 行 —— 不动")
	}
	if err := os.WriteFile(p+".bak-"+now.Format("20060102-150405"), b, 0o600); err != nil {
		return fmt.Errorf("备份失败，未落盘：%w", err)
	}
	return os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644)
}
