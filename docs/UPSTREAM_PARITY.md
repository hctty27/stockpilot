# StockPilot 上游功能差异审计

审计日期：2026-11-30（Asia/Shanghai）

## 1. 审计基线与结论

| 项目 | 基线 |
|---|---|
| StockPilot | main，19a73f34695f878517e653dc1494590cffce690c |
| 上游正式版 | ZhuLinsen/daily_stock_analysis v3.35.0，2026-11-16 |
| 上游最新主线 | 88b577ea1c8a94599ae5748b5b71c77ceb542bc0，2026-11-29 |
| v3.35.0 到上游 main | ahead 98 commits，behind 0 |

本审计同时检查上游 v3.35.0 发布说明、v3.35.0 到 main 的提交差异、当前 main 的 README/功能文档/核心源码，以及 StockPilot main 的 README、功能文档、API 路由和 Go 源码。

注意：98 commits 是提交数量，不是 98 项新功能，其中包含修复、重构、文档、CI 和体验优化。本报告只把能确认的用户能力纳入功能对照。代码目录或文件存在不等于生产环境已验证；外部供应商是否可用仍需在用户部署环境实测。

### 总结

**StockPilot 已经拥有自己的 A 股基础投研、报告、多角色分析、持仓流水和策略回测能力，但它不是上游的等价 Go 移植版，也尚未覆盖上游当前主线的完整核心能力。**

全市场量化选股已在 PR #23 合入 main，完成确定性 MVP，但尚未达到上游 LLM 重排、热点增强和一键深度分析的完整漏斗。当前最大的功能缺口转为：
1. 可路由、可配置、可评估的 Skill / Agent 系统，以及多轮辩论和自我审查；
2. 持久化决策信号、后验结果与策略权重反馈闭环；
3. ETF 双动量轮动；
4. 实时告警中心和组合风险暴露；
5. 多市场及更完整的数据源能力。

## 2. 状态定义

- **已实现**：StockPilot 已有可用的同类基础功能，且核心用户流程基本成立；不代表算法或数据口径与上游完全相同。
- **部分实现**：有相关实现，但市场范围、流程深度、数据质量、持久化、可配置性或算法语义明显窄于上游。
- **未实现**：当前 main 中没有可确认的端到端同类能力。
- **无需移植**：上游项目工程或生态实现细节，不属于 StockPilot 的产品目标；如有需要，使用 Go 原生方式实现等价能力即可。

## 3. 功能差异矩阵

