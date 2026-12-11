package org

import (
	"os"
	"path/filepath"
	"testing"
)

// 本机层优先；没有就退回 persona；改了映射指纹要变（否则漂移检测漏一处）。
func TestResolveOpenIDLocalFirst(t *testing.T) {
	v := t.TempDir()
	src, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "orgs", "domains"))
	if err := os.CopyFS(v, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	o, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	// persona 里有值 → 来源是 persona
	if id, from := o.ResolveOpenID("alice"); id == "" || from != "persona" {
		t.Fatalf("该从 persona 取：%q/%q", id, from)
	}
	before := o.InputsHash(Host{VaultRoot: v})

	// 本机层覆盖
	if err := os.MkdirAll(filepath.Join(v, "local"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LocalIDsPath(v), []byte("# 本机映射\nalice\tou_from_local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o2, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	if id, from := o2.ResolveOpenID("alice"); id != "ou_from_local" || from != "local" {
		t.Fatalf("本机层该优先：%q/%q", id, from)
	}
	if after := o2.InputsHash(Host{VaultRoot: v}); after == before {
		t.Fatal("映射变了，inputs 指纹必须变 —— 否则改了映射不触发重渲染")
	}
}

// 没有本机层时不该报错（迁移期两处并存）。
func TestLoadLocalIDsMissing(t *testing.T) {
	ids, err := LoadLocalIDs(t.TempDir())
	if err != nil || len(ids) != 0 {
		t.Fatalf("没有文件该返回空且不报错：%v %v", ids, err)
	}
	if d := LocalIDsDigest(t.TempDir()); d != "none" {
		t.Fatalf("没有文件时指纹该是 none：%q", d)
	}
}
