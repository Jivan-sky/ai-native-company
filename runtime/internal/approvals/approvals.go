// Package approvals —— 提案的「待批 → 点头 → 结账」这一段。
//
// 它在整条链里的位置（SPEC §6 授权模型 / §7 写路径；2026-10-10 拍板 —— 本包不新定口径）：
//
//	提案（信封 kind: proposal）→ 待批队列（本包）→ 人给一个可识别信号 → 留痕
//	                                                          ↓
//	                   grants/ 那个文件由**人侧的管理者 bot** 写，不是 ANC 本体
//
// 四条口径，都是已经拍过的：
//
//  1. **ANC 只做三件**：收提案、送给该批的人、留痕 —— 不写真相源，也不替人判断该不该给。
//  2. **点头只认三个字**：approve / reject / hold，别的一律拒。把「他这句算不算批准」
//     交给模型猜，就是把门交给一个能被说服的东西（§6）。
//  3. **不校「点的人是不是该批的人」**：先原样留痕，判断交给 agent。要校，是后面的事 ——
//     现在写进代码，等于把还没定的口径钉死。
//  4. **待批是「进行中的事实」→ 热层；点头是「达标」→ 先落库、再清热层**（反序会丢东西）。
package approvals

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"anc/internal/audit"
	"anc/internal/envelope"
	"anc/internal/hot"
	"anc/internal/org"
	"anc/internal/timeline"
)

// QueuePrefix 是待批条目在热层里的 id 前缀。
//
// 为什么要前缀：热层里还躺着「进行中的任务」，两种东西共用一个命名空间，只靠 status
// 分不出来 —— 分不出来就等于没有队列。
const QueuePrefix = "prop:"

// StatusPending 是待批的当前态。词表沿用 timeline（认不出的态照列，见 FromState）。
const StatusPending = "pending"

// KindDecision 是结账落在 timeline 上的 kind（timeline 的约定词，不强卡）。
const KindDecision = "decision"

// StatusDone 用 timeline 的词表原话：这一条已经落定了。
const StatusDone = "done"

// Signal 是「点头」—— 三个**可识别**的信号。
type Signal string

const (
	SignalApprove Signal = "approve"
	SignalReject  Signal = "reject"
	SignalHold    Signal = "hold"
)

// Signals 顺序固定：提示、用例、对拍都照这一份，不再各排一遍。
var Signals = []Signal{SignalApprove, SignalReject, SignalHold}

// ParseSignal 只认这三个字（大小写与前后空白不算数）。**其余一律不认，不猜。**
func ParseSignal(s string) (Signal, bool) {
	for _, k := range Signals {
		if strings.EqualFold(strings.TrimSpace(s), string(k)) {
			return k, true
		}
	}
	return "", false
}

// Verdict 是信号的人话。展示用；判据永远只看 Signal 这三个字。
func (s Signal) Verdict() string {
	switch s {
	case SignalApprove:
		return "同意"
	case SignalReject:
		return "驳回"
	case SignalHold:
		return "挂起"
	}
	return string(s)
}

// Pending 是一条待批提案。
//
// 提案正文**不解析、不截断、不结构化**（2026-10-10 撤回「给提案定结构化字段」那一版：
// 起点是人话；结构只出现在终点 —— grants/ 那七个字段）。
type Pending struct {
	ID       string // 提案 id（信封 id）
	Who      string // 谁提的（bot 名）
	To       string // 该谁批：域表 who 那一列 —— **岗位**，不是人名（人名在展示层现算）
	Domain   string // 客体：哪块业务
	Project  string // 客体：哪个项目
	Title    string // 队列里那一行的一句话（含「代谁」）
	Body     string // 提案原文
	Enqueued string // RFC3339：什么时候进的队列
	Status   string // 当前态；从热层读回来是原样，不在这里改写
	// Refs 是依据材料（合同条款、比价单、附件）。与 timeline 同一字段名、同一含义。
	Refs []string
	// DueAt 是"什么时候要办完"（RFC3339）。空 = 提案人没说 —— 那是事实，不是缺陷。
	DueAt string
	// Action 是"这件事在做什么"（提案人填的自由文本）。先例按 (域, 动作) 归组用。
	Action string
}

