# HitokotoGo

一个现代、轻量的一言服务。公开 API 提供分类、长度、文本/JS/JSONP 与 GBK 输出，账户系统使用 JWT，登录用户可以跨设备收藏句子。支持 OauthGo 聚合第三方登录、个人 API Key 优先返回收藏句子，以及可动态修改全部系统设置的后台管理。首个账户通过 `/setup` 初始化为超级管理员。

## 技术栈

- **后端**：Go 1.27、Gin、GORM、JWT（HS256）、bcrypt
- **数据库**：SQLite（纯 Go 驱动，可无 CGO 交叉编译）、MySQL、PostgreSQL
- **前端**：React 19、TypeScript、Vite、Tailwind CSS v4、Zustand；包含首页、统计页、Swagger 文档页、登录/注册、`/setup` 初始化、`/oauth/callback` 回调、收藏与 API Key 管理以及 `/admin` 后台（位于 `web/`）
- **数据**：一言句子包本地索引，启动时检查更新，后台可按需同步或配置定时同步
- **第三方登录**：OauthGo 聚合登录（兼容 Rainbow `connect.php` 协议，默认服务地址 `https://o.1v.fit`）

## 项目结构

```text
HitokotoGo/
├── cmd/hitokotogo/          # 服务入口、优雅关闭、定时更新
├── internal/
│   ├── auth/                # JWT 签发/校验、注册登录、初始化与第三方登录服务、API Key 生成
│   ├── config/              # 环境变量与配置校验
│   ├── database/            # GORM 与 SQLite/MySQL/PostgreSQL 驱动、升级后管理员提升
│   ├── httpapi/             # Gin 路由、中间件、处理器（认证/OAuth/API Key/后台/句子）
│   ├── metrics/             # 请求计数与负载窗口
│   ├── model/               # User、Favorite、OAuthAccount、APIKey、Setting 数据模型
│   ├── oauthgo/             # OauthGo connect.php 与渠道发现客户端
│   ├── quote/               # 句子索引、筛选（含收藏优先）和事务化更新
│   ├── repository/          # 用户、收藏、第三方绑定、API Key 与设置的数据访问
│   └── settings/            # 设置项注册表、校验与运行时存储
├── web/                     # React 页面；构建产物通过 //go:embed 写入二进制
├── data/                    # 运行时句子包与本地数据库，已忽略提交
├── Dockerfile
└── docker-compose.yml
```

## 本地运行

环境要求：Go 1.27、Node.js 24。

```bash
# 1. 构建前端
cd web
npm ci
npm run build
cd ..

# 2. 准备配置
cp .env.exp .env

# 3. 启动后端（默认 SQLite，并自动准备句子数据）
go run ./cmd/hitokotogo
```

访问 `http://localhost:8080`。首次启动且数据库中没有用户时，请访问 `/setup` 创建第一个账户，该账户自动成为超级管理员并进入 `/admin` 后台。之后注册的账户均为普通用户。原首页的排版、背景图、打字机与自动刷新行为，以及原统计页和文档页风格均保持不变；统计页仅增补请求趋势折线图与分类占比条。运行时配置由 `/api/v1/client-config` 提供给 React。用户管理入口为 `/login`、`/register`、`/favorites` 和 `/admin`，登录页会展示 OauthGo 第三方登录入口，收藏页提供个人 API Key 管理。

首次启动会从 `SENTENCES_URL` 下载句子包到 `data/`。数据库文件默认位于 `data/hitokotogo.db`。从旧版本升级时，如果数据库中已有用户但没有超级管理员，启动时会把最早创建的账户自动提升为 `super_admin`。

生产构建会通过 `web/embed.go` 中的 `//go:embed all:dist` 将前端写入可执行文件。部署时只需分发二进制、配置文件和可选的 `data/`，无需另行携带静态页面目录。

## 配置

