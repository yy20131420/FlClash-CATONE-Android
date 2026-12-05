# CATONE 源码包与 Git 历史

本次交付只在本地整理源码和 Git 历史，没有推送或发布到公开仓库。

源码快照 ZIP 包含 CATONE 主仓库已跟踪源码，以及固定版本的 Mihomo、prism_ui 子模块源码。压缩包不包含 APK、构建缓存或 `.git` 对象；APK 单独交付，历史由 Git bundle 包提供。

历史包由三个 bundle 组成：

- CATONE 主仓库：包含官方 FlClash v0.9.5 上游历史及本地 `catone-v0.9.5` 分支提交。
- Mihomo 子模块：锁定提交 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`。
- prism_ui 子模块：锁定提交 `cae9a43572bddb9b20b9350ef7fde3f434a758c7`。

验证 bundle：

```bash
git bundle verify CATONE-main-history.bundle
git bundle verify CATONE-mihomo-history.bundle
git bundle verify CATONE-prism-ui-history.bundle
```

如需重新克隆主仓库历史，可执行：

```bash
git clone CATONE-main-history.bundle CATONE-v095-rewrite
```

主仓库的 `.gitmodules` 仍指向上游子模块仓库。离线恢复子模块完整历史时，可分别克隆对应的 Mihomo 与 prism_ui bundle；源码快照 ZIP 本身已含两份子模块的完整工作树。
