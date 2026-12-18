# Versta Desktop + Ogma TUI 极简发版计划（精简版）

## 精简原则

去掉所有首版不必要的复杂度：
- **不建 `homebrew-tap`**（Ogma 已有 `curl | sh` + `ogma update`，Versta 已有 `.dmg` + 应用内自更新，等以后有外部需求再补）；
- **不改 Ogma 现有 `release.yml`**（已有流水线自带打包、校验和 `install.sh` 冒烟，且 `curl` 下载不触发 macOS quarantine，无需折腾 CLI 二进制公证）；
- **发版 CI 不重复跑全套 S0/A0/A10/A12**（`main` 分支已有 `ci.yml` 兜底，发版只做构建、验签和上传 Draft）；
- **不刻意发假补丁版做升级演练**（本地已测过增量更新包，真实升级留到自然发下一版时顺手验证）。

---

## 最终发版流程

```mermaid
flowchart LR
  O1["Ogma: 改版本 + 写 docs/releases/v0.4.1.md\n推送 Tag v0.4.1"] --> O2["现有 release.yml 自动构建\n发布至 shqingda/ogma-releases"]
  O2 --> V1["Versta: 写 CHANGELOG.md\n推送 Tag v0.1.0"]
  V1 --> V2["新增极简 release.yml\nbundle-ogma.sh + mygo build -upload"]
  V2 --> V3["产出 Draft Release\n(.dmg + 签名更新包)\n手动抽查后 Publish"]
```

---

## Open Questions（仅 3 个必要确认）

> [!NOTE]
> 1. **Apple Developer 证书**：目前有现成的 Developer ID Application 证书吗？没有的话，Versta 首版先用 `-sign -`（ad-hoc 签名），工作流预留证书 Secret 判断，以后填上即可自动公证。
> 2. **Versta 更新私钥 `mygo-update.key`**：原私钥还能找到吗？找不到就直接 `go tool mygo keygen` 重生成一对新密钥，把新公钥写进 `mygo.config.ts`，私钥放进 GitHub Secret `MYGO_UPDATER_PRIVATE_KEY`（尚未发过版，零历史包袱）。
> 3. **Versta 仓库是否公开**：若 `shqingda/versta` 是私有仓，只需把 `mygo.config.ts` 的 `updates.github` 指向公开分发仓（如 `shqingda/versta-releases`）；若本身公开则直接发在本仓。

---

## Proposed Changes（极简清单）

### 1. Ogma TUI / CLI（零 CI 改动）
- #### [MODIFY] [package.json](file:///Users/shqingda/Projects/ogma/package.json) & [CHANGELOG.md](file:///Users/shqingda/Projects/ogma/CHANGELOG.md)
  - 版本号升为 `0.4.1`（或 `0.5.0`），补充变更记录。
- #### [NEW] `docs/releases/v0.4.1.md`
  - 写明发版说明，推 Tag `v0.4.1` 即由现有 [release.yml](file:///Users/shqingda/Projects/ogma/.github/workflows/release.yml) 自动发布到 `shqingda/ogma-releases`。

---

### 2. Versta Desktop（仅 3 处改动）
- #### [MODIFY] [mygo.config.ts](file:///Users/shqingda/Projects/versta/mygo.config.ts)
  - 仅在需要重生成更新密钥或指向独立公开分发仓时更新 `updates.publicKey` / `updates.github`。
- #### [NEW] `.github/workflows/release.yml`（约 45 行）
  - 触发：`push.tags: ["v*"]`（支持手动 `workflow_dispatch` 指定 `ogma_ref`）。
  - 步骤（`macos-15` arm64）：
    1. Checkout Versta + 指定 Tag/Commit 的 Ogma；
    2. 装 Go / Bun / Node / pnpm / ripgrep；
    3. `./scripts/bundle-ogma.sh`；
    4. 写入临时 `MYGO_UPDATER_PRIVATE_KEY`（`trap` 自动清理）；若配置了 Apple 证书 Secret 则导入签名与公证，否则 `-sign -`；
    5. `go tool mygo build -platform darwin/arm64 -upload`（自动生成 `.app`、`.dmg`、全量/增量签名更新包并上传为 Draft Release）；
    6. `codesign --verify --deep --strict build/darwin-arm64/Versta.app`。
- #### [MODIFY] [CHANGELOG.md](file:///Users/shqingda/Projects/versta/CHANGELOG.md) & [README.md](file:///Users/shqingda/Projects/versta/README.md)
  - `CHANGELOG.md` 补全 `0.1.0` 说明（`mygo build -upload` 自动读它做 Release Notes）；
  - `README.md` 补 2 段安装命令：Versta 下载 `.dmg`，Ogma 一行 `curl | sh`。

---

## Verification Plan（只留必要项）

1. **Ogma**：推 Tag 后，现有 `release.yml` 自动验证 `SHA256SUMS.txt` 与本地 `curl install.sh | sh` 安装；发布后本机跑一次 `og --version`。
2. **Versta**：推 Tag 后，CI 验证 `codesign --verify --deep --strict` 并产出 Draft Release；你手动下载一次 `.dmg` 拖进 `/Applications` 打开确认正常后点 Publish。
