package main

// anc experience —— 经验对象（治理判据 7/8/12）。
//
// 为什么要有这条命令：经验是**唯一会改 Agent 行为**的东西，所以它不能像草稿那样随手改。
// 状态机只允许往前走：candidate → approved → deployed → retired；
// 没 approve 就 deploy 一律拒（判据 7），每次 deploy 留版本与 digest（判据 8），
// 否决与废止都留理由（判据 12）。

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"anc/internal/approvals"
	"anc/internal/envelope"
	"anc/internal/exp"
	"anc/internal/org"
)

const experienceUsage = `anc experience —— 经验对象（候选 → 确认 → 部署 → 废止）

  anc experience add --vault D --id ID --title T --claim C --scope S --from EV[,EV] [--by WHO]
  anc experience propose --vault D --id ID --by WHO [--domain D] [--why W]  # 提案进审批队列
  anc experience approve --vault D --id ID --by WHO --approval <提案id> [--why W]  # 必须凭审批回执
  anc experience deploy  --vault D --id ID --by WHO
  anc experience reject  --vault D --id ID --by WHO --why W
  anc experience retire  --vault D --id ID --by WHO --why W
  anc experience rollback --vault D --id ID --by WHO     # 内容回到上一版（版本号继续往前走）
  anc experience use     --vault D --id ID --by WHO [--task ID] [--note N]   # 记「这条经验被哪次任务用了」
  anc experience list    --vault D [--json]

纪律：
  - add 必须给 --from（没有出处的经验无法回溯）
  - approve 必须凭 approvals 回执（谁批、凭什么、可否决都在 decisions/<提案id>.json）
  - deploy 必须先 approve（未经人工确认不得生效）
  - reject / retire 必须给 --why（否决与下线的理由比同意更重要）
`

