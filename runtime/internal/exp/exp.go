// Package exp —— 经验对象：从「一次决策/卡点/突破」里提炼出来、**要改 Agent 行为**的条目。
//
// 为什么单独成对象（治理判据 7/8/12）：
//   - 判据 7：经验未经人工确认不得生效。第一版根本没有对象，所谓"部署"是把草稿 cp 成技能文件，
//     等于生效通道不受管 —— 不是被拦住了，是没人管。
//   - 判据 8：部署可回滚。要回滚就得有版本、有部署台账、有 digest。
//   - 判据 12：飞轮要有出口。没有否决与废止，三个月后规则库变成没人敢删的沼泽。
//
// 状态机（只能往前走，回退一律留痕）：
//
//	candidate ──approve──▶ approved ──deploy──▶ deployed ──retire──▶ retired
//	    └──────────reject──▶ rejected（可 revive 回 candidate）
//
// 落点：<vault>/experiences/<id>.md（frontmatter 是事实），
//
//	<vault>/experiences/ledger.jsonl（追加式台账：谁在什么时候做了什么，带 digest）。
package exp

import (
	"anc/internal/prov"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	Dir             = "experiences"
	Ledger          = "ledger.jsonl"
	StatusCandidate = "candidate"
	StatusApproved  = "approved"
	StatusDeployed  = "deployed"
	StatusRetired   = "retired"
	StatusRejected  = "rejected"
)

// Experience 是一条经验。
type Experience struct {
	ID         string // 稳定 id（文件名），不可复用
	Title      string
	Claim      string   // 一句话结论（要能直接被 Agent 读）
	Scope      string   // 适用范围：哪类任务/哪个域；空 = 未声明（部署时要求填）
	From       []string // 出处：事件 id / 文件:行号（判据 1 的血缘）
	Evidence   []string // 证据：支撑这条结论的具体事实
	Status     string
	By         string // 谁提的
	ApprovedBy string
	// ApprovedDigest 是**确认那一刻**的内容指纹。部署时当前内容必须与它一致 ——
	// 否则"确认的是 A、部署的是 B"，判据 7 就被绕过了。
	ApprovedDigest string
	// ApprovalRef 是这次确认背后的**审批回执**（approvals 提案 id）。
	// 为什么要有它：experience approve 原本是个单点动作，留下 approved_by 就完事；
	// 但"谁批的、凭什么、可否决"需要一张回执 —— 它指回 decisions/<提案id>.json。
	ApprovalRef string
	At          string // 最近一次状态变更
	Version     int    // 部署版本：每次 deploy +1
	Note        string
	// Harness / Model 是「这条经验是谁在什么模型上抽出来的」；空 = 没记。
	Harness string
	Model   string
	// 六格「判断序列」——代码只搬运，不替人判断：情境 → 信号 → 判断 → 动作 → 反例。
	// 空着不拦 approve/deploy（经验允许只记结论）；缺哪格就是缺哪格，不编。
	Situation      string
	Signals        string
	Decision       string
	Action         string
	Counterexample string
}

// 台账的一行。
type Entry struct {
	At          string `json:"at"`
	Action      string `json:"action"` // add|approve|deploy|reject|revive|retire
	ID          string `json:"id"`
	By          string `json:"by"`
	Why         string `json:"why,omitempty"`
	FromStatus  string `json:"from_status,omitempty"`
	ToStatus    string `json:"to_status"`
	Version     int    `json:"version,omitempty"`
	ApprovalRef string `json:"approval_ref,omitempty"` // 这次确认的审批回执（提案 id）
	Digest      string `json:"digest,omitempty"`       // 部署时的**经验**内容指纹
	SkillDigest string `json:"skill_digest,omitempty"` // 部署时写出的 SKILL.md 指纹
}

var (
	ErrNotFound    = errors.New("没有这条经验")
	ErrBadState    = errors.New("状态不允许这一步")
	ErrNotApproved = errors.New("经验未经人工确认，不得部署")
)

func dirOf(vault string) string { return filepath.Join(vault, Dir) }

