# StockPilot 上游功能一致性审计

审计基线：StockPilot `main`（合并 P0.1–P0.10 后）与 `ZhuLinsen/daily_stock_analysis` 当前公开主线（本轮检索到 v3.34.0 release）。

## 结论

StockPilot **不是上游的等价 Go 移植版**。它是以 A 股、单进程、轻量 Web 工作台为目标的独立 Go 实现，已经覆盖若干上游核心投研环节，但数据源、算法、市场覆盖、Agent 编排和客户端能力仍有明显差异。CI 通过只证明仓库测试和构建通过，不证明外部行情接口在用户生产网络中可用，也不证明算法输出与上游完全一致。

## 功能对照

| 领域 | StockPilot 当前实现 | 上游公开能力 | 一致性判断 |
|---|---|---|---|
| 日线行情 | 腾讯前复权、东方财富前复权、可选 Tushare；A 股为主 | AkShare、Baostock、YFinance、Tushare、Pytdx、Longbridge、Futu、TickFlow 等多市场数据源 | 部分覆盖，数据源链不同 |
| 实时行情 | 东方财富主源，腾讯/新浪备用；不拼接不同来源报价字段 | 多市场实时行情及多 Provider 路由 | 部分覆盖 |
| 技术指标 | Go 计算 MA、MACD、RSI、ATR、均线乖离、成交量倍数；P1.3 新增 BOLL、Donchian、ATR/HV/VCP、KDJ、Wilder ADX、OBV/VWAP/MFI、ROC、60日回撤和 Sharpe 的独立快照 | 技术 Agent 工具调用、量价分析、形态和多因子工具 | 核心日线因子已覆盖一组上游 QuantFactorResult；仍需与上游固定样本逐项黄金值对照，不能声称完整投研体系一致 |
| 财务与公告 | 东方财富财务摘要、有限公告索引及正文摘录 | 多 Provider 基本面、公告和研究上下文 | 部分覆盖 |
| 新闻 | Tavily、Brave、博查、SerpAPI、MiniMax、SearXNG 可选链路 | 多新闻源、社交情绪及情报聚合 | 部分覆盖 |
| 筹码分布 | 原先为日线换手率模型估算；本分支新增可选 Tushare `cyq_chips` 原始数据，失败回退估算 | Tushare CYQ、妙想等 Provider，带数据源优先级和熔断 | 本分支合并后更接近，但仍缺妙想等 Provider |
| 市场复盘 | 指数成分广度、沪深京 A 股全市场快照；东方财富失败时可选 Tushare stock_basic + daily 收盘数据回退；行业 5/10 日轮动、概念/行业涨跌榜 | 多市场复盘、TickFlow/SW1 行业结构和市场情绪 | A 股部分覆盖，Tushare 回退不是实时数据，数据源及维度仍不完全一致 |
| 规则评分 | 技术/财务/资金/市场四维规则分，固定权重及输入完整度门槛 | DecisionSignal、策略配置、历史表现与评估 | 不同算法，不等价 |
| 买卖参考 | MA/ATR/历史区间生成假设性回踩场景 | 技术 Agent 与多策略决策框架 | 不等价，StockPilot 不是上游策略引擎 |
| AI 分析 | 单次 OpenAI 兼容请求，结构化报告与降级 | 多 Agent、工具调用、策略问股、多轮协商和自我审查 | 明显缺口 |
| 回测/评估 | 报告后第 1/3/5/10/20 个有效日收益观察；不是策略回测 | 回测、策略评估、决策信号结果追踪 | 不等价 |
| 持仓与交易 | 手动持仓、交易流水、移动加权成本 | 持仓、导入及更广的组合功能 | 部分覆盖 |
| 客户端/通知 | 轻量 Web、Telegram | Web/桌面、Bot、API、企业微信/飞书/Discord/Slack/邮件等 | 明显缺口 |
| 市场范围 | 当前重点为沪深京 A 股 | A 股、港股、美股、日股、韩股、台股及 ETF | 明显缺口 |

## 本轮已修复的算法差异