// ProposalTitle 是队列里的一句话。**带上「代谁」** —— 审批的人第一眼要知道是谁在要权。
func ProposalTitle(who, onBehalfOf, domain, project string) string {
	subj := firstNonEmpty(onBehalfOf, who, "（没写谁）")
	where := firstNonEmpty(domain, project, "（没写哪块业务）")
	return subj + " 申请 " + where + " 的权"
}

// QueueID 是待批在热层里的 id（热层自己还会再加一层 key 前缀）。
func QueueID(proposalID string) string { return QueuePrefix + strings.TrimSpace(proposalID) }

// ProposalID 把热层 id 还原成提案 id；不属于本队列的返回 false。
func ProposalID(queueID string) (string, bool) {
	id := strings.TrimSpace(queueID)
	if !strings.HasPrefix(id, QueuePrefix) {
		return "", false
	}
	if id = strings.TrimPrefix(id, QueuePrefix); id == "" {
		return "", false
	}
	return id, true
}

// FromEnvelope 把一份提案信封变成待批条目。
//
// **只收 proposal**：ask / report / notify / ingest 的去处都不是「等人点头」，
// 收进来只会让队列变成一个什么都往里塞的筐。
func FromEnvelope(e envelope.Envelope, at time.Time) (Pending, error) {
	if !strings.EqualFold(strings.TrimSpace(e.Kind), envelope.KindProposal) {
		return Pending{}, fmt.Errorf("只收 kind: %s 的信封 —— 这一份是 %q", envelope.KindProposal, e.Kind)
	}
	id := strings.TrimSpace(e.ID)
	if id == "" {
		return Pending{}, errors.New("信封没有 id —— 队列靠它指认，没有 id 就点不了头")
	}
	return Pending{
		ID:      id,
		Who:     strings.TrimSpace(e.Who),
		Domain:  strings.TrimSpace(e.Scope.Domain),
		Project: strings.TrimSpace(e.Scope.Project),
		Title: firstNonEmptyApproval(strings.TrimSpace(e.Title),
			ProposalTitle(e.Who, e.OnBehalfOf, e.Scope.Domain, e.Scope.Project)),
		Body:     e.Body,
		Refs:     e.Refs,
		DueAt:    strings.TrimSpace(e.DueAt),
		Action:   strings.TrimSpace(e.Action),
		Enqueued: at.Format(time.RFC3339),
		Status:   StatusPending,
	}, nil
}

// Approver 从域表解出「该谁批」：批的人 = 该业务在域表里写的那个**岗**（口径已定 ——
// 域表只答「找谁」，不答「谁有权批」，所以这里解出来的是岗位，人名由展示层现算）。
//
// 返回 (岗位, 说明)：解不出岗位时，说明里写为什么。队列里宁可带一句「不知道该谁批」，
// 也不要一个空的 to 让人以为只是没填。
func Approver(o *org.Org, domain string) (string, string) {
	slug := strings.TrimSpace(domain)
	if slug == "" {
		return "", "信封没写 scope.domain —— 不知道该谁批"
	}
	if o == nil {
		return "", "没加载到 org 真相源 —— 不知道该谁批"
	}
	d, ok := o.Domain(slug)
	if !ok {
		return "", fmt.Sprintf("域表里没有 %q 这个域 —— 不知道该谁批", slug)
	}
	who := strings.TrimSpace(d.Who)
	if who == "" {
		return "", fmt.Sprintf("域 %q 的 who 那一列是空的 —— 不知道该谁批", slug)
	}
	return who, ""
}

// Queue 是本包要的热层那几个动作。`*hot.Store` 满足它 ——
// 接口留着只为一件事：用例能用一个假队列把「先落库、再清热层」这条顺序测出来，不必起 Redis。
type Queue interface {
	Get(id string) (hot.State, bool, error)
	Put(s hot.State) (hot.State, error)
	Drop(id string) error
	List() ([]hot.State, error)
}

// ErrNotQueued 是「这条提案不在待批队列里」：要么没提过，要么已经结过账。
var ErrNotQueued = errors.New("待批队列里没有这条提案")

