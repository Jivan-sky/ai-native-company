#!/usr/bin/env python3
"""org-audit.py —— 「智能组织体检」的可复跑测量脚本。

只读：git / demo vault / 知识库 / GitHub issue。不改任何文件，不调模型。
所有指标都在 docs/ORGANIZATION-AUDIT.md 里预先登记过（先写后测）。

用法：
  python3 dev/org-audit.py --repo .. --vault /tmp/loop-cli \
      --kb /Users/shijiwen/D/Obsidian_database/03_Knowledge \
      [--token-file ../runtime/.devbox/macos/secrets.env] [--since 2026-12-11]

输出：可读摘要 + `--json` 机读。
"""
import argparse, collections, glob, json, os, re, subprocess, sys, urllib.request


def sh(args, cwd=None):
    return subprocess.run(args, cwd=cwd, capture_output=True, text=True).stdout


def git_metrics(repo, since):
    total = int(sh(["git", "-C", repo, "rev-list", "--count", "HEAD"]).strip() or 0)
    since_n = int(sh(["git", "-C", repo, "rev-list", "--count", "--since", since, "HEAD"]).strip() or 0)
    body = sh(["git", "-C", repo, "log", "--since", since, "--format=%b"])
    trailers = collections.Counter(re.findall(r"^Co-Authored-By: (.+)$", body, re.M))
    return {"commits_total": total, "commits_since": since_n, "coauthor_trailers": dict(trailers)}


def issue_metrics(repo_slug, token):
    """用 search API 只取 total_count：响应极小，不会被大响应体打断。"""
    def count(state):
        url = ("https://api.github.com/search/issues?q=repo:%s+is:issue+is:%s&per_page=1"
               % (repo_slug, state))
        req = urllib.request.Request(url, headers={
            "Authorization": "Bearer " + token,
            "User-Agent": "anc-org-audit",
            "Accept": "application/vnd.github+json",
        })
        with urllib.request.urlopen(req, timeout=60) as r:
            return json.load(r).get("total_count", 0)
    o = count("open")
    c = count("closed")
    return {"issues_total": o + c, "open": o, "closed": c}


def vault_metrics(vault):
    tl = []
    for f in glob.glob(os.path.join(vault, "timeline", "*.jsonl")):
        tl += [json.loads(l) for l in open(f) if l.strip()]
    au = []
    for f in glob.glob(os.path.join(vault, "audit", "*.jsonl")):
        au += [json.loads(l) for l in open(f) if l.strip()]
    ex = sorted(glob.glob(os.path.join(vault, "experiences", "*.md")))
    ex_ids = [os.path.basename(p)[:-3] for p in ex]
    files = [p for p in glob.glob(os.path.join(vault, "**", "*"), recursive=True) if os.path.isfile(p)]
    reuse = {}
    for eid in ex_ids:
        n = 0
        for p in files:
            if p.endswith(eid + ".md"):
                continue
            try:
                if eid in open(p, errors="ignore").read():
                    n += 1
            except OSError:
                pass
        reuse[eid] = n
    # 使用台账（P3 的判据）：`experiences/usage.jsonl` 里「哪条经验被哪次任务用过」
    used_ids, use_events = set(), 0
    for uf in glob.glob(os.path.join(vault, "experiences", "usage.jsonl")):
        for line in open(uf):
            line = line.strip()
            if not line:
                continue
            try:
                u = json.loads(line)
            except ValueError:
                continue
            if u.get("task"):
                use_events += 1
                used_ids.add(u.get("id", ""))
    six = 0
    for p in ex:
        s = open(p).read()
        if all(re.search(r"^%s:" % k, s, re.M) for k in ("situation", "signals", "decision", "action", "counterexample")):
            six += 1
    return {
        "timeline_entries": len(tl),
        "timeline_with_harness": sum(1 for e in tl if e.get("harness")),
        "timeline_with_model": sum(1 for e in tl if e.get("model")),
        "timeline_with_session_ref": sum(1 for e in tl if any("session:" in r for r in e.get("refs", []))),
        "timeline_with_commit_ref": sum(1 for e in tl if any("commit:" in r for r in e.get("refs", []))),
        "timeline_status": dict(collections.Counter(e.get("status") for e in tl)),
        "audit_entries": len(au),
        "audit_with_harness": sum(1 for e in au if e.get("harness")),
        "audit_with_model": sum(1 for e in au if e.get("model")),
        "audit_actions": dict(collections.Counter(e.get("action") for e in au)),
        "experiences": len(ex),
        "experiences_with_sixgrid": six,
        "experience_mentions_elsewhere": reuse,
        "experience_usage_events": use_events,
        "experience_used_by_task": sorted(x for x in used_ids if x),
        "experience_with_approval": sum(
            1 for p in ex if re.search(r"^approved_by:", open(p).read(), re.M)),
        "grants": len(glob.glob(os.path.join(vault, "grants", "*"))),
        "approval_receipts": len(glob.glob(os.path.join(vault, "decisions", "*.json"))),
        "approvals_dir": os.path.isdir(os.path.join(vault, "approvals")),
        "members": len(glob.glob(os.path.join(vault, "members", "*"))),
        "roles": len(glob.glob(os.path.join(vault, "roles", "*"))),
    }


