# go-textual 开发说明

Go 重写 [Textual](https://github.com/Textualize/textual)。上游源码在 `ref/textual/`（git submodule，当前 8.2.8），`ref/textual/src/textual/` 是行为的唯一权威，`ref/textual/tests/` 是行为基准。

## 常用命令

```bash
go build ./...
go test ./...                        # 全量较慢，优先按包运行
go test ./geometry ./color ./css     # 单包测试
go test ./... -coverprofile=cover.out
golangci-lint run ./...              # 必须 0 issues
golangci-lint fmt                    # gofmt + goimports + gci
go run ./examples/clock              # 交互运行示例
go run ./examples/clock -test        # 无头运行，打印首屏
```

## 结构

- 模块 `github.com/chhongzh/go-textual`。根包 `textual` 是运行时核心：`App`、`Screen`、DOM、`Widget`、消息泵、布局、合成器、样式表与内置 widget。
- 其余能力在 26 个子包中（`geometry`、`keys`、`color`、`css`、`render`、`reactive`、`binding`、`texterrors` 等），调用方直接导入子包；根包不提供兼容 facade。
- 子包不得导入根包，依赖方向见 `PACKAGES.md`。
- 每个 Python 模块对应一个 Go 文件：`app.py` → `app.go`，`widgets/_button.py` → `widgets_button.go`；拆出的包保持同样的映射。

## 约定

- 行为与上游对齐：布局、CSS 解析与优先级、事件与消息、焦点、渲染输出（ANSI、换行、宽度、裁剪、样式叠加）以 `ref/textual/src/textual/` 为准。存疑时运行上游代码做对照，Python 侧依赖 `markdown-it-py` 与 `pygments`。
- 导出标识符与 Python 公共 API 同名并转 PascalCase（`compose` → `Compose`）；私有实现不导出。
- 只依赖标准库与 `github.com/chhongzh/go-rich`，不新增第三方依赖。
- Traceback 是 Go 原生的：panic 栈帧与 error 的 `Unwrap` 链经 `texterrors` + `go-rich/traceback` 渲染；不引入 Python 异常类型、局部变量捕获、异常组等解释型语言概念。
- Lint 必须 0 issues。`//nolint` 只用于 API 兼容或有意的语义，并写明理由。
- 导出标识符必须有以名称开头的文档注释；声明注释以句号结尾（godot）。
- 示例对应 `ref/textual/examples`，每个示例支持 `-test` 无头模式。
- 测试覆盖率目标 >= 90%。

## 参考

- `PACKAGES.md`：子包职责与依赖方向。
- `PORTING.md`：移植约定、Go 原生差异与已知限制。