// State 转成热层那条。Note 放**提案原文** —— 队列里必须能直接读到人话，
// 否则审批的人还得回去翻信封，中间就多了一次「猜」。
func (p Pending) State() hot.State {
	status := strings.TrimSpace(p.Status)
	if status == "" {
		status = StatusPending
	}
	return hot.State{
		ID:      QueueID(p.ID),
		Status:  status,
		By:      p.Who,
		To:      p.To,
		Domain:  p.Domain,
		Project: p.Project,
		Title:   p.Title,
		Note:    p.Body,
		Refs:    p.Refs,
		DueAt:   p.DueAt,
		Action:  p.Action,
		AsOf:    p.Enqueued,
	}
}

// FromState 是 State 的逆。
//
// **status 不是 pending 的照收** —— 队列里出现别的态（有人手工改过），宁可列出来让人看见：
// 静默丢掉的那一条，在审批人眼里就是「压根没提过」。
func FromState(s hot.State) (Pending, error) {
	id, ok := ProposalID(s.ID)
	if !ok {
		return Pending{}, fmt.Errorf("热层条目 %q 不在待批队列里（前缀 %q）", s.ID, QueuePrefix)
	}
	return Pending{
		ID:       id,
		Who:      s.By,
		To:       s.To,
		Domain:   s.Domain,
		Project:  s.Project,
		Title:    s.Title,
		Body:     s.Note,
		Refs:     s.Refs,
		DueAt:    s.DueAt,
		Action:   s.Action,
		Enqueued: s.AsOf,
		Status:   s.Status,
	}, nil
}

// Enqueue 把提案放进队列。
//
// **已经在队里就不重复入队**（幂等），并把队里那条原样回给调用方 ——
// 重入会把「等了多久」的时间戳冲掉，让人以为这是刚提的。
func Enqueue(q Queue, p Pending) (Pending, bool, error) {
	if q == nil {
		return Pending{}, false, errors.New("没有队列 —— 热层没接上")
	}
	if s, ok, err := q.Get(QueueID(p.ID)); err != nil {
		return Pending{}, false, err
	} else if ok {
		cur, err := FromState(s)
		if err != nil {
			return Pending{}, false, err
		}
		return cur, false, nil
	}
	saved, err := q.Put(p.State())
	if err != nil {
		return Pending{}, false, err
	}
	out, err := FromState(saved)
	if err != nil {
		return Pending{}, false, err
	}
	return out, true, nil
}

// ListPending 从热层里挑出待批的那几条，按「进队时间」从早到晚。
// **不按 status 过滤**：前缀就是队列的边界（理由见 FromState）。
func ListPending(q Queue) ([]Pending, error) {
	if q == nil {
		return nil, errors.New("没有队列 —— 热层没接上")
	}
	list, err := q.List()
	if err != nil {
		return nil, err
	}
	out := make([]Pending, 0, len(list))
	for _, s := range list {
		p, err := FromState(s)
		if err != nil {
			continue // 不是这个队列的（进行中的任务躺在一起），不算错
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return earlier(out[i].Enqueued, out[j].Enqueued) })
	return out, nil
}

// earlier 比两个 RFC3339 时刻。**读不懂的排后面**（宁可疑，不静默当成最早或最晚）。
func earlier(a, b string) bool {
	ta, oka := parseStamp(a)
	tb, okb := parseStamp(b)
	switch {
	case oka && okb:
		return ta.Before(tb)
	case oka:
		return true
	case okb:
		return false
	}
	return a < b
}

func parseStamp(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	return t, err == nil
}

// Decision 是一次点头。
type Decision struct {
	ProposalID string
	By         string // 谁点的：open_id / 人名 / bot 名 —— **原样**（先留痕，不校）
	Signal     Signal
	Why        string
	// Via 是**这一次点头是怎么来的**：哪个前端、落在哪台 bot、原始的平台标识
	// （看板来的通常是空的；飞书卡片那条回程由 CLI 填）。它进审计那一行的 Detail ——
	// 「谁在哪儿点的头」是行使记录的一部分，事后要能一路回到那一张卡片。
	Via string
	At  time.Time
}

