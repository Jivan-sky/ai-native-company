# 开放议题验收复核 · 2026-12-03

本表按抓取时 GitHub 上的 41 条开放议题逐条阅读正文及已有讨论，并与 `b3c65d9` 的实现复核。表中的历史实测指原作者记录，首轮优先级是本次审查建议。试点选哪项业务、哪两台机器仍由负责人决定。最新状态请查 [GitHub Issues](https://github.com/Jivan-sky/ai-native-company/issues)。

若先验证两台机器分别用 Claude Code 和 Codex 接同一件工作，最短依赖是 **#30 接宿主 → #52/#70 取正确上下文 → #58 认领和交付**。跨域操作再叠加 #32/#76，成员自有机先验 #56 的事件与原文边界。飞书卡片、业务知识库选档和成本结算均有独立的业务前提。

复核后将同机双宿主和技能废止的证据回写 [#30](https://github.com/Jivan-sky/ai-native-company/issues/30#issuecomment-7383036606)、[#58](https://github.com/Jivan-sky/ai-native-company/issues/58#issuecomment-7383037264)、[#27](https://github.com/Jivan-sky/ai-native-company/issues/27#issuecomment-7383037918)。

## 关闭判断

**#46 已按调研交付口径关闭。** 正文将“明确做不到和所缺前提”列为可交付结论。首评给出 Coze 和 PI 的具体前提，末评保留 Coze 独立、暂缓豆包工作，并把已实测的 WorkBuddy 指向 #54。[结帖记录](https://github.com/Jivan-sky/ai-native-company/issues/46#issuecomment-7383034576)保留了三者的区别。[正文](https://github.com/Jivan-sky/ai-native-company/issues/46) · [首轮实测与前置条件](https://github.com/Jivan-sky/ai-native-company/issues/46#issuecomment-6045043415) · [最后更正](https://github.com/Jivan-sky/ai-native-company/issues/46#issuecomment-6082336492)

**#54 和 #29 建议继续开放。** #54 的探索题已有答案，末评另明确要求完成真实接线。#29 早期全天样本与独立工具一致，末次复核修正了逐行相加的算法；新算法精确对上的范围是一段会话。两条各缺一项具体交付证据。[#54 末评](https://github.com/Jivan-sky/ai-native-company/issues/54#issuecomment-6082338212) · [#29 末评](https://github.com/Jivan-sky/ai-native-company/issues/29#issuecomment-6038851068)

## 试点主路径与组织权限

首轮先验双宿主接同一个任务，身份、可见范围、接单和验收须说得清。下表的跨域和客户授权项只在试点使用相应权力时成为前置条件。

| 议题 | 已有结论及其证据范围 | 验收余项或触发条件 |
|---|---|---|
| [#30 双宿主接线](https://github.com/Jivan-sky/ai-native-company/issues/30) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/30#issuecomment-6081199778) | 已定接入与观测可替换。历史实测里 CC/Codex 通过 MCP 交互，Hermes、OpenClaw、DSH 的接入和真回话证据各不相同。 | 先做 CC、Codex 两台机器同一任务的交接与结果对账；原票要求的五种宿主飞书来回、扩展分发与 usage 来源仍分别登记。#46 管平台调研。 |
| [#58 任务由 Agent 拉取](https://github.com/Jivan-sky/ai-native-company/issues/58) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/58#issuecomment-6172626261) | CLI、MCP、看板已在 Windows 沙箱验证过个人待办与热层未接入的区别。讨论保留 owner 点头、飞书只送指针两项。 | 先在第二台机器由真实 Agent 拉取、认领并提交；谁能派、谁能验给出可核身份。采用飞书时再验 #65。 |
| [#52 上下文读出口](https://github.com/Jivan-sky/ai-native-company/issues/52) | 单次读取、拒绝及指路、审计和相对路径有协议证据。真实宿主已接过 MCP，但这不能证明其回答用了正确域的数据。 | 结合 #70 明确 grant 对读出口的影响；双宿主各用真实上下文答业务问题，核对无身份和跨域读的拒绝、审计与回复。 |
| [#70 上下文和检索的跨域口径](https://github.com/Jivan-sky/ai-native-company/issues/70) | 可检索范围与默认装配范围由不同路径计算。正文列出只装本域、按可见范围装入两种方案，尚无拍板评论。 | 让域负责人确认主动装配与按需检索能读哪些字段；同一份双域样本跑 context、search 和 bench，检查跨域数据指针。 |
| [#32 业务域与统一权限](https://github.com/Jivan-sky/ai-native-company/issues/32) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/32#issuecomment-6097772801) | 自定义域、跨域行使默认拒、授权及审计已有沙箱验证。讨论涉及动作、所有者、不同企业的隔离维度。 | 正式跨域前用客户自己的两个域验一次授权、撤回、拒绝和 git 差异；分开说明“可发现”“能读”“可执行”。关联 #52、#70、#76。 |
| [#76 首笔根授权](https://github.com/Jivan-sky/ai-native-company/issues/76) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/76#issuecomment-7058445916) | 机制已有受托签发和版本撤回。谁代表客户、授权覆盖什么仍要客户明示。 | 取得委任后核对重复或并发签发只生效一次、撤根只断其子链、旧副本和重签处理；沙箱身份证明不等同于客户授权。 |
| [#56 私人会话原文](https://github.com/Jivan-sky/ai-native-company/issues/56) | 事件和指针的边界已定。个人原文是否在限时授权下接入，以及撤回后旧副本的处置，正文列作待决。 | 员工机器试点先核实接收物只有事件和指针；只在选择接收原文后，由本人确定授权目标、期限和副本处置，验证撤回。 |
| [#45 离线与重连](https://github.com/Jivan-sky/ai-native-company/issues/45) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/45#issuecomment-6045069262) | 固定信封和薄客户端已有讨论；MCP 无状态是否能满足定向重连，讨论明确列为待验证。 | 试点里若承诺无人值守恢复，就让 worker 断联 30 分钟、重连、对账，并核实撤销设备后的拒绝和客户端可读范围。 |
| [#6 出站白名单](https://github.com/Jivan-sky/ai-native-company/issues/6) | 正文只列宿主 API、git、业务系统等候选，缺少接入所需的具体目的地、默认策略及拒绝记录。 | 使用真实客户网络前，由客户圈定首个用例的地址/用途；验证允许访问和拒绝可见。新系统按实际需要加入。 |

## 已定机制与交付证据

这些议题有规格、实现或历史实测，可以缩小余项。单个样本通过只支持其覆盖的入口与运行环境。

| 议题 | 已有结论及其证据范围 | 验收余项或触发条件 |
|---|---|---|
| [#72 技能草稿到真实宿主](https://github.com/Jivan-sky/ai-native-company/issues/72) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/72#issuecomment-7058445126) | 草稿检查、角色技能目录与缺失提示已实现。发布、岗位声明、宿主发现和实际使用是四件事。 | 要验第二次复用时，核对同一批准摘要、真实岗位新会话、中文/英文正例与近邻反例；换版、废止或半途更新后不能继续选旧版。与 #26、#55 同验。 |
| [#26 知识改进的回路](https://github.com/Jivan-sky/ai-native-company/issues/26) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/26#issuecomment-6996760111) | 结账触发、候选、人工批准、写正式技能及回滚已有实现。CLI 与 MCP/看板触发蒸馏的行为有差异。 | 从一件已验业务留下方法，再由另一岗位的下一件业务引用具体版本，留结果；复查重试和撤回，沿用 #72 的宿主发现证据。评级由责任人确认。 |
| [#82 治理十五条总账](https://github.com/Jivan-sky/ai-native-company/issues/82) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/82#issuecomment-7058424949) | 后续评论已按 7 成立、4 部分、2 改写、2 未做盘点；这是当次评审口径。各子项有自己的交付范围。 | 逐项回填对象、入口、可复跑命令、反例和结果，引用 #72/#76 独立验收。客户指标 API 与看板取数是否一致单独核对。 |
| [#29 按宿主原生记录取用量](https://github.com/Jivan-sky/ai-native-company/issues/29) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/29#issuecomment-6038851068) | 已选原生记录。讨论有 Claude 当日对拍和末次按 message.id 合并主/子 Agent 的会话精确对账；早期逐行相加口径后来修正。 | 用修正后的聚合重新对一整天、一个 bot 的各模型输入/输出/缓存，保存独立来源及覆盖率。金额归 #12。 |
| [#39 会话判断与适配器](https://github.com/Jivan-sky/ai-native-company/issues/39) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/39#issuecomment-6044593506) | 规则可从数据加载并返回依据；仓库已有 Codex、DSH、CodeBuddy、OpenClaw 读取器。手录 timeline 只证明有记录出口。 | 在试点两宿主各取正常和已知故障的脱敏样本，重复计算对原件，确认正常样本不虚构根因、不可读明确报缺。模型给建议须单独标识和复核。 |
| [#40 判据谁维护](https://github.com/Jivan-sky/ai-native-company/issues/40) | 判据文件带 `version` / `author` / `signed_by`；`anc trail rules` 看版本，两版可比（`+` 新增 / `-` 删除 / `~` 改动，删改退出码 1）；`trail --json` 输出 `rules_version`/`rules_author`，结论能回指所用版本。回滚 = 换回上一版文件。 | 首次现场改判据时，给一条规则设业务责任人并实做一次改版+回滚，按版本回放既有样本。长期无命中的统计尚未实现。 |
| [#31 自带凭据与计量边界](https://github.com/Jivan-sky/ai-native-company/issues/31) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/31#issuecomment-6036133822) | 讨论已确定由谁付费和谁持机两轴划分；本机持有原始记录时可核用量，员工自有机只收回执。 | 各跑一例组织供给和自带凭据，日报把实测/估算/不可得与数据出处区分；金额归 #12，原文归 #56。 |
| [#34 管理者对话发布组织变更](https://github.com/Jivan-sky/ai-native-company/issues/34) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/34#issuecomment-6098056353) | 已确定由域 owner 审、源头由人、管理者侧写组织事实，自动审批另归 #62。 | 在已授权的试点里，由非技术负责人通过对话提出、批准一笔组织调整，验证生效记录和撤回后下一次行使；与 #76 根授权区分。 |
| [#35 入离职和 Agent 生命周期](https://github.com/Jivan-sky/ai-native-company/issues/35) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/35#issuecomment-6057629901) | 已选状态迁移与保留历史。有讨论区分常规离职、紧急撤权和 bot 限时留岗。 | 选一位试点成员演练停服务、失效凭据和白名单、归档及历史检索；留岗时限由负责人给出，并与 #76 验同一授权链。 |
| [#3 技能分层与权限](https://github.com/Jivan-sky/ai-native-company/issues/3) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/3#issuecomment-6996761896) | 原问题包括客户库、共享层和用户层的覆盖及发布权。后评补了授权/例外/更正/废止，仍未逐项回答原问题。 | 定义组织批准技能和用户自有技能的优先级及生效点；用一个技能说明发布内容、授予工具能力分别由谁批准。复用 #72 的跨宿主撤版样本。 |

## 有设备、客户或上游前置条件

按实际交付渠道选择。试点若采用该平台或处理对应客户数据，就核对该行的真实前置条件。

| 议题 | 已有结论及其证据范围 | 验收余项或触发条件 |
|---|---|---|
| [#23 macOS 无人值守装机](https://github.com/Jivan-sky/ai-native-company/issues/23) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/23#issuecomment-6732155913) | 已有原生 CLI 和诊断实测。末评明确 launchd、钥匙串、网关和重启后回话仍待覆盖。 | 若承诺交付 Mac 托管主机，用干净机器记录安装时间、钥匙串/服务配置、授权的重启与一次真回话。前台 MCP 试验另计。 |
| [#4 Windows 服务身份隔离](https://github.com/Jivan-sky/ai-native-company/issues/4) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/4#issuecomment-6044949760) | 讨论把范围缩到服务侧业务 bot；成员自有机按机器边界处理。 | 交付 Windows 托管时建两个服务账户，验证独立 HOME、持久化目录、凭据和实际访问隔离，记录与 Linux/macOS 的等价保证。 |
| [#42 Windows 任务自启及误诊](https://github.com/Jivan-sky/ai-native-company/issues/42) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/42#issuecomment-6197058873) | 历史证据区分电池限制、任务被禁用与凭据桥；最近补的是只读诊断。 | 在获准维护的 Windows 设备上确认是否启用任务、是否改电池/开机策略；在选定条件下验插拔电、登录/重启和诊断文案。 |
| [#48 中文名的端到端覆盖](https://github.com/Jivan-sky/ai-native-company/issues/48) | 中文名基本转码和已知大小写碰撞有测试，缺真实中文名 bot 回话及系统载体路径。 | 使用独立可用的飞书 app，在 Linux/Windows 查中文路径在服务定义、重启后仍正确；存量键冲突单独保留兼容判断。 |
| [#49 飞书多机的应用归属](https://github.com/Jivan-sky/ai-native-company/issues/49) | 两台机器用同一 app_id 均报 ready，但事件只到其中一台已有现场记录。 | 飞书多机上线前在独立应用、单活接收等方案中选定归属；用实际消息验证路由和交接，无重复或无声漏单。关联 #58/#65。 |
| [#65 飞书审批卡片](https://github.com/Jivan-sky/ai-native-company/issues/65) | ANC 已有卡片相关处理，正式网关发卡、透传 action 与覆写原消息的闭环需真回调。 | 上游接口可用时验证同一 message_id 的终态、重复点击不重复操作，并核对 timeline 决策与 audit 调用两份记录。 |
| [#18 open_id 存放边界](https://github.com/Jivan-sky/ai-native-company/issues/18) | 组织文件现在可含平台标识，渲染依赖它。正文给出修改 §2.3、实时解析或本机映射三案。 | 与 #69 先决定标识归属、同步和指纹；若选外置，验组织库无标识且 allow_from 精确，映射变动触发渲染。 |
| [#69 owner 标识回填](https://github.com/Jivan-sky/ai-native-company/issues/69) | 正文要求默认预演、标记 owner 兜底及保留真人填过的值；验收需要可访问真实飞书应用。 | 先解决 #18 存放位置，再用获准应用验 dry-run、显式应用、无渲染漂移，错误凭据/断网时原文件完整。 |
| [#21 daemon 凭据落点](https://github.com/Jivan-sky/ai-native-company/issues/21) | 正文关注上游默认捕获凭据的行为。参数或模板中有占位符不足以说明最终服务文件和 bot 均正常。 | 所交付的服务载体分别验实际安装后的文件无明文、凭据桥正常且能回话，仅记录结果；macOS 与 #23 合验。 |
| [#22 网关未知配置键](https://github.com/Jivan-sky/ai-native-company/issues/22) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/22#issuecomment-6037578223) | 正文要求错误键能被测试检出，讨论补充已知键放错 TOML 层也会被忽略。已有部分固定键断言。 | 升级或交付该网关前，按锁定版本核对渲染字段和所属段；用误拼、错层两个反例验出失败，保存所用 schema/样例版本。 |
| [#20 网关命令行选项](https://github.com/Jivan-sky/ai-native-company/issues/20) | 版本 1.3.4 的部分双横线/单横线选项有实跑差异。原验收覆盖整个 RUNBOOK 和 host 配置。 | 对实际交付平台、锁定版本的安装/诊断命令逐条记录结果；有状态操作仅在测试部署做，输出回填命令来源。 |
| [#46 服务侧平台接线调研](https://github.com/Jivan-sky/ai-native-company/issues/46) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/46#issuecomment-6082336492) | 正文明确“最小回路”或“写明缺少什么前提”都算交付。WorkBuddy 已测，Coze 缺 token 或可测对象及网络，PI 缺产品识别与可用二进制；豆包工作已明确暂缓。 | 已按调研范围收口。真实 WorkBuddy 接线由 #54 跟踪；Coze、PI 获得前提时再实测。 |
| [#54 WorkBuddy 第二条接线](https://github.com/Jivan-sky/ai-native-company/issues/54) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/54#issuecomment-6082338212) | 已选第二条 harness 腿，网关端点实回，runs 曾接单后失败。末评明确实际接线尚未完成。 | 有对应凭据和业务需求时，从 ANC 交一件工作到目标宿主并收回成功产物和痕迹。可引用 #46 已完成的调研。 |
| [#67 企业知识库如何选档](https://github.com/Jivan-sky/ai-native-company/issues/67) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/67#issuecomment-6148312133) | 28 篇自用笔记已试问，出现命中原文但答错；跨域未测，token 未得。客户场景阈值尚无现场依据。 | 若首条业务需要检索，先取获准客户语料，验回源、答不出时的诚实、跨域拒绝留痕、用量和耗时；重档再测重装成本。 |
| [#36 业务数据同步与项目周期](https://github.com/Jivan-sky/ai-native-company/issues/36) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/36#issuecomment-6036991433) | 已有项目与立项书副本的登记/投影。讨论区分客方真源、同步副本与可能影响权力的挂域字段。 | 选定实际来源后让对方确认谁触发、谁维护、修订冲突和人工确认点；用源修订、权限和同项目回链逐笔对账。 |

## 根据真实需求再排期

目前的决定、真实业务样本或现场约束尚不足以把这些议题列入首个跨机试点的必交范围。

| 议题 | 已有结论及其证据范围 | 验收余项或触发条件 |
|---|---|---|
| [#9 多 Agent 编排](https://github.com/Jivan-sky/ai-native-company/issues/9) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/9#issuecomment-6245330327) | 已有明确决定沿用宿主编排能力，ANC 处理组织关系和派收。末评要求真实业务触发第一种模式。 | 出现串行、扇出、汇总或评审的具体需求时，点名一种模式和调用入口，真跑留痕后再关。 |
| [#11 模型选择与控制面板](https://github.com/Jivan-sky/ai-native-company/issues/11) | 静态绑定、运行时覆盖和按任务路由分属不同要求；已有模型表与绑定查询。 | 若现场必须分配模型，先让两个 bot 用不同 provider 成功完成工作；若仍要求运行时改动，明确权限并验审计，面板后置。 |
| [#12 统一用量与成本](https://github.com/Jivan-sky/ai-native-company/issues/12) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/12#issuecomment-6745809085) | 用量事件、可选价格表和一份 DSH 样本对账已有记录。历史评论仍列真实价格、Codex 模型归属、历史调价和展示。 | 先沿 #29 对准用量；真有结算需求时，再按实际模型、价格生效日期与来源对账；订阅/不可知金额保留独立语义。 |
| [#27 沉淀资产淘汰](https://github.com/Jivan-sky/ai-native-company/issues/27) | 原票要求一个季度实际数据；有废止和回滚机制，缺长期引用证据及谁能判过期。 | 积累足够观察期后，由业务负责人核引用、冲突、保留和归档规则；验证停用后新任务取不到、历史仍可查。 |
| [#55 沉淀能力件的范围](https://github.com/Jivan-sky/ai-native-company/issues/55) | 三种能力件已经入库，原票要求负责人对范围、六条候选门槛及是否留钩子表态。正式技能发布的出现未回答这些问题。 | 选中具体能力件后补评测提示与可复现基线，按原议题的噪音区间解读；资产真实使用的证据归 #26/#72。 |
| [#57 多个常驻 Agent 的发布权](https://github.com/Jivan-sky/ai-native-company/issues/57) | 正文明确等真实业务或客户反馈，不先固化角色数量、分工和配置。 | 出现多个发布者争用同一分工的案例，再由 owner 决定发布主体、复核与撤回；沿用已有审计与授权。 |
| [#62 自动审批与权力下放](https://github.com/Jivan-sky/ai-native-company/issues/62) · [末评](https://github.com/Jivan-sky/ai-native-company/issues/62#issuecomment-6098515377) | 讨论已确定当前由域 owner 人工拍板。看板能人工审批只覆盖审批入口。 | 灰度显示人工审批确有瓶颈时，先找 owner 确认适用范围与撤回方式，验证人批/自动批的授权形状一致、来源可区分。 |

## 代码对照

- #52/#70 可对照上下文默认装配与按需检索的可见范围。[上下文装配](../../runtime/internal/ctxpack/pack.go) · [组织可见性](../../runtime/internal/org/access.go)
- #26/#72 可对照各入口的结账、发布和岗位装配。隔离样本中，`retire` 后 `skill list` 已不列该技能，已声明该技能的岗位仍能从 `context pack` 拿到文件指针。[CLI 结账](../../runtime/task.go) · [MCP 结账](../../runtime/envelope.go) · [看板结账](../../runtime/internal/board/tasks.go) · [部署与废止](../../runtime/internal/exp/exp.go) · [技能效果统计](../../runtime/internal/effect/effect.go)
- #82 可对照指标计算和看板消费。隔离 HTTP 实测中，同一 case 的两个 `done` 事件被计为两条；只有事件条数不能说明验收了多少独立事项。[计算口径](../../runtime/internal/metrics/metrics.go) · [看板取数](../../runtime/boardui/src/core/api.ts)
