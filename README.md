# StockPilot · 个人 AI 投研工作台

轻量 Go 单进程投研工具，功能参考 [daily_stock_analysis](https://github.com/ZhuLinsen/daily_stock_analysis)（MIT，© 2026 ZhuLinsen）。本仓库为原项目的 Fork，Go 实现独立编写，保留上游许可证与 Git 历史。

## Docker 部署（Linux）

```sh
mkdir -p /home/project/stockpilot
cd /home/project/stockpilot
curl -fL https://raw.githubusercontent.com/hctty27/stockpilot/main/compose.release.yaml -o compose.yaml
[ -f .env ] || curl -fL https://raw.githubusercontent.com/hctty27/stockpilot/main/.env.example -o .env
mkdir -p data backups
sudo chown 10001:10001 data
sudo chmod 700 data backups
chmod 600 .env
openssl rand -hex 32
# 编辑 .env：ADMIN_PASSWORD 至少 12 位；将生成的密钥填入 CONFIG_ENCRYPTION_KEY。
vim .env
docker compose config --quiet
docker compose pull
docker compose up -d
curl -fsS http://127.0.0.1:8081/healthz
```

默认使用宿主机目录绑定挂载（bind mount），容器以 UID 10001 非 root 运行。首次启动前必须创建 data 并赋予正确权限。上述命令针对常规 Linux rootful Docker；若以 root 执行可去掉 sudo，rootless/userns-remap 环境需根据 UID 映射调整。

```text
stockpilot/
├── compose.yaml
├── .env
├── compose.override.yaml  # 可选：本地网络等自定义配置
├── data/
│   └── stockpilot.db      # SQLite，启动后创建
└── backups/               # 预留备份目录，非自动备份
```

访问使用 HTTPS 反向代理（宿主机 127.0.0.1:8081）；反代若在 Docker 内须配置可达的网络。默认 Secure Cookie，仅本机 HTTP 或 SSH 隧道测试时可设置 SESSION_COOKIE_SECURE=false，公网保持 HTTPS。使用管理员密码登录，在系统设置配置 AI Base URL、API Key、模型、Tavily、Telegram 和定时任务。CPA 若只监听宿主机 127.0.0.1，需先配置容器可达的安全地址。首次拉取 GHCR 若权限不足，请检查包可见性。

## 数据与升级

数据默认位于 ./data/stockpilot.db；.env 中加密密钥须单独安全备份。停止服务后备份整个 data 目录和 .env，保护备份权限；backups 不会自动写入。更新镜像使用：

```sh
docker compose pull
docker compose up -d
```

**旧命名卷用户注意：** 原版本使用 stockpilot-data 命名卷，直接更换 Compose 会启动一个新的空数据库。先停止旧服务，通过 docker inspect stockpilot 确认 /app/data 对应的旧卷，备份并复制完整内容至新 data 目录，确保 UID 10001 可读写，再切换 Compose。不要删除原卷，直到新部署数据验证无误。新部署无需迁移。若仍希望使用命名卷，可通过本地 override 替换挂载并声明该卷。

## 核心功能

- 沪深 A 股自选股、腾讯财经与东方财富历史日线容灾、MA/MACD/RSI、K 线及成交量。
- 行情快照、估值、资金流、市场指数与行业涨幅前列纳入 AI 输入和报告详情，部分接口失败不阻断日线分析。
- 最近八个已披露报告期主要财务指标（累计营收、归母净利润、同比、ROE、EPS、毛利率、每股经营现金流及净资产）与最近十条公司公告索引，独立于 Tavily；缺失数据不填零，公告仅部分正文摘录。
- 沪深 A 股智能搜索（名称、代码、拼音）：新版东方财富代码表主源与旧 suggest 兼容备用；失败仍可手动录入。内存 TTL 缓存：搜索 5 分钟、完整市场快照 30 秒、完整公司数据 10 分钟；保留原采集时间，过期数据不冒充新数据，部分失败不缓存，无 Redis。
- 规则决策仪表盘：Go 计算技术/财务/资金/市场四维信号（40/30/20/10），正向100、中性50、负向0，按可用规则取均值；仅四维均可评分且输入完整度≥80%时生成综合分。历史20日日线高低区间作为潜在支撑压力参考、MA5/10与MA10/20趋势、ATR14简单均值及波动提示。规则分非上涨概率，完整度非可信度，未经回测校准；AI 解读而不生成评分，Web 与 Telegram 展示。
- 个股及三大指数行情快照新增腾讯财经备用（分源标记、保留行情时间；不把不同来源字段拼成单一报价），财务/资金流/行业仍依赖东方财富。
- 持仓管理：自选股手动记录股数及成本、SQLite 持久化、使用最近未复权快照计算参考市值/浮盈亏，缺报价不计为零；仅主动勾选才向 AI 传递持仓快照，AI 文本可能经 Telegram 推送。持仓历史报告不会因修改或清除当前持仓而删除；不含成交记录、费用、已实现盈亏或账户同步。
- 市场监控：默认关闭的独立盘后复盘（交易日15:10后，默认15:30），三大指数当日收盘时点校验、行业前后五名快照及可选 AI 解读；自选股交易时段每5分钟监控日涨跌幅（默认5%，可设1–20%），仅使用10分钟内有时间戳的当日报价。同股同方向每日仅一次；SQLite 历史与 Telegram 推送，先持久化再发送，不重放未知结果。复盘失败可手动重试，不含全市场涨跌家数或涨跌停统计。
- 历史分析验证：新报告记录实际完成时间，观察下一有效日线开盘至第1/3/5/10/20根非零成交量日线收盘的前复权收益（不含当日日线、费用及成交模拟）；最近保留100条报告，按规则版本及分组统计平均收益和正收益占比。AI 可选明确五日方向假设，独立统计到期命中率，不确定及旧报告排除。自动验证默认关闭，开启后交易日18:30执行，可手动运行，SQLite保存最近一次验证。行情限最近120根日线，超出覆盖或缺失标记，不保证历史数据完整；样本可重叠、非策略回测或投资收益。
- 交易流水：手动登记买卖、实际总费用、日期及股数；经确认将手动持仓作为期初，之后以移动加权平均成本（人民币分记账）自动派生持仓，禁止超卖、重复流水编号、逆序录入；可撤销最后一笔，暂不支持退出账本或删除有账本的自选股。已实现盈亏仅覆盖登记流水，不含期初前成交；不自动处理分红送转、税务申报或券商同步。持仓集中度仅在所有记录持仓有报价时计算，报价可能来自不同时间；不代表全部资产仓位。不发送流水给AI，派生持仓按授权发送。
- 新闻容灾：Tavily 主源、Brave News Search 备用（可单独使用），近一周搜索、最多五条有效去重结果；设置页保存/清除独立密钥，沿用运行配置加密，失败降级并标注检索来源与可用日期。Brave 需自备 API Key，可能收费。
- AI 多轮问股：已完成报告详情内追问，仅使用该报告历史行情、财务、公告、新闻及规则指标；最近三轮历史+新问题，浏览器内存保存，切换报告或刷新清空；不自动附带持仓、流水或原AI报告，不刷新行情。复用 AI 渠道，25秒超时、最多2个并发问股请求，文本显示。
- 公告正文：最近三条公告尽力获取第一页、每条最多1200字符的正文摘录，验证编号及披露日期；未获取时保留索引，非PDF全文解析。大盘复盘补充三个指数各自的供应商成分涨跌平家数，不相加、不冒充全市场数据。系统设置显示本次进程内固定来源的 HTTP/JSON 调用次数、失败/限流及延迟，重启清零，不记录密钥/URL，不代表业务数据有效性；429 不再立即重试。
- 发布质量保障：交易日同日定时补跑（忙碌/短暂停机错过指定分钟时，恢复后最多入队一次，不补历史日期）；严格前复权日线来源，选择最新采集的持仓快照，AI 调用前重新读取持仓授权；外部 JSON 完整性及4MiB大小校验，带密钥请求拒绝重定向；CI 新增 Chromium 浏览器路由、记账及持仓联动冒烟测试，浏览器依赖仅用于 CI。
- OpenAI Chat Completions 兼容 AI 分析，结构化报告及普通文本降级；可选 Tavily 新闻、Telegram 推送。
- 串行分析任务、失败重试、最多保留 100 条报告、摘要轮询及正文按需加载。
- 北京时间定时分析：内置 2026 年交易所休市日历；其他年份提示未覆盖，可设置 MARKET_CLOSED_DATES，错过设定分钟不补跑。
- SQLite 持久化、旧 state.json 首次事务迁移、条件 UPSERT、独立登录页与七天会话、可选 AES-256-GCM 配置加密。
- 原生 JS/SVG 响应式 WebUI、深浅色主题；静态资源内嵌 Go 二进制，无 Python/Node 运行时。

日线为历史行情；分析时额外采集东方财富个股行情快照、动态 PE/PB、市值、换手率、量比、三大指数、行业涨幅前列及最近五条日资金流。快照可能延迟，采集时间不是交易所时间，资金流为供应商估算，估值不代表完整财报。增强数据独立超时及降级，缺失值不填零，旧报告兼容；第三方非官方接口可能失效或限流。AI 报告仅供研究。实际外部接口联调和分析峰值内存仍需在部署环境验证。不支持多实例共享数据库、自动交易或完整交易策略回测。

## 开发与发布

Go 1.26+（镜像构建使用 Go 1.27）。本地开发可用 go test -race ./...、go vet ./...，或初始化 data 与 .env 后 docker compose up -d --build。Verify 工作流验证 PR；Publish GHCR 仅允许 main 发布 linux/amd64 镜像 latest 和 sha-<commit> 标签，保留 Actions 手动 Run workflow，也可明确更新 `.github/release-request.txt` 并用以 `release: ` 开头的提交信息提交到 main 来触发。普通代码提交及 PR 合并不触发发布；每次发布仍需通过 Verify 和镜像冒烟测试。

## 安全及数据迁移

CONFIG_ENCRYPTION_KEY 建议使用 openssl rand -hex 32 生成，启用后自动迁移已有明文配置。丢失或更改密钥将无法读取密文；无密钥时兼容明文存储并警告。旧 JSON、历史备份及文件系统残留可能含明文，不是全库加密。旧 JSON 迁移后不再更新；回退旧版本无法获得迁移后的新数据。会话令牌仅存 HMAC 摘要，登录失败限流为进程级，建议公网入口配置额外保护。新闻和 Telegram 测试会真实调用外部服务，可能产生费用或发送消息。行情 GET 临时故障有限重试，AI 和通知 POST 不自动重放。

### 行情容灾

日线默认腾讯前复权 → 东方财富前复权 → 已配置的 Tushare 前复权（历史验证优先东方财富）。可选在 `.env` 设置 `TUSHARE_TOKEN`，重建容器生效；需有 `daily` 和 `adj_factor` 权限。Tushare 使用 HTTPS、同日复权因子计算，因子不完整则拒绝，不降级为未复权日线。日线源连续三次连接或服务端故障触发60秒熔断，限流直接触发；按源记录有效日线成功率。新浪财经仅用于个股/指数行情快照备用，不提供前复权日线，不混合快照字段。公开接口可能限流或变更；日线过旧可能是停牌，不自动判为最新。

### 新闻搜索源

支持 Tavily、Brave、博查 Web Search、SerpAPI Google 新闻、MiniMax Token Plan 搜索、SearXNG。设置页面保存或清除密钥、调整完整六项优先级、单独测试已保存的源。配置从环境变量初始化，保存后使用 SQLite 中的运行配置（配置 `CONFIG_ENCRYPTION_KEY` 后加密存储）。MiniMax 需支持搜索的 Token Plan 密钥，部署变量 `MINIMAX_SEARCH_REGION=cn` 或 `global`；普通模型密钥未必可用。SearXNG 仅使用部署变量 `SEARXNG_URL` 指定的可信实例（启用 JSON 输出），不发现公共实例。使用 HTTPS 或可信内部网络，不跟随重定向。各源最多 6 秒、整条链路最多 30 秒；首个有效结果集返回，不同时调用所有付费源。可解析的绝对日期超过 14 日或在未来的条目过滤，未知及相对日期保留并标记时效不确定；检索日期可能为页面更新时间。各源均可能受配额及网络限制。