// New 建一次点头，并把该拦的拦在这里。
//
// **必带 who**：匿名点头等于没点头 —— 留痕的第一性问题就是谁点的。
func New(proposalID, by string, sig Signal, why string, at time.Time) (Decision, error) {
	id := strings.TrimSpace(proposalID)
	if id == "" {
		return Decision{}, errors.New("缺少提案 id —— 点头要指认是对哪一条点的")
	}
	who := strings.TrimSpace(by)
	if who == "" {
		return Decision{}, errors.New("缺少 -by —— 匿名点头等于没点头")
	}
	if _, ok := ParseSignal(string(sig)); !ok {
		return Decision{}, fmt.Errorf("认不出的信号 %q —— 只认 %s", sig, signalList())
	}
	if at.IsZero() {
		at = time.Now()
	}
	return Decision{
		ProposalID: id,
		By:         who,
		Signal:     sig,
		Why:        strings.TrimSpace(why),
		At:         at,
	}, nil
}

// signalList 是三个信号连起来的那一句话（提示文案只此一处）。
func signalList() string {
	parts := make([]string, 0, len(Signals))
	for _, s := range Signals {
		parts = append(parts, string(s))
	}
	return strings.Join(parts, " / ")
}

// Verdict 是这次点名的人话（带上 -why）。
func (d Decision) Verdict() string {
	if w := strings.TrimSpace(d.Why); w != "" {
		return d.Signal.Verdict() + "：" + w
	}
	return d.Signal.Verdict()
}

// AuditRecord 是这次点头要落的审计行。
//
// 类别记 `invoke`（read / write / invoke 三个已知类别里，这是**一次行使**）；
// 三个信号都算 `ok` —— `denied` 是「我这次行使被拒了」，而驳回是**决定的内容**，
// 不是这次行使的结果，所以它写在 Why / Detail 里，不写在 Result 里。
func (d Decision) AuditRecord(p Pending) audit.Record {
	return audit.Record{
		ID:     "approval-" + p.ID + "-" + string(d.Signal),
		At:     d.At.Format(time.RFC3339),
		Actor:  d.By,
		Role:   firstNonEmpty(p.To, "system"), // 这条账记在「该谁批」的岗位上
		Action: audit.ActionInvoke,
		Object: firstNonEmpty(p.Domain, p.Project),
		Result: audit.ResultOK,
		Why:    d.Verdict(),
		Tool:   "anc approvals",
		Source: "manual",
		// 判据 1/13：这条回执的**依据**是那份提案 —— 决策不能只说"我批了"，要指得出批的是哪一份。
		Basis:       "proposal:" + p.ID,
		DerivedFrom: []string{"proposal:" + p.ID},
		Detail:      "提案 " + p.ID + "：" + p.Title + viaLine(d.Via),
	}
}

// viaLine 把「怎么来的」缀在审计那一行后面。空 = 不加任何东西（**不写「（无）」**：
// 一个没有来源说明的行，比一行写着「来源：无」的更容易看出是没记，而不是记了个「无」）。
func viaLine(via string) string {
	if s := strings.TrimSpace(via); s != "" {
		return " · 经 " + s
	}
	return ""
}

// TimelineEntry 是这次点头要落的那条库行。
//
// case 用**提案 id**：一份 id 贯穿热层、审计、时间线 —— 事后要查「这条权怎么来的」，
// 一个 id 就能把三段串起来。
func (d Decision) TimelineEntry(p Pending) timeline.Entry {
	return timeline.Entry{
		ID:      "approval-" + p.ID + "-" + string(d.Signal),
		Case:    p.ID,
		At:      d.At.Format(time.RFC3339),
		Kind:    KindDecision,
		Status:  StatusDone,
		By:      d.By,
		To:      p.To,
		Domain:  p.Domain,
		Project: p.Project,
		Title:   p.Title + " —— " + d.Verdict(),
		Act:     p.Action,
		Detail:  p.Body,
		Refs:    p.Refs,
		// 判据 1/13：决策的出处（提案）与依据（提案 id 即这一轮的授权起点）。
		Basis:       "proposal:" + p.ID,
		DerivedFrom: []string{"proposal:" + p.ID},
	}
}

// Receipt 是结账的结果（给人看、也给日志留）。
type Receipt struct {
	Pending  Pending
	Decision Decision
	Timeline string // 落库那一行写到了哪个文件
	Audit    string // 审计那一行写到了哪个文件
	At       string
	// Already = 本轮早就裁过了，这次是重投（返回原裁决，不新增任何行）。
	Already bool
}

// ErrConflict：这一轮已经有另一个裁决。两个相反意见不能都"成功" ——
// 谁先落下唯一回执，谁就是这一轮的裁决。
var ErrConflict = errors.New("这一轮已经裁过")

