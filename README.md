# Assets 固定资产管理系统

独立固定资产管理系统，从 CMDB 拆出的资产模块。Go 后端 + Vue3 前端（前端工程见 `web/`，源码已就绪，在服务器上编译）。

> 建库脚本：`deployment/mysql/init.sql`（5 张表，密级四档种子已启用）
> 策划背景见 CMDB 仓库 `docs/固定资产系统拆分规划.md`

## 目录结构

```
Assets/
├── cmd/assetsd/          # 后端主程序入口
├── internal/
│   ├── api/              # HTTP 路由与 handler
│   ├── auth/             # 认证：Provider 抽象 + local 实现 + PBKDF2 + 会话
│   ├── code/             # AssetCodeGenerator 编号生成
│   ├── config/           # YAML 配置
│   └── store/            # MySQL 数据访问
├── configs/config.yaml   # 配置示例（含测试账号）
├── deployment/
│   ├── mysql/            # 建库脚本
│   ├── linux/            # 后端部署包说明与服务单元
│   └── nginx/            # /assets/ 静态路由 + /api/ 反代配置
├── web/                  # Vue3 + Element Plus 前端源码（服务器 yarn build）
│   └── src/              # 登录 / 码值管理 / 资产台账 / 报废
└── go.mod
```

## 编译与运行

```bash
go build -o assetsd ./cmd/assetsd
./assetsd -config configs/config.yaml
```

生成密码哈希（输出可填入 `configs/config.yaml` 的 `password_hash`）：

```bash
echo -n '你的明文密码' | ./assetsd -hash-password
```

**测试账号**：`admin` / `Admin@123456`（仅本地验证用，部署前务必改密码）。

修改 `configs/config.yaml` 的 `mysql.dsn` 指向实际数据库（当前示例为 `192.168.4.100:3306/assets`）。

## 编号规则

`编号 = 公司码 + 分类码 + 序号 + 密级档位码`

- 公司码 `01-`（自带连字符）、分类码 `01`、序号 1–9 补零成 `01`–`09`、10 起不补、密级码 `00`
- 例：`01-` + `01` + `01` + `00` = `01-010100`
- 序号取自 `asset_code_seq` 计数器，事务内 `SELECT ... FOR UPDATE` 行锁取号，杜绝并发撞号
- `asset_code` 有唯一索引兜底
- 报废只改 `usage_status`，不删除记录，序号不回退

## 密级四档（建档锁定）

| 码 | 名称 | 说明 |
|---|---|---|
| `00` | 非涉密 | 普通联网办公 |
| `01` | 中间转换 | 中转机 |
| `02` | 内部工作 | 不联网，不算涉密资产 |
| `03` | 涉密专用 | 须填 `secret_level`（绝密/机密/秘密），不进编号 |

四档是"使用环境/网络域分类"，不是法定密级；系统只记录、不替用户定密。