| 功能领域 | 上游当前 main 的能力 | StockPilot 当前 main 的能力 | 状态 |
|---|---|---|---|
| A 股基础分析与报告 | 单股/批量分析、结构化报告、市场与事件上下文 | 自选股分析、AI 报告、报告历史、结构化报告展示 | 已实现（基础闭环） |
| 行情与 K 线 | 多市场、多 Provider、实时/历史行情、统一市场身份和质量元数据 | A 股为主；腾讯、东方财富、新浪、可选 Tushare；前复权/原始行情路径 | 部分实现 |
| 数据源路由与能力中心 | Provider 优先级、按能力检测、来源健康、质量/降级诊断和多市场路由 | 有 Provider fallback、缓存、source-health HTTP/JSON 调用计数；没有上游同等级的数据能力目录和完整 Provider 路由 | 部分实现 |
| 技术指标与量化因子 | 量化因子库、版本化 Factor Contract、因子快照和质量字段；多个消费端复用统一计算 | MA、MACD、RSI、ATR、BOLL、Donchian、HV/VCP、KDJ、ADX、OBV、VWAP、MFI、ROC、回撤、Sharpe 等自有 Go 因子 | 部分实现 |
| 财务与基本面 | 多 Provider 基本面聚合、估值/成长/盈利/机构/资金流等上下文，失败可降级 | 东方财富财务摘要和最近八个报告期的部分财务指标；部分资金流字段 | 部分实现 |
| 新闻、公告和事件情报 | 多搜索源、公告/事件、热点、社交情绪等可组合情报链路 | Tavily、Brave、博查、SerpAPI、MiniMax、SearXNG 可选新闻源；东方财富公告索引及有限正文摘录 | 部分实现 |
| 筹码分布 | Tushare CYQ、妙想等 Provider 及数据源优先级 | 可选 Tushare cyq_chips 原始筹码；不可用时回退东方财富换手率估算，并标记估算 | 部分实现 |
| A 股市场复盘 | 市场广度、情绪、市场结构、行业/风格轮动、结构化复盘计划 | A 股全市场快照、指数成分广度、行业 5/10 日轮动、概念/行业榜单、盘后复盘 | 部分实现 |
| 市场情绪历史快照 | 独立 MarketSentimentSnapshot、涨跌停池及历史序列 | 有当次市场脉冲/涨跌停相关快照；没有同等的独立持久化情绪快照和查询体系 | 部分实现 |
| 全市场量化选股 | Screening Engine、多策略 YAML、硬过滤、因子评分、候选排名、LLM 重排、Why Selected/Why Now、热点与候选漏斗 | 已新增确定性 MVP：东方财富完整分页快照、ST/停牌/低流动性过滤、限量前复权日线评分、因子解释和运行历史；当前仅沪深代码进入技术排名，尚无自定义 YAML 策略、LLM 重排及热点增强 | 部分实现 |
| 候选晋升与深度分析漏斗 | 选股历史、候选晋升自选、批量提交深度分析，并保留来源与理由 | 已支持选股历史、候选勾选及晋升自选；晋升后仍需用户从自选股页面手动触发 AI 分析，未实现一键批量深度分析与来源回链 | 部分实现 |
| ETF 双动量轮动 | 规则化双动量、多因子评分、反波动率配权、交易成本回测、年度比较、参数扫描和风险指标 | market_rotation.go 是行业/板块轮动，不是 ETF 轮动；没有 ETF 双动量组合引擎 | 未实现 |
| 基础多 Agent 分析 | 多阶段 Agent、工具注册表、阶段状态、并行调度、失败降级 | single / multi / multi_tools；五个分域角色 + 最多 4 个按市场状态路由的 Skill Agent；基础角色与 Skill 有独立并发/超时及失败诊断 | 部分实现 |
| Skill / 策略技能系统 | Skill 注册、路由、执行、调度、聚合、工具调用、策略问股和自定义 Skill | 已新增 Go Skill Registry、内置/自定义 YAML 加载、市场状态 Router、最多 4 个 Skill 并发执行、严格观点校验和确定性聚合；暂缺用户侧 Skill 管理、策略问股和 Skill 专属工具调用 | 部分实现 |
| 多策略辩论与自我审查 | Supporting/Opposing 观点分组、冲突检测、Mediator、自我审查、修订投影和多轮 deliberation | 已有有效 Skill 观点集合、支持/异议分组、共识/冲突等级；高强度冲突触发方向拦截；尚无 Mediator、自我审查、修订投影和多轮 deliberation | 部分实现 |
| 结构化决策信号 | DecisionSignal 持久化、动作/置信度/期限/市场阶段、状态生命周期、去重、失效和 reassess | 有四维规则评分和报告内策略方向快照；没有独立 DecisionSignal 生命周期、状态 API 和完整去重契约 | 部分实现 |
| 决策后验评估与权重反馈 | 独立 outcome 记录、按策略/期限统计、用户反馈、历史样本、达到门槛后的有界权重调整 | 有报告前向收益观察、五策略方向统计和 30 个有效样本门槛；数据依赖保留报告，没有独立不可变 outcome 存储，也没有自适应权重反馈 | 部分实现 |
| 历史报告表现验证 | AI 建议与后续行情验证，并有独立策略结果评估 | 已有第 1/3/5/10/20 个有效交易日收益观察和五日方向命中统计 | 已实现（基础观察，不等价） |
| 组合策略撮合回测 | 策略回测服务、量化指标、ETF 轮动回测、参数敏感性和年度分析 | 已有五种确定性策略的 A 股资金曲线撮合：下一有效开盘执行、T+1、费用/滑点、涨跌停锁板、持仓盯市、MDD、Sharpe、胜率、Profit Factor 等 | 部分实现（有自己的回测引擎，但策略范围与上游不同） |
| 持仓与交易流水 | 多账户/多市场持仓、导入、交易记录和组合服务 | 手动持仓、交易流水、移动加权成本、已实现盈亏和报价估值 | 部分实现 |
| 券商持仓导入 | Futu OpenD 组合/持仓接入及导入服务 | 没有券商账户连接和持仓同步 | 未实现 |
| 组合风险与暴露 | 持仓风险旗标、集中度、行业/市场/币种暴露、FX 质量、回撤和价格质量诊断 | 只有有限的自选持仓估值、浮盈亏和集中度参考；没有完整组合风险服务和暴露看板 | 部分实现 |
| 实时告警中心 | 可配置告警规则、指标条件、持仓/自选/市场范围、触发历史、通知结果和持久化冷却 | 有自选股价格涨跌阈值监控和盘后市场复盘；没有通用规则中心、触发历史及完整冷却体系 | 部分实现 |
| 跨资产/宏观上下文 | 可选跨资产 Provider、风险偏好、宏观与市场关联上下文 | 没有独立跨资产上下文服务 | 未实现 |
| 结构化 ResearchArtifact | Thesis、Evidence、Invalidation Conditions、Next Actions、数据质量与来源时间 | 有 AI 报告和有限结构化字段；没有独立、版本化的研究产物契约 | 未实现 |
| 通知渠道 | 企业微信、飞书、Telegram、Discord、Slack、钉钉、邮件及多种推送服务/自定义 Webhook | Telegram 推送 | 部分实现 |
| Bot / 会话入口 | 多平台 Bot、策略问股、历史会话、深度研究等命令 | 没有独立 Bot 命令体系；主要通过 Web 和 Telegram 报告推送 | 未实现（Bot 产品能力） |
| REST API | 版本化 FastAPI API、Schema、认证、健康状态、研究/选股/组合等端点 | 有内部 JSON HTTP API，覆盖自选、报告、分析、持仓、流水、回测、设置等 | 部分实现 |
| MCP | 可选只读 stdio MCP 服务，封闭工具面 | 没有 MCP Server | 未实现 |
| 智能导入 | 图片/Vision、CSV/Excel、剪贴板导入和置信度确认 | 没有图片、文件和剪贴板批量导入 | 未实现 |
| 多市场 | A 股、港股、美股、日股、韩股、台股、澳股及 ETF；按市场定义行情、日历和策略边界 | 当前核心逻辑为沪深京 A 股 | 未实现 |
| AI 模型协议 | 原生多协议 HTTP/SSE transport、渠道路由、模型 fallback，当前主线已移除 LiteLLM 依赖 | OpenAI Chat Completions 兼容接口 | 部分实现 |
| Agent 轨迹评估 | Golden samples、工具命中、阶段轨迹、股票范围诊断及离线评估入口 | 有单元测试和集成测试，没有同等的 Agent trajectory eval 数据集与评估运行器 | 未实现 |
| 桌面客户端 | Electron 桌面端、自动更新、启动诊断及恢复 UI | 仅 Web 工作台 | 未实现（非当前部署目标） |

