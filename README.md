# Sparq App

`sparq-app` 是 Sparq 默认壳，负责默认启动入口、运行配置和本地运行数据。入口调用 `sparq.Run(bootstrap.Options())`。扩展包和后台消费者清单位于 [bootstrap/bootstrap.go](bootstrap/bootstrap.go)。

## 目录

```text
bootstrap/bootstrap.go    # 应用信息、HTTP 服务、后台消费者和扩展包
cmd/sparq/                # 默认启动入口和生成的本地插件 Bundle 装配文件
config/                   # 默认 app 和 plugins 配置
public/admin/             # 构建后的 Admin Shell 静态资源
public/assets/            # 公开静态资源
run/                      # 宿主控制通道和插件进程运行文件（运行时创建）
storage/database/         # SQLite 数据库（运行时创建）
storage/logs/             # 应用日志
plugins/                  # 当前激活的 ManagedProcess 插件包
themes/                   # 已安装主题，目录名为 <code>@<version>
storage/uploads/public/   # 公开上传资源
storage/uploads/private/  # 私有上传资源，不直接暴露
plugins/.staging/         # 插件更新临时目录
storage/tmp/uploads/      # 分片上传临时目录
storage/tmp/themes/       # 主题下载和解压临时目录
```

## 启动

在 `sparq-app/` 目录内查看当前应用的全部命令、单条命令的选项，或在前台启动实例：

```bash
go run ./cmd/sparq --help
go run ./cmd/sparq schema:publish --help
go run ./cmd/sparq run
```