// Add 建一条候选。候选**不生效**，只是进池子等人工确认。
func Add(vault string, e Experience) (Experience, error) {
	id := strings.TrimSpace(e.ID)
	if id == "" {
		id = "exp-" + time.Now().UTC().Format("20060102-150405")
	}
	if strings.ContainsAny(id, "/\\ ") {
		return Experience{}, fmt.Errorf("id %q 不能带路径分隔符或空格 —— 它要当文件名", id)
	}
	if strings.TrimSpace(e.Claim) == "" {
		return Experience{}, errors.New("claim 不能为空 —— 一条说不清结论的'经验'不是经验")
	}
	if len(e.From) == 0 {
		return Experience{}, errors.New("from 不能为空 —— 没有出处的经验无法回溯（判据 1）")
	}
	if _, err := os.Stat(filepath.Join(dirOf(vault), id+".md")); err == nil {
		return Experience{}, fmt.Errorf("id %q 已经存在 —— 经验不许覆盖，要改就新增一条并更正旧的", id)
	}
	e.ID, e.Status = id, StatusCandidate
	if strings.TrimSpace(e.Harness) == "" && strings.TrimSpace(e.Model) == "" {
		pi := prov.Detect(e.By)
		e.Harness, e.Model = pi.Harness, pi.Model
	}
	e.At = time.Now().Format(time.RFC3339)
	if err := save(vault, e); err != nil {
		return Experience{}, err
	}
	if err := appendLedger(vault, Entry{At: e.At, Action: "add", ID: id, By: e.By, ToStatus: e.Status}); err != nil {
		return Experience{}, err
	}
	return e, nil
}

// Approve 是**唯一**能让经验有资格生效的动作，必须留人。
//
// 不带审批回执的版本（库层保留，供老调用方与单测）；CLI 的 approve 走 ApproveWithRef。
func Approve(vault, id, by, why string) (Experience, error) {
	return ApproveWithRef(vault, id, by, why, "")
}

// ApproveWithRef 是带审批回执的确认：ref = decisions/<提案id>.json 里的提案 id。
// 校验"回执存在、是同意、批准人对得上、批的确实是这条经验"是 CLI 的活（见 experience.go）；
// 这里只负责把它记进经验与台账。
func ApproveWithRef(vault, id, by, why, ref string) (Experience, error) {
	e, err := Get(vault, id)
	if err != nil {
		return Experience{}, err
	}
	if by = strings.TrimSpace(by); by == "" {
		return Experience{}, errors.New("approve 必须写 --by（谁确认的）")
	}
	if e.Status == StatusRetired {
		return Experience{}, fmt.Errorf("%w：已废止的经验要重新走 add", ErrBadState)
	}
	// 指纹只覆盖**内容**（标题 / 结论 / 范围 / 出处），不含 status、version、时间 ——
	// 否则每次状态变化都会让指纹失效，等于逼人反复确认。
	d := contentDigest(e)
	from := e.Status
	e.Status, e.ApprovedBy, e.ApprovedDigest, e.At = StatusApproved, by, d, time.Now().Format(time.RFC3339)
	if strings.TrimSpace(ref) != "" {
		e.ApprovalRef = strings.TrimSpace(ref)
	}
	if err := save(vault, e); err != nil {
		return Experience{}, err
	}
	return e, appendLedger(vault, Entry{At: e.At, Action: "approve", ID: id, By: by, Why: why,
		ApprovalRef: strings.TrimSpace(ref), FromStatus: from, ToStatus: e.Status})
}