// DecisionReceipt 是**唯一裁决回执**：一轮（proposal_id）只有一份，用 O_EXCL 创建。
//
// 它是并发的串行点：两个操作者都读到待批、都想裁，只有一个人能创建成功；
// 另一个拿到 EEXIST，转去读这份回执 —— 于是「两个相反决定都成功」在物理上不可能。
//
// 回执**不可覆盖**，并且自带当时的提案快照：这样即使队列已经清掉，
// 重投也能凭它把漏掉的投影补齐（`ensureProjections` 按稳定 ID 幂等补）。
type DecisionReceipt struct {
	ProposalID string   `json:"proposal_id"`
	Round      int      `json:"round"` // v1 恒 1：hold 后重新提请会换新提案 ID，不换轮次
	Decision   Decision `json:"decision"`
	Pending    Pending  `json:"pending"`
}

const decisionsDir = "decisions"

// ReceiptFor 读一份裁决回执（没有就 found=false）。给"经验部署必须凭回执"这类入口用。
func ReceiptFor(vault, proposalID string) (DecisionReceipt, bool, error) {
	return readReceipt(receiptPath(vault, proposalID))
}

func receiptPath(vault, proposalID string) string {
	return filepath.Join(vault, decisionsDir, proposalID+".json")
}

func readReceipt(path string) (DecisionReceipt, bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DecisionReceipt{}, false, nil
		}
		return DecisionReceipt{}, false, err
	}
	var r DecisionReceipt
	if err := json.Unmarshal(b, &r); err != nil {
		return DecisionReceipt{}, false, fmt.Errorf("裁决回执读不懂（%s）：%w", path, err)
	}
	return r, true, nil
}

// createReceipt 用 O_EXCL 创建。created=false 表示已经有人先裁了（不是错误）。
func createReceipt(vault string, d Decision, p Pending) (string, bool, error) {
	path := receiptPath(vault, d.ProposalID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return path, false, err
	}
	b, err := json.MarshalIndent(DecisionReceipt{ProposalID: d.ProposalID, Round: 1, Decision: d, Pending: p}, "", "  ")
	if err != nil {
		return path, false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return path, false, nil
		}
		return path, false, err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return path, true, err
	}
	return path, true, nil
}

// ensureProjections 按稳定 ID 补写两本流水：已经有的不重复写。
// 「投影可重复执行」是这套恢复的前提 —— 所以进度不记在回执里，靠 ID 查。
func ensureProjections(vault string, p Pending, d Decision) (tlPath, auPath string, err error) {
	want := "approval-" + p.ID + "-" + string(d.Signal)

	have := false
	if doc, lerr := timeline.Load(vault); lerr == nil {
		for _, e := range doc.Entries {
			if e.ID == want {
				have = true
				break
			}
		}
	}
	if !have {
		tlPath, err = timeline.Append(vault, d.TimelineEntry(p))
		if err != nil {
			return "", "", fmt.Errorf("裁决已定（回执已落），但时间线写不进去：%w", err)
		}
	}

	have = false
	if doc, lerr := audit.Load(vault); lerr == nil {
		for _, r := range doc.Records {
			if r.ID == want {
				have = true
				break
			}
		}
	}
	if !have {
		auPath, err = audit.Append(vault, d.AuditRecord(p))
		if err != nil {
			return tlPath, "", fmt.Errorf("时间线已写，但审计写不进去（重投会只补这一刀）：%w", err)
		}
	}
	return tlPath, auPath, nil
}