def kb_metrics(kb):
    notes = sorted(glob.glob(os.path.join(kb, "**", "*.md"), recursive=True))
    src = rev = 0
    for p in notes:
        s = open(p, errors="ignore").read()
        src += bool(re.search(r"^source:", s, re.M))
        rev += bool(re.search(r"^reviewed_at:", s, re.M))
    return {"notes": len(notes), "with_source": src, "with_reviewed_at": rev}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--repo", default=".")
    ap.add_argument("--vault", default="/tmp/loop-cli")
    ap.add_argument("--kb", default="")
    ap.add_argument("--since", default="2026-12-11 00:00")
    ap.add_argument("--token-file", default="")
    ap.add_argument("--slug", default="Jivan-sky/ai-native-company")
    ap.add_argument("--json", action="store_true")
    a = ap.parse_args()

    token = ""
    if a.token_file and os.path.exists(a.token_file):
        for line in open(a.token_file):
            if line.startswith("GITHUB_TOKEN="):
                token = line.split("=", 1)[1].strip().strip('"').strip("'")
    out = {
        "schema": "anc.org-audit/v1",
        "since": a.since,
        "git": git_metrics(a.repo, a.since),
        "vault": vault_metrics(a.vault),
    }
    if a.kb:
        out["knowledge"] = kb_metrics(a.kb)
    if token:
        try:
            out["github"] = issue_metrics(a.slug, token)
        except Exception as e:  # 网络/令牌问题不影响本地指标
            out["github"] = {"error": str(e)}

    if a.json:
        print(json.dumps(out, ensure_ascii=False, indent=2))
        return
    g, v = out["git"], out["vault"]
    print("智能组织体检 · 原始指标（只读）")
    print("  提交        %d 条（%s 起 %d 条）" % (g["commits_total"], a.since, g["commits_since"]))
    print("  署名分布    %s" % dict(g["coauthor_trailers"]))
    if "github" in out:
        gh = out["github"]
        print("  issue       %s" % (gh if "error" in gh else "总 %d / 开 %d / 关 %d" % (gh["issues_total"], gh["open"], gh["closed"])))
    print("  timeline    %d 条；harness %d、model %d；会话指针 %d、提交指针 %d" % (
        v["timeline_entries"], v["timeline_with_harness"], v["timeline_with_model"],
        v["timeline_with_session_ref"], v["timeline_with_commit_ref"]))
    print("  audit       %d 条；harness %d、model %d" % (v["audit_entries"], v["audit_with_harness"], v["audit_with_model"]))
    print("  经验        %d 条（六格 %d）；有 approved_by %d；被任务用过 %d 次 / %d 条 %s" % (
        v["experiences"], v["experiences_with_sixgrid"], v["experience_with_approval"],
        v["experience_usage_events"], len(v["experience_used_by_task"]), v["experience_used_by_task"]))
    print("  决策权      grants %d、成员的审批回执 %d、members %d、roles %d" % (
        v["grants"], v["approval_receipts"], v["members"], v["roles"]))
    if "knowledge" in out:
        k = out["knowledge"]
        print("  知识卡      %d 篇；source %d；reviewed_at %d" % (k["notes"], k["with_source"], k["with_reviewed_at"]))


if __name__ == "__main__":
    main()