## 3.1 本轮新增：A 股智能选股 MVP（2026-11-30）

- 已在 Go 单进程架构中增加完整市场快照分页、完整性/时间戳校验、硬过滤、横截面快照预评分、限量前复权日线评分和因子解释。
- 已增加 SQLite 选股运行历史、任务状态 API、历史详情 API，以及候选晋升自选股入口和 Web 选股页面。
- 默认最低成交额 5,000 万元，默认对 40 只候选执行二阶段日线评分，允许配置 5–60 只；日线阶段最多 4 路并发。
- 最终评分权重：技术 40%、动量 25%、流动性 20%、估值 10%、活跃度 5%；缺失因子不按 0 分处理，剩余权重重新归一化。
- 当前快照覆盖沪深京，但现有日线/证券身份契约只支持沪深代码，因此北交所证券会计入不支持数量并排除出最终排名。当前不包含自定义 YAML 策略、LLM 排名、热点事件增强和一键批量深度分析。
- PR #23 已于 2026-11-30 合入 main；不涉及自动交易或券商委托。

## 3.2 Skill / Agent Runtime v1（2026-11-30，当前 PR）

- 已增加 Go Skill Registry：内置 5 个 YAML Skill，支持 `AGENT_SKILL_DIR` 加载自定义 `.yaml/.yml`，严格字段校验、文件大小/数量限制和自定义 ID 覆盖。
- 已增加市场状态 Router，最多选择 4 个 Skill；默认 3 路并发、单 Skill 12 秒超时，环境变量可在受限范围内调整。
- 已增加 SkillAgent 结构化输出、信号/置信度校验、缺失证据隔离、诊断记录、支持/异议分组、共识与冲突合成。
- Skill Runtime 结果保存在报告的 AgentTrace 中并在 Web 详情展示；没有新增数据库表，也不改变现有确定性 `strategy_snapshot` 的权威地位。
- 高强度 Skill 多空冲突会触发多 Agent 方向 `uncertain` 保护。当前尚无 Mediator、自我审查、修订投影、多轮辩论和 Skill Outcome 权重反馈。

