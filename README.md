# StockPilot · 个人 AI 投研工作台

轻量 Go MVP，功能参考 [daily_stock_analysis](https://github.com/ZhuLinsen/daily_stock_analysis)（MIT，© 2026 ZhuLinsen）。本仓库为原项目的 Fork，Go 实现独立编写，保留上游许可证和 Git 历史。面向个人单用户部署。

## 部署

```sh
cp .env.example .env
chmod 600 .env
# 编辑 .env，修改管理员密码，填写 AI 参数
vim .env
docker compose up -d --build
```

访问 `http://127.0.0.1:8081`（服务器上绑定环回）。使用 SSH 隧道 `ssh -L 8081:127.0.0.1:8081 root@服务器IP` 或 HTTPS 反向代理。网页登录使用 `ADMIN_PASSWORD`；不得通过公网明文 HTTP 使用。CPA 若仅监听 127.0.0.1，需先配置容器可达的安全地址。健康检查 `/healthz`。数据存储于 Docker 命名卷，勿使用 `down -v`，定期备份 `state.json`。

## 当前实现

沪深股票代码及名称手工录入；腾讯财经非官方日线接口、均线、RSI14、MACD；收盘折线图；可选 Tavily 新闻搜索；OpenAI 兼容 Chat Completions；异步串行分析、最多保留 100 份报告、失败状态；可选 Telegram 通知；北京时间工作日定时执行（默认关闭，不含节假日历，错过时刻不补跑）。单用户 Cookie 会话认证；内嵌响应式暗色前端，无 Node/Python 运行时。使用原子 JSON 文件存储，不是 SQLite；避免额外依赖，适合少量自选股；不适合多实例共享数据。当前 API 参数通过环境变量设置，未提供 Web 配置页或亮色主题。行情是历史日线非实时，第三方接口可能限流或改变；尚未在美国服务器进行端到端外部接口验证。没有自动交易、全市场选股或回测。模型报告仅供研究。

## 本地开发

Go 1.23+，`go test ./...`；设置环境变量后 `go run .`。生产部署须使用 HTTPS。公开发布前审查第三方行情和资讯的服务条款。

## 开发状态

初始 MVP，尚未发布 GHCR 镜像。后续计划：SQLite、模块化 Go 后端、独立设置与任务页面、多数据源容灾、交易日历、正式构建和发布流程。

## P0 可靠性改进

行情先尝试腾讯财经，失败后尝试东方财富，分别设定超时，报告显示实际来源；日线校验日期、OHLC、成交量并去重。批量任务先持久化排队，再串行执行；失败可在报告详情手动重试，重试创建新报告保留原始失败记录。重启会把未完成任务标记为失败，不自动补跑。报告先保存再推送。备用行情尚待美国服务器实际连通性验证；仍使用 JSON 存储，SQLite 待迁移。

## AI 渠道设置

可在网页底部 AI 设置区域保存 Base URL、模型 ID 和密钥，支持 CPA 等兼容 Chat Completions 的服务。首次使用默认读取环境变量，保存后以本地持久化配置优先。密钥不会通过查询接口返回；留空保留已有密钥。测试已保存渠道会发起一次真实模型调用，可能产生费用。配置仅适用于可信管理员；密钥明文保存于权限受限的 state.json，请保护数据卷和备份。禁止在明文公网 HTTP 上使用，避免将 API 地址指向不可信服务。当前仅支持一个渠道，不支持多模型容灾；SQLite 仍待迁移。

## 工程结构

Go 后端按模型、存储、行情与指标、外部 HTTP、分析与推送、任务调度、API、AI 配置拆分为同一 package 的独立文件，保持单进程及无第三方依赖。Docker 构建工具链使用 Go 1.27 系列；go.mod 保留 Go 1.23 语言兼容基线。本地可用 `go test -race ./...`、`go vet ./...` 验证。SQLite 迁移仍待完成。

## CI 与发布

Verify 工作流验证重构分支和 PR：Go vet、race 测试、Docker 构建和 HTTP 冒烟测试。它不发布镜像。Publish GHCR 仅允许 main 分支手动执行，先测试再发布 linux/amd64 镜像的 `latest` 与 `sha-<commit>` 标签；没有自动发布。Fork 可能需要在 Actions 页面启用工作流，手动发布工作流需进入默认分支后才可运行。正式镜像发布后使用 `docker compose -f compose.release.yaml pull` 和 `docker compose -f compose.release.yaml up -d`。首次拉取若提示权限不足，请检查 GHCR 包的可见性。

## SQLite 数据迁移（开发版）

默认使用 `data/stockpilot.db`，纯 Go 驱动 modernc.org/sqlite v1.61.0，Go 1.26+。首次启动时若存在旧 `state.json`，事务导入自选股、报告、调度与 AI 配置；旧文件不修改，迁移标记避免重复导入。数据库默认 0600；AI 密钥仍未加密，请保护数据卷和旧文件。支持 `DATABASE_PATH` 与 `STATE_PATH`（旧 JSON 路径）。旧文件仅是迁移前快照，回退旧版本会缺少迁移后的数据，不能当作持续同步备份。停止服务再备份数据库及旧 JSON；不支持多实例同时写入。报告内容保留 JSON payload，关系表保存股票及报告索引、配置；当前是有界全量事务写入，非完整增量数据库重构。CI 尚待验证。

## 投研界面（开发版）

工作台、自选股、历史报告、分析任务、系统设置采用独立 hash 导航；报告/任务支持搜索及状态过滤，深浅色主题存储在浏览器。报告详情使用原生 SVG 日线 K 线、MA5/10/20、成交量和悬浮 OHLC 信息，支持最近 30、60 或全部日线。行情为历史分析快照，不代表实时价格。样式与脚本拆分并内嵌 Go，无 CDN、无 Node 运行时。当前仍是原生 JS 实现，暂未引入 Vue/shadcn 或 Lightweight Charts；CI 增加 JS 语法与静态资源冒烟检查，浏览器视觉及交互仍需验证。

## 登录与会话

访问首页未登录时进入独立登录页；使用 ADMIN_PASSWORD 登录，默认 7 天会话，SQLite 仅存 HMAC 后的令牌摘要。重启不丢失有效会话，修改密码后旧会话失效；退出登录立即撤销当前令牌。默认 Secure、HttpOnly、SameSite=Strict；HTTPS 反代保持默认 SESSION_COOKIE_SECURE=true。仅本机 HTTP/SSH 隧道测试可显式设置 SESSION_COOKIE_SECURE=false，公网必须使用 HTTPS。最多保留 16 个有效会话；进程级每分钟最多 8 次失败登录，重启会重置限流，公网建议额外配置反代限流或 Cloudflare Access。所有写接口要求 X-StockPilot 请求头，拒绝 cross-site 请求。不再接受 Basic Auth。尚待最新 CI 和浏览器联调。

## 定时、新闻与 Telegram 设置

系统设置支持工作日北京时间调度、Tavily Key、Telegram Bot Token 和 Chat ID；首次读取环境变量，保存后 SQLite 配置优先，无需重启。空白密钥保留原值，勾选清除可移除。测试新闻会调用真实 Tavily 接口，可能产生费用；测试 Telegram 会向已保存 Chat ID 发送真实消息。仅管理员可操作，查询接口不返回密钥，数据库仍为未加密存储。调度仅排除周末，不含交易所节假日，错过设定分钟不补跑。

## 资源优化

状态接口仅返回最多 100 条轻量报告摘要；完整正文、K 线和新闻由 `/api/reports/{id}` 按需加载。历史及任务列表客户端每页 15 条，非数据库分页。运行中 3 秒、空闲 30 秒轮询，页面隐藏时暂停；恢复可见时立即刷新。SQLite 使用条件 UPSERT 和删除缺失记录，避免重写未变化的行；仍在内存保留有界报告集合并在保存时遍历序列化，新增报告可能更新既有排序字段。保留旧存储结构兼容性。实际资源节省需实测。

## AI 结构化报告

新分析要求模型按 JSON 输出核心结论、技术趋势、利好、利空、风险、观察条件、数据局限，Go 校验结构、字段及长度；兼容 JSON 代码围栏。通过校验后按模块显示，并生成 Telegram 文本摘要。普通文本或无效结构降级保留原文并标注警告，不额外调用模型；模型明确拒绝、过滤或截断时任务标记失败。历史纯文本报告仍可查看。为兼容自定义 OpenAI 接口，本版不强制使用 response_format；结构校验并不保证内容真实，新闻及行情仍需独立核验。