## API 一览

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/health` | 健康检查 |
| GET | `/api/v1/auth/status` | 认证状态 |
| POST | `/api/v1/auth/login` | 登录，返回 token |
| POST | `/api/v1/auth/logout` | 注销 |
| GET | `/api/v1/auth/me` | 当前用户 |
| GET/POST | `/api/v1/companies` | 公司码值列表/新增 |
| PUT/DELETE | `/api/v1/companies/{id}` | 修改/删除公司码值（锁定或已引用拒绝） |
| GET/POST | `/api/v1/categories` | 分类码值列表/新增 |
| PUT/DELETE | `/api/v1/categories/{id}` | 修改/删除分类码值 |
| GET | `/api/v1/grades` | 密级四档（只读） |
| GET/POST | `/api/v1/assets` | 资产列表（可按 `?status=` 过滤）/新增（自动生成编号） |
| POST | `/api/v1/assets/{id}/scrap` | 报废（只改状态，不删除） |
| POST | `/api/v1/code/preview` | 编号预演（不落库、不占号） |
| GET/POST | `/api/v1/warranties` | 硬件维保台账列表/新增 |
| GET/PUT/DELETE | `/api/v1/warranties/{id}` | 维保详情/修改/删除 |

除 health / auth status / login 外均需 `Authorization: Bearer <token>`。

## 认证设计（预留 LDAP）

`auth.Provider` 接口隔离认证后端：

- `local`（当前）：配置中 PBKDF2 哈希校验
- `ldap`（预留）：`LDAPProvider` 已占位，IAM 阶段 A 落地后实现 bind 校验，业务代码不动

业务层只依赖接口，切换后端不碰 API / store / code。

## 数据边界

固定资产台账只记"物的固有属性与权属"，**不存 IP/MAC/VLAN 等运行时配置**（属 CMDB，需要时从 CMDB 读）。

## 服务器路径约定

- 后端运行时与源码：`/opt/assets/`（包内 `assets/` 顶层目录解压到 `/opt/`）
- 前端源码不落服务器：在 `/tmp/assets-build` 临时构建，产物复制到 `/opt/assets/web/`（`dist/*` 直接放这里）后删除临时目录；Vite `assetsDir: ''` 扁平化，产物是 `index.html` + `index-xxxx.js/css`，无 `assets/` 子目录
- Nginx：单 IP（`192.168.4.19`）+ 80 端口靠路径前缀分流，直接复用 Ubuntu 默认站点 `sites-enabled/default`（已是 `listen 80 default_server` + 欢迎页）作唯一入口，在其 server 块内 include 各项目 location 片段。CMDB 仓库 `deployment/nginx/cmdb.conf` → `/etc/nginx/snippets/cmdb.conf`（`/cmdb/` 前端 + 反代 8089）；Assets 仓库 `deployment/nginx/assets.conf` → `/etc/nginx/snippets/assets.conf`（`/assets/` alias `/opt/assets/web/` + `/api/` 反代 `127.0.0.1:8085`）。访问 `http://192.168.4.19/cmdb/` 与 `/assets/`；新增项目写个 location 片段丢进 `snippets/`，在 default 加一行 include 即可（模板见 CMDB 仓库 `deployment/nginx/default.conf.example`）。不用删默认站点、也不用重建欢迎页
- 详见 `deployment/linux/README-DEPLOY.md` 与 `deployment/nginx/`

## 当前状态与待办

- [x] Go module + 骨架（cmd/assetsd + internal 分层）
- [x] 本地登录 + LDAP provider 抽象 + PBKDF2
- [x] AssetCodeGenerator（FOR UPDATE 堵并发 + 事务 + 唯一索引兜底）
- [x] 码值管理 CRUD（建档锁定、已引用拒删）
- [x] 资产登记 / 列表 / 报废
- [x] 单元测试 + 编译验证
- [x] 真机端到端连调（2026-12-10，27 项断言全通过）
- [x] `web/` Vue3 前端工程（登录 / 码值 / 资产登记 / 列表 / 报废）
- [x] Nginx 部署配置（location 片段，被 Ubuntu 默认站点 include；Vite 产物扁平化）
- [ ] 从 CMDB 迁移码值与资产数据（并行期后）
- [x] 远程仓库 `git@github.com:kelubo/Assets.git`（origin/main，私有）

## 验证情况

- `go build ./cmd/assetsd`：通过
- `go vet ./...`：无告警
- `go test ./...`：auth / code 包全部通过
- 真机连调（2026-12-10，`cmdb` 服务器 `192.168.4.100:3306/assets`，服务 `127.0.0.1:8085`）：
  `deployment/smoketest.py` **27 通过 / 0 失败**，覆盖健康检查、登录、码值 CRUD、编号预演、
  00/03 档登记（03 档 `secret_level` 校验）、列表与中文状态过滤、报废、已引用码值拒删（409）。
  测试数据按 `deployment/cleanup.sql` 清理（资产禁删是业务铁律）。
- 前端：源码就绪，未在本地编译；在服务器临时目录执行 `yarn install && yarn build`，
  产物复制到 `/opt/assets/web/` 后删除源码，由 Nginx `/assets/`（alias）路由提供。
