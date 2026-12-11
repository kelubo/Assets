# Assets 固定资产管理系统 · Linux 部署包

后端 API：Go 单二进制（纯静态，`CGO_ENABLED=0`，无 libc 依赖）。
前端源码：Vue3 + Element Plus + Vite，仅存于 git 仓库；部署包不含源码，在服务器临时目录编译后只保留产物。

## 包内容

```
assets/
├── bin/assetsd                  # Linux 二进制（主程序）
├── configs/config.yaml          # 配置（需填数据库密码）
├── deployment/
│   ├── mysql/init.sql           # 建库脚本（库已建过可跳过）
│   ├── nginx/assets.conf        # Nginx：Assets location 片段（snippets/assets.conf，被默认站点 include）
│   ├── smoketest.py             # 端到端连调脚本
│   └── cleanup.sql              # 连调测试数据清理
├── start.sh                     # 前台启动脚本
├── assetsd.service              # systemd 服务单元（可选）
└── README-DEPLOY.md             # 本文件
```

> 当前仅提供 Linux amd64（x86_64）包，包内二进制为静态编译（`CGO_ENABLED=0`），无 libc 依赖。ARM 包暂不提供。

## 服务器目录总览

```
/opt/assets/                  # 后端运行时（tar 解包到此）
├── bin/assetsd               # 后端二进制
├── configs/config.yaml       # 配置（含真实密码，禁止入库）
├── deployment/               # 建库 / Nginx 配置 / 连调脚本
├── start.sh / assetsd.service
└── README-DEPLOY.md

/opt/assets/web/              # 前端构建产物（dist/* 直接放这里）
├── index.html
├── index-xxxx.js             # Vite 扁平化产物（assetsDir: ''，无 assets/ 子目录）
└── index-xxxx.css

/etc/nginx/sites-enabled/default         # Ubuntu 自带默认站点，作唯一入口（原地加两行 include）
/etc/nginx/snippets/cmdb.conf            # 从 CMDB 仓库 nginx/cmdb.conf 复制（CMDB location 片段）
/etc/nginx/snippets/assets.conf          # 从 deployment/nginx/assets.conf 复制（Assets location 片段）
/etc/systemd/system/assetsd.service      # 从 assetsd.service 复制
```

> 前端源码不放在 `/opt/assets/`；构建在 `/tmp/assets-build` 临时目录完成，产物复制后删除。
> Nginx：单 IP + 80 端口靠路径分流，复用 Ubuntu 默认站点 `sites-enabled/default`（已是 default_server + 欢迎页）作唯一入口，
> `http://192.168.4.19/cmdb/` → CMDB、`http://192.168.4.19/assets/` → Assets；CMDB 与 Assets 各是 location 片段，被 default include。

## 一、部署步骤

### 1. 上传并解压

```bash
tar -xzf assets-deploy-linux-amd64.tar.gz -C /opt/
cd /opt/assets
chmod +x bin/assetsd start.sh
```

包内顶层目录就是 `assets/`，解压后直接得到 `/opt/assets/`，与 systemd 单元路径一致。
旧的 `/opt/assets-deploy/` 可保留观察一段时间，确认新路径无误后再移除。

### 2. 改配置（必做）

```bash
vi configs/config.yaml
```

必须改的两处：

- **数据库密码**：`dsn` 里的 `CHANGE_ME` 换成真实 MySQL 密码
  ```
  dsn: "root:真实密码@tcp(192.168.4.100:3306)/assets?charset=utf8mb4&parseTime=True&loc=Local"
  ```
- **测试账号密码哈希**：`password_hash` 目前是连调用测试哈希，正式使用必须换。
  生成新哈希（明文从标准输入喂进去）：
  ```bash
  echo -n '你的新密码' | ./bin/assetsd -hash-password
  ```
  把输出整串替换到 `password_hash`。

`listen` 默认 `0.0.0.0:8085`，若前端用 Nginx 反代且只在本机，可改回 `127.0.0.1:8085` 更安全。

### 3. 建库（若已建好可跳过）