## 4. StockPilot 已经具备、应保留的能力

以下是 StockPilot 已有的实质性能力，不应为了追齐上游而推倒重做：

1. Go 单进程、SQLite 持久化、原生 Web UI；无需引入 Python、Node 或 Redis 作为生产运行时。
2. A 股自选股、搜索、行情快照、日线和财务/公告上下文。
3. 多新闻源 fallback、行情来源健康统计、外部 JSON 完整性校验。
4. Tushare 原始 CYQ 筹码计算及估算降级，价格基准不匹配时拒绝混用。
5. A 股市场广度、行业/概念榜单和 5/10 日行业轮动。
6. 五角色 AI 分析、受限只读 Function Calling、风险角色失败/方向分歧时的保守拦截。
7. 五种确定性策略规则：多头趋势、唐奇安趋势、布林收口突破、RSI/KDJ 均值回归、VCP 突破。
8. 五策略组合撮合回测，已覆盖费用、滑点、T+1、涨跌停锁板、仓位约束和资金曲线。
9. 手动持仓、交易流水和移动加权成本。
10. 历史报告的前向收益观察、策略方向分组统计。
11. Telegram 推送、盘后复盘和自选股价格监控。
12. 单进程数据源健康统计和 Docker 部署。

### 两个容易混淆的边界

- StockPilot 的 market_rotation.go 是行业/板块轮动，不是上游 ETF 双动量轮动。
- StockPilot 同时有两类回测：backtest.go 是历史 AI 报告的前向收益观察；backtest_engine.go 是五种自有规则的组合撮合模拟。两者均不能被宣传为与上游完整策略体系等价。

## 5. v3.35.0 之后上游 main 的新增核心差异

v3.35.0 到 2026-11-29 main 的 98 次提交中，确认与投研核心直接相关的变化包括：

