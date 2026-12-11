package org

// 本机层：`open_id → 成员` 的映射（议题 #18 选项 c）。
//
// 为什么要单独一层：SPEC §2.3 说真相源只存岗位与职责、不存个人标识；
// 但 `allow_from` 渲染时必须知道"谁可以跟这个 bot 说话"。两者都要满足，只有一条路：
// **真相源不放标识，标识放本机**（与 secrets.env 同层，不进 git）。
//
// 文件：`<vault>/local/open_ids.tsv`，一行一条：
//
//	# 注释
//	alice	ou_xxxxxxxx
//
// 与 personas 的 `feishu.open_id` 并存时**本机层优先** —— 迁移期不用一次改完，
// 但新数据应只写本机层。`anc org check` 会提示"还在真相源里写 open_id"。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LocalIDsPath 是本机映射文件的位置（vault 内、被 .gitignore 排除）。
func LocalIDsPath(vault string) string {
	return filepath.Join(vault, "local", "open_ids.tsv")
}

// LoadLocalIDs 读本机映射。文件不在 = 没有本机映射（不是错误）。
func LoadLocalIDs(vault string) (map[string]string, error) {
	b, err := os.ReadFile(LocalIDsPath(vault))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		parts := strings.SplitN(t, "\t", 2)
		if len(parts) != 2 {
			parts = strings.SplitN(t, " ", 2)
		}
		if len(parts) != 2 {
			continue
		}
		member := strings.TrimSpace(parts[0])
		id := strings.TrimSpace(parts[1])
		if member != "" && id != "" {
			out[member] = id
		}
	}
	return out, nil
}

// LocalIDsDigest 是本机映射的内容指纹 —— 进渲染的 inputs，改了映射就会触发重渲染。
//
// 没有这个文件时返回固定串（"none"），这样"从无到有"也会改变指纹。
func LocalIDsDigest(vault string) string {
	b, err := os.ReadFile(LocalIDsPath(vault))
	if err != nil {
		return "none"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// ResolveOpenID 解一个成员的 open_id：本机层优先，真相源兜底。
//
// 返回 (id, 来源)。来源写进渲染产物与 doctor，读的人据此知道"这个 id 从哪来的"。
func (o *Org) ResolveOpenID(member string) (string, string) {
	if o == nil {
		return "", ""
	}
	if ids, err := LoadLocalIDs(o.Root); err == nil {
		if id := strings.TrimSpace(ids[member]); id != "" {
			return id, "local"
		}
	}
	if m, ok := o.Member(member); ok {
		if id := strings.TrimSpace(m.Feishu.OpenID); id != "" {
			return id, "persona"
		}
	}
	return "", ""
}

// AppendLocalID 把一条映射写进本机层（不存在就建，重复则覆盖）。
//
// 供 `anc org backfill-openid --to-local` 用：回填不该再把标识写回 git 里的真相源。
func AppendLocalID(vault, member, openID string) error {
	member = strings.TrimSpace(member)
	openID = strings.TrimSpace(openID)
	if member == "" || openID == "" {
		return errors.New("成员与 open_id 都不能为空")
	}
	ids, err := LoadLocalIDs(vault)
	if err != nil {
		return err
	}
	if ids == nil {
		// 文件还不存在时 LoadLocalIDs 返回 nil —— 写回 nil map 会 panic
		ids = map[string]string{}
	}
	ids[member] = openID
	var b strings.Builder
	b.WriteString("# 本机层：open_id → 成员（不进 git；议题 #18 选项 c）\n")
	for _, name := range sortedIDKeys(ids) {
		b.WriteString(name + "\t" + ids[name] + "\n")
	}
	p := LocalIDsPath(vault)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(b.String()), 0o600)
}

func sortedIDKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