数据库已在 `192.168.4.100` 建好并验证通过的，跳过此步。否则：

```bash
mysql -h 192.168.4.100 -u root -p < deployment/mysql/init.sql
```

### 4. 启动

前台（先看日志）：

```bash
./start.sh
```

看到 `Assets 启动完成` 即成功。按 `Ctrl+C` 停止。

后台（systemd，推荐）：

```bash
sudo cp assetsd.service /etc/systemd/system/
sudo vi /etc/systemd/system/assetsd.service   # 确认 WorkingDirectory/ExecStart 路径
sudo systemctl daemon-reload
sudo systemctl enable --now assetsd
sudo systemctl status assetsd
sudo journalctl -u assetsd -f                  # 看日志
```

## 二、前端构建与 Nginx

前端源码只在 git 仓库，部署包不携带。在服务器的临时目录构建，产物复制到 `/opt/assets/web/` 后删除源码：

```bash
# 服务器能读 GitHub 时：
git clone git@github.com:kelubo/Assets.git /tmp/assets-build
cd /tmp/assets-build/web
yarn install
yarn build
mkdir -p /opt/assets/web
cp -r dist/* /opt/assets/web/
rm -rf /tmp/assets-build

# 若服务器无 GitHub 读权限：把仓库 web/ 目录临时上传到 /tmp/assets-build/web，
# 然后从上面的 yarn install 一步继续，构建完同样删除 /tmp/assets-build。
```

> 若服务器没有 yarn：Node 22 可用 `corepack enable && corepack prepare yarn@1.22.22 --activate`；
> 或按系统方式安装 Yarn 1.x。`yarn install` 会生成 `yarn.lock`，把它提交回仓库即可锁定依赖版本。

Nginx 约定：单 IP（`192.168.4.19`）+ 80 端口靠**路径前缀**分流。直接复用 Ubuntu 自带的默认站点 `sites-enabled/default` 作唯一入口（它已是 `listen 80 default_server`、根路径给 nginx 欢迎页），在它的 server 块内 include CMDB 与 Assets 两个 location 片段。不用删默认站点、也不用重建欢迎页。

**首次部署**（默认站点原地改，这里放 Assets 片段）：

```bash
# 1) 放 CMDB 与 Assets 的 location 片段（各来自对应仓库）
sudo mkdir -p /etc/nginx/snippets
sudo cp <CMDB仓库>/deployment/nginx/cmdb.conf      /etc/nginx/snippets/cmdb.conf
sudo cp /opt/assets/deployment/nginx/assets.conf     /etc/nginx/snippets/assets.conf

# 2) 在 Ubuntu 默认站点的 server { } 内加两行 include
sudo cp /etc/nginx/sites-available/default /etc/nginx/sites-available/default.bak
sudo vi /etc/nginx/sites-available/default
#   include /etc/nginx/snippets/cmdb.conf;
#   include /etc/nginx/snippets/assets.conf;
sudo nginx -t && sudo nginx -s reload
```

> 参考模板：CMDB 仓库 `deployment/nginx/default.conf.example`（= Ubuntu 默认站点 + 两行 include）。

**以后 Assets 升级**：只替换自己的片段即可，默认站点不用动：

```bash
sudo cp /opt/assets/deployment/nginx/assets.conf /etc/nginx/snippets/assets.conf
sudo nginx -t && sudo nginx -s reload
```

访问 `http://192.168.4.19/assets/`；CMDB 在 `http://192.168.4.19/cmdb/`。根路径 `/` 显示 nginx 默认欢迎页。

> 为什么是片段：IP 直访无域名可区分，nginx 先按 `listen`+`server_name` 选 server、再在选中的 server 内匹配 location，两个独立 server 无法靠 `/cmdb/`、`/assets/` 分流。所以直接复用系统自带的 `default_server`，把各项目的 location 写成片段由它 include，新增项目同理加一行 include。
>
> 默认站点的欢迎页 `root` 用 Ubuntu 自带值 `/var/www/html`（RHEL/CentOS 为 `/usr/share/nginx/html`，按系统调整）；本方案不删 `sites-enabled/default`，因为它正是我们复用的入口。

