# 仓库模块化架构

仓库由三个可独立验证的部分组成：

- 严格 TypeScript + Preact 的浏览器应用，由 Vite 构建为静态站点。
- Go 命令 `cmd/mltd-portal build-data`，读取上游翻译仓库并生成 `public/data/**`。
- Go 命令 `cmd/mltd-portal relay`，为自托管站点提供可选、受限的同源写入中继。

生产数据生成和中继不依赖 Python 或 Node 服务。Node.js 用于 Vite 构建、图片发布辅助工具和跨实现契约测试。

## 运行时分层

```text
共享领域事实
  shared/facts.json
  shared/song-variants.json
  shared/image-compositions.json
       ↓
严格 TypeScript 纯逻辑与数据层
  src/lib/terms.ts
  src/lib/taxonomy.ts
  src/lib/data.ts
  src/lib/library.ts
  src/lib/songs.ts
  src/lib/pagination.ts
  src/lib/read-stats.ts
       ↓
浏览器适配与界面
  src/main.tsx              Preact 挂载与启动失败回退
  src/Shell.tsx             应用外壳
  src/app.ts                路由、状态、视图编排与事件绑定
  src/lib/*-ui.ts           DOM、图片、写入等浏览器适配
       ↓
  index.html + Vite         `_site/` 静态生产产物
```

`src/lib/search-worker.ts` 是模块 Worker，源码通过 `import.meta.url` 创建并由 Vite 按模块 Worker 打包。生产入口和 Worker 都来自 `src/`，不再维护可单独加载的浏览器脚本副本。

`vite.config.ts` 使用相对 `base`，以便部署在子路径；`publicDir: public` 使生成数据和人工维护的静态资源一起进入构建；生产目录固定为 `_site`，并输出构建清单和带内容哈希的资产。

## 数据生成

```text
上游 Assets / Client 本地检出
       ↓
cmd/mltd-portal
       ↓
internal/builddata
  cli.go / generator.go       参数、管线、产物编排
  shared.go                   `shared/` 内嵌事实
  metadata.go / library.go    曲目、偶像、专题与搜索数据
  images.go                   图片、拼接和投稿索引
  validation.go               计数、路径、哈希与引用校验
       ↓
public/data/**                确定性 JSON 分片
       ↓
Vite                          `_site/` 生产静态站点
```

本地位置统一使用命令行参数或环境配置；生成器只读上游检出，不写上游。正常模式先写暂存目录，全部成功后再原子替换目标目录；`--check` 只比较现有产物与预期，不写入，并在漂移时以状态码 2 退出。`--hydrate-originals` 是显式写入媒体的恢复模式，不能与 `--check` 同用。

生产 CLI 逐文件渲染并立即写入暂存目录；检查模式也逐文件比较，避免把完整产物树常驻内存。译文行使用私有紧凑记录，保留空值、分页顺序和可选字段；源文 SHA-256 以 32 字节保存，在输出当前页面时再格式化。`Build`、`Bundle.Rows` 和其他进程内接口继续提供原有视图，特殊标量保留原始对象。修改行结构后必须用真实上游逐个比对逻辑文件名和内容字节，并重新测量内存，不能只依赖小夹具。

暂存根目录在生成阶段保持私有；完成并通过严格检查后，发布函数将静态根目录设为 `0755`，再替换目标目录，使独立的 Web 服务用户能够读取产物。文件继续按 `0644` 写入，目录写入权限只属于生成用户。权限或替换失败必须保留原有发布目录。

受限服务器应在生成服务中设置 `GOMEMLIMIT`，并保留独立的进程内存上限；生成器的软内存目标不能替代输入规模和峰值测量。前端在构建机生成 `_site/`，与同一源码提交的 Go 二进制配套发布。共享事实嵌入二进制，定时任务更新 Assets/Client 时必须使用已部署的配套版本，并准确记录待部署的 Portal 代码变更。

常用入口：

```sh
npm run data
npm run data:check
npm run build
```

`npm run data` 生成 `public/data/**`；`npm run build` 只负责 Vite 打包，因此生产构建顺序必须是先生成数据，再构建站点。图片媒体的复制或挂载发生在数据生成之后、生产打包之前，具体流程见 [IMAGES.md](IMAGES.md)。

数据 schema、分页和页面字段的兼容约束继续由生成器契约测试与前端契约测试共同守护。生成失败不能留下半份目录。

## 共享事实与生产消费者

`shared/facts.json` 是术语、分类和领域元数据的单一静态事实源，TypeScript 的 `terms.ts`、`taxonomy.ts` 与 Go 生成器都消费它。

`shared/song-variants.json` 提供歌曲、版本关系和默认演唱成员；TypeScript 的 `song-metadata.ts` 与 Go 的元数据生成复用同一份事实。人工中文译名与补充覆盖仍在明确的 TypeScript 模块中维护。生成器逐个检查实际歌词资源，在 `portal.json.song_metadata` 记录缺失曲名、默认演唱名单和自动识别结果；不能确认的编号、属性或演唱成员不会被推测。

