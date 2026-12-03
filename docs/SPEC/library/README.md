# 专题细则与历史证据

当前产品边界、后端组织架构、流程和接口从 [SPEC 总览](../README.md) 进入。查某个取舍由谁拍板、后来是否修正，先看[决策账本](DECISIONS.md)。下列专题保留作出决定时的业务问题、设计过程和证据。涉及“已接”“缺口”的结论只对应原文所测的版本、环境和入口。

## 已拍板的规则与设计依据

| 主题 | 使用范围 |
|---|---|
| [决策账本](DECISIONS.md) | 按序号追加决定。#20 约定业务判断归属，#22、#23 确立 Agent 接口优先，#24、#25 确立本阶段顺序和规格维护位置。 |
| [判据 15 与任务卡](CRITERIA-15-AND-TASKCARD.md) | #20–23 的理由，含待批事项所需的依据与缺失信息。工程验收按当前接口。 |
| [上下文与权限治理](GOVERNANCE-FLYWHEEL.md) | 授权、例外、经验确认及废止的设计。文中的候选模型、排期和完成状态须与决策、实现分别核对。 |
| [身份、组织与能力](IDENTITY.md) | 解释外部身份、组织成员和能力判定的职责。文末“第一步”记录当时的方案。 |
| [C1/C2 授权模拟](C1C2-AUTHORITY-SIM.md) | 说明受托签发、权威生效点的取舍和模拟默认值。真实客户授权须由该组织给出。 |
| [上下文装配治理](CONTEXT-GOVERNANCE.md) | 记录组织上下文的来源、可见性与装配成本问题，含当次测量和建议。 |
| [任务路由的设计依据](ROUTING-FROM-NEWAPI.md) | 解释岗位资格、路由候选、交接留痕和自动重试的取舍。具体入口见[后端接口](../interfaces.md)。 |
| [语言与交付边界](LANG-POLICY.md) | Go 控制面、构建期 TypeScript 和可选伴生件的成本分析，保留当时的待决选项。 |

## 人工观测与指标

| 主题 | 使用范围 |
|---|---|
| [指标合同](METRICS.md) | 记录看板各指标的公式、来源、刷新语义和已知偏差；业务自定义指标的实例定义在客户 vault 的 `metrics.md`。 |
| [前端接口采样](FRONTEND-CONTRACT.md) | 2026-11-15 的 HTTP 返回样本分析。复核当前结构用[契约快照](../../../runtime/contracts/)与[校验程序](../../../runtime/dev/contract-check.mjs)。 |
| [产品问题与读者](PRODUCT-SPINE.md) | 当时看板为哪些人、哪些决策服务。当前后端优先级以账本 #22–24 为准。 |
| [界面技术选型 ADR](ADR-UI-LAYER.md) | 保留手写界面和框架方案的权衡及修正。技术选型见账本 #13，本阶段顺序见 #24。 |

## 运行设计、验证入口与样本

- [运行层设计与实测](../../../runtime/DESIGN.md)含历次架构取舍及 §7 各平台验证的版本与范围。[运行手册](../../../runtime/README.md)说明命令及配置。
- [接口 JSON 快照](../../../runtime/contracts/)与[开发验证说明](../../../runtime/dev/README.md)随实现维护。[测试样本](../../../runtime/testdata/)和[开发环境配置](../../../runtime/dev/compose.yaml)标明验证输入与运行环境。
- [上游实现资料](../../README.md)提供来源及同步约定。

## 按原版本查验的历史材料

以下材料保留其当时的上下文，可用于追问“这个假设从哪里来、当时怎样验证”。本阶段的范围从 [SPEC 总览](../README.md) 读取。

| 类别 | 材料 |
|---|---|
| 权限、治理和接口审计 | [判定点盘点](../../../runtime/docs/AUTHZ-ENTRY-INVENTORY.md)、[治理对象盘点](../../../runtime/docs/GOVERNANCE-P0-INVENTORY.md)、[治理检查点](../../../runtime/docs/GOVERNANCE-CHECKPOINT.md)、[不变量审计 · 20464cc](../../../runtime/docs/INVARIANT-AUDIT-20464cc.md)、[Agent 与计算机操作面的自审](../../../runtime/docs/AUDIT-AND-AGENT-SURFACE.md) |
| 设计研究与执行材料 | [Hermes 学习机制研究](../../../runtime/docs/HERMES-LOOP-LESSONS.md)、[治理长程任务提示词](../../../runtime/docs/prompts/GOVERNANCE-LONG-RUN.md) |
| 需求与阶段排期 | [历史需求收件箱](../../../runtime/docs/REQUEST-INBOX.md)、[看板 v3 计划](../../../runtime/docs/PLAN-v3.md)、[审计后 v4 计划](../../../runtime/docs/PLAN-v4.md) |
| 看板走查与反馈 | [三档账号模拟走查](../../../runtime/docs/ROLE-WALKTHROUGH.md)、[2026-11-14 界面走查](../../../runtime/docs/UI-AUDIT-2026-11-14.md)、[界面反馈清单](../../../runtime/docs/UI-ISSUES-LIST.md)、[五方评审](../../../runtime/docs/UI-PANEL-REVIEW.md) |
| 看板方案与视觉草案 | [v2 简报](../../../runtime/docs/UI-BRIEF.md)、[v3 口述草案](../../../runtime/docs/UI-SPEC-v3.md)、[四项界面需求](../../../runtime/docs/UI-FOUR-THINGS.md)、[改版诊断](../../../runtime/docs/UI-REDESIGN-BRIEF.md)、[视觉方向](../../../runtime/docs/VISUAL-DIRECTION.md)、[台账交互设计](../../../runtime/docs/INTERACTION-DESIGN.md) |