核心路由（详见 `deployment/nginx/assets.conf`；Vite 已扁平化，无 `/assets/assets/` 双层路径）：

```nginx
location ^~ /assets/ {
    alias /opt/assets/web/;
    try_files $request_filename /assets/index.html;   # 静态文件用 $request_filename；SPA fallback
}

location ^~ /api/ {
    proxy_pass http://127.0.0.1:8085;      # 末尾不要加 /，保留 /api/v1 前缀
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

**一个必须注意的点**（照搬 CMDB 配置时最容易踩）：

- **alias 下不能用 `$uri`**：`root` 场景下 `try_files $uri` 正确；但 Assets 在 `/assets/` 子路径用 `alias`，`$uri` 带 `/assets/` 前缀会被再次拼到 alias 路径后（nginx ticket 97），导致 JS/CSS 全部 404。所以用 `$request_filename`，fallback 参数 `/assets/index.html` 是 URI、会重新走 location 匹配。CMDB 的 `/cmdb/` 配置同理（其静态资源 location 也用 `$request_filename`）。

访问 `http://192.168.4.19/assets/`（CMDB 在 `/cmdb/`）。前端请求走同源 `/api/v1`，无需 CORS。
后端 8085 端口建议只监听 `127.0.0.1`，由 Nginx 反代。

## 三、连调验证

服务起来后，另一终端执行（需 Python 3）：

```bash
python3 deployment/smoketest.py --base http://127.0.0.1:8085
```

**2026-12-10 真机验证**：在 `cmdb` 服务器（数据库 `192.168.4.100:3306/assets`，服务 `127.0.0.1:8085`）实跑，**27 通过 / 0 失败**。

脚本跑：健康检查 → 登录 → 码值 CRUD → 编号预演 → 登记 00 档和 03 档资产 → 列表/过滤 → 报废 → 引用拒删，共 27 项断言。测试哈希对应口令为 `Admin@123456`（脚本内已用字节拼接写入，直接跑即可）——连调专用，验证完按第 2 步改掉。

序号按「公司码 + 分类码」共用流水，不按密级档位分池：第一台 `99-990100`，第二台（03 档）`99-990203`。重跑前先按下面命令清理，否则序号会从上次续、测试码值也可能被引用。

测试写入用专用码值 `99-` / `99`，连调后清理：

```bash
mysql -h 192.168.4.100 -u root -p < deployment/cleanup.sql
```

> 资产业务铁律是"永不删除"，正常业务走报废改状态；连调测试数据不是真实资产，用 cleanup.sql 按测试码值精准清除，不经过 API。

## 四、API 一览

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/health` | 健康检查 |
| GET | `/api/v1/auth/status` | 认证状态 |
| POST | `/api/v1/auth/login` | 登录（`username`/`password`）→ 返回 token |
| POST | `/api/v1/auth/logout` | 登出 |
| GET | `/api/v1/auth/me` | 当前用户 |
| GET/POST | `/api/v1/companies` | 公司码值列表/新增 |
| PUT/DELETE | `/api/v1/companies/{id}` | 公司改名/删除 |
| GET/POST | `/api/v1/categories` | 分类码值列表/新增 |
| PUT/DELETE | `/api/v1/categories/{id}` | 分类改名/删除 |
| GET | `/api/v1/grades` | 密级四档（只读） |
| GET/POST | `/api/v1/assets` | 资产列表（可 `?status=报废`）/登记 |
| POST | `/api/v1/assets/{id}/scrap` | 报废（只改状态） |
| POST | `/api/v1/code/preview` | 编号预演（不落库不占号） |

除 health/auth 外均需 `Authorization: Bearer <token>`。

## 五、常见问题

- **启动报"连接数据库失败"**：检查 DSN 密码、4.100 是否可达、`assets` 库是否存在。
- **登录 401**：确认 `password_hash` 与口令匹配（用 `-hash-password` 重新生成）。
- **跨域**：前端另域名访问时在 Nginx 层加 CORS 头，或前后端同域走路径路由。