| 变量 | 默认值 | 说明 |
|---|---|---|
| `APP_ENV` | `development` | `production` 会启用 Gin 发布模式并强制使用独立 JWT 密钥 |
| `HOST` / `PORT` | `0.0.0.0` / `8080` | 监听地址 |
| `DATABASE_DRIVER` | `sqlite` | `sqlite`、`mysql` 或 `postgres` |
| `DATABASE_DSN` | `data/hitokotogo.db?...` | GORM 对应驱动的连接字符串 |
| `JWT_SECRET` | 仅开发用默认值 | 至少 32 字节；生产环境必须显式配置 |
| `JWT_ISSUER` / `JWT_TTL` | `hitokotogo` / `24h` | 签发者与访问令牌有效期 |
| `SENTENCES_URL` | `https://sentences-bundle.hitokoto.cn` | 句子包地址 |
| `DATA_DIR` | `data` | 运行时句子包与数据库目录 |
| `AUTO_UPDATE` / `UPDATE_INTERVAL` | `true` / `1h` | 是否定时检查及检查周期 |
| `REFRESH_INTERVAL` / `BACKGROUND_REFRESH` / `BACKGROUND_API` | `5000` / `false` / `https://t.alcy.cc/pc` | 原有首页的刷新与背景图配置 |
| `SITE_NAME` / `SITE_URL` | `HitokotoGo` / 空 | 站点名称与公开访问地址（用于生成 OAuth 回调地址） |
| `ALLOW_REGISTRATION` | `true` | 是否允许通过邮箱注册新账户 |
| `API_KEY_REQUIRED` | `false` | 是否强制句子接口携带有效 API Key |
| `OAUTH_ENABLED` | `true` | 是否启用 OauthGo 第三方登录 |
| `OAUTH_BASE_URL` | `https://o.1v.fit` | OauthGo 服务地址（兼容读取 `OAUTHGO_BASE_URL`） |
| `OAUTH_APPID` / `OAUTH_APPKEY` | 空 | OauthGo 应用凭据；两项均非空时第三方登录才可用 |
| `OAUTH_PROVIDERS` | 空 | 逗号分隔的登录渠道（如 `qq,wx,alipay,gitee`），留空自动从 OauthGo 获取 |
| `OAUTH_REDIRECT_URI` | 空 | 完整回调地址；留空时使用 `SITE_URL` 或当前请求地址拼接 `/api/v1/auth/oauth/callback` |

除数据库、监听地址、JWT 密钥等启动期配置外，上表大部分设置都可以在 `/admin` 后台动态修改：后台设置持久化到 `settings` 表并优先于环境变量，保存后立即生效（例如 JWT 有效期、首页配置、注册开关、API Key 要求、OAuth 配置）。环境变量仅作为首次启动或未在后台保存时的默认值。

数据库 DSN 示例：

```dotenv
# MySQL
DATABASE_DRIVER=mysql
DATABASE_DSN=user:password@tcp(mysql:3306)/hitokotogo?charset=utf8mb4&parseTime=True&loc=UTC

# PostgreSQL
DATABASE_DRIVER=postgres
DATABASE_DSN=host=postgres user=hitokotogo password=secret dbname=hitokotogo port=5432 sslmode=disable TimeZone=UTC
```

服务启动时通过 GORM `AutoMigrate` 创建并更新 `users`、`favorites`、`oauth_accounts`、`api_keys`、`settings` 表。

## API

可直接访问 `/docs` 查看 Swagger 接口文档，规范位于 `/openapi.yaml`。Swagger UI 资源随前端本地打包，不依赖运行时 CDN；规范覆盖句子、统计、运行时配置、JWT 账户、第三方登录、API Key、后台管理与收藏接口。

```bash
# 随机一句（默认长度 0～30）
curl "http://localhost:8080/v2"

# 多分类 + 长度闭区间
curl "http://localhost:8080/v2?c=a&c=d&min_length=10&max_length=40"

# 纯文本 / GBK / JS / JSONP
curl "http://localhost:8080/v2?encode=text&charset=gbk"
curl "http://localhost:8080/v2?encode=js&select=.hitokoto"
curl "http://localhost:8080/v2?callback=demo.cb"

# 携带个人 API Key：优先返回该用户收藏中符合筛选的句子，无匹配则正常随机
curl "http://localhost:8080/v2?key=hkg_xxx&c=a&min_length=5&max_length=30"
curl -H "X-API-Key: hkg_xxx" "http://localhost:8080/api/v1/quote"
```

`/v2` 与 `/api/v1/quote` 行为一致。错误响应在 `/v2` 保持官方一言的 `status/message/data/ts` 结构。API Key 可通过查询参数 `key`（或 `api_key`）、`X-API-Key` 请求头或 `Authorization: Bearer <key>` 提供；提供无效密钥返回 401。后台开启 `api.require_key` 后必须提供有效密钥，否则返回 401。密钥仅在生成时完整显示一次，数据库只保存 SHA-256 哈希与展示前缀，重新生成会使旧密钥立即失效。