不带参数执行时默认运行 `run`，按 Ctrl+C 停止前台应用。构建后在相同目录执行 `./bin/sparq run`。已安装实例可执行 `./bin/sparq route:list` 查看应用路由；`./bin/sparq plugin:list` 通过本机控制通道查询正在运行的宿主。命令接入及自定义扩展包示例见 [Sparq CLI](https://github.com/zane-xin/sparq/tree/main/cli)。

## 升级已安装的实例

默认壳启用 `sparq.DefaultBackground()`，包括任务、调度、可靠事件投递和 Outbox。升级时先在已安装的实例目录中执行新版 `./bin/sparq migrate`，成功后再运行 `./bin/sparq run`。启动过程会核对代码资源的激活版本，缺少迁移或待审批的发布可能阻止启动。

需要同时初始化数据时，改用 `./bin/sparq migrate --seed`。首次安装由向导自动执行初始化。日常补跑使用 `./bin/sparq db:seed`。已成功的迁移与 Seeder 各自保留记录，重试时跳过已完成项。具体行为见[数据库准备](https://github.com/zane-xin/sparq/tree/main/cli#准备应用数据库)。

## 接入应用自己的扩展包

例如，应用里的订单包已通过 `orders.Package{}` 实现 `sparq.Package`，在 `bootstrap/bootstrap.go` 中导入该包，并把它加入 `Options()` 的扩展包清单。

```go
Packages: []sparq.Package{
	platform.Default(options...),
	orders.Package{},
},
```

订单包通过 `r.Commands` 声明的命令会出现在 `go run ./cmd/sparq --help` 里。通过 `r.API` 等方法注册的路由可在已安装实例运行 `go run ./cmd/sparq route:list` 查看。需要参与安装向导和平台迁移的插件通过 `platform.Default(platform.WithPlugins(...))` 声明。

直接调用 `platform.Default()` 保留默认组织和站点插件。首次传入 `platform.WithPlugins(...)` 时会替换默认可选清单，后续调用按顺序追加。平台必需插件始终保留。例如，`platform.WithPlugins(site.Package())` 只选择站点，`platform.WithPlugins()` 省略全部可选插件。

## 同时开发后端和 Admin Shell

保留 `sparq-app/` 与 `sparq-admin/` 两个独立仓库，由 [sparq.dev.yaml](sparq.dev.yaml) 指定后端监听配置和 Shell 源码路径。默认后端为 `http://127.0.0.1:19090`，Shell 为 `http://127.0.0.1:5188`，API 请求由 Shell 代理到后端。默认壳没有自己的业务前端，所以 `frontend.mode` 为 `disabled`。

以下命令均从包含 `sparq-app/`、`sparq-admin/` 和 `sparq-tool/` 的开发 workspace 根目录执行。先安装 Shell 依赖：

```bash
pnpm --dir sparq-admin install
```

如果实例尚未安装，先单独启动后端：

```bash
make -C sparq-app dev
```

访问 `http://127.0.0.1:19090/?token=安装令牌`，将占位文字替换为本次启动时终端显示的令牌，按页面提示完成安装，然后 Ctrl+C 停止后端。联调使用运行态 `/__readyz__` 判断后端就绪；安装阶段尚无该接口，不能直接等待联调命令完成安装。

默认壳在 [bootstrap.Options](bootstrap/bootstrap.go) 中声明两个 GET 探针。`/__healthz__` 返回 200 只代表 HTTP 已响应。`/__readyz__` 在资源恢复、后台消费启动和最终确认完成前返回 503，进入 running 后返回 200。两个 watch 配置都等待后者，并预留 35 秒供宿主退出。若增加应用的关闭预算，也应相应调大 `stop.grace_timeout`。

检查执行计划，再启动联调：

```bash
make dev-app-plan
make dev-app
```

根目录 Makefile 会先构建当前源码的工具，也可直接使用源码入口：

```bash
go run ./sparq-tool/cmd/sparq-tool dev app --file sparq-app/sparq.dev.yaml --dry-run
go run ./sparq-tool/cmd/sparq-tool dev app --file sparq-app/sparq.dev.yaml
```

`--dry-run` 仅校验配置、路径和启动顺序，不启动服务或检查端口占用。正式启动会先构建并等待后端健康检查，再启动 Shell；看到就绪提示后访问 `http://127.0.0.1:5188`。工具显式注入 API 代理，覆盖 Shell `.env` 中的旧地址。Ctrl+C 或任一开发进程退出会停止本次启动的全部进程；已占用端口会在启动前报错，请先停止之前手动启动的实例。

开发 workspace 的 `sparq.dev.yaml` 使用`config/sparq.workspace.watch.yaml`，同时监听默认壳及 `sparq-platform`、`sparq`、`sparq-protocol` 源码（Schema/Blade 已合入 Sparq），包含 Go 文件和通过 `go:embed` 编入后端的 `*.schema.json`、`*.schema.jsonc` 声明，变更后重新构建 `tmp/sparq-dev`；Shell 使用 Vite HMR。字典编码等 Schema 字段名称由后端返回，后端重新构建并在启动时同步资源后才能更新，仅刷新浏览器不会重新读取磁盘上的 Schema 声明。更换监听配置后需停止原联调进程再执行 `make dev-app`，否则旧进程仍使用原监听范围。

独立克隆时将 `backend.watch_file` 改为 `config/sparq.watch.yaml`，该配置只监听当前应用，不要求相邻框架仓库。

在开发 workspace 中联调尚未发布的设计器，使用根目录 `make dev-87`。该命令先构建本地公共前端包，再读取 [sparq.designer.dev.yaml](sparq.designer.dev.yaml)，统一启动后端 19090 与设计器前端 5187。前端执行 `pnpm dev:test`，加载本地构建产物并将同源 API 请求代理到后端，无需发布 npm。后端沿用 workspace 源码监听和当前开发实例；Ctrl+C 停止本次启动的全部进程。首次运行前需要安装 `packages/sparq-frontend` 与 `sparq-admin` 的依赖并完成实例安装；端口已占用时先停止原有实例。

已安装新版工具后，可以将上面的 `go run ./sparq-tool/cmd/sparq-tool` 替换为 `sparq-tool`。旧版工具不识别新增 `admin` 字段，请先使用源码入口。只需启动后端时仍可在 `sparq-app/` 执行 `make dev`。正式构建路径继续使用 `build.yaml` 的 `admin.path`、`frontend.path`，与开发进程配置独立。

## 构建

正式应用构建使用配置文件，不再从 `sparq-app`、`sparq-frontend` 或 Website 目录之间推导组件。可复制 [build.example.yaml](build.example.yaml) 为 `build.yaml` 后按项目路径修改：

```bash
sparq-tool build app --config sparq-app/build.yaml --target linux/amd64
sparq-tool build app --config sparq-app/build.yaml --env release --version 0.2.0
```

`app.path`、`app.package` 和 `app.binary` 描述应用入口；`updater.path`、`admin.path`、`frontend.path` 只有设置后才参与构建。前端项目会执行 `commands` 中的 package script（默认 `build`），并要求生成非空 `dist/`。需要发布应用运行文件或目录时，在 `copy` 中显式声明，源路径相对于 `app.path`，目标路径相对于 `output.dir`；未声明的配置文件不会自动发布。构建结果统一写入 `output.dir`：Admin 位于 `public/admin/`，二次开发前端位于 `public/admin/__app__/`，版本和 Git Hash 位于 `build-manifest.json`。

`--env release` 会读取与基础配置同目录的 `build.release.yaml`，不会读取 `config/app.dev.yaml` 或改变应用的 `APP_ENV`。前端包管理器由 `sparq-tool` 自动识别，不需要在构建配置中声明 `pnpm`。

macOS/Linux：

```bash
make dev
make build
make build GOOS=linux GOARCH=amd64
make release VERSION=0.1.0
```

`release` 会将 `VERSION` 自动注入 CLI 版本（例如 `v0.1.0`）。如需追加其他 Go linker flags，可通过 `LDFLAGS` 传入。

默认壳的普通构建和正式发布都包含 MySQL、PostgreSQL、SQLite 三种数据库驱动：

```bash
make release VERSION=0.2.0
# 直接构建生产二进制
make build TAGS=production
```

`release` 与 `release-optimized` 默认使用 `RELEASE_TAGS=production`。该标签保留给跨模块生产扩展能力，不再改变内置数据库驱动集合。

`production` 是跨模块的生产构建约定，后续确有开发专用能力时沿用该标签；它与运行配置 `app.env`、版本号和调试符号开关独立。旧的数据库专用构建标签已移除。

插件构建默认使用 `go.tags: production`，测试阶段默认不加标签；本地调试 Runner 可显式设置 `go.tags: ""`。自定义标签会替换默认值，生产扩展标签应写为 `production,custom`。

生产安装可以选择 MySQL、PostgreSQL 或 SQLite，安装器只展示当前二进制已注册的驱动。SQLite 连接仅在被默认连接或连接组引用时启用，安装配置切换到其他数据库后不会额外打开 SQLite。配置引用未注册的自定义驱动时，启动会返回驱动未注册错误。

正式分发时可以使用精简构建，默认关闭 CGO 并通过 `-s -w -buildid=` 去除符号表、DWARF 调试信息和构建 ID：

```bash
make release-optimized VERSION=0.2.0
```

生产安装包使用 `sparq-tool` 分两步生成。`build app` 按工作区 `build.yaml` 构建配置声明组件，`package app` 再按目标平台组装配置与公开资源：

```bash
sparq-tool build app .. --target linux/amd64 --version 0.2.0
sparq-tool package app .. --target linux/amd64 --version 0.2.0
```

默认构建会移除 Go 调试信息；需要使用 Delve 或检查 Admin source map 时，显式传入 `build app --debug`。前端路径和构建脚本统一在 `build.yaml` 中声明。

`sparq-app` 只包含默认壳和运行时目录。应用、updater、Admin 和二次开发前端均通过构建配置按需启用，分别写入输出目录的根路径、`public/admin` 和 `public/admin/__app__`；Website 使用自己的 `build.yaml`，不会被默认壳归档带入。

Windows：

```powershell
.\make.cmd dev
.\make.cmd build
.\make.cmd build -GOOS linux -GOARCH amd64
.\make.cmd release -Version 0.1.0
```

默认多平台发布目标：

```text
linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
```

## 配置

首次启动时，在安装地址后添加 `?token=安装令牌`，将占位文字替换成终端显示的令牌。浏览器会在后续步骤中自动携带凭据。向导会在应用根目录生成 `.env`，成功后写入 `storage/installed`。普通安装无需编辑 YAML。环境变量示例见 [.env.example](.env.example)。

手动部署时，先准备好 `APP_KEY`、数据库、初始数据和管理员账号，再在应用根目录创建空文件 `storage/installed`。该文件只用于跳过向导。系统会自动生成实例身份文件 `storage/sparq.json`，升级时请保留这两个文件及 `.env`。

默认壳将日志写入 `storage/logs/app.log`，默认每天轮转。普通 HTTP 访问日志跟随 `app.debug`，开发环境默认开启，生产环境默认关闭。生产环境默认记录耗时达到一秒的请求、HTTP 5xx 和 panic。请求日志、带请求上下文的系统日志及后台操作、登录、审计记录通过 `request_id` 关联。托管插件固定存放在 `plugins/`，上传分片临时目录为 `storage/tmp/uploads/`。

如需提前配置，可以只在根目录的 `.env` 写入需要指定的值。例如，以下配置使用 SQLite，并为新建的表添加 `shop_` 前缀。

```dotenv
DB_CONNECTION=install
DB_DRIVER=sqlite
DB_DATABASE=storage/database/shop.sqlite
DB_PREFIX=shop_
```

使用 MySQL 或 PostgreSQL 时，将 `DB_DRIVER` 改为 `mysql` 或 `postgres`，将 `DB_DATABASE` 改为库名，按需指定 `DB_HOST`、`DB_PORT` 和 `DB_USERNAME`。可通过系统环境变量提供 `DB_PASSWORD`。已有库无需勾选建库。使用 `DB_DSN` 时请先创建数据库，并省略主机、端口、库名、用户名和密码等独立参数。

同名变量以系统环境为准，其次读取 `.env`。向导锁定已提供的字段，系统注入的值不会写回文件。修改后需重新启动应用，并为迁移命令提供相同的环境变量。请妥善保管 `.env` 和 `APP_KEY`。安装后更改 `DB_PREFIX` 会切换访问的表名，已有表不会自动重命名。

默认配置文件：

```text
sparq-app/config/app.yaml
```

完整配置示例：

```text
sparq-app/config/app.example.yaml
```

开发环境会继续加载：

```text
sparq-app/config/app.dev.yaml
```

在应用目录启动时，可以临时通过系统环境变量选择开发环境和监听地址。

```bash
APP_ENV=dev APP_ADDR=127.0.0.1:19090 ./bin/sparq run
```

常用值可以保存到应用根目录的 `.env`，参见 [.env.example](.env.example)。配置优先级从高到低为系统环境变量、`.env`、`config/app.{env}.yaml`、`config/app.yaml` 和代码默认值。`APP_DEBUG=false` 可显式关闭调试。启动、迁移及其他读取配置的命令共享此顺序。发行包优先使用可执行文件旁的 `config/` 目录，源码运行时请以应用目录为工作目录。

### 后台展示

后台名称、Logo 和登录页文案在 `config/app.yaml` 的 `admin` 下配置，不需要重新构建前端：

```yaml
admin:
  title: 运营中心
  subtitle: 业务管理平台
  logo_url: /assets/admin-logo.svg
  favicon_url: /assets/favicon.ico
  login:
    headline: 欢迎使用运营中心
    description: 统一管理业务与资源
    image_url: /assets/login-cover.webp
```

该片段只展示后台配置。修改后重启后端并刷新浏览器，导航、登录页和浏览器标题使用同一份后台名称；`app.title` 仍是应用名称，不代替 `admin.title`。所有展示项都可省略或留空，并逐项使用默认方案：名称为 `Sparq Admin`，副标题和登录宣传标题为 `Admin Console`，Logo 为字母 `S`，浏览器图标和登录配图使用内置资源，说明使用默认管理工作区文案。

图片配置是浏览器访问 URL，需在登录前可访问。使用 `/assets/` 时，将文件放在 `public/assets/`，并保留示例中的 `static.dirs` 映射；也可使用公开的 HTTPS 图片地址。仅填写 URL 不会自动复制或发布本地文件。上述示例文件需由应用自行提供。

### 工作台默认指标与个人调整

工作台首次进入默认展示插件、数据模型、资源文件和主题四项指标，默认集合由 `sparq/admin.DefaultDashboardMetrics()` 的代码声明，并在创建 Admin Session 时传入。应用代码可调整该集合的来源、顺序、标题和概述，插件来源采用 `plugin:<插件编码>:<指标编码>`，例如 `plugin:shop:orders`；对应插件需先声明原生 `kind: metric` 组件及数据 Capability。这份声明只决定初始布局和“恢复默认”的结果，没有指标数量限制，不从 YAML 读取。

用户点击工作台右侧设置按钮即可增减区块、拖拽或使用前移/后移排序、调整宽度和颜色，再保存为个人布局。插件指标在“添加区块”中选择，已展示项不能重复添加；未列入默认集合的指标初始隐藏，可手动加入。所有内置指标都保留在候选列表中。更改代码默认值不会覆盖已保存的个人顺序、尺寸和隐藏状态，用户可通过“恢复默认”预览新的初始布局并决定是否保存。

插件、模型、文件使用对应目录接口的真实总数；文件不含归档项，主题按主题编码去重统计，同一主题多个版本只计一次。统计仍受现有接口的查看权限保护，无权限时卡片显示“—”，不请求数据。此功能无需新增 `admin.dashboard` 应用配置。

## 运行数据

默认运行数据写入：

```text
sparq-app/storage/
```

`run/` 与 `storage/` 属于默认壳实例，不属于 `github.com/zane-xin/sparq-platform` 核心包。`sparq-tool package app` 生成的首次安装包包含 `config/app.yaml`、`config/app.example.yaml` 和已经构建的 `public/`，但会排除实例配置 `.env` 和运行期插件资源 `public/admin/plugin-assets/`；`run/`、数据库、日志、插件包和更新临时目录由 Web 安装器或宿主首次运行时创建。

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
    "github.com/zane-xin/sparq-platform/organization"
    "github.com/zane-xin/sparq-platform/plugin/package"
    "github.com/zane-xin/sparq-platform/site"
)

func main() {
    sparq.Run(bootstrap.Options(
        platform.WithPlugins(organization.Package(), site.Package()),
        platform.WithPlugins(pluginpackage.Locals(sparqPluginPackages...)...),
    ))
}
```

`pluginpackage.Locals` 将协议包转换为当前宿主的插件，单个协议包可使用 `pluginpackage.Local(pkg)`。修改插件清单后重新执行 `local sync` 并构建。宿主在启动时合并内置、本地和已安装的远程插件，运行时无需读取源码目录中的 `plugin.yaml`。

Local 插件共享宿主进程的数据库、Redis、Cache 和 Logger；插件间仍通过 capability 调用，不直接引用对方 Service。插件根 `Register` 只进入内部模块装配，数据库迁移、Provider、路由和实例创建由插件 `internal` 模块处理。

官方插件当前没有公开发布版本，源码模块由根目录 `go.work` 管理。本地聚合构建必须从该 workspace 执行，不能在 `sparq-app/go.mod` 中添加指向公共代理的伪版本依赖。

## 使用固定版本的 Admin 归档独立发布

先发布 Go 依赖并更新本仓库 go.mod/go.sum；`make check-release` 始终关闭外层 Go workspace。下载可信的 Admin 归档及摘要后，在本仓库执行（下列版本与路径需替换为实际发行值）：

```sh
make release VERSION=0.3.0 \
    ADMIN_VERSION=0.2.0 \
    ADMIN_ARTIFACT=/absolute/path/sparq-admin-0.2.0.tar.gz \
    ADMIN_SHA256=<归档对应的64位SHA256>
```

App 版本与 Admin 版本独立。脚本先校验归档摘要、Admin 版本、文件清单和内容指纹，然后解压到新发布目录。拒绝路径越界、符号链接、内部插件资源和已有目标；不会覆盖运行中的 `__app__` 或 `plugin-assets`。发行包包含默认配置、Runtime 二进制、指定 Admin 和 release.json，归档及 SHA256 位于 dist/。

本地 public/admin、public/assets、上传目录、storage 和安装配置不会复制进默认发行物。业务应用的额外静态资产应使用自己的显式构建配置。根 workspace 的 build.dev.yaml 仅用于联调，不是正式发布输入。既有工具的官方签名整包通道继续遵循其原有版本约束。

验证归档处理：`python3 -m unittest discover -s scripts -p 'test_*.py'`。
