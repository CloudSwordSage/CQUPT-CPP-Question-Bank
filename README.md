# CQUPT-CPP-Question-Bank

[CQUPT] 重庆邮电大学 C++ 程序设计题库客户端。

基于 Go + Wails v3 + Vue 3 的 Windows 桌面应用，面向内网刷题平台（默认 `http://10.16.49.144:8082`），提供章节浏览、答题、最终判定、历史、统计、错题本与 Markdown / JSON 导出。

## 功能

- 首次配置：学号、密码、服务器地址；密码使用 Windows DPAPI（当前用户范围）加密。
- 验证码登录：内置 ddddocr OCR 自动识别，失败时自动切换手动输入。
- 会话保持：内存 Cookie，会话失效时自动重登一次。
- 题库浏览：章节 → 程序 → 题目三级浏览，本地缓存 24 小时可调。
- 答题反馈：本次对错、正确答案、解析，与平台最终判定分栏展示。
- 最终判定：按平台规则（答错后需连续答对两次）从提交历史推导，不把单次正确当作通过。
- 提交历史：分页、跳页、跳转已缓存题目。
- 章节统计：已做数与正确率、未做清单，标注平台每日更新时间。
- 错题本：全量同步提交历史，失败页可续传，点击重做。
- 导出：当前章节 / 错题本 / 全部已缓存，Markdown 或 JSON；未捕获答案标注“未获取”/`null`。
- 错误降级：网络、超时、5xx、业务错误与解析错误分别提示；OCR 不可用时手动验证码仍可用。

## 界面预览

### 章节与实时进度

![章节与实时进度](docs/screenshots/chapters.png)

### 程序列表与完成率

![程序列表与完成率](docs/screenshots/programs.png)

### 答题双栏与最终判定

![答题双栏与最终判定](docs/screenshots/quiz.png)

### 章节统计

![章节统计](docs/screenshots/stats.png)

## 安装

发布包为 Inno Setup 安装程序：

```text
CQUPT-CPP-Question-Bank-Setup-v<version>.exe
```

安装要求：

- Windows 10 1809+ / Windows 11 x64
- WebView2 Runtime（Windows 11 通常自带）
- Microsoft Visual C++ 2015-2022 Redistributable (x64)

安装包未做代码签名，Windows SmartScreen 可能提示未知发布者。卸载默认保留 `%APPDATA%\CQUPT-CPP-Question-Bank\` 下的配置、缓存与日志。

## 首次使用

1. 启动应用，填写学号、密码；服务器地址默认 `http://10.16.49.144:8082`。
2. 保存后自动登录；OCR 失败时输入验证码图片中的字符。
3. 在“章节”页选择章节与程序，进入答题页。
4. 提交答案后可查看本次结果与最终判定；答错后需再连续答对两次才会通过。
5. 在“统计”“错题本”“历史”页查看进度与记录；在“设置”页导出题目。

## 开发环境

| 组件 | 版本/要求 |
|---|---|
| Go | 1.26.x（Go 1.24 可通过 `GOTOOLCHAIN=auto` 自动下载） |
| Node.js | 20+ |
| Wails CLI | v3.0.0-beta.34 |
| C 工具链 | MSYS2 UCRT64 gcc，`CGO_ENABLED=1` |
| ONNX Runtime | 1.25.0 Windows x64（`third_party/onnxruntime/win64/onnxruntime.dll`） |
| Inno Setup | 6.5+（安装器构建） |

开发运行：

```powershell
$env:CGO_ENABLED = "1"
$env:PATH = "D:\msys64\ucrt64\bin;" + $env:PATH
$env:CC = "gcc"
wails3 dev
```

常用命令：

```powershell
go test ./...
go vet ./...
wails3 generate bindings -clean=true -ts -i
Set-Location frontend; npm run build
wails3 build CGO_ENABLED=1
```

## 生产构建与安装包

```powershell
# 1. 构建 exe
$env:CGO_ENABLED = "1"
$env:PATH = "D:\msys64\ucrt64\bin;" + $env:PATH
wails3 build CGO_ENABLED=1

# 2. 复制运行时资源
New-Item -ItemType Directory -Force bin\models | Out-Null
Copy-Item third_party\onnxruntime\win64\onnxruntime.dll bin\ -Force
Copy-Item assets\models\* bin\models\ -Force
Copy-Item LICENSE, NOTICE, README.md bin\ -Force

# 3. 生成安装包
ISCC.exe installer\setup.iss /DAppVersion=1.0.0
```

产物：

- `bin\cqupt-qb.exe`
- `dist\CQUPT-CPP-Question-Bank-Setup-v<version>.exe`
- Nightly：`ISCC.exe installer\setup.iss /DAppVersion=0.0.0 /DBuildSuffix=-nightly-<yyyyMMdd>-<sha>`

## 本地数据

```text
%APPDATA%\CQUPT-CPP-Question-Bank\
├── settings.json          # 配置与 DPAPI 密码密文
├── answers.json           # 已捕获的正确答案与解析
├── submissions.json       # 本地提交索引
├── wrongbook.json         # 错题本缓存
├── cache\                 # 章节、程序、题目缓存
├── models\                # 可选：运行时模型副本
└── logs\app.log           # 脱敏日志，5MB 轮转
```

在设置页可以打开数据目录、清除缓存或清除全部本地数据。日志不会记录密码、Cookie 与完整学号。

## 安全说明

- 密码仅以 DPAPI 密文落盘，前端只拿到 `hasPassword`。
- `JSESSIONID` 只保存在进程内存，不写入磁盘。
- 题目 HTML 不使用 `v-html` 渲染；结构化失败时按纯文本展示。
- 客户端只访问用户配置的 `baseURL`，不含遥测、自动更新或远程配置。
- 平台为 HTTP 明文传输，建议仅在校园内网使用。

## 已知限制

- 仅支持 Windows x64；未验证 Windows ARM64。
- 平台接口变化时按错误提示降级，不保证服务端升级后的兼容性。
- 统计接口每日更新，统计页数据可能滞后于答题记录。
- OCR 依赖 ONNX Runtime 与模型文件；缺失时自动切换手动验证码。
- 安装包未签名。

## 目录结构

```text
main.go                  # Wails 应用入口
services\                # Wails 服务层
internal\                # api / auth / ocr / practice / history / stats / wrongbook / exporter / cache / settings / logging
frontend\src\            # Vue 3 视图与组件
assets\models\           # OCR 模型与字符集
third_party\onnxruntime\ # Windows x64 推理运行时
installer\               # Inno Setup 脚本、语言包与图标
docs\                    # 需求、设计、任务、测试与构建文档
.github\workflows\       # CI、发行、发布与 Nightly
```

## 免责声明

> [!WARNING]
> **免责声明**
>
> 1. 本项目仅供个人学习和技术交流使用。若因使用本项目导致成绩、账号、数据或其他损失，由使用者自行承担，作者不承担任何责任。
> 2. 如果你已经掌握 C 语言，并希望借这个项目了解 Go、Wails、Vue 等新技术，欢迎使用；但请自行确认使用方式符合学校规定与平台服务条款。
> 3. 本项目为非官方第三方客户端，与学校及平台运营方无隶属或授权关系。
> 4. 后续版本可能加入自动化答题能力，相关功能默认关闭，启用前会显示风险提示；是否启用及由此产生的后果由使用者自行负责。
> 5. 软件按“现状”提供，不附带任何明示或默示的担保。

## 许可证

项目代码遵循仓库根目录 `LICENSE`。第三方组件与图标许可证见 `NOTICE` 与 `installer/README.md`。
