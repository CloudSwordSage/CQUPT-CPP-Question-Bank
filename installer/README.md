# 安装器资源说明

本目录保存 Inno Setup 6 安装器脚本与随仓库提交的构建资源，保证本地与 CI 使用同一份文件。

## 文件

| 文件 | 说明 |
|---|---|
| `setup.iss` | Inno Setup 6 安装脚本，由本地与 CI 共用 |
| `languages/ChineseSimplified.isl` | Inno Setup 官方简体中文语言包，取自 Inno Setup 6.7.0 的 `Languages\ChineseSimplified.isl` |
| `assets/cpp.svg` | Simple Icons 的 C++ 图标（CC0 1.0），颜色 `#00599C` |
| `assets/cpp.png` | 由 `cpp.svg` 渲染的 256x256 PNG，用于生成 ICO |
| `assets/cpp.ico` | 16/32/48/64/128/256 多尺寸 Windows 图标 |

## 图标来源与生成

- 图标来源：Simple Icons 项目 `cplusplus` 图标，许可证 CC0 1.0，`https://github.com/simple-icons/simple-icons`。
- SVG 下载地址：`https://cdn.simpleicons.org/cplusplus/00599C`。
- PNG 生成方式：用 Microsoft Edge headless 将 `cpp.svg` 以 256x256 渲染为透明背景 PNG。
- ICO 生成方式：

```powershell
wails3 generate icons -input installer/assets/cpp.png `
  -windowsfilename installer/assets/cpp.ico `
  -macfilename installer/assets/tmp/icon.icns
```

生成命令仅用于开发期更新图标，CI 直接使用仓库内的 `cpp.ico`，不依赖网络。

## 语言包

`languages/ChineseSimplified.isl` 从开发机 Inno Setup 6.7.0 安装目录复制并随仓库提交。CI 不下载、不依赖构建机预装中文语言包。升级 Inno Setup 时需同步更新该文件并回归安装界面。

## 构建安装包

```powershell
ISCC.exe installer\setup.iss /DAppVersion=0.1.0
```

Nightly 构建：

```powershell
ISCC.exe installer\setup.iss /DAppVersion=0.0.0 /DBuildSuffix=-nightly-20261210-abc1234
```

产物位于 `dist\CQUPT-CPP-Question-Bank-Setup-v<版本>.exe`。安装包包含应用 exe、`onnxruntime.dll`、`models\`、`LICENSE`、`NOTICE` 与 `README.md`。

## 安装行为

- 安装目录：`{autopf}\CQUPT-CPP-Question-Bank`，需要管理员权限。
- 创建开始菜单快捷方式；桌面快捷方式为可选任务。
- 未检测到 `MSVCP140.dll` / `VCRUNTIME140.dll` 时提示安装 Microsoft Visual C++ 2015-2022 Redistributable (x64)。
- 卸载默认保留 `%APPDATA%\CQUPT-CPP-Question-Bank\` 下的配置、缓存与日志。
