package prov

import "testing"

// 小后缀的格式：`[谁 · harness · 模型]`，空项不占位。
func TestSuffix(t *testing.T) {
	cases := []struct {
		in   Info
		want string
	}{
		{Info{By: "alice", Harness: "dsh", Model: "DeepSeek V4.1 Flash"}, "[alice · dsh · DeepSeek V4.1 Flash]"},
		{Info{By: "alice"}, "[alice]"},
		{Info{}, ""},
	}
	for _, c := range cases {
		if got := c.in.Suffix(); got != c.want {
			t.Errorf("%+v → %q，期望 %q", c.in, got, c.want)
		}
	}
}

// 模型 id → 公司 + 版本；认不出的原样返回，不编。
func TestDisplay(t *testing.T) {
	cases := map[string]string{
		"deepseek-flash":     "DeepSeek V4.1 Flash",
		"gpt-6.3-astra":      "GPT-6.3 Astra",
		"claude-opus-5-5":    "Claude Opus 5.5",
		"some-unknown-model": "some-unknown-model",
	}
	for id, want := range cases {
		if got := Display(id); got != want {
			t.Errorf("Display(%q)=%q，期望 %q", id, got, want)
		}
	}
}

// 探测：Claude 只看环境变量；没环境变量且没有 Codex 配置时只回 by。
func TestDetectFromEnv(t *testing.T) {
	t.Setenv("DSH_SESSION_ID", "")
	t.Setenv("CODEX_HOME", "/nonexistent-codex-home")
	t.Setenv("ANTHROPIC_MODEL", "claude-opus-5-5")
	got := Detect("alice")
	if got.Harness != "claude" || got.Model != "Claude Opus 5.5" {
		t.Fatalf("该认出 claude：%+v", got)
	}
	t.Setenv("ANTHROPIC_MODEL", "")
	if got := Detect("alice"); got.Harness != "" || got.Model != "" {
		t.Fatalf("没有可探测的源时不该编：%+v", got)
	}
}
