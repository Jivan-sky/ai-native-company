# 本轮关单与证据（2026-12-11）

> 13 条 open issue 在这一轮关掉，每条写清：**结论 / 改了什么 / 怎么验**。
> 关单评论在 GitHub 上，这里是同一份账的仓库侧副本 —— 换台机器也查得到。

## 代码闭环（11 条）

| # | 结论 | 改了什么 | 证据 | 怎么验 |
|---|---|---|---|---|
| #3 | skill 三层：L0 仓库 / L1 vault / 无个人层 | `skill/`、`<vault>/skills/`；去掉 `50-skills/` | `b511ca0` | `anc skill audit <vault>`（越界 exit 1） |
| #18 | open_id 放本机层，真相源不存标识 | `local/open_ids.tsv` + `.gitignore`；`InputsHash` v9 含映射指纹 | `1225827` `2108739` | 新建 vault：`grep -c open_id: members/*/persona.md` 全 0；`render` 后 `allow_from` 仍是 `ou_*` |
| #26 | 飞轮四环接得上 | `TestFlywheelEndToEnd` 一条链跑完 落下来→蒸馏→固化→回流→效果 | `2f086aa` | `go test -run TestFlywheelEndToEnd .` |
| #27 | 沉淀淘汰：陈旧可机检，删除仍要人 | `effect` 的 `days_since_deploy` / `stale`（30 天 + 零采纳） | `d337d9b` | `anc effect <vault>`（陈旧标 `← 待退役`） |
| #35 | 离职三步：停人、撤权、留档 | `anc org offboard`；停用后 `Identity()` 解不出 | `d142b8f` | `anc org offboard <vault> alice`（dry-run 先看计划） |
| #40 | 判据可署名/版本/diff | `version`/`author`/`signed_by`；`anc trail rules <a> <b>` | `75ae8fd` | 删改判据 → exit 1 |
| #49 | 一应用一腿 | DESIGN §2.1 三层防御 + 三条纪律 | `d9e4efc` | 两成员同 `app_id` → `org check` 红 |
| #69 | owner open_id 回填 | `anc org backfill-openid`（dry-run / 备份 / 只动占位符） | `c6abb74` | 无 secret → 明确"取不到"且不落盘 |
| #70 | 跨域两把尺子：上下文收紧、检索放开 | `ctxpack` 的 `gaps` 明写边界 | `9a3ef48` | `context pack --who alice` 看 `gaps[0]` |
| #72 | 技能格式契约 | `skillguard.Contract` + `skill audit` 两段报 | `56a3645` | `name` 与目录名不一致 → 告警 |
| #21 | 上游明文捕获：选 (a) | 永远带 `--no-capture-secrets` | `gateway.go:80` + 守护测试 | `go test ./internal/gateway/` |

## 结论已在 issue 内写明（2 条）

| # | 结论 | 依据 |
|---|---|---|
| #57 | 驻留 agent 发布权：**不写死、不预留**，等真实业务 | issue 第五节「现在明确不做」；代码里没有半成品 |
| #62 | 自动审批：**不做**，三条前提未齐 | issue 自己写的结论 + `envelope/gate.go` 顶部「授权的产生这一半：现在没有」 |

## 机制已落、仍等一句话（1 条，未关）

| # | 已落 | 只差 |
|---|---|---|
| #6 | `access.outbound` 声明 + `doctor` 逐条拨 TCP | 被拦表现（报错/静默）、审计是否记失败尝试 |

## 复跑全绿的口径

```bash
cd runtime
bash dev/dev.sh all          # gofmt / vet / test / 交叉编译 / 烟测 / 脱敏 / authz
go test -run TestFlywheelEndToEnd .
```

**没验过的部分**：真飞书 app（#69 的真值回填）、真宿主技能发现（#72）、
真业务跑一圈（#26）—— 都在各自 issue 的评论里写明，不在上面这张表里充数。
