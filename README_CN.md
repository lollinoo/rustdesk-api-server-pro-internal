Rustdesk Api Server Pro
============
[English](README.md) | [简体中文](README_CN.md)

这是一个开源的 RustDesk 客户端 API 服务器，提供用于管理数据的 Web 界面。

![Dashboard](./img/1.jpeg "Dashboard")

> 我们致力于用最简单的代码和结构实现功能！

## 特性
- 目标 RustDesk 客户端版本为 1.5.3
- 使用 Go 实现的 API 服务器
- 可视化管理界面
    - 国际化支持
    - 统计面板
    - 用户管理
    - 两步验证 & 邮件验证码
    - 会话管理
    - 日志审计
- 轻量化&跨平台
    - 最小sqlite即可
    - 支持主流操作系统和架构



## RustDesk 1.5.3 兼容性

服务端版本采用 `<RustDesk 客户端版本>-v<修订号>` 格式，例如 `1.5.3-v1` 的下一个版本是 `1.5.3-v2`。适配新版客户端时，请同时更新 `RUSTDESK_VERSION` 和此处的兼容性说明。新客户端对应的首个服务端版本从 `-v1` 开始。重新适配之前支持过的客户端时，修订号从该客户端的上一次发布继续递增。

- 支持本地账号登录、会话刷新、注销及登录选项查询。
- 支持心跳和系统信息上报，包括 1.4.6 至 1.5.3 客户端使用的数字版本格式。
- 支持 Flutter 个人地址簿和旧版 Sciter 地址簿接口。Sciter 写入旧版地址簿时会保留 Flutter 地址簿中的联系人。
- 接收连接、文件传输和告警审计事件。同一事件标识的重试在至少五分钟内去重。审计备注接口将备注绑定到登录令牌。客户端需使用会话 ID 和匹配的对端 ID 获取审计 GUID。

手动启动新版服务前，在 `server.yaml` 所在目录运行 `rustdesk-api-server-pro sync` 更新现有数据库结构。Docker 启动脚本会自动执行该命令。

