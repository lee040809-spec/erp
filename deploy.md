# 部署指南

## 图纸随程序目录迁移（Windows 和 Linux）

在本机 .env 和打包用的 .env.production 中统一设置以下一行。

~~~dotenv
DRAWING_STORAGE_DIR=@exe/drawings
~~~

新版后端根据自身可执行文件的位置解析该配置，与启动命令所在目录无关。文件保存在磁盘上，不嵌入二进制或发布压缩包。数据库仅保存新图纸的标识及相关资料。

| 系统 | 后端程序示例 | 对应图纸根目录 |
| --- | --- | --- |
| Windows | F:/code/machining-erp-main/platform/go-server/bin/erp-server-memory.exe | F:/code/machining-erp-main/platform/go-server/bin/drawings/ |
| Linux | /opt/erp/erp-server | /opt/erp/drawings/ |

### 第一次升级和更换服务器

1. 在旧服务器的后端启动日志中找到 **Drawing storage directory**，记录实际目录。旧版 Linux 配置可能是 /var/lib/machining-erp/drawings，旧版 Windows 可能是 platform/go-server/data/drawings。以日志为准。先暂停上传和业务写入，备份数据库、图纸和工作目录中的 data/order-requests。
2. 将适合目标系统的新程序放到目标目录。将旧图纸根目录的**内容**复制到程序旁的 drawings/，保留两位子目录及原文件名。不要套成 drawings/drawings，不要补 PDF 扩展名。同名文件应核对 SHA-256，有差异先停下核实。不同主机即使共用数据库也不会自动共享文件。
3. 校验文件数和逐文件 SHA-256。仅让 ERP 运行账号读写 drawings/。Linux 默认示例可先用 sudo install -d -m 700 -o erp -g erp /opt/erp/drawings 创建目录，再以 erp 身份复制文件。程序本身和上级目录无需授予服务写权限。Windows 服务账号需要对 drawings 文件夹有修改权限。图纸仅通过有权限校验的 API 访问，禁止放在公开静态目录下。
4. 核对服务路径、数据库连接、图纸配置和订单提交记录目录。进程环境变量优先，其次是工作目录中生产用的 .env.production 或开发用的 .env，最后使用打包默认值。旧绝对路径仍可用，但会覆盖新默认值。需要随程序迁移时请改为 @exe/drawings。旧版本程序不识别此标记。跨系统要更换对应平台的二进制，图纸目录可直接复制。
5. 启动后核实日志中的实际图纸目录，抽查旧图纸预览和下载，再试传、重启和预览新图。验证完成前保留原文件。回退前先将新增文件同步回原目录，恢复原程序及绝对路径配置。

### 后续维护

升级仅替换程序和前端，切勿清空整个程序目录或使用会删除 drawings 的同步选项。定期将图纸与数据库一起备份到另一台机器。服务会检查图纸目录可写性，无法写入时启动报错。新空目录可写不代表旧图纸已经迁移。

使用 go run 开发时请显式指定持久化绝对路径，因为临时编译的程序会被清理。使用历史图纸迁移工具时，若采用 @exe/drawings，必须传入后端日志中的实际绝对路径，例如 -storage /opt/erp/drawings，避免误写到维护工具自己的目录。

## Linux x86-64 发布包

按 README 的步骤验证并构建前端，在 platform/go-server 中执行 go run ./cmd/package-linux -arch amd64。生产参数来自该目录的 .env.production，构建时嵌入后端二进制。打包工具只生成 Linux 包；可在 Windows 开发机上交叉编译。Go 编译工具链及前端依赖须预先安装。

本轮生成的是连接 platform_test 的测试部署包，不能当作已确认的正式生产数据源。SMTP_HOST 留空，暂不发送邮件。

将 releases 中的私有 tar.gz 通过安全渠道复制到云服务器，解压到 /opt/erp。不要把包或二进制提交 Git。创建非登录运行账号 erp，为其提供程序执行权限和图纸目录读写权限。前端文件需允许 Nginx 用户读取，后端程序仅由运行账号读取执行。

新建订单的本机防重记录存放在服务工作目录的 `data/order-requests/`。首次部署前，按实际服务账号创建目录，升级时保留，并与对应数据库一起备份。不同服务器各自保存记录，无法凭此阻止跨服务器同时建单。

```sh
sudo install -d -m 700 -o erp -g erp /opt/erp/data/order-requests
```

审核包内 erp.service、nginx-erp.conf 后，分别安装到系统服务和 Nginx 站点目录；不要覆盖整份 nginx.conf。示例已匹配 /platform/ 路径，并允许 25MB 请求以容纳最大 20MB 图纸。根据现有站点配置端口、域名和证书。

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now erp
sudo nginx -t
sudo systemctl reload nginx
sudo journalctl -u erp -n 50
```

部署后检查页面、`/api/platform/health`、登录和新旧图纸预览。用浏览器网络面板找到实际请求的 `pdf.worker*.mjs` 地址，运行 `curl -I "完整地址"`，确认返回 200 且 `Content-Type` 为 `text/javascript` 或 `application/javascript`。如果返回 HTML 或二进制类型，检查站点的静态文件路径与 `.mjs` 规则。若上传返回 413，检查每层代理的请求大小限制是否为表单预留空间。单份图纸仍限制为 20 MB。

程序已嵌入生产配置，无需另传 .env.production；有外部覆盖需要时，将该文件放在服务工作目录 /opt/erp，限制权限后重启服务。外部配置优先级高于嵌入默认值，系统环境变量优先级最高。

切换程序前备份数据库和图纸并核对结构升级，部署包不自动建表、迁移业务数据或复制图纸。旧 Windows 本地启动方式只是开发兼容入口，不再作为发布包提供。

### 合格与交货登记修改（2026-10-17）

升级此功能前先备份数据库，然后执行 `sql/019_production_record_changes.sql`（Go 服务目录内也提供同名 SQL）。只新增 `production_record_changes` 修改历史表，原表及原数据保持不变；也可用现有 production-flow-migrate 增量迁移工具，执行后会核对原列与原数据哈希。

在“办理零件 → 2 确认合格 / 3 登记交货”中，展开“查看 / 修改已登记记录”，选择记录修改数量、日期，修改原因始终必填。原记录编号、原始单价快照和费用关联保持不变；合格数量变更会重算订单数量以内的计产值数量及备用数量，日期变更更新相应月份的统计和关联费用归属。已结账月份无法直接改动。

修改记录与关联汇总在同一事务中保存。涉及已交货数量、批次投产上限、末道已完工数量或时间顺序冲突时，整次修改回退，不会只改一半。旧日期未知的交货累计记录可在核实原单据后补正日期，但不会自动拆成多次交货。

### 日常启动检查（2026-10-20）

日常启动默认只读取基础表，不执行自动建表或改表。网络读取超时不会被当成“表不存在”；连接和读取检查遇到短暂网络错误时最多尝试3次，账号、权限或缺表错误直接返回。首次初始化空库时，管理员可临时设置 `ERP_AUTO_MIGRATE=true` 创建核心表；业务表仍须按对应 SQL 迁移。不要在日常启动环境中保留该初始化开关。

双击 `start.bat` 由 Windows 独立运行 ERP。启动失败窗口会显示最近的后端错误和日志位置；启动器会等待后端有限重试完成。编译更新后使用 `stop.bat` 停止现有服务，再替换后端程序并重新启动。