// Deploy 让经验真正生效。**未确认一律拒**——这是执行者唯一要守的那条。
func Deploy(vault, id, by string) (Experience, error) {
	e, err := Get(vault, id)
	if err != nil {
		return Experience{}, err
	}
	if e.Status != StatusApproved && e.Status != StatusDeployed {
		return Experience{}, fmt.Errorf("%w（当前 %s）—— 先 approve", ErrNotApproved, e.Status)
	}
	if e.ApprovedDigest != "" && contentDigest(e) != e.ApprovedDigest {
		return Experience{}, fmt.Errorf("%w：内容在你确认之后被改过 —— 重新 approve 一次再部署", ErrNotApproved)
	}
	if strings.TrimSpace(e.Scope) == "" {
		return Experience{}, errors.New("scope 不能为空 —— 部署前要写清这条经验用在哪，否则会被套到不该用的地方")
	}
	// 指纹只覆盖**内容**（标题 / 结论 / 范围 / 出处），不含 status、version、时间 ——
	// 否则每次状态变化都会让指纹失效，等于逼人反复确认。
	d := contentDigest(e)
	from := e.Status
	e.Status, e.Version, e.At = StatusDeployed, e.Version+1, time.Now().Format(time.RFC3339)
	// 固化：写 skills/<id>/SKILL.md（覆盖前归档旧版）；失败就不改状态
	skillDigest, serr := writeSkill(vault, e)
	if serr != nil {
		return Experience{}, fmt.Errorf("写 skills 失败（状态未改）：%w", serr)
	}
	if err := save(vault, e); err != nil {
		return Experience{}, err
	}
	return e, appendLedger(vault, Entry{At: e.At, Action: "deploy", ID: id, By: by, FromStatus: from,
		ToStatus: e.Status, Version: e.Version, Digest: d, SkillDigest: skillDigest})
}

// Reject 是否决：进"垃圾池"，但状态可查、也可 revive —— 判据 12 要的出口。
func Reject(vault, id, by, why string) (Experience, error) {
	e, err := Get(vault, id)
	if err != nil {
		return Experience{}, err
	}
	if strings.TrimSpace(why) == "" {
		return Experience{}, errors.New("reject 必须写 --why —— 否决的理由比同意更重要")
	}
	from := e.Status
	e.Status, e.At = StatusRejected, time.Now().Format(time.RFC3339)
	if err := save(vault, e); err != nil {
		return Experience{}, err
	}
	return e, appendLedger(vault, Entry{At: e.At, Action: "reject", ID: id, By: by, Why: why, FromStatus: from, ToStatus: e.Status})
}

// Retire 废止：已生效的东西要能下线，且留理由。
func Retire(vault, id, by, why string) (Experience, error) {
	e, err := Get(vault, id)
	if err != nil {
		return Experience{}, err
	}
	if strings.TrimSpace(why) == "" {
		return Experience{}, errors.New("retire 必须写 --why —— 下线一条已生效的经验，理由必须留在账上")
	}
	from := e.Status
	e.Status, e.At = StatusRetired, time.Now().Format(time.RFC3339)
	if err := save(vault, e); err != nil {
		return Experience{}, err
	}
	return e, appendLedger(vault, Entry{At: e.At, Action: "retire", ID: id, By: by, Why: why, FromStatus: from, ToStatus: e.Status})
}

// Get 读一条。
func Get(vault, id string) (Experience, error) {
	b, err := os.ReadFile(filepath.Join(dirOf(vault), id+".md"))
	if err != nil {
		return Experience{}, ErrNotFound
	}
	return parse(string(b))
}

