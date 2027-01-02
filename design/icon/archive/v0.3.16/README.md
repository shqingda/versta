# Versta v0.3.16 图标归档

原版取自 [v0.3.16](https://github.com/shqingda/versta/tree/daff337032ad6a2e78970b5a65bb316223714be0)，沿用当时的目录结构。

- [应用图标 PNG](resources/icon.png) 和 [macOS 图标 ICNS](design/icon/Versta.icns)
- [菜单栏图标](cmd/versta/tray_icon.png)
- [SVG 和生成脚本](design/icon/)

要重新生成旧图标，把本目录复制到临时目录，在副本里运行 `./design/icon/build-layers.sh`。当前版本从仓库根目录的 `resources` 和 `cmd/versta` 取图标。
