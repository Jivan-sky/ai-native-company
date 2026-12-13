// Package prov —— 「这一刀是谁记的」：谁、哪个 harness、哪个模型（公司 + 版本）。
//
// 为什么要它：一条记录的判断力取决于写它的模型。同一个问题，Claude 和 GPT 给的结论
// 可能完全不同；模型换版本也会变。只记 by（人名）等于把"用了什么脑子"这件事丢了。
//
// 口径：能探测就自动探测（DSH 会话记录 / Codex config / 环境变量），
// 探测不到就留空 —— **不猜**，也不拿厂商名糊过去。
package prov

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Info 是一刀的作者三件套。
type Info struct {
	By      string `json:"by,omitempty"`      // 人的编号（alice / dshbot）
	Harness string `json:"harness,omitempty"` // dsh / codex / claude / …
	Model   string `json:"model,omitempty"`   // 公司 + 型号 + 版本，如 "DeepSeek V4.1 Flash"
}

// Suffix 是「小后缀」：附在记录/提交后面的一行短注释。
func (i Info) Suffix() string {
	var parts []string
	if i.By != "" {
		parts = append(parts, i.By)
	}
	if i.Harness != "" {
		parts = append(parts, i.Harness)
	}
	if i.Model != "" {
		parts = append(parts, i.Model)
	}
	if len(parts) == 0 {
		return ""
	}
	return "[" + strings.Join(parts, " · ") + "]"
}

// Display 把模型 id 变成「公司 + 版本」；认不出就原样返回。
//
// 与 dev/agent-model.sh 的映射保持一致：两处都改，别各写一套。
func Display(id string) string {
	id = strings.TrimSpace(id)
	switch id {
	case "deepseek-flash":
		return "DeepSeek V4.1 Flash"
	case "deepseek-v4-flash":
		return "DeepSeek V4 Flash"
	case "deepseek-v4":
		return "DeepSeek V4"
	case "gpt-6.3-astra":
		return "GPT-6.3 Astra"
	case "gpt-6.3":
		return "GPT-6.3"
	case "gpt-6":
		return "GPT-6"
	case "claude-opus-5-5":
		return "Claude Opus 5.5"
	case "claude-opus-5":
		return "Claude Opus 5"
	case "claude-fable-5":
		return "Claude Fable 5"
	}
	return id
}

// Detect 探测当前这刀是谁记的。
//
// 顺序与 dev/agent-model.sh 一致：
//  1. DSH：会话记录里最后一条 model
//  2. Codex：本仓库最近的 rollout → config.toml
//  3. Claude Code：ANTHROPIC_MODEL
//
// `repo` 用来认领 Codex 的 rollout（空 = 当前目录）。
func Detect(by string) Info {
	info := Info{By: strings.TrimSpace(by)}

	if sess := os.Getenv("DSH_SESSION_ID"); sess != "" {
		info.Harness = "dsh"
		if id := dshModel(os.Getenv("DSH_HOME"), sess); id != "" {
			info.Model = Display(id)
		}
		return info
	}
	if id := codexModel(os.Getenv("CODEX_HOME")); id != "" {
		info.Harness = "codex"
		info.Model = Display(id)
		return info
	}
	if m := os.Getenv("ANTHROPIC_MODEL"); m != "" {
		info.Harness = "claude"
		info.Model = Display(m)
		return info
	}
	return info
}

func dshModel(home, sess string) string {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(h, ".dsh")
	}
	dir := filepath.Join(home, "sessions")
	var found string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if filepath.Base(p) == sess {
			found = filepath.Join(p, "session.v4.jsonl.zstd")
			return filepath.SkipAll
		}
		return nil
	})
	if found == "" {
		return ""
	}
	// 压缩过：交给 zstd 解；读不到就算了，不猜。
	out, err := exec.Command("zstd", "-dc", found).Output()
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`"model":"([^"]+)"`)
	ms := re.FindAllStringSubmatch(string(out), -1)
	if len(ms) == 0 {
		return ""
	}
	return ms[len(ms)-1][1]
}

func codexModel(home string) string {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(h, ".codex")
	}
	wd, _ := os.Getwd()
	if id := codexRolloutModel(home, wd); id != "" {
		return id
	}
	b, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "model") && strings.Contains(line, "=") {
			v := strings.SplitN(line, "=", 2)[1]
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

// codexRolloutModel 在最近的 rollout 里找 cwd 落在 repo 之下的那一段，取最后一个非 auto-review 的 model。
func codexRolloutModel(home, repo string) string {
	root := filepath.Join(home, "sessions")
	if repo == "" {
		return ""
	}
	var files []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(filepath.Base(p), "rollout-") {
			return nil
		}
		files = append(files, p)
		return nil
	})
	// 取最近若干个就够（每段开场就写 cwd）
	for i := len(files) - 1; i >= 0; i-- {
		b, err := os.ReadFile(files[i])
		if err != nil {
			continue
		}
		s := string(b[:min(4000, len(b))])
		if !strings.Contains(s, `"cwd":`) {
			continue
		}
		var meta struct {
			Payload struct {
				Cwd string `json:"cwd"`
			} `json:"payload"`
		}
		for _, line := range strings.SplitN(s, "\n", 3) {
			if json.Unmarshal([]byte(line), &meta) == nil && meta.Payload.Cwd != "" {
				cwd := meta.Payload.Cwd
				rp, _ := filepath.EvalSymlinks(repo)
				cp, _ := filepath.EvalSymlinks(cwd)
				if strings.HasPrefix(cp, rp) || strings.HasPrefix(cwd, repo) {
					re := regexp.MustCompile(`"model":"([^"]+)"`)
					ms := re.FindAllStringSubmatch(string(b), -1)
					for j := len(ms) - 1; j >= 0; j-- {
						if ms[j][1] != "codex-auto-review" {
							return ms[j][1]
						}
					}
				}
				break
			}
		}
	}
	return ""
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