- 当配置 `TUSHARE_TOKEN` 时，优先请求 Tushare `cyq_chips`，并以同日 Tushare `daily.close` 校验价格基准。
- 原始筹码指标按上游 Tushare 计算口径：价格升序、percent 归一化、价格小于等于收盘价的占比作为获利比例、percent 加权平均成本、15/85 与 5/95 百分位计算 70%/90% 成本区间及集中度。
- 不允许将 Tushare 未复权收盘价与 StockPilot 报告日线的复权价格基准混用；同日价格不匹配即拒绝原始 CYQ。
- Tushare 未配置、无权限、数据尚未更新或请求失败时，回退原有东方财富换手率模型，并在报告和 UI 明确标记为估算，不伪装成上游 CYQ。
- 原始数据接口最大 6000 行，解析器对字段缺失、重复字段、股票代码、交易日期、价格、占比和行数做校验。

## P1.4 第一阶段

本次新增五种参考上游 YAML 交易策略的确定性 Go 规则，以及可审计的方向观点合成、冲突隔离和日线风险拦截。并非上游自然语言 Skill 执行器；新增基于保留报告的策略效果统计（每股每信号日每版本去重，按策略/窗口分桶，30 个有效方向样本门槛）。尚未实现自定义 YAML、Agent 路由、全市场选股、持仓相关动作、独立不可变 outcome 存储、完整撮合回测和权重反馈。所有阈值未回测校准。

## 仍需单独验收的事项

1. 使用用户自己的 Tushare Token 在部署环境实测 `cyq_chips` 权限、更新时点和限流；代码测试不能代替真实账号联调。
2. 市场广度有 Tushare `daily + stock_basic` 收盘数据回退，但它不是实时行情，不提供逐股票盘中时间戳；仍未接入 TickFlow 实时全市场 Universe。
3. 涨跌停估算对 IPO 无涨跌幅限制、风险警示板规则变更等特殊情况仍需进一步校准。
4. 技术指标需要选定统一的行情样本、复权口径和初始化窗口，与上游/第三方库逐项做数值黄金样本对照。
5. 行业归属依赖供应商行业标签，尚未建立可追溯的成分股历史映射。
6. AI 单次分析与上游多 Agent 策略问股不是同一能力；如要追齐，需要单独设计工具权限、预算、超时、会话状态和评估集。
7. 当前历史收益观察不是撮合回测，不包含手续费、滑点、涨跌停成交约束和组合资金曲线。

## 开发原则

- 不为了“功能数量相同”而直接复制上游 Python 架构；保留 StockPilot 的 Go 单进程和轻量部署目标。
- 对每个声称“与上游一致”的算法，必须明确来源、字段、价格口径、日期、公式和缺失数据行为，并提供固定样本测试。
- 外部数据源只在权限、日期、代码和价格口径校验通过后参与报告；否则明确降级，不把估算伪装成原始数据。
- 未完成真实环境联调前，不宣称生产数据源已验收。

## 参考

- 上游项目：https://github.com/ZhuLinsen/daily_stock_analysis
- 上游 v3.34.0 发布记录：https://github.com/ZhuLinsen/daily_stock_analysis/releases/tag/v3.34.0
- 上游妙想筹码 Provider：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/data_provider/miaoxiang_fetcher.py
- 上游 Tushare CYQ 算法：https://github.com/ZhuLinsen/daily_stock_analysis/blob/main/data_provider/tushare_fetcher.py
- Tushare 每日筹码分布功能说明：https://tushare.pro/document/1?doc_id=291
- Tushare 特色数据权限与积分说明：https://tushare.pro/document/1?doc_id=290（筹码分布属于特色数据，需核对账户实际权限）

## P1.5 第一阶段

可选单模型多角色编排：五个并行分域分析及原有综合报告，角色结构化输出、失败降级、方向分歧与风险限制，持久化简要 trace。不是上游的工具调用 Agent、多轮协商、skill 路由、跨模型 Provider 或独立可信共识；尚需实际 AI 服务联调和质量评估。

### P1.5 第二阶段

新增可配置三种模式、严格限定当前报告角色快照的 Chat Completions 只读函数调用、低敏工具轨迹及方向决策审计。并非上游完整多 Provider 工具注册表、实时行情查询、跨股票工具、MCP、Agent 自定义技能或多轮辩论；尚需真实兼容渠道联调。