// List 列出全部，按 id 排序（可重放：同一份目录永远同一个顺序）。
func List(vault string) ([]Experience, error) {
	entries, err := os.ReadDir(dirOf(vault))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Experience
	for _, en := range entries {
		if en.IsDir() || !strings.HasSuffix(en.Name(), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dirOf(vault), en.Name()))
		if err != nil {
			continue
		}
		if e, err := parse(string(b)); err == nil {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// LedgerOf 读台账（审计与回滚都靠它）。
func LedgerOf(vault string) ([]Entry, error) {
	b, err := os.ReadFile(filepath.Join(dirOf(vault), Ledger))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Entry
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e Entry
		if json.Unmarshal([]byte(line), &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

// contentDigest 是"这条经验的实质内容"的指纹：标题 / 结论 / 范围 / 出处。
// 状态与版本不进指纹 —— 它们本来就是会变的元数据。
func contentDigest(e Experience) string {
	h := sha256.New()
	h.Write([]byte(e.Title + "\x00" + e.Claim + "\x00" + e.Scope + "\x00" + strings.Join(e.From, ",")))
	return hex.EncodeToString(h.Sum(nil))
}

func digest(vault, id string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dirOf(vault), id+".md"))
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func appendLedger(vault string, e Entry) error {
	if err := os.MkdirAll(dirOf(vault), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dirOf(vault), Ledger), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	_, err = f.Write(append(b, '\n'))
	return err
}

// save 写一条（覆盖同 id）。用临时文件 + rename，避免写一半留下坏文件。
func save(vault string, e Experience) error {
	if err := os.MkdirAll(dirOf(vault), 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dirOf(vault), e.ID+".md")
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, []byte(render(e)), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func render(e Experience) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\ntitle: %s\nstatus: %s\n", e.ID, e.Title, e.Status)
	fmt.Fprintf(&b, "scope: %s\nby: %s\n", e.Scope, e.By)
	if e.Harness != "" {
		fmt.Fprintf(&b, "harness: %s\n", e.Harness)
	}
	if e.Model != "" {
		fmt.Fprintf(&b, "model: %s\n", e.Model)
	}
	if e.ApprovedBy != "" {
		fmt.Fprintf(&b, "approved_by: %s\n", e.ApprovedBy)
	}
	if e.ApprovedDigest != "" {
		fmt.Fprintf(&b, "approved_digest: %s\n", e.ApprovedDigest)
	}
	if e.ApprovalRef != "" {
		fmt.Fprintf(&b, "approval_ref: %s\n", e.ApprovalRef)
	}
	fmt.Fprintf(&b, "at: %s\nversion: %d\n", e.At, e.Version)
	// 六格：单行写进 frontmatter（空的不写，读回来就是空）
	for _, kv := range [][2]string{
		{"situation", e.Situation}, {"signals", e.Signals}, {"decision", e.Decision},
		{"action", e.Action}, {"counterexample", e.Counterexample},
	} {
		if strings.TrimSpace(kv[1]) != "" {
			fmt.Fprintf(&b, "%s: %s\n", kv[0], oneLine(kv[1]))
		}
	}
	fmt.Fprintf(&b, "from: %s\n", strings.Join(e.From, ", "))
	if len(e.Evidence) > 0 {
		fmt.Fprintf(&b, "evidence: %s\n", strings.Join(e.Evidence, ", "))
	}
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n\n%s\n", e.Title, e.Claim)
	if e.Note != "" {
		fmt.Fprintf(&b, "\n## 备注\n\n%s\n", e.Note)
	}
	return b.String()
}

// parse 读 frontmatter。写法刻意朴素：这一层不引 YAML 依赖（零依赖约束）。
func parse(s string) (Experience, error) {
	var e Experience
	if !strings.HasPrefix(s, "---\n") {
		return e, errors.New("缺 frontmatter")
	}
	body := s[4:]
	end := strings.Index(body, "\n---\n")
	if end < 0 {
		return e, errors.New("frontmatter 没有结束标记")
	}
	for _, line := range strings.Split(body[:end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "id":
			e.ID = v
		case "title":
			e.Title = v
		case "status":
			e.Status = v
		case "scope":
			e.Scope = v
		case "harness":
			e.Harness = v
		case "model":
			e.Model = v
		case "situation":
			e.Situation = v
		case "signals":
			e.Signals = v
		case "decision":
			e.Decision = v
		case "action":
			e.Action = v
		case "counterexample":
			e.Counterexample = v
		case "by":
			e.By = v
		case "approved_by":
			e.ApprovedBy = v
		case "approval_ref":
			e.ApprovalRef = v
		case "approved_digest":
			e.ApprovedDigest = v
		case "at":
			e.At = v
		case "version":
			// 不解析版本号 = 每次读回来都是 0，部署永远停在 v1（第一版就是这么错的）
			if n, err := strconv.Atoi(v); err == nil {
				e.Version = n
			}
		case "from":
			if v != "" {
				e.From = strings.Split(v, ",")
				for i := range e.From {
					e.From[i] = strings.TrimSpace(e.From[i])
				}
			}
		case "evidence":
			if v != "" {
				e.Evidence = strings.Split(v, ",")
				for i := range e.Evidence {
					e.Evidence[i] = strings.TrimSpace(e.Evidence[i])
				}
			}
		}
	}
	if e.ID == "" {
		return e, errors.New("frontmatter 缺 id")
	}
	// 正文里有标题与结论 —— 不解析它们，contentDigest 就会在"读回来"之后永远对不上
	// （第一版就栽在这：approve 时算得出指纹，deploy 读回来 Claim 是空的）。
	rest := strings.TrimSpace(body[end+5:])
	if strings.HasPrefix(rest, "# ") {
		if i := strings.Index(rest, "\n"); i > 0 {
			if e.Title == "" {
				e.Title = strings.TrimSpace(strings.TrimPrefix(rest[:i], "# "))
			}
			rest = strings.TrimSpace(rest[i+1:])
		}
	}
	if i := strings.Index(rest, "\n## "); i >= 0 {
		e.Claim = strings.TrimSpace(rest[:i])
		e.Note = strings.TrimSpace(rest[i:])
	} else {
		e.Claim = rest
	}
	return e, nil
}

// oneLine 把多行压成一行：frontmatter 是键值对，换行会把文件写坏。
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " / ")
	return strings.TrimSpace(s)
}

// UsageFile 是「谁用了哪条经验」的追加式台账。
//
// 为什么要单独一份：`ledger.jsonl` 记的是**状态机**（谁提、谁批、谁部署），
// 代表「这条经验被生产出来了」；能不能算「组织能力」，看的是它后来**被用过**没有。
// 两件事分开记，才不会把"部署"当成"复用"（P3 的判据就靠这份文件）。
const UsageFile = "usage.jsonl"

// Use 是一次「某条已部署经验被某次任务真的用到」的记录。
type Use struct {
	At      string `json:"at"`
	ID      string `json:"id"`
	By      string `json:"by"`
	Task    string `json:"task,omitempty"`
	Note    string `json:"note,omitempty"`
	Harness string `json:"harness,omitempty"`
	Model   string `json:"model,omitempty"`
}

// RecordUse 记一条使用。只有 deployed 的经验能被"用"——没部署的不在 skill 里，
// 用了多半是引用错 id，宁可报错也不要记成一次回流。
// 同一 (id, task, by) 重复调用只记一次（settle 会重投）。
func RecordUse(vault string, u Use) (Use, error) {
	u.ID, u.By = strings.TrimSpace(u.ID), strings.TrimSpace(u.By)
	u.Task = strings.TrimSpace(u.Task)
	if u.ID == "" {
		return Use{}, errors.New("use 需要 --id（哪条经验）")
	}
	if u.By == "" {
		return Use{}, errors.New("use 必须写 --by（谁用的）")
	}
	e, err := Get(vault, u.ID)
	if err != nil {
		return Use{}, err
	}
	if e.Status != StatusDeployed {
		return Use{}, fmt.Errorf("%w（当前 %s）—— 只有已部署的经验才谈得上被用", ErrBadState, e.Status)
	}
	if existing, err := Uses(vault); err == nil {
		for _, x := range existing {
			// 同一条任务用了同一条经验 = 一件事，记一次；谁记的都算
			if x.ID == u.ID && x.Task == u.Task && u.Task != "" {
				return x, nil
			}
		}
	}
	if u.At == "" {
		u.At = time.Now().Format(time.RFC3339)
	}
	if u.Harness == "" && u.Model == "" {
		pi := prov.Detect(u.By)
		u.Harness, u.Model = pi.Harness, pi.Model
	}
	f, err := os.OpenFile(filepath.Join(dirOf(vault), UsageFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return Use{}, err
	}
	defer f.Close()
	b, _ := json.Marshal(u)
	if _, err := f.Write(append(b, '\n')); err != nil {
		return Use{}, err
	}
	return u, nil
}

// Uses 读回全部使用记录；文件不存在 = 还没人用过（不是错误）。
func Uses(vault string) ([]Use, error) {
	b, err := os.ReadFile(filepath.Join(dirOf(vault), UsageFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Use
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var u Use
		if err := json.Unmarshal([]byte(line), &u); err != nil {
			continue // 坏行跳过，不把整份台账读崩
		}
		out = append(out, u)
	}
	return out, nil
}
