package main

// anc distill from-trail —— 从一次真实会话里抽「事实包」，给六格经验当原料。
//
// 它**不写经验**：六格里的「判断 / 动作 / 反例」是模型或人的判断（D20），
// 工具只把记录里**确定有**的东西摆出来：多少轮、用了什么、哪里失败、被拒了几次、证据指针长什么样。
//
// 用法：
//   anc trail <vault> --json > /tmp/s.json
//   anc distill from-trail --trail /tmp/s.json --session <id> [--json]

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type trailSession struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	AgentType string `json:"agent_type"`
	Found     bool   `json:"found"`
	Cwd       string `json:"cwd"`
	Turns     []struct {
		At    string `json:"at"`
		Ask   string `json:"ask"`
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	} `json:"turns"`
	Usage struct {
		In  int64 `json:"in"`
		Out int64 `json:"out"`
	} `json:"usage"`
	Failures []struct {
		Kind string `json:"kind"`
		Tool string `json:"tool"`
		Why  string `json:"why"`
		At   string `json:"at"`
	} `json:"failures"`
	Problems []string `json:"problems"`
}

// trail --json 的每一项是 {"session": {...}, "findings": [...]}（不是裸 session）
type trailExport struct {
	Sessions []struct {
		Session trailSession `json:"session"`
	} `json:"sessions"`
}

const distillTrailUsage = `anc distill from-trail —— 从会话记录抽「事实包」（不写经验）

  anc trail <vault> --json > /tmp/s.json
  anc distill from-trail --trail /tmp/s.json --session <id> [--json]

它给六格经验当原料：
  情境  项目 / 会话 / 起止
  信号  失败与被拒的原话、工具分布、多少轮
  证据  harness:<会话 id>#turn-<n> 这样的指针

判断 / 动作 / 反例 **不在这里生成** —— 那是模型或人的判断，工具不替。
`

func cmdDistillFromTrail(args []string) int {
	fs := flag.NewFlagSet("distill from-trail", flag.ContinueOnError)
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
		fmt.Fprint(os.Stderr, distillTrailUsage)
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

	tools := map[string]int{}
	fails := s.Failures
	denied := 0
	for _, f := range fails {
		if f.Kind == "denied" {
			denied++
		}
	}
	for _, t := range s.Turns {
		for _, tl := range t.Tools {
			tools[tl.Name]++
		}
	}
	type toolCount struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	var tcs []toolCount
	for k, v := range tools {
		tcs = append(tcs, toolCount{k, v})
	}
	sort.Slice(tcs, func(i, j int) bool { return tcs[i].Count > tcs[j].Count })

	start, end := "", ""
	if len(s.Turns) > 0 {
		start, end = s.Turns[0].At, s.Turns[len(s.Turns)-1].At
	}
	facts := map[string]any{
		"schema":  "anc.distill.trail-facts/v1",
		"session": s.ID, "project": s.Project, "harness": s.AgentType,
		"found": s.Found, "cwd": s.Cwd,
		"turns": len(s.Turns), "started": start, "ended": end,
		"tools": tcs, "failures": len(fails), "denied": denied,
		"failure_samples": firstNFailures(fails, 5),
		"evidence_hint":   "harness:" + s.ID + "#turn-<n>",
		"problems":        s.Problems,
		"note":            "工具只给事实；「判断/动作/反例」由模型或人写 —— 六格中这三格不许由工具编",
	}
	if *asJSON {
		printJSON(facts)
		return 0
	}
	fmt.Printf("会话 %s（%s / %s）%d 轮\n", s.ID, s.Project, s.AgentType, len(s.Turns))
	fmt.Printf("  起止    %s → %s\n", start, end)
	totalCalls := 0
	for _, tc := range tcs {
		totalCalls += tc.Count
	}
	fmt.Printf("  工具    %d 次（%d 种），前三是：", totalCalls, len(tcs))
	for i, tc := range tcs {
		if i >= 3 {
			break
		}
		fmt.Printf("%s×%d ", tc.Name, tc.Count)
	}
	fmt.Println()
	fmt.Printf("  失败    %d 次（其中被权限挡下 %d 次）\n", len(fails), denied)
	for _, f := range firstNFailures(fails, 3) {
		fmt.Printf("    - [%s] %s：%s\n", f["kind"], f["tool"], strings.TrimSpace(f["why"]))
	}
	fmt.Printf("  证据指针例：harness:%s#turn-<n>\n", s.ID)
	return 0
}

func firstNFailures(fs []struct {
	Kind string `json:"kind"`
	Tool string `json:"tool"`
	Why  string `json:"why"`
	At   string `json:"at"`
}, n int) []map[string]string {
	var out []map[string]string
	for i, f := range fs {
		if i >= n {
			break
		}
		out = append(out, map[string]string{"kind": f.Kind, "tool": f.Tool, "why": f.Why, "at": f.At})
	}
	return out
}