| 上游变化 | 当前上游能力 | StockPilot 差异 |
|---|---|---|
| 选股候选晋升漏斗（#2577） | 选股候选可晋升自选并提交批量分析 | 已有候选勾选晋升自选；仍需用户手动触发分析，未实现批量深度分析和来源回链 |
| 多空证据辩论（#2562） | 飞书结构化卡片与条件触发多空证据辩论 | 只有五角色基础综合和风险拦截 |
| 跨资产上下文（#2542） | 可选 cross-asset-v1 风险偏好上下文 | 未实现 |
| A 股收盘情绪快照（#2538） | 独立市场情绪快照 | 只有市场脉冲类上下文 |
| 结构化市场复盘（#2440） | 分化诊断、权重贡献、风格轮动、催化消化和次日计划 | 只有基础指数/行业复盘 |
| 量化因子与五套经典策略（#2664） | 因子库、五套内置策略和策略选择器 | 五种确定性规则 + 五个 YAML Skill 专家；Skill Router 按量化市场状态选择，但策略执行和上游仍不完全等价 |
| ETF 轮动增强（#2668） | 多因子评分、反波动率配权、个券诊断与回测风险指标 | 未实现 ETF 轮动 |
| 回测量化看板（#2666） | Sharpe、回撤、胜率等量化分析 | 有自有回测指标，缺少上游同一分析模型与页面能力 |
| 选股量化交互（#2667） | 因子筛选、指标拆解和排序交互 | 未实现 |
| Futu 市场扩展（#2654） | Futu OpenD 支持美股和 A 股市场 | 未实现券商 Provider |
| 澳股支持（#2652） | 澳股市场路由、复盘和分享图 | 未实现多市场 |
| 原生 LLM 传输（#2682/#2683/#2689） | 四协议 HTTP/SSE transport，移除 LiteLLM 并补充原生 Provider | 仅 OpenAI Chat Completions 兼容 |
| 只读 MCP（#2583） | stdio MCP 封闭只读工具面 | 未实现 MCP |
| Agent 稳定性（#2680） | 单/多 Agent 容错和多语言一致性增强 | 有本地超时、降级和角色状态，但缺少完整上游编排契约 |
| 桌面诊断恢复（#2684） | 桌面启动诊断、恢复 UI 和 macOS 安装器 | 无桌面客户端 |

上游当前 main 的市场支持边界应以 docs/market-support.md 为准；不是每个市场都具备 A 股相同的财务、板块、资金流、市场宽度和组合能力。支持某个市场不等于该市场所有数据能力完整。

## 6. 建议补齐顺序

### P0：形成完整投研闭环

1. **Skill / Agent 编排**：在已合入的 Registry、Router、并行 SkillAgent 和确定性 Aggregator 上，补齐 Baseline Evidence Chain、Mediator、自我审查、修订投影和多轮 deliberation；保留当前只读工具边界，不开放任意命令或自动交易。
2. **DecisionSignal 决策信号**：将报告中的动作、置信度、期限、市场阶段、证据、失效条件和状态生命周期独立持久化；提供查询、去重、失效和复核接口。
3. **Outcome 反馈闭环**：将信号样本与结果独立保存，记录数据截止时间和结果口径；增加用户反馈、样本门槛和有界策略权重反馈。不得直接用重叠报告样本冒充独立交易。
4. **智能选股增强**：在已完成的 A 股全市场筛选 MVP 上补充 LLM 重排、热点/事件增强、Why Selected/Why Now、批量深度分析和来源回链；不复制上游 Python 服务结构。
5. **ETF 双动量**：独立实现 ETF Universe、复权价格、动量/波动因子、反波动率权重、再平衡、交易成本、年度收益、参数扫描和数据质量告警。

### P1：提高实用性和可信度