// Settle 是「结账」：**回执先落 → 投影 → 清热层**。
//
// 三段的顺序不能换：
//   - 回执是唯一裁决点（O_EXCL）。它先于两本流水，才能保证「谁先裁谁赢」，
//     而不是「谁写得快谁赢」——后者在两本流水之间失败时会留下第二笔。
//   - 投影可重复执行：按稳定 ID 查重，重投只补缺的那本。
//   - 热层最后清：清了就看不见还在办的事了。
func Settle(q Queue, vault string, d Decision) (Receipt, error) {
	if q == nil {
		return Receipt{}, errors.New("没有队列 —— 热层没接上")
	}
	if strings.TrimSpace(vault) == "" {
		return Receipt{}, errors.New("缺少 vault —— 落库与审计都要写进真相源")
	}
	if strings.TrimSpace(d.ProposalID) == "" {
		return Receipt{}, errors.New("裁决需要提案 id")
	}

	path := receiptPath(vault, d.ProposalID)
	if prev, ok, err := readReceipt(path); err != nil {
		return Receipt{}, err
	} else if ok {
		return replay(q, vault, d, prev)
	}

	s, ok, err := q.Get(QueueID(d.ProposalID))
	if err != nil {
		return Receipt{}, err
	}
	if !ok {
		return Receipt{}, fmt.Errorf("%w：%s —— 要么没提过，要么已经结过账（看 timeline 里 case=%s 的行）",
			ErrNotQueued, d.ProposalID, d.ProposalID)
	}
	p, err := FromState(s)
	if err != nil {
		return Receipt{}, err
	}

	if _, created, err := createReceipt(vault, d, p); err != nil {
		return Receipt{}, err
	} else if !created {
		// 输了竞态：对方先落。转去读它的裁决。
		prev, ok, rerr := readReceipt(path)
		if rerr != nil {
			return Receipt{}, rerr
		}
		if !ok {
			return Receipt{}, fmt.Errorf("%w：回执刚被别人建出来又读不到，重试一次", ErrConflict)
		}
		return replay(q, vault, d, prev)
	}

	tlPath, auPath, err := ensureProjections(vault, p, d)
	if err != nil {
		// 回执已落、投影没齐 —— 如实报，重投会只补缺的那本。
		return Receipt{Pending: p, Decision: d, Timeline: tlPath, Audit: auPath, At: d.At.Format(time.RFC3339)}, err
	}
	if err := q.Drop(QueueID(d.ProposalID)); err != nil {
		return Receipt{Pending: p, Decision: d, Timeline: tlPath, Audit: auPath, At: d.At.Format(time.RFC3339)},
			fmt.Errorf("库与审计都落了（%s / %s），热层没清掉 —— 清掉前别再点：%w", tlPath, auPath, err)
	}
	return Receipt{Pending: p, Decision: d, Timeline: tlPath, Audit: auPath, At: d.At.Format(time.RFC3339)}, nil
}

// replay 处理「这一轮已经裁过」：同参重投返回原裁决，换信号 / 换人则冲突。
// 投影可能还没齐（上次在审计那一步失败），所以这里仍然幂等补一遍。
func replay(q Queue, vault string, d Decision, prev DecisionReceipt) (Receipt, error) {
	if string(prev.Decision.Signal) != string(d.Signal) || prev.Decision.By != d.By {
		return Receipt{}, fmt.Errorf("%w：上一笔是 %s 在 %s 做的「%s」，不是你现在点这个",
			ErrConflict, prev.Decision.By, prev.Decision.At, prev.Decision.Signal)
	}
	tlPath, auPath, err := ensureProjections(vault, prev.Pending, prev.Decision)
	if err != nil {
		return Receipt{Pending: prev.Pending, Decision: prev.Decision, Timeline: tlPath, Audit: auPath,
			At: prev.Decision.At.Format(time.RFC3339), Already: true}, err
	}
	// 队列里若还留着（上次清队失败），补清；已经没了就算了。
	if _, ok, gerr := q.Get(QueueID(prev.ProposalID)); gerr == nil && ok {
		_ = q.Drop(QueueID(prev.ProposalID))
	}
	return Receipt{Pending: prev.Pending, Decision: prev.Decision, Timeline: tlPath, Audit: auPath,
		At: prev.Decision.At.Format(time.RFC3339), Already: true}, nil
}

// firstNonEmpty 取第一个非空。本包只用它，不再往 main 里借。
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// roleOrSystem 见 main / board 的同名助手：解析不出岗位就记 system。
func roleOrSystem(vault, ref string) string {
	if r := org.RoleOfVault(vault, ref); r != "" {
		return r
	}
	return "system"
}

// firstNonEmptyApproval 取第一个非空串。写成小函数而不是引外部工具：
// 这一层只依赖标准库，与包内其他文件的风格一致。
func firstNonEmptyApproval(xs ...string) string {
	for _, x := range xs {
		if s := strings.TrimSpace(x); s != "" {
			return s
		}
	}
	return ""
}
