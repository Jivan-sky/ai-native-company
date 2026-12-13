package main

// anc distill six —— 从一次会话的事实包里，搭出「六格经验」的脚手架。
//
// 它填**能确定的三格**：情境（项目/会话/起止）、信号（失败与被拒的原话、工具分布）、
// 证据（harness:<id>#turn-<n>）。
// 它**不填**判断 / 动作 / 反例 —— 那是人或模型的判断（D20），工具只把料摆好，
// 并给出一条可直接复制的 `experience add` 命令（三格留空由人补，不是占位符）。

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

const distillSixUsage = `anc distill six --trail <trail.json> [--session <id>] [--json]

从会话记录搭六格脚手架：
  填：情境 / 信号 / 证据
  不填：判断 / 动作 / 反例（人或模型写，工具不编）

输出里带一条可直接复制的 ` + "`anc experience add …`" + ` 命令。
`

// sixScaffold 是脚手架：三格有值，三格明确缺。
type sixScaffold struct {
	Schema    string   `json:"schema"`
	Session   string   `json:"session"`
	Situation string   `json:"situation"`
	Signals   string   `json:"signals"`
	Evidence  []string `json:"evidence"`
	Missing   []string `json:"missing"` // 必须由人/模型补的三格
	Command   string   `json:"command"` // 可直接复制的 experience add
}

func cmdDistillSix(args []string) int {
	fs := flag.NewFlagSet("distill six", flag.ContinueOnError)
	trailFile := fs.String("trail", "", "trail --json 的输出文件")
	session := fs.String("session", "", "会话 id（不写 = 取第一条）")
	asJSON := fs.Bool("json", false, "输出 JSON")
	fa, pos := splitArgs(args, map[string]bool{"json": true})
	if err := fs.Parse(fa); err != nil {
		return 2
	}
	if len(pos) > 0 && *trailFile == "" {
		*trailFile = pos[0]
	}
	if *trailFile == "" {
		fmt.Fprint(os.Stderr, distillSixUsage)
		return 2
	}
	raw, err := os.ReadFile(*trailFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：读不到 %s：%v\n", *trailFile, err)
		return 1
	}
	var ex trailExport
	if err := json.Unmarshal(raw, &ex); err != nil {
		fmt.Fprintf(os.Stderr, "错误：不是 trail --json 的输出：%v\n", err)
		return 1
	}
	var s *trailSession
	for i := range ex.Sessions {
		if *session == "" || ex.Sessions[i].Session.ID == *session {
			s = &ex.Sessions[i].Session
			break
		}
	}
	if s == nil {
		fmt.Fprintf(os.Stderr, "错误：这份 trail 里没有会话 %q\n", *session)
		return 1
	}
	start, end := "", ""
	if len(s.Turns) > 0 {
		start, end = s.Turns[0].At, s.Turns[len(s.Turns)-1].At
	}
	situation := fmt.Sprintf("项目 %s / %s 会话 %s，%s → %s，共 %d 轮",
		emptyDash(s.Project), emptyDash(s.AgentType), s.ID, emptyDash(start), emptyDash(end), len(s.Turns))
	var sig []string
	if n := len(s.Failures); n > 0 {
		sig = append(sig, fmt.Sprintf("失败 %d 次", n))
		for i, f := range s.Failures {
			if i >= 3 {
				break
			}
			sig = append(sig, fmt.Sprintf("%s（%s）：%s", f.Tool, f.Kind, truncate(f.Why, 80)))
		}
	}
	if len(s.Turns) > 0 {
		sig = append(sig, fmt.Sprintf("共 %d 轮对话", len(s.Turns)))
	}
	if len(sig) == 0 {
		sig = append(sig, "这次会话没有失败记录，也没有可读的轮次 —— 信号格是空的")
	}
	evidence := []string{"harness:" + s.ID}
	cmd := fmt.Sprintf("anc experience add --vault <vault> --id exp-<名字> --title '<一句话>' --claim '<结论>' "+
		"--scope '<适用范围>' --from %q --by <你> --situation %q --signals %q",
		"harness:"+s.ID, situation, strings.Join(sig, "；"))
	out := sixScaffold{
		Schema: "anc.distill.six/v1", Session: s.ID, Situation: situation,
		Signals: strings.Join(sig, "；"), Evidence: evidence,
		Missing: []string{"判断（Decision）", "动作（Action）", "反例（Counterexample）"},
		Command: cmd,
	}
	if *asJSON {
		printJSON(out)
		return 0
	}
	fmt.Printf("六格脚手架 —— 会话 %s\n\n", s.ID)
	fmt.Printf("  情境（已填）  %s\n", out.Situation)
	fmt.Printf("  信号（已填）  %s\n", out.Signals)
	fmt.Printf("  证据（已填）  %s\n", strings.Join(out.Evidence, ", "))
	fmt.Printf("  判断 / 动作 / 反例（未填）\n")
	fmt.Printf("      → 必须人或模型写；工具不编（D20）\n\n")
	fmt.Printf("  可复制：\n  %s\n", out.Command)
	return 0
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