func cmdExperience(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, experienceUsage)
		return 2
	}
	sub := args[0]
	fs := flag.NewFlagSet("experience "+sub, flag.ContinueOnError)
	vault := fs.String("vault", "", "vault 目录")
	id := fs.String("id", "", "经验 id")
	title := fs.String("title", "", "标题")
	claim := fs.String("claim", "", "一句话结论")
	scope := fs.String("scope", "", "适用范围")
	from := fs.String("from", "", "出处：事件 id 或 文件:行号，逗号分隔")
	by := fs.String("by", "", "谁")
	why := fs.String("why", "", "为什么")
	situation := fs.String("situation", "", "情境：当时在什么场景（六格之一）")
	signals := fs.String("signals", "", "信号：看到了什么才这么判断")
	decision := fs.String("decision", "", "判断：据此决定什么")
	action := fs.String("action", "", "动作：具体怎么做")
	counter := fs.String("counterexample", "", "反例：什么情况下这个判断是错的")
	task := fs.String("task", "", "use 时：哪次任务用了它")
	useNote := fs.String("note", "", "use 时：一句话说明用了哪一部分")
	approval := fs.String("approval", "", "approve 时：审批提案 id（decisions/<id>.json 的回执）")
	domain := fs.String("domain", "", "propose 时：业务域 slug（空 = 取 scope 的 '/' 前半段）")
	asJSON := fs.Bool("json", false, "输出 JSON")

	o := addHotOpts(fs)
	flagArgs, pos := splitArgs(args[1:], map[string]bool{})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if *vault == "" && len(pos) > 0 {
		*vault = pos[0]
	}
	if *vault == "" {
		fmt.Fprintln(os.Stderr, "错误：缺 --vault")
		return 2
	}

	var (
		out any
		err error
	)
	switch sub {
	case "add":
		var e exp.Experience
		e, err = exp.Add(*vault, exp.Experience{ID: *id, Title: *title, Claim: *claim,
			Scope: *scope, From: splitComma(*from), By: *by,
			Situation: *situation, Signals: *signals, Decision: *decision,
			Action: *action, Counterexample: *counter})
		out = e
	case "propose":
		e, gerr := exp.Get(*vault, *id)
		if gerr != nil {
			err = gerr
			break
		}
		if strings.TrimSpace(*by) == "" {
			err = fmt.Errorf("propose 必须写 --by（提案人）")
			break
		}
		dom := strings.TrimSpace(*domain)
		if dom == "" {
			if i := strings.Index(e.Scope, "/"); i > 0 {
				dom = e.Scope[:i]
			}
		}
		when := time.Now()
		pid := "exp-approve-" + e.ID
		env := envelope.Envelope{
			ID: pid, TS: when.Format(time.RFC3339), Who: strings.TrimSpace(*by),
			Kind: envelope.KindProposal, Title: "批准经验 " + e.ID + "：" + e.Title,
			Action: "experience.approve", Body: firstNonEmpty(strings.TrimSpace(*why), e.Claim),
			Refs: []string{"exp:" + e.ID}, Scope: envelope.Scope{Domain: dom},
		}
		pending, perr := approvals.FromEnvelope(env, when)
		if perr != nil {
			err = perr
			break
		}
		if o0, oerr := org.Load(*vault); oerr == nil {
			who, _ := approvals.Approver(o0, dom)
			pending.To = who
		}
		st, herr := o.open()
		if herr != nil {
			return hotUnreachable(herr)
		}
		saved, created, eerr := approvals.Enqueue(st, pending)
		st.Close()
		if eerr != nil {
			return hotFail(eerr)
		}
		if *asJSON {
			printJSON(saved)
			return 0
		}
		fmt.Println("anc experience propose —— 经验确认提案已入队")
		fmt.Printf("  提案 id   %s\n", saved.ID)
		fmt.Printf("  经验      %s（%s）\n", e.ID, e.Title)
		fmt.Printf("  该谁批    %s\n", firstNonEmpty(saved.To, "（域没写或域表里没这个域）"))
		if !created {
			fmt.Println("  结果      已经在队里（不重复入队）")
		}
		fmt.Printf("  下一步    anc approvals decide %s %s --by <批准人> --signal approve|reject|hold\n", *vault, saved.ID)
		return 0
	case "approve":
		pid := strings.TrimSpace(*approval)
		if pid == "" {
			err = fmt.Errorf("approve 要先有审批回执：experience propose → approvals decide --signal approve → approve --approval <提案 id>")
			break
		}
		rec, found, rerr := approvals.ReceiptFor(*vault, pid)
		if rerr != nil {
			err = rerr
			break
		}
		if !found {
			err = fmt.Errorf("没有找到审批回执 %s —— 先走 experience propose + approvals decide", pid)
			break
		}
		if rec.Decision.Signal != approvals.SignalApprove {
			err = fmt.Errorf("这张回执不是同意（%s）—— 只有 approve 才能确认经验", rec.Decision.Signal)
			break
		}
		if a, b := strings.TrimSpace(rec.Decision.By), strings.TrimSpace(*by); a != b {
			err = fmt.Errorf("回执上的批准人是 %q，你现在用的是 %q —— 不能拿别人的点头来确认", a, b)
			break
		}
		okRef := false
		for _, r := range rec.Pending.Refs {
			if r == "exp:"+*id || r == "experience:"+*id {
				okRef = true
			}
		}
		if !okRef {
			err = fmt.Errorf("这份提案批的不是经验 %q（refs=%v）", *id, rec.Pending.Refs)
			break
		}
		out, err = exp.ApproveWithRef(*vault, *id, *by, *why, pid)
	case "deploy":
		if e, gerr := exp.Get(*vault, *id); gerr == nil && e.Status == exp.StatusApproved && strings.TrimSpace(e.ApprovalRef) == "" {
			err = fmt.Errorf("这条经验还没走审批：先 experience propose → approvals decide → experience approve --approval <提案 id>")
			break
		}
		out, err = exp.Deploy(*vault, *id, *by)
	case "reject":
		out, err = exp.Reject(*vault, *id, *by, *why)
	case "retire":
		out, err = exp.Retire(*vault, *id, *by, *why)
	case "rollback":
		out, err = exp.Rollback(*vault, *id, *by)
	case "use":
		out, err = exp.RecordUse(*vault, exp.Use{ID: *id, By: *by, Task: *task, Note: *useNote})
	case "list":
		var list []exp.Experience
		list, err = exp.List(*vault)
		out = list
	default:
		fmt.Fprint(os.Stderr, experienceUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	if *asJSON {
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	switch v := out.(type) {
	case exp.Use:
		fmt.Printf("已经记下：%s 被 %s 用在 %s\n", v.ID, v.By, firstNonEmpty(v.Task, "（未写任务）"))
	case exp.Experience:
		fmt.Printf("%s  %s  v%d  %s\n", v.ID, v.Status, v.Version, v.Title)
	case []exp.Experience:
		for _, e := range v {
			fmt.Printf("%-24s %-10s v%-2d %s\n", e.ID, e.Status, e.Version, e.Title)
		}
	}
	return 0
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