账户、第三方登录、API Key 与后台接口：

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| `GET` | `/api/v1/setup/status` | 否 | 是否仍需初始化首个超级管理员 |
| `POST` | `/api/v1/setup` | 否 | 仅在零用户时创建首个超级管理员并返回 JWT |
| `POST` | `/api/v1/auth/register` | 否 | 注册普通用户并返回 JWT（关闭注册时拒绝） |
| `POST` | `/api/v1/auth/login` | 否 | 登录并返回 JWT |
| `GET` | `/api/v1/auth/oauth/providers` | 否 | 获取可用第三方登录渠道 |
| `GET` | `/api/v1/auth/oauth/start/:provider` | 否 | 发起 OauthGo 登录（支持 `?next=/path`） |
| `GET` | `/api/v1/auth/oauth/callback` | 否 | OauthGo 回调，成功后跳转前端 `/oauth/callback` |
| `GET` | `/api/v1/auth/me` | Bearer | 当前用户（含 `role`） |
| `GET` | `/api/v1/auth/api-key` | Bearer | 查看是否已创建 API Key 及前缀 |
| `POST` | `/api/v1/auth/api-key` | Bearer | 生成或重新生成 API Key（完整密钥仅返回一次） |
| `DELETE` | `/api/v1/auth/api-key` | Bearer | 撤销 API Key |
| `GET` | `/api/v1/favorites` | Bearer | 收藏列表 |
| `POST` | `/api/v1/favorites` | Bearer | 收藏句子，重复请求幂等 |
| `DELETE` | `/api/v1/favorites/:uuid` | Bearer | 取消收藏 |
| `GET` | `/api/v1/admin/settings` | 超级管理员 | 获取全部系统设置（含只读系统信息） |
| `PUT` | `/api/v1/admin/settings` | 超级管理员 | 批量校验并保存设置，运行时生效 |
| `GET` | `/api/v1/admin/users` | 超级管理员 | 用户列表及收藏、API Key、OAuth 绑定概况 |
| `POST` | `/api/v1/admin/quotes/sync` | 超级管理员 | 立即同步句子包并重新加载内存索引 |

OauthGo 配置示例：在 `https://o.1v.fit` 创建应用并获取 AppID / AppKey，将 `https://你的域名/api/v1/auth/oauth/callback` 加入应用回调白名单，然后在后台“第三方登录（OauthGo）”中填写并启用，或在 `.env` 中配置 `OAUTH_APPID`、`OAUTH_APPKEY` 等环境变量。首次通过第三方登录且在本地没有绑定账户时，会自动创建一个普通用户并绑定该第三方身份；如果系统尚无任何用户，第三方登录回调会引导先前往 `/setup`。

其他公开接口：`GET /api/v1/categories`、`GET /api/v1/sentences/:uuid`、`GET /api/v1/stats`、`GET /healthz`。

## 验证

```bash
go vet ./...
go test ./...
go build ./cmd/hitokotogo

cd web
npm run typecheck
npm run build
```

测试覆盖 JWT 签发/过期/篡改、句子筛选与收藏优先选择、更新包路径校验与版本保护、SQLite 自动迁移、`/setup` 首个超级管理员、注册登录、后台设置校验与运行时生效、API Key 收藏优先/撤销、OauthGo 第三方登录回调、鉴权、幂等收藏以及文本/GBK/JS/JSONP 输出。

## Docker

```bash
export JWT_SECRET="$(openssl rand -base64 48)"
docker compose up --build -d
```

镜像使用 Node 24 构建 React 前端、Go 1.27 将前端内嵌进静态后端，最终镜像只保留可执行文件和系统运行依赖，并以非 root 用户运行。默认 SQLite 数据挂载在 `./data`；接入外部 MySQL/PostgreSQL 时覆盖 `DATABASE_DRIVER` 与 `DATABASE_DSN` 即可。

GitHub Actions 生成的发布包同样只包含 `hitokotogo` / `hitokotogo.exe` 与 `.env.exp`，不再附带独立的 `web/dist` 或 `frontend` 目录。

## 句子包更新安全

更新时先下载到 `data/.bundle-*` 暂存目录并校验版本、分类 key、句子 JSON 数组与路径范围，全部通过后才替换本地文件，版本文件最后提交。失败时保留现有可加载的数据，损坏的本地句子文件会在启动时强制重新下载修复。

## License

MIT
