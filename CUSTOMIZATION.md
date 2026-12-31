# Tailscale Custom Fork 说明与维护指南

本文档汇总本仓库（`feature/custom` 分支）相对于上游 [tailscale/tailscale](https://github.com/tailscale/tailscale) 的**全部定制特性**、**GitHub Actions 自动化配置（含 `WORKFLOW_PAT` 权限设置）**以及**本地同步/解冲突流程**。

---

## 一、分支架构与设计原则

```text
upstream/main (tailscale/tailscale)
   │  同步（fast-forward）
   ▼
  main           ── 与上游 main 100% 一致（无定制提交、无 merge 提交）

upstream tag（如 v1.104.7 / v1.106.3）
   │
   ▼
feature/custom   ── 默认分支：上游 release tag + 定制代码 + 文档 + 自定义 Workflows
   ▲
   └── 当前基线直接由根目录 VERSION.txt 决定（如 1.104.7 -> v1.104.7）
```

* **`feature/custom`（GitHub 默认分支）**：唯一的定制开发与发布分支。始终基于某一个上游 release tag，升级上游版本时通过 `git rebase --onto <新tag> v$(cat VERSION.txt)` 只重放定制提交。
* **`main`**：纯上游镜像分支，严禁提交任何定制代码或自定义 workflow。由于与上游无分叉，GitHub 网页点击 **Sync fork** 即可纯快进（fast-forward）同步。

---

## 二、已集成的自定义特性

| 特性 | 说明 | 主要涉及文件 |
| :--- | :--- | :--- |
| **强制走 DERP 中继 (`force-derp`)** | 新增 `tailscale debug force-derp` 开关，动态强制所有节点流量走 DERP，禁用直连 UDP 与 NAT 打洞 | `cmd/tailscale/cli/debug_forcederp.go`、`ipn/ipnlocal/forcederp.go`、`ipn/localapi/debug_forcederp.go`、`wgengine/magicsock/forcederp.go`、`wgengine/magicsock/endpoint.go`、`wgengine/magicsock/magicsock.go` |
| **默认启用 `--no-logs-no-support`** | `tailscaled` 默认开启 `--no-logs-no-support=true`，无需额外加参即可禁用外部日志与遥测上传 | `cmd/tailscaled/tailscaled.go` |
| **显式帮助与 `tailscaled debug` 用法** | `tailscaled --help` 显式列出 `install-system-daemon`、`uninstall-system-daemon`、`debug`；无参运行 `tailscaled debug` 打印用法 | `cmd/tailscaled/tailscaled.go`、`cmd/tailscaled/debug.go` |
| **跨平台系统服务安装与参数透传** | 为 Linux 增加原生的 `systemd` 服务安装/卸载支持，并在 Linux / macOS / Windows 上支持向守护进程透传启动参数 | `cmd/tailscaled/install_linux.go`、`cmd/tailscaled/install_darwin.go`、`cmd/tailscaled/install_windows.go` |
| **独立构建 `derper`** | Release 流水线同步交叉编译并打包 `linux/amd64` 架构的 `derper` 中继服务端 | `.github/workflows/build-and-test.yml` |
| **`derper` 白名单文件 (`-verify-client-file`)** | 新增 `-verify-client-file` 参数，指定包含允许连接的 nodekey 文件（每行一个，支持 `#` 注释和空行），仅放行列表内的非 mesh 客户端 | `cmd/derper/derper.go`、`derp/derpserver/verifyclientfile.go`、`derp/derpserver/derpserver.go` |

### 1. Force DERP Relay (`force-derp`) 使用方法

```bash
# 开启强制 DERP 中继（禁用直连 UDP 和 NAT 打洞）
tailscale debug force-derp true

# 恢复默认行为（允许 NAT 打洞和 P2P 直连）
tailscale debug force-derp false

# 查询当前是否处于 force-derp 模式
tailscale debug force-derp
```

**实现机制**：
* 开启时立即清空现有直连路径缓存（`bestAddr`）。
* 停止向控制平面（Coordination Server）上报本地 UDP endpoint，防止对端尝试直连。
* 覆写 WireGuard 路径选择逻辑，出站流量严格走 DERP 中继地址。
* 丢弃入站直连 UDP 流量并抑制收发 disco 打洞探测包。

### 2. 默认 `--no-logs-no-support`

* 不带参数直接启动 `tailscaled` 即自动禁用日志上报和遥测。
* 若临时需要上报日志，可显式传入 `--no-logs-no-support=false`。

### 3. 系统服务安装与参数透传

* `tailscaled --help` / `tailscaled help` 会完整显示隐藏子命令说明：
  * `install-system-daemon [flags]`：在 Linux (`systemd`)、Windows (SCM) 或 macOS (`launchd`) 注册并启动系统服务，支持透传参数（例如 `-statedir=/data/tailscale`、`--port=41641`）。
  * `uninstall-system-daemon`：停止并卸载系统服务。
  * `debug`：内置网络诊断工具（`--ifconfig`、`--monitor`、`--derp`、`--get-url`）。

### 4. `derper` 客户端白名单文件（`-verify-client-file`）

```bash
# allowed-nodes.txt 示例（支持空行和 # 注释）：
# nodekey:0123456789abcdef...
# nodekey:fedcba9876543210...

derper -verify-client-file=/path/to/allowed-nodes.txt
```

* 文件每行一个 `nodekey:<64位十六进制>`，自动忽略空行、首尾空白及 `#` 开头的注释行。
* 任一行格式非法时 `derper` 启动会直接报错并退出（提示具体行号）。
* 若文件为空（或仅含注释），则拒绝所有非 mesh 客户端连接；受信任的 mesh peer 依然免检。
* 可与 `-verify-clients` / `-verify-client-url` 同时使用（需通过全部启用的校验）。

---

## 三、首次配置：GitHub Secret `WORKFLOW_PAT`（必读）

因为 `.github/workflows/upgrade-upstream.yml` 和 `.github/workflows/release-custom.yml` 存放在 `feature/custom` 分支中，每次自动 rebase 都会把包含 `.github/workflows/` 的提交重放为新的 commit SHA。

GitHub 出于安全限制，**禁止默认的 `GITHUB_TOKEN` 推送任何修改 `.github/workflows/` 的提交**。因此必须配置一个最小权限的 **Fine-grained PAT**，并在仓库 Secrets 中命名为 **`WORKFLOW_PAT`**：

1. 打开 GitHub 右上角头像 → **Settings → Developer settings → Personal access tokens → Fine-grained tokens → Generate new token**。
2. **Repository access**：选择 `Only select repositories` → 仅勾选当前 `tailscale` Fork 仓库。
3. **Repository permissions**：仅将以下两项设为 **Read and write**（其余保持 `No access`）：
   * **Contents**：`Read and write`
   * **Workflows**：`Read and write`
4. 生成并复制 Token，打开本仓库的 **Settings → Secrets and variables → Actions → New repository secret**：
   * **Name**：`WORKFLOW_PAT`（必须与此处完全一致）
   * **Secret**：粘贴刚才生成的 Token

> 注：如果仅使用 `Release Custom Tailscale`（不运行自动 rebase），默认 `GITHUB_TOKEN` 即可工作；但要运行 `Upgrade Upstream Tag & Release` 自动强推分支，必须配置 `WORKFLOW_PAT`。

---

## 四、GitHub Actions 自动化工作流

### 1. 升级上游版本、验证并发版：`upgrade-upstream.yml`

* **入口**：**Actions → Upgrade Upstream Tag & Release → Run workflow**
* **输入参数**：
  * `tag`（可选）：目标上游 release tag（例如 `v1.106.3`）。**留空**时自动通过 GitHub API 获取 `tailscale/tailscale` 最新的正式 Release tag（避开 `-pre` 预发布版本）。
  * `auto_release`（默认 `true`）：全部测试和全平台构建通过并推送后，发布对应的 GitHub Release `<tag>-custom`。
* **严格执行顺序（`rebase → test → 全平台 build → push → upload releases`）**：
  1. **Rebase**：读取当前根目录 `VERSION.txt` 拼出旧基线 `v$(cat VERSION.txt)`，从上游强制拉取旧/新两个 tag 并执行 `git rebase --onto <新tag> <旧tag>`（启用 `diff3` 冲突标记）。
     * **若出现冲突**：**不会推送**。在 **Summary** 中输出 Markdown 冲突表格（冲突文件、冲突块数、可折叠 `diff3` diff 详情、本地解决命令），上传 `rebase-conflicts` artifact 并标红失败。
  2. **Test + 全平台 Build**（复用 `build-and-test.yml`，此时仍未推送 `origin`）：将 rebase 后的提交临时打包为 `rebased-bundle` artifact，在独立 runner 上先运行核心包 `go test`，通过后并行完成 4 平台（`linux/amd64`、`linux/arm64`、`darwin/arm64`、`windows/amd64`）与 `derper`（`linux/amd64`）编译。任一单测或任一平台编译失败，都会中止在推送之前，**绝不污染 `origin/feature/custom`**。
  3. **Push `feature/custom`**：只有上述全部测试与全平台构建均通过后，才用 `WORKFLOW_PAT` 配合 `--force-with-lease` 强推 `feature/custom` 到 `origin`。
  4. **Upload Releases**：若勾选了 `auto_release`，基于刚刚推送的 commit 创建或更新 Release `<tag>-custom` 并上传所有压缩包与 `sha256sums.txt`。

### 2. 单独测试与发版：`release-custom.yml`

* **入口**：**Actions → Release Custom Tailscale → Run workflow**（无必填参数）
* **适用场景**：在本地解决了 rebase 冲突并推送后，或者在当前基线上新增了定制提交需要重新发版时。
* **执行步骤**：复用 `build-and-test.yml` 读取 `feature/custom` 的 `VERSION.txt`，运行单测、并行编译 4 平台 + `derper`、生成 `sha256sums.txt` 并发布或更新 `<tag>-custom`。

---

## 五、本地开发与手动解冲突流程

### 1. 日常功能开发与验证

```bash
git switch feature/custom
git pull origin feature/custom

# 运行定制相关的单元测试
go test ./wgengine/magicsock/... ./cmd/tailscaled/... ./cmd/tailscale/cli/... ./ipn/localapi/...

# 跨平台编译检查
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o /dev/null ./cmd/tailscaled
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o /dev/null ./cmd/tailscaled
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o /dev/null ./cmd/tailscaled
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/tailscaled
```

> 切勿使用 `git add .`，避免误提交本地工具文件（如 `mise.toml`、`out/`）。

### 2. 当 Action 报 rebase 冲突时，如何在本地处理

```bash
git fetch origin
git fetch upstream --tags --force
git switch feature/custom

# 使用 --onto 只迁移你自己的提交（切勿省略后面的 v$(cat VERSION.txt)）
git rebase --onto <新tag> "v$(tr -d '[:space:]' < VERSION.txt)"
```

使用 `diff3` 冲突格式时的判断口诀：
* `|||` 到 `===`：修改前的旧基线代码；
* `|||` 对比 `===`：找出**你真正改了什么**；
* `|||` 对比 `<<<`：看清**上游新版本改了什么**（如新增函数参数、删除旧变量等）；
* 以 `<<<` 上游新版代码为底，只把你真正新增/修改的逻辑接上去即可。

解决全部冲突并验证通过后推送：
```bash
git add <冲突文件>
git rebase --continue
go test ./wgengine/magicsock/... ./cmd/tailscaled/... ./cmd/tailscale/cli/... ./ipn/localapi/...
git push --force-with-lease origin feature/custom
```
推送完成后，直接去 GitHub **Actions → Release Custom Tailscale → Run workflow** 即可自动完成编译和发版。

### 3. 保持 `main` 与上游同步

* **网页端**：直接在仓库主页点击 **Sync fork**（由于 `main` 无定制提交，会直接 fast-forward，不会产生 merge 提交）。
* **命令行**：
  ```bash
  git fetch upstream
  git push origin refs/remotes/upstream/main:refs/heads/main
  ```