`shared/image-compositions.json` 保存以原图 SHA-256 绑定的完整图拼接布局，TypeScript 图片渲染与 Go 图片索引共同消费。该文件不包含下载地址、模型输出或审核状态。

不能把不同字段、补充规则或测试 oracle 当作重复副本删除。修改共享事实时必须同时运行读取它的 TypeScript、Go 和契约测试。

## 写入边界

```text
浏览器操作
  src/lib/token-storage.ts       本机 Token
  src/lib/github-write.ts        字节级编辑、哈希与 GitHub API
  src/lib/relay-write.ts         中继优先、GitHub 直连退路
       ↓ 可选 POST /api/edit
cmd/mltd-portal relay
       ↓
internal/relay
  core.go       配置、git 子进程、仓库锁与提交
  http.go       路由、认证头、请求限制和错误响应
  patch.go      JSONL / manifest 字节级补丁
  errors.go     稳定错误码与凭据清洗
```

中继启动必须提供 `RELAY_REPOS` 映射。值是已存在的本地可写仓库检出，键是页面写入请求使用的仓库标识；未登记仓库、非约定路径和越界请求都会被拒绝。`RELAY_HOST`、`RELAY_PORT`、`RELAY_BRANCH`、`RELAY_MAX_BODY`、`RELAY_GIT_TIMEOUT_MS` 和 `RELAY_PATH_PREFIXES` 只用于运行限制与部署适配。

中继从请求的 `Authorization: Bearer` 头取 GitHub Token，只将其传给当次 git 操作，不写入磁盘或响应；错误文本经过清洗。浏览器 Token、AI 密钥和中继仓库映射都不能进入静态数据或提交到仓库。

`POST /api/edit` 是唯一写入路由，`GET /api/health` 只用于自托管健康检查。站点没有中继时，浏览器必须把路由级 `no_route` 或连接失败与业务拒绝区分开，并回退到 GitHub Contents API。`source_changed`、`not_found`、`ambiguous`、`forbidden` 等业务错误不能触发自动直连重试。

## 测试与 oracle 放置

- `internal/**/*_test.go` 是 Go 生成器、补丁、HTTP 和仓库行为的直接测试。
- `test/*.mjs` 是无浏览器契约测试，覆盖 TypeScript 数据、搜索、写入、图片和前端产物。
- `test_helpers/fixtures/**` 是合成的上游仓库夹具，不是产品数据；测试不能写入真实上游。
- `test_helpers/node-generator.mjs` 及其直接导入的 Node 生成支持模块保留为迁移期的行为 oracle，只由数据契约测试使用。`scripts/` 中的拼接布局导入和媒体发布工具是显式构建期辅助入口；这些 Node 代码都不会成为站点运行时或常驻服务。
- `test_helpers/native-cli.mjs` 在测试期间构建真实 Go 可执行文件，用于 CLI 退出码、漂移、分页和失败关闭测试。
- `test_helpers/relay_driver/main.go` 把既有的 JavaScript 契约断言连接到 Go 中继实现；测试自行启动进程并使用临时仓库和临时端口。

跨实现测试通过同一输入比较 Go 产物、TypeScript 读取行为和旧 oracle 的稳定输出。测试成功不意味着 oracle 可以重新成为生产入口；发现契约冲突时，按既有公开数据契约修复实现。测试接入调整只负责连接新的源码与入口，保留原断言与夹具。

## 扩展方式

- 新增筛选或排序：扩展 `src/lib/data.ts` 或对应纯模块，并增加无浏览器测试。
- 新增页面：在 `src/app.ts` 注册路由与控制器，在 Preact 外壳中提供挂载点；复用现有 UI、分页和状态模块。
- 新增 Worker：使用 `import.meta.url` 创建模块 Worker，并验证 Vite 生产产物中的实际 Worker URL，而不是依赖开发服务器路径。
- 新增上游资源类型：更新 `shared/facts.json` 的分类事实及消费它的 TypeScript 类型与 Go 适配器，保持输出格式稳定。
- 新增写入目标：保持“读取、校验源文哈希或版本、单次提交”的协议；凭据和网络细节留在适配器，不进入纯编辑逻辑。
- 新增共享事实：放在 `shared/`，让 TypeScript 与 Go 消费者显式读取；不要维护第二份手写事实。

## 当前验证

`npm test` 是合并前统一入口，依次运行 Go 测试、严格 TypeScript 检查、数据契约、前端契约、写入契约和中继契约。CI 使用 Node.js 22、`go.mod` 指定的 Go 工具链和同一命令。任何未移植错误、未跑通的生产构建或失败的跨实现断言都应作为真实限制报告，不能用放宽断言或跳过测试替代。
