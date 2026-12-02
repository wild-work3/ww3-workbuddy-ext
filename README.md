# ww3-workbuddy-ext

ww3 **WorkBuddy 双区渠道插件** —— 扫码登录（设备流 state 轮询），国内版与国际版共用一套实现。

| 项 | 值 |
|---|---|
| 插件 ID | `workbuddy` |
| 插槽 | `model`（声明 `chat.generate`；W3-71 不再有插件 kind） |
| 命名空间前缀 | `workbuddy`（国内版）、`workbuddyai`（国际版） |
| 认证范式 | `device_poll`（[AUTH_FLOW.md](https://github.com/wild-work3/ww3-protocol/blob/main/docs/AUTH_FLOW.md)） |
| 协议 | IPC 协议 v1（`protocol: {min:1, max:1}`） |
| 运行形态 | 一请求一进程（`execution.control = call`、`conversation = call`），不常驻 |

## 构建

本仓**独立可构建**，协议依赖是 `require github.com/wild-work3/ww3-protocol v1.2.0` + 提交的 `vendor/`（克隆即可离线构建），不依赖 ww3 主仓、其他渠道插件或工作区脚本：

```bash
bash build.sh                              # → dist/workbuddy-ext.exe（本机平台）
bash build.sh --zip                        # 另打 dist/workbuddy-<version>-<os>-<arch>.zip
bash build.sh --zip --target linux/arm64   # 交叉编译（CI 用；本地日常不需要）
```

包名带平台后缀是**强制约定**：同一个版本号为 6 个平台各发一个包，注册文件的 `versions[].file`
靠它区分。单一可执行文件在各平台的形态：Windows `.exe`（PE/COFF）、Linux 无扩展名（ELF）、
macOS 无扩展名（Mach-O）。

## 自测

### 契约符合性（conformance）

```bash
# 下载预编译的 ww3-conformance（无需 Go）
curl -L -o ww3-conformance.exe \
  https://github.com/wild-work3/ww3-conformance/releases/latest/download/ww3-conformance-windows-amd64.exe

# B 层：仓库自带 conformance.json，全部打本地 mock 上游，零真实请求
./ww3-conformance.exe --exe dist/workbuddy-ext.exe --descriptor conformance.json \
  --out conformance-report --json-summary conformance-summary.json --print-snippet
```

### CLI 自测

```bash
./dist/workbuddy-ext.exe manifest --out -
./dist/workbuddy-ext.exe ping --data ./data
./dist/workbuddy-ext.exe accounts --data ./data --config '{"region":"workbuddy"}'
```

## 数据目录

集成运行时 core 给所有插件传同一个 `<安装根>/data` 根（W3-58）；独立运行时可通过 `--data` 指定，缺省 `$WW3_DATA`，再缺省 exe 所在目录：

```
<data>/auths/     凭据（与旧版 wild-work.exe 的 auths/ 格式可互换）
<data>/logs/      日志
<data>/stats/     插件自记流水（平铺 `plugin@workbuddy@YYYYMMDD.jsonl`）
```

凭据按区域分文件（`auths/workbuddy-<标识>.json` / `auths/workbuddyai-<标识>.json`）——
只按账号标识存会让两区凭据互相覆盖。

## 发布

发布包根只有可执行文件，不含 `manifest.json`（清单由 `manifest` 命令自报）；`dist/manifest.json` 仅供 CI/注册表使用。打 tag 触发 `.github/workflows/release.yml`：

1. **6 平台矩阵构建**（`windows`/`linux`/`darwin` × `amd64`/`arm64`，全在 `ubuntu-latest` 上交叉编译）；
2. 汇总发 GitHub Release（`workbuddy-<ver>-<os>-<arch>.zip` + `.sha256`）；
3. 下载最新版 `ww3-conformance`，对本机平台二进制跑契约校验（B 层，全打 mock）；
4. 生成注册表条目（每个平台一条 `versions[]`）并以 PR 形式提到
   [`ww3-ext-registry`](https://github.com/wild-work3/ww3-ext-registry)。

全平台构建/校验/提 PR **由本仓 CI 完成**，本地不做交叉编译；
`docs/渠道插件全平台发布说明.md` 属主程序工作区内部资料，**不随本仓发布**，构建方式以本仓 `build.sh --help` 为准。

注册表只强制要求 `repo` / `version` / `file` / `sha256`；准入摘要属**可选**信息，
第 3~4 步失败不会阻断发布（摘要只是让面板多显示一个徽章与能力矩阵）。

## 相关仓库与契约

以下仓库分别负责集成、契约、分发和可选自检，**本插件独立构建不依赖它们或其他插件**：

- [主程序 wild-work3](https://github.com/wild-work3/wild-work3)：gateway / core 与官方样板插件。
- [协议契约 ww3-protocol](https://github.com/wild-work3/ww3-protocol)：文档、Schema、样例及 Go 参考实现；本仓内置协议副本。
- [插件市场 ww3-ext-registry](https://github.com/wild-work3/ww3-ext-registry)：注册文件，也支持手动安装。
- [契约验证工具 ww3-conformance](https://github.com/wild-work3/ww3-conformance)：独立自检 CLI，摘要属可选发布信息。

- 插件协议：[`ww3-protocol/docs/PLUGIN_PROTOCOL.md`](https://github.com/wild-work3/ww3-protocol/blob/main/docs/PLUGIN_PROTOCOL.md)
- 对话流式契约：[`IPC_CHAT.md`](https://github.com/wild-work3/ww3-protocol/blob/main/docs/IPC_CHAT.md)
- CLI 契约：[`PLUGIN_CLI.md`](https://github.com/wild-work3/ww3-protocol/blob/main/docs/PLUGIN_CLI.md)
- Go SDK / 参考实现：[`ww3-protocol`](https://github.com/wild-work3/ww3-protocol)
