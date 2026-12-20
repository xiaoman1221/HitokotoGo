# HitokotoGo

一个现代、轻量的一言服务。公开 API 提供分类、长度、文本/JS/JSONP 与 GBK 输出，账户系统使用 JWT，登录用户可以跨设备收藏句子。

## 技术栈

- **后端**：Go 1.27、Gin、GORM、JWT（HS256）、bcrypt
- **数据库**：SQLite（纯 Go 驱动，可无 CGO 交叉编译）、MySQL、PostgreSQL
- **前端**：React 19、TypeScript、Vite、Tailwind CSS v4、Zustand；首页、统计页与 Swagger 文档页保持原貌，同时保留登录、注册、收藏与退出登录（位于 `web/`）
- **数据**：一言句子包本地索引，启动时检查更新，可选定时同步

## 项目结构

```text
HitokotoGo/
├── cmd/hitokotogo/          # 服务入口、优雅关闭、定时更新
├── internal/
│   ├── auth/                # JWT 签发/校验、注册登录服务
│   ├── config/              # 环境变量与配置校验
│   ├── database/            # GORM 与 SQLite/MySQL/PostgreSQL 驱动
│   ├── httpapi/             # Gin 路由、中间件、处理器
│   ├── metrics/             # 请求计数与负载窗口
│   ├── model/               # User、Favorite 数据模型
│   ├── quote/               # 句子索引、筛选和事务化更新
│   └── repository/          # 用户与收藏的数据访问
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

访问 `http://localhost:8080`。原首页的排版、背景图、打字机与自动刷新行为，以及原统计页和文档页风格均保持不变；统计页仅增补请求趋势折线图与分类占比条。运行时配置由 `/api/v1/client-config` 提供给 React。用户管理入口为 `/login`、`/register` 和 `/favorites`，登录后首页会在当前句子旁显示收藏操作。

首次启动会从 `SENTENCES_URL` 下载句子包到 `data/`。数据库文件默认位于 `data/hitokotogo.db`。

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

数据库 DSN 示例：

```dotenv
# MySQL
DATABASE_DRIVER=mysql
DATABASE_DSN=user:password@tcp(mysql:3306)/hitokotogo?charset=utf8mb4&parseTime=True&loc=UTC

# PostgreSQL
DATABASE_DRIVER=postgres
DATABASE_DSN=host=postgres user=hitokotogo password=secret dbname=hitokotogo port=5432 sslmode=disable TimeZone=UTC
```

服务启动时通过 GORM `AutoMigrate` 创建并更新 `users`、`favorites` 表。

## API

可直接访问 `/docs` 查看 Swagger 接口文档，规范位于 `/openapi.yaml`。Swagger UI 资源随前端本地打包，不依赖运行时 CDN；规范覆盖句子、统计、运行时配置、JWT 账户与收藏接口。

```bash
# 随机一句（默认长度 0～30）
curl "http://localhost:8080/v2"

# 多分类 + 长度闭区间
curl "http://localhost:8080/v2?c=a&c=d&min_length=10&max_length=40"

# 纯文本 / GBK / JS / JSONP
curl "http://localhost:8080/v2?encode=text&charset=gbk"
curl "http://localhost:8080/v2?encode=js&select=.hitokoto"
curl "http://localhost:8080/v2?callback=demo.cb"
```

`/v2` 与 `/api/v1/quote` 行为一致。错误响应在 `/v2` 保持官方一言的 `status/message/data/ts` 结构。

账户与收藏接口：

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| `POST` | `/api/v1/auth/register` | 否 | 注册并返回 JWT |
| `POST` | `/api/v1/auth/login` | 否 | 登录并返回 JWT |
| `GET` | `/api/v1/auth/me` | Bearer | 当前用户 |
| `GET` | `/api/v1/favorites` | Bearer | 收藏列表 |
| `POST` | `/api/v1/favorites` | Bearer | 收藏句子，重复请求幂等 |
| `DELETE` | `/api/v1/favorites/:uuid` | Bearer | 取消收藏 |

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

测试覆盖 JWT 签发/过期/篡改、句子筛选、更新包路径校验与版本保护、SQLite 自动迁移、注册登录、鉴权、幂等收藏以及文本/GBK/JS/JSONP 输出。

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
