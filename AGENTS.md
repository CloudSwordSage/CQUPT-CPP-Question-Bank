# AGENTS.md

## 项目概览

- Windows x64 桌面客户端：Go 1.26 + Wails v3.0.0-beta.34 + Vue 3/TypeScript/Vite，用于内网 C++ 题库刷题（平台默认 `http://10.16.49.144:8082`）。
- 仓库名含 “C++”，但**没有 C++ 源码或 CMake**；`gcc` 只用于 cgo（ddddocr/onnxruntime），不要套用 C++/CMake 构建流程。
- Wails 是 **v3**（`application.New`、`application.Service`），不是 v2；不要套用 v2 的 API 示例。
- 分层：`main.go`（服务与事件注册）→ `services/`（暴露给前端的 DTO、参数校验、中文错误）→ `internal/`（平台 API、认证、业务与判定）→ `frontend/src`（Vue）；`frontend/bindings/` 是生成的 TS 绑定，已提交。
- 平台接口逆向记录见 `docs/分析报告.md`；架构、状态机与错误语义见 `docs/系统设计.md`；环境与安装包细节见 `docs/环境与构建.md`（其中 `build/bin` 是旧描述，实际产物在 `bin\`）。

## 环境与命令

```powershell
$env:CGO_ENABLED = "1"
$env:CC = "gcc"
$env:PATH = "D:\msys64\ucrt64\bin;" + $env:PATH   # CI 为 C:\msys64
```

- 每次新终端都要重新设置；`CGO_ENABLED=0` 时 `go test ./...` 会因 `onnxruntime_go` 直接构建失败。
- 版本基线：Go 1.26.x、Node 20+、Wails CLI `v3.0.0-beta.34`。不要随意升级 Wails 或 OCR 模型/ONNX Runtime，升级需同时回归绑定、OCR 与安装包。
- Taskfile 任务用 `wails3 task <name>`（不依赖单独安装的 `task` CLI）；开发模式用 `wails3 dev`，Vite 固定端口 9245。

干净检出的验证顺序：

```powershell
Set-Location frontend
npm ci
npm run build
Set-Location ..
go test ./...
go vet ./...
wails3 build CGO_ENABLED=1
```

- `main.go` 用 `//go:embed all:frontend/dist` 嵌入前端；干净检出必须先 `npm run build`，否则 `go test ./...`/`go vet ./...` 的根包会因 embed 找不到目录失败。
- 前端没有 lint/unit test 脚本；`npm run build` 已包含 `vue-tsc` 类型检查，只查类型用 `npx vue-tsc --noEmit`。
- `wails3 build` 的 Taskfile 默认 `CGO_ENABLED=0`，必须显式传 `CGO_ENABLED=1`；产物是 `bin\cqupt-qb.exe`。
- `wails3 build` 会自动执行 `go mod tidy`、重生成绑定、构建前端；只改前端可单独 `npm run build`。
- 单包/单测：`go test ./internal/verdict -run TestCompute -v`。

## 改接口与前端绑定时

- `services/` 中导出的方法、参数和 DTO 字段会生成到 `frontend/bindings/`；改完执行 `wails3 generate bindings -clean=true -ts -i` 并提交生成结果，禁止手改生成文件。
- 新服务还要在 `main.go` 的 `Services` 中注册；新事件在 `main.go` 的 `init` 中用 `application.RegisterEvent[T]` 注册，并在 `frontend/src/events.ts` 订阅。
- 前端调用统一走 `frontend/src/api.ts`；平台 HTTP 只放 `internal/api`，不要在 Vue 或 `services` 里另写请求。
- 对外错误统一用 `api.UserMessage` / `services.userError` 转成中文；日志用 `slog`，不要记录密码、Cookie、完整学号。

## 业务与安全约束

- 最终判定不是“最近一次答对即通过”：答错后需要再连续答对两次；提交历史不完整时必须返回 `Pending`。规则和用例在 `internal/verdict`，不要用单次提交或不完整历史替代。
- 密码只能用 Windows DPAPI 密文落盘，前端只拿 `hasPassword`；`JSESSIONID` 只留在内存。题干 HTML 不能用 `v-html` 渲染，解析失败按纯文本显示。
- 用户数据固定在 `%APPDATA%\CQUPT-CPP-Question-Bank`；删除或清空会丢失配置、缓存、错题本与日志，未经确认不要执行。
- 平台相关单元测试用 `httptest` 模拟、用 `t.TempDir` 隔离文件；不要依赖真实内网 `10.16.49.144`、真实账号或凭据。

## 打包安装包

`wails3 build` 不会复制 OCR 资源；`installer/setup.iss` 只从 `bin\` 取文件：

```powershell
New-Item -ItemType Directory -Force bin\models | Out-Null
Copy-Item third_party\onnxruntime\win64\onnxruntime.dll bin\ -Force
Copy-Item assets\models\* bin\models\ -Force
Copy-Item LICENSE, NOTICE, README.md bin\ -Force
ISCC.exe installer\setup.iss /DAppVersion=<version>
```

- 本机 PATH 中是 `D:\InnoSetup\ISCC.exe`（CI 为 `Program Files (x86)\Inno Setup 6\ISCC.exe`）；产物在 `dist\CQUPT-CPP-Question-Bank-Setup-v<version>.exe`。
- Nightly：`/DAppVersion=0.0.0 /DBuildSuffix=-nightly-<yyyyMMdd>-<sha>`，不要占用正式版本号。
- 更换模型或 `onnxruntime.dll` 后必须重新复制到 `bin\`，否则安装包仍是旧资源。

## Git 与发行

- 开发基线是 `dev`；`main` 只通过受控合并接收变更，不要直接提交。
- 正式发行：`dev` 以 `git merge --no-ff` 合入 `main`，合并提交正文必须有且仅有一个 `Release-Type: minor|patch|major`；`release.yml` 创建 `v*` Tag 并触发 `publish.yml`，不要手工创建或移动 Tag。
- `nightly.yml` 使用固定 `nightly` Tag 的预发布，产物名带日期和短 SHA；CI 顺序是 `npm ci → npm run build → go test → go vet → wails3 build CGO_ENABLED=1`。
