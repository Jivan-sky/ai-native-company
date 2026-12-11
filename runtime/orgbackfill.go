package main

// anc org backfill-openid —— 用应用信息回填 owner 的 open_id（议题 #69）。
//
// 默认 dry-run：只说计划。--apply 才写，写前备份。
// 取不到（缺 secret / 网络不通 / 飞书拒绝）就如实说，不落占位符、不静默跳过。

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"anc/internal/feishu"
	"anc/internal/org"
	renderpkg "anc/internal/render"
)

const orgBackfillUsage = `anc org backfill-openid <vault> [--apply] [--base <URL>] [--json]

用 "app_id + app_secret" 调飞书应用信息 API，把**应用 owner** 的 open_id
回填进 members/<名>/persona.md（只回填占位符 ou_<名> 或空值）。

  --apply     真落盘（默认只打印计划）；落盘前备份 persona.md
  --to-local  写进本机层 local/open_ids.tsv（不进 git）—— 议题 #18 选项 c 的正路
  --base      飞书开放平台地址（默认 https://open.feishu.cn；测试用）

secret 从环境变量取，键名与渲染同一支（render.FeishuSecretKey）：
  ANC_FEISHU_SECRET_<成员名>   （中文名会被转义，见 render.FeishuSecretKey）

注意：这是「owner 兜底」，不是「归属判定」—— owner 不一定等于这个 bot 的服务对象。
`

func cmdOrgBackfillOpenID(args []string) int {
	fs := flag.NewFlagSet("org backfill-openid", flag.ContinueOnError)
	apply := fs.Bool("apply", false, "真落盘（默认 dry-run）")
	base := fs.String("base", "", "飞书开放平台地址")
	asJSON := fs.Bool("json", false, "输出 JSON")
	toLocal := fs.Bool("to-local", false, "写进本机层 local/open_ids.tsv（不进 git），不改 persona")
	fa, pos := splitArgs(args, map[string]bool{"apply": true, "json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprint(os.Stderr, orgBackfillUsage)
		return 2
	}
	vault, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	plan, err := org.BackfillPlan(vault)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	cli := feishu.New(*base)
	type row struct {
		Member  string `json:"member"`
		AppID   string `json:"app_id,omitempty"`
		Old     string `json:"old_open_id,omitempty"`
		New     string `json:"new_open_id,omitempty"`
		AppName string `json:"app_name,omitempty"`
		Skip    string `json:"skip,omitempty"`
		Err     string `json:"error,omitempty"`
		Applied bool   `json:"applied,omitempty"`
	}
	var rows []row
	failed := 0
	now := time.Now()
	for _, it := range plan {
		r := row{Member: it.Member, AppID: it.AppID, Old: it.OldOpen}
		if it.Skip != "" {
			r.Skip = it.Skip
			rows = append(rows, r)
			continue
		}
		key := renderpkg.FeishuSecretKey(it.Member)
		secret := os.Getenv(key)
		if secret == "" {
			r.Err = "取不到：环境里没有 " + key
			failed++
			rows = append(rows, r)
			continue
		}
		newID, appName, ferr := cli.AppOwner(it.AppID, secret)
		if ferr != nil {
			r.Err = "取不到：" + ferr.Error()
			failed++
			rows = append(rows, r)
			continue
		}
		r.New, r.AppName = newID, appName
		if *apply {
			var aerr error
			if *toLocal {
				aerr = org.AppendLocalID(vault, it.Member, newID)
			} else {
				aerr = org.ApplyOpenID(vault, org.BackfillItem{Member: it.Member, NewOpen: newID}, now)
			}
			if aerr != nil {
				r.Err = "写不进去：" + aerr.Error()
				failed++
				rows = append(rows, r)
				continue
			}
			r.Applied = true
		}
		rows = append(rows, r)
	}

	if *asJSON {
		b, _ := json.MarshalIndent(map[string]any{"vault": vault, "apply": *apply, "rows": rows, "failed": failed}, "", "  ")
		fmt.Println(string(b))
		if failed > 0 {
			return 1
		}
		return 0
	}
	fmt.Printf("anc org backfill-openid —— %s\n", map[bool]string{true: "落盘", false: "dry-run（只打印计划）"}[*apply])
	for _, r := range rows {
		switch {
		case r.Skip != "":
			fmt.Printf("  – %-10s 跳过：%s\n", r.Member, r.Skip)
		case r.Err != "":
			fmt.Printf("  ✗ %-10s %s\n", r.Member, r.Err)
		case r.Applied:
			fmt.Printf("  ✅ %-10s %s → %s（%s）\n", r.Member, r.Old, r.New, r.AppName)
		default:
			fmt.Printf("  → %-10s %s → %s（%s）\n", r.Member, r.Old, r.New, r.AppName)
		}
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "\n%d 条取不到 —— 按规矩不落占位符、不静默跳过；补 secret 或人工填。\n", failed)
		return 1
	}
	if !*apply {
		fmt.Println("\n（dry-run，未落盘；要写加 --apply）")
	}
	return 0
}
