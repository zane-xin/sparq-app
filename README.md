# Sparq App

`sparq-app` 是 Sparq 默认壳，负责默认启动入口、运行配置和本地运行数据。入口调用 `sparq.Run(bootstrap.Options())`。扩展包和后台消费者清单位于 [bootstrap/bootstrap.go](bootstrap/bootstrap.go)。

## 目录

```text
cmd/sparq/                # Go 程序入口
bootstrap/                # 默认壳装配
dev/                      # 可选的后端源码监听配置
runtime/                  # 本地实例根目录
    config/               # app.yaml、app.dev.yaml 和 app.example.yaml
    .env.example          # 实例变量示例
    .env                  # 本地密钥、数据库和站点参数
    public/               # 本地公开资源
    plugins/              # 已安装插件
    themes/               # 已安装主题
    storage/              # 数据库、实例身份、安装标记、上传和日志
    run/                  # 运行中的宿主控制信息
bin/                      # 开发二进制
```

本地开发时，应用根目录为 `runtime/`。配置、数据库和日志等相对路径都从这里解析。

从旧的源码布局升级时，先停止本地服务并备份实例。把原来的 `.env`、`storage/`、`public/`、`plugins/` 和 `themes/` 一起移入 `runtime/`。如目标中已有数据，先核对实例身份和数据库，避免覆盖。手工修改的配置请合并到 `runtime/config/`。`run/` 由下次启动重新创建。

## 启动与命令

在 `sparq-app/` 目录内查看当前应用的全部命令、单条命令的选项，或在前台启动实例：

```bash
make run ARGS="--help"
make run ARGS="schema:publish --help"
make dev
```