6. **数据能力中心**：Provider 注册、市场/字段能力、优先级、熔断、数据新鲜度、缺失字段、来源与降级原因；将现有 source-health 计数升级为业务数据质量视图。
7. **实时告警中心**：持久化规则、指标条件、持仓/自选范围、触发记录、通知结果、冷却和重复抑制。
8. **组合风险与导入**：集中度、行业/市场/币种暴露、缺价/过期价、回撤与止损风险；Futu 账户同步作为可选 Provider，不应成为基础持仓功能的前置依赖。
9. **ResearchArtifact**：将报告观点转成结构化 Thesis、Evidence、Invalidation Conditions、Next Actions 和 Data Quality。
10. **市场情绪与跨资产**：先完成 A 股情绪快照历史化，再按需增加宏观/跨资产风险偏好。
11. **多渠道通知**：在 Telegram 现有实现上抽象统一通知接口，再按实际需求增加飞书、企业微信、邮件等。

### P2：按用户需求扩展

12. 图片/CSV/Excel/剪贴板智能导入。
13. 多市场支持，优先评估港股和美股，再考虑日/韩/台/澳市场。
14. 版本化 REST API、只读 MCP。
15. 桌面客户端。若继续以服务器 Docker + Web 为主要交付方式，桌面端不是核心阻塞项。

## 7. 无需直接移植的上游实现

以下内容不建议照搬其技术栈或项目形态：

- FastAPI、SQLAlchemy、Pydantic、Python Worker 等上游实现细节：StockPilot 保持 Go；需要等价能力时用 Go 实现，不移植 Python 运行时。
- 上游 Electron 桌面端：当前目标是轻量 Web 工作台，桌面端可留作 P2 可选项。
- 上游 Astro 文档站、GitHub Actions 每日分析工作流、上游自己的 CI 和发布脚本：属于上游产品/维护体系，不是 StockPilot 投研核心。
- 上游 Agent 开发用的 Claude/Codex/GitHub 协作 Skills：不属于终端用户的投研能力。
- 上游特定 Provider 的全部实现：只接入有实际需求、权限可得、质量可验证的数据源；不要为了数量引入不稳定依赖。

## 8. 验收原则

- 不以同名文件、页面或指标数量判定功能一致。
- 每个算法必须记录数据源、证券身份、交易日期、复权口径、字段、公式、初始化窗口和缺失数据行为。
- 所有历史回测必须明确是否使用未来数据、是否含费用/滑点、执行时点、交易单位、涨跌停和未平仓估值规则。
- 策略权重和参数必须在训练/验证样本确定，最终测试集只用于一次性样本外评估；避免反复调参造成过拟合。
- 外部 Provider 必须在真实部署环境联调；单元测试通过不代表供应商接口生产可用。
- 对缺失数据必须显示 unknown/unavailable，不得把缺失当成 0、通过或中性。
- 对自动交易保持关闭；决策信号和回测结果不直接产生券商委托。

## 9. 可复核来源

### StockPilot

- 仓库：https://github.com/hctty27/stockpilot
- 当前 main：https://github.com/hctty27/stockpilot/commit/ca7219b4426cba9fceb9763be62e56f805727ec7
- README：https://github.com/hctty27/stockpilot/blob/main/README.md
- 当前审计文件：https://github.com/hctty27/stockpilot/blob/main/docs/UPSTREAM_PARITY.md

### 上游

- 仓库：https://github.com/ZhuLinsen/daily_stock_analysis
- v3.35.0：https://github.com/ZhuLinsen/daily_stock_analysis/releases/tag/v3.35.0
- v3.35.0 到 main 的提交差异：https://github.com/ZhuLinsen/daily_stock_analysis/compare/v3.35.0...main
- 当前 main：https://github.com/ZhuLinsen/daily_stock_analysis/commit/88b577ea1c8a94599ae5748b5b71c77ceb542bc0
- 选股引擎：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/screening-engine.md
- ETF 轮动：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/etf-rotation.md
- 决策信号：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/decision-signals.md
- 多策略契约：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/multi-strategy-contract.md
- 因子契约：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/factor-contract.md
- 市场支持边界：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/market-support.md
- 组合风险看板：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/portfolio-risk-exposure-dashboard.md
- 告警中心：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/alerts.md
- 通知能力：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/docs/notifications.md

