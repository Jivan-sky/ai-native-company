package skillguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, vault, name, body string) {
	t.Helper()
	d := filepath.Join(vault, "skills", name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// skill 不许声明工具/权限 —— 那属于另一个权限域。
func TestAuditFlagsPermissionKeys(t *testing.T) {
	v := t.TempDir()
	writeSkill(t, v, "good", "---\nname: good\ndescription: 正常\n---\n\n正文\n")
	writeSkill(t, v, "bad", "---\nname: bad\ndescription: 越界\nallowed_tools: [Bash]\n---\n\n正文\n")
	writeSkill(t, v, "worse", "---\nname: worse\nsandbox: none\ngrant: all\n---\n\n正文\n")

	fs, err := Audit(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 3 {
		t.Fatalf("该报 3 处（bad 1 + worse 2），拿到 %d：%+v", len(fs), fs)
	}
	if fs[0].Skill != "bad" || fs[0].Key != "allowed_tools" {
		t.Fatalf("排序或键不对：%+v", fs[0])
	}
	for _, f := range fs {
		if f.Why == "" {
			t.Errorf("每条都要说明为什么：%+v", f)
		}
	}
}

// 没有 skills/ 目录 = 没有技能，不是错误。
func TestAuditMissingDirIsNotError(t *testing.T) {
	fs, err := Audit(t.TempDir())
	if err != nil || len(fs) != 0 {
		t.Fatalf("空 vault 该返回空且不报错：%v %v", fs, err)
	}
}

// 正文里提到 allowed_tools 不算越界 —— 只有 frontmatter 里的键才算。
func TestAuditIgnoresBodyMentions(t *testing.T) {
	v := t.TempDir()
	writeSkill(t, v, "doc", "---\nname: doc\ndescription: 讲怎么配\n---\n\n工具由角色的 allowed_tools 决定。\n")
	fs, err := Audit(v)
	if err != nil || len(fs) != 0 {
		t.Fatalf("正文提到不该报：%v %v", fs, err)
	}
}

// 旧骨架的 50-skills/ 还在而 skills/ 没有 → 给出改名提示（不说它坏，只说读不到）。
func TestOldLayoutIssue(t *testing.T) {
	v := t.TempDir()
	if msg := OldLayoutIssue(v); msg != "" {
		t.Fatalf("两者都没有时不该提示：%q", msg)
	}
	if err := os.MkdirAll(filepath.Join(v, "50-skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if msg := OldLayoutIssue(v); !strings.Contains(msg, "改名为 skills") {
		t.Fatalf("旧布局该提示改名：%q", msg)
	}
	if err := os.MkdirAll(filepath.Join(v, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if msg := OldLayoutIssue(v); msg != "" {
		t.Fatalf("两个都在时不该提示（不猜哪个该用）：%q", msg)
	}
}

// 格式契约：目录名 = name，description 非空，必须有 frontmatter（议题 #72）。
func TestContractChecksFormat(t *testing.T) {
	v := t.TempDir()
	writeSkill(t, v, "good", "---\nname: good\ndescription: 正常\n---\n\n正文\n")
	writeSkill(t, v, "noname", "---\ndescription: 有描述没名字\n---\n\n正文\n")
	writeSkill(t, v, "mismatch", "---\nname: other\ndescription: 名字对不上\n---\n\n正文\n")
	writeSkill(t, v, "nodesc", "---\nname: nodesc\ndescription:\n---\n\n正文\n")
	writeSkill(t, v, "nofm", "# 没有 frontmatter\n")

	fs, err := Contract(v)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for _, f := range fs {
		keys[f.Skill] = keys[f.Skill] + f.Key + ","
	}
	if _, bad := keys["good"]; bad {
		t.Fatalf("good 不该报：%+v", fs)
	}
	for _, want := range []string{"noname:name", "mismatch:name", "nodesc:description", "nofm:frontmatter"} {
		found := false
		for _, f := range fs {
			if strings.HasPrefix(want, f.Skill+":") && strings.Contains(want, f.Key) {
				found = true
			}
		}
		if !found {
			t.Errorf("该报 %s，拿到 %+v", want, fs)
		}
	}
}