`make dev` 和 `make run` 都会进入 `runtime/` 执行程序。按 Ctrl+C 停止前台应用。执行 `make build` 后，先进入 `runtime/`，再执行 `../bin/sparq run`。已安装实例可执行 `../bin/sparq route:list` 查看应用路由；`../bin/sparq plugin:list` 通过本机控制通道查询正在运行的宿主。命令接入及自定义扩展包示例见 [Sparq CLI](https://github.com/zane-xin/sparq/tree/main/cli)。

## 配置事件存储

默认壳在进程内分发事件。可在 [app.example.yaml](runtime/config/app.example.yaml) 查看 `events` 配置，将需要的项写入实例的 `config/app.yaml`。首次安装直接按该配置建表，表名带有安装时设置的前缀。

| 驱动 | 使用场景 | 新建事件表 |
| --- | --- | --- |
| `local`（默认） | 进程内异步通知，进程退出可能丢失未处理的事件 | 无 |
| `redis` | 通过 Redis Streams 跨进程分发 | 无 |
| `local` 或 `redis` 并设置 `events.outbox: true` | 将待发布事件与业务写入放在同一事务中 | `event_outbox` |
| `database` | 需要数据库记录消费状态、重试和死信 | `event_outbox`、`event_deliveries` |

选择 `redis` 时需配置 `redis.enabled: true` 和 `redis.addr`，使用支持 Streams 和 Lua 的 Redis 5 或更高版本。多个应用共用 Redis 时请分别设置 `events.redis.prefix`。同一事件 ID 重试时复用首次接收记录，避免重发跨越停用区间。驱动不会自动清理流、首次发布索引 `<流名>:published` 和启停历史，请根据消费进度、发件箱积压和重试窗口管理容量。

数据库和 Redis 可靠事件默认尝试 5 次。插件停用前已分配的待办保留，停用期间产生的新事件跳过，临时离线的已登记订阅可在恢复后继续处理。Redis 仅提供当前死信摘要和指定消费者的单笔恢复。请同步各进程与 Redis 服务端时钟，升级时同步更新各实例。

`sparq.DefaultBackground()` 会按配置启动相应的事件任务。Outbox 只保证待发布记录和业务数据一起提交，消费端需要按事件 ID 处理重复投递。数据库驱动按发布进程当前注册的订阅生成投递记录，各实例应装配相同的订阅。切换前先处理积压，停用后已有表会保留。详见 [Sparq 事件](https://github.com/zane-xin/sparq#events)。

## 选择 Job 队列

默认壳使用进程内队列 `local`。没有可执行的 Job 时，Worker 等待处理器注册，不轮询队列。未处理的本地任务随进程退出丢失。即使事件使用数据库，Job 仍沿用自己的队列配置。

需要重启后继续处理的任务，在实例的 `config/app.yaml` 中加入或修改以下配置。

```yaml
queues:
  driver: database
  worker_concurrency: 1
```

首次安装时向导会在默认写库创建带实例前缀的 `queue_messages`。已有实例按下节执行迁移。也可按 [配置示例](runtime/config/app.example.yaml) 选择 `redis`，它的持久性取决于 Redis 服务端设置。切换前先处理旧队列中的待办，切换驱动不会搬移消息。详见 [Sparq 队列](https://github.com/zane-xin/sparq#queues)。

## 多进程调度

同一应用只让一个进程触发计划。其他副本设置 `scheduler.disabled: true` 后仍可消费共享队列。每个进程的 Job 并发默认 1，单次任务默认超时 30 秒。调整 `queues.worker_concurrency` 时请核对下游容量和连接池。

使用同一应用数据库的进程按共享的插件启停状态投递和执行 Job。停用后拒绝新投递，尚未开始的旧任务保留，恢复绑定后继续处理。Worker 自动轮转可执行队列，超过 64 个队列时分组领取。

调度器重启或计划重新启用后等待下一周期，跳过错过的周期。已投递的 Job 仍按队列规则处理。任务失败后默认等待 5、10、20、40 秒，共尝试 5 次。需要人工恢复时按原消息 ID 核对业务结果，防止重复处理。

## 升级已安装的实例

从 v0.25.0 升级到 v0.26.0 时，请在启动前执行迁移，为操作日志增加可空的代理授权字段，并更新 Admin v0.26.0 静态资源。早于 v0.25.0 的导入表结构无法直接升级到统一会话表，请保留原有实例和数据，使用独立空库安装。

升级或启用新的事件表、队列表时，在已安装的实例目录执行 `./sparq migrate`，成功后再运行 `./sparq run`。本地开发时从源码根目录执行 `make run ARGS="migrate"`。启动过程会核对代码资源的激活版本，缺少迁移或待审批的发布可能阻止启动。

需要同时初始化数据时，改用 `./sparq migrate --seed`。首次安装由向导自动执行初始化。日常补跑使用 `./sparq db:seed`。已成功的迁移与 Seeder 各自保留记录，重试时跳过已完成项。具体行为见[数据库准备](https://github.com/zane-xin/sparq/tree/main/cli#准备应用数据库)。

## 接入应用自己的扩展包

例如，应用里的订单包已通过 `orders.Package{}` 实现 `sparq.Package`，在 `bootstrap/bootstrap.go` 中导入该包，并把它加入 `Options()` 的扩展包清单。

```go
Packages: []sparq.Package{
	platform.Default(options...),
	orders.Package{},
},
```

订单包通过 `r.Commands` 声明的命令会出现在 `make run ARGS="--help"` 里。通过 `r.API` 等方法注册的路由可在已安装实例运行 `make run ARGS="route:list"` 查看。需要参与安装向导和平台迁移的插件写进 `platform.Plugin.Packages`，见[本地插件聚合](#本地插件聚合)。该写法从 Platform `v0.26.0` 开始使用。

使用可选 Captcha 版本的 Platform 时，`platform.Default()` 的网页安装向导预选站点（`sparq-site`）和人机验证（`sparq-captcha`）。取消人机验证后，管理员可直接使用账号和密码登录。组织（`sparq-org`）和前台用户（`sparq-user`）按需勾选，也可以稍后在插件管理中补装并重启。

`platform.Plugin{}` 保留默认清单。首个非 `nil` 的 `Packages` 替换默认可选清单，后续列表按顺序追加。`platform.Plugin{Packages: []pluginpackage.Package{site.Package()}}` 只保留站点作为可选插件。`platform.Plugin{Packages: []pluginpackage.Package{}}` 只保留平台必需插件。

## 编译

在 `sparq-app/` 执行 `make build`，Go 会将当前平台的可执行文件写入 `bin/`。指定目标平台时，例如 `make build GOOS=linux GOARCH=amd64`，只生成对应平台的单个程序。

Windows 使用 `.\make.cmd dev`、`.\make.cmd run -Args "version"` 和 `.\make.cmd build`。编译完成后，在 `runtime/` 执行 `..\bin\sparq.exe run`。

默认壳只编译 Go 程序。应用组件的组合与打包由 `sparq-tool` 负责。

## 配置

首次启动时，在浏览器中打开终端打印的完整安装链接。链接已包含本次安装令牌，请勿分享。安装期间如果重启了应用，请使用新链接。向导会在应用根目录生成 `.env`，成功后写入 `storage/installed`。普通安装无需编辑 YAML。环境变量示例见 [.env.example](runtime/.env.example)。

默认链接在运行 Sparq 的电脑上打开。如果通过域名远程安装，请先将域名转发到 Sparq 的监听端口，并将 `APP_URL` 设为该站点的 HTTPS 根地址，再启动应用。

首次使用安装向导时，`.env` 中的 `APP_KEY=` 可以留空。向导会生成随机密钥并保存到 `.env`。如果通过系统环境变量提供 `APP_KEY`，每次启动都要提供相同的非空值，向导不会把它写回文件。

手动部署新实例时，可以在实例目录执行 `./sparq key:generate`。本地开发时在源码根目录执行 `make run ARGS="key:generate"`。命令会在 `.env` 中写入随机生成的 `APP_KEY`，保留其他配置并只显示写入路径。请在创建安装标记之前执行。已有密钥或系统已设置该变量时，命令会拒绝写入。

手动部署时，先准备好 `APP_KEY`、数据库、初始数据和管理员账号，再在应用根目录创建空文件 `storage/installed`。已安装实例缺少密钥时会停止启动，请恢复原密钥。更换密钥会导致缓存中的云市场会话无法解密。系统会自动生成实例身份文件 `storage/sparq.json`，升级时请保留这两个文件及 `.env`。

默认壳将日志写入 `storage/logs/app.log`，默认每天轮转。普通 HTTP 访问日志跟随 `app.debug`，开发环境默认开启，生产环境默认关闭。生产环境默认记录耗时达到一秒的请求、HTTP 5xx 和 panic。请求日志、带请求上下文的系统日志及后台操作、登录、审计记录通过 `request_id` 关联。托管插件固定存放在 `plugins/`，上传分片临时目录为 `storage/tmp/uploads/`。

SQLite 默认使用 `storage/database/sparq.db`。如需提前配置，可以只在根目录的 `.env` 写入需要指定的值。以下配置使用自定义数据库文件 `shop.db`，并为新建的表添加 `shop_` 前缀。

```dotenv
DB_CONNECTION=install
DB_DRIVER=sqlite
DB_DATABASE=storage/database/shop.db
DB_PREFIX=shop_
```

使用 MySQL 或 PostgreSQL 时，将 `DB_DRIVER` 改为 `mysql` 或 `postgres`，将 `DB_DATABASE` 改为库名，按需指定 `DB_HOST`、`DB_PORT` 和 `DB_USERNAME`。可通过系统环境变量提供 `DB_PASSWORD`。已有库无需勾选建库。使用 `DB_DSN` 时请先创建数据库，并省略主机、端口、库名、用户名和密码等独立参数。

向导会回填 `.env` 和 YAML 中的普通配置，你可以直接编辑，安装时将选择保存到 `.env`。系统环境变量优先，对应字段锁定并在下方显示变量名，系统注入的值不会写回文件。修改系统变量后需重新启动应用，并为迁移命令提供相同的环境变量。请妥善保管 `.env` 和 `APP_KEY`。安装后更改 `DB_PREFIX` 会切换访问的表名，已有表不会自动重命名。

默认配置文件：

```text
sparq-app/runtime/config/app.yaml
```

完整配置示例：

```text
sparq-app/runtime/config/app.example.yaml
```

开发环境会继续加载：

```text
sparq-app/runtime/config/app.dev.yaml
```

在 `sparq-app/runtime/` 中使用已构建的开发二进制时，可通过系统环境变量选择环境和监听地址。

```bash
APP_ENV=dev APP_ADDR=127.0.0.1:19090 ../bin/sparq run
```

常用值可以保存到应用根目录的 `.env`，参见 [.env.example](runtime/.env.example)。配置优先级从高到低为系统环境变量、`.env`、`config/app.{env}.yaml`、`config/app.yaml` 和代码默认值。`APP_DEBUG=false` 可显式关闭调试。启动、迁移及其他读取配置的命令共享此顺序。源码运行时请使用 `make dev` 或 `make run`。直接使用 Go 命令时，先进入 `runtime/` 再执行 `go run ../cmd/sparq run`。

### 后台展示

在 `config/app.yaml` 的 `admin` 下设置后台名称、副标题、Logo 和浏览器图标。修改后重启后端并刷新浏览器即可生效。

```yaml
admin:
  title: 运营中心
  subtitle: 业务管理平台
  logo_url: /assets/admin-logo.svg
  favicon_url: /assets/favicon.ico
```

`admin.title` 指定后台名称，`app.title` 指定应用名称。未设置时，后台名称默认为 `Sparq Admin`，副标题默认为 `Admin Console`，Logo 使用字母 `S`，浏览器图标使用内置资源。

在后台「设置中心 → 系统设置 → 登录页设置」中配置登录布局、背景和品牌文案。登录页标题和 Logo 留空时沿用后台名称和 Logo。旧版 YAML 中的登录页文案和背景图不再生效，如需继续使用，请在此处保存。

图片配置是浏览器访问 URL，需在登录前可访问。使用 `/assets/` 时，将文件放在 `public/assets/`，并保留示例中的 `static.dirs` 映射；也可使用公开的 HTTPS 图片地址。仅填写 URL 不会自动复制或发布本地文件。上述示例文件需由应用自行提供。

### 工作台默认指标与个人调整

工作台首次进入默认展示插件、数据模型、资源文件和主题四项指标，默认集合由 `sparq/admin.DefaultDashboardMetrics()` 的代码声明，并在创建 Admin Session 时传入。应用代码可调整该集合的来源、顺序、标题和概述，插件来源采用 `plugin:<插件编码>:<指标编码>`，例如 `plugin:shop:orders`；对应插件需先声明原生 `kind: metric` 组件及数据 Capability。这份声明只决定初始布局和“恢复默认”的结果，没有指标数量限制，不从 YAML 读取。

用户点击工作台右侧设置按钮即可增减区块、拖拽或使用前移/后移排序、调整宽度和颜色，再保存为个人布局。插件指标在“添加区块”中选择，已展示项不能重复添加；未列入默认集合的指标初始隐藏，可手动加入。所有内置指标都保留在候选列表中。更改代码默认值不会覆盖已保存的个人顺序、尺寸和隐藏状态，用户可通过“恢复默认”预览新的初始布局并决定是否保存。

插件、模型、文件使用对应目录接口的真实总数；文件不含归档项，主题按主题编码去重统计，同一主题多个版本只计一次。统计仍受现有接口的查看权限保护，无权限时卡片显示“—”，不请求数据。此功能无需新增 `admin.dashboard` 应用配置。

## 运行数据

默认运行数据写入：

```text
sparq-app/runtime/storage/
```

`run/` 和 `storage/` 由实例运行时创建。升级应用时请保留 `storage/`、`.env` 和本地配置。

## 本地插件聚合

本地插件公开 `Manifest()` 和 `Register(ctx, runtime)`。在包含默认壳和插件源码的 workspace 根目录运行以下命令。

```bash
go run ./sparq-tool/cmd/sparq-tool local sync .
```

工具读取 `go.work` 的 `use` 清单，将支持 `local` 的插件写入 `sparq-app/cmd/sparq/plugins_gen.go`。生成的 `sparqPluginPackages` 是协议包清单。默认壳可以在没有生成文件时独立构建，首次接入本地插件需要在应用入口显式传入清单。

[bootstrap.Options](bootstrap/bootstrap.go) 会将平台选项传给 `platform.Default`。例如，在 [cmd/sparq/main.go](cmd/sparq/main.go) 中保留默认组织、站点并追加本地插件。

```go
package main

import (
    "github.com/zane-xin/sparq"
    "github.com/zane-xin/sparq-app/bootstrap"
    "github.com/zane-xin/sparq-platform"
    "github.com/zane-xin/sparq-platform/org"
    "github.com/zane-xin/sparq-platform/plugin/package"
    "github.com/zane-xin/sparq-platform/site"
)

func main() {
    sparq.Run(bootstrap.Options(
        platform.Plugin{Packages: []pluginpackage.Package{org.Package(), site.Package()}},
        platform.Plugin{Packages: pluginpackage.Locals(sparqPluginPackages...)},
    ))
}
```

`pluginpackage.Locals` 将协议包转换为当前宿主的插件，单个协议包可使用 `pluginpackage.Local(pkg)`。修改插件清单后重新执行 `local sync` 并构建。宿主在启动时合并内置、本地和已安装的远程插件，运行时无需读取源码目录中的 `plugin.json`。

Local 插件共享宿主进程的数据库、Redis、Cache 和 Logger；插件间仍通过 capability 调用，不直接引用对方 Service。插件根 `Register` 只进入内部模块装配，数据库迁移、Provider、路由和实例创建由插件 `internal` 模块处理。

官方插件当前没有公开发布版本，源码模块由根目录 `go.work` 管理。本地聚合构建必须从该 workspace 执行，不能在 `sparq-app/go.mod` 中添加指向公共代理的伪版本依赖。