在 RustDesk 客户端的 **API Server** 设置中填入此服务的地址。`rustdesk install --version` 选择 [RustDesk Server OSS（`hbbs` 和 `hbbr`）](https://github.com/rustdesk/rustdesk-server/releases) 的发行版本，其版本号与桌面客户端独立。

当前支持本地账号和个人地址簿。OIDC、共享地址簿权限、设备分组管理、定制客户端部署、录屏上传和服务端切换控制授权不在支持范围内。服务端切换控制授权需要与负责验证设备密钥及使用授权的中继协调服务集成。

运行 `cd backend && go test ./...`，可使用 SQLite 验证 HTTP 接口。测试涵盖 [RustDesk 1.5.3 客户端](https://github.com/rustdesk/rustdesk/tree/1.5.3) 的请求及旧版请求格式。

## Playwright E2E（全栈联调）

- 覆盖场景：`login`、`devices`、`users`、`audit`
- 用例目录：`soybean-admin/tests/e2e`
- 筛选测试通过 Python 3 写入临时数据，并在测试后删除。测试数据库不在 `backend/server.db` 时，请设置 `E2E_SQLITE_PATH`。

### 前置条件

1. 启动后端并创建管理员账号：

```shell
cd backend
go run . sync
go run . user add admin admin123456 --admin
E2E_SKIP_CAPTCHA=true go run . start
```

2. 安装前端依赖与 Playwright 浏览器：

```shell
cd soybean-admin
pnpm i
npx playwright install chromium
```

### 执行测试

```shell
cd soybean-admin
E2E_ADMIN_USER=admin E2E_ADMIN_PASS=admin123456 pnpm test:e2e
```

### CI

- `build-release.yml` 已支持可选 Playwright 全栈 E2E 任务。
- 通过 `workflow_dispatch` 触发时设置 `run_playwright_e2e=true`。

## 使用Docker部署（推荐）
1. 拉取镜像。私有包需要先使用有包读取权限的 GitHub 用户名登录，并在密码提示符处输入具有 `read:packages` 权限的经典个人访问令牌。
```shell
docker login ghcr.io -u YOUR_GITHUB_USERNAME
docker pull ghcr.io/lollinoo/rustdesk-api-server-pro-internal:latest
```
2. 创建配置
```shell
cat > /your/path/server.yaml <<'EOF'
signKey: "sercrethatmaycontainch@r$32chars" # this is the token signing key. change this before start server
debugMode: true # debug mode
db:
  driver: "sqlite"
  dsn: "./server.db"
  timeZone: "Asia/Shanghai" # setting the time zone fixes the database creation time problem
  showSql: false

  # driver: "mysql"
  # dsn: "root:123@tcp(localhost:3306)/test?charset=utf8mb4"
httpConfig:
  printRequestLog: true
  staticdir: "/app/dist"
  port: ":12345" # api server port

smtpConfig:
  host: "127.0.0.1"
  port: 1025
  username: "test"
  password: "test"
  encryption: "none" # none ssl/tls starttls
  from: "test@localhost.com"

jobsConfig:
  deviceCheckJob:
    duration: 30
EOF
```
3. 运行镜像
```shell
docker run \
--name rustdesk-api-server-pro \
-d \
-e ADMIN_USER=admin \
-e ADMIN_PASS=yourpassword \
-e TZ=Asia/Shanghai \
-p 8080:12345 \
-v /your/path:/app/data \
ghcr.io/lollinoo/rustdesk-api-server-pro-internal:latest
```
4. 添加管理员账号（如果设置了用于初始化管理员账号密码的环境变量，此步骤可以忽略，但我仍推荐你使用此方式创建管理员账号，而不是通过环境变量初始化）
```shell
docker exec -w /app/data rustdesk-api-server-pro rustdesk-api-server-pro user add admin yourpassword --admin
```
> 示例配置监听 `12345` 端口。上述 Docker 命令将其映射到宿主机的 `8080` 端口。

> 默认配置文件路径 `/app/data/server.yaml`，可以通过`-v`指定您自己的配置文件

### Docker Compose

在 `docker-compose.yaml` 同级目录下，将配置文件保存为 `./data/server.yaml`，然后运行：

```shell
docker compose pull
docker compose up -d
```

Compose 默认使用 `latest`。如需固定发行版本，请在同级目录的 `.env` 文件中设置 `RUSTDESK_IMAGE_TAG`（例如 `RUSTDESK_IMAGE_TAG=v1.5.3-v1`），再执行上述命令。要在首次启动时创建管理员，请在部署环境中同时设置 `ADMIN_USER` 和 `ADMIN_PASS`，也可以按上文的方式通过 `docker exec` 创建账户。

### 环境变量

| 变量  | 默认值 | 说明 |
| :------------: | :------------: | :------------: |
|ADMIN_USER|-|默认管理员账号|
|ADMIN_PASS|-|默认管理员密码|
|TZ|-|容器操作系统时区；必须与 YAML 文件中的应用设置相匹配|

## 源代码编译
### 必要环境
- Golang >= 1.21.4
- NodeJs ~= 推荐最新LTS版本
- pnpm 9

### 编译
1. 获取源码

```shell
git clone https://github.com/lollinoo/rustdesk-api-server-pro-internal.git
```

2. 编译api-server

```shell
cd backend && go build
```

3. 编译前端
```shell
cd soybean-admin && pnpm i && pnpm build
```

### 运行

#### api-server
1. 同步数据表结构
```shell
rustdesk-api-server-pro.exe sync
```

2. 创建第一个账号
```shell
rustdesk-api-server-pro.exe user add admin yourpassword --admin
```
> --admin 是一个可选项，启用后添加的用户为管理员用户，否则是普通用户

3. 启动
```shell
rustdesk-api-server-pro.exe start
```
> 默认监听`8080`端口

#### Web管理界面
此步骤你需要一个WEB服务器软件（例如：nginx、apache等），通过将打包后的产物复制到WEB根目录即可。

一般情况下，打包后的产物在`soybean-admin/dist`目录中。

反向代理配置，你需要将在`nginx`或其他WEB服务器中配置反向代理，通过反向代理服务端才能正确访问到接口地址。

下面是`nginx`反向代理的参考配置：
```nginx
#PROXY-START /api for rustdesk client
location ^~ /api
{
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host 127.0.0.1;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header REMOTE-HOST $remote_addr;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_http_version 1.1;
    # proxy_hide_header Upgrade;

    add_header X-Cache $upstream_cache_status;
}
#PROXY-END/

#PROXY-START /admin for web-ui
location ^~ /admin
{
    proxy_pass http://127.0.0.1:8080/admin;
    proxy_set_header Host 127.0.0.1;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header REMOTE-HOST $remote_addr;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_http_version 1.1;
    # proxy_hide_header Upgrade;

    add_header X-Cache $upstream_cache_status;
}
#PROXY-END/
```

## CLI命令行
```shell
Usage:
  rustdesk-api-server-pro [command]

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  help        Help about any command
  rustdesk    About rustdesk-server command
  start       Start the api-server
  sync        The api-server database synchronization
  user        User management

Flags:
  -h, --help   help for rustdesk-api-server-pro

Use "rustdesk-api-server-pro [command] --help" for more information about a command.
```

## 来源与许可

本项目是 [lantongxue/rustdesk-api-server-pro](https://github.com/lantongxue/rustdesk-api-server-pro) 的独立维护版本，已修改 RustDesk 1.5.3 兼容性和内部部署配置。项目根目录的 [LICENSE](LICENSE) 为 GNU AGPLv3。原项目的版权声明为 © 2024 lantongxue。上游旧版 README 曾标注 MIT。Soybean Admin 前端组件保留其 [MIT 许可证和版权声明](soybean-admin/LICENSE)。

部署修改版本时，使通过网络与程序交互的用户可以获取所部署版本的对应源代码。将 `VITE_SOURCE_URL` 指向这些用户可访问的准确版本。Docker 构建可以通过 `--build-arg VITE_SOURCE_URL=<url>` 指定该地址。
