# Go 重写 Textual (Textualize/textual)

本仓库用 Go 语言重写 Python 库 [textual](https://github.com/Textualize/textual)。
上游源码已克隆到 `ref/textual/`（版本见 `ref/textual/pyproject.toml`，当前 8.2.8）。

## 硬性要求

1. 在不破坏 Go best practice 的情况下，尽可能还原 Python textual 的 API（类型、方法、参数语义、默认值）。
2. 功能要 100% 一模一样（布局、样式、事件/消息、焦点、渲染输出与 Python textual 对齐）。
3. 尽可能并优先使用 dynamic workflow：先并行还原各模块，再统一用 workflow 做测试与对照验证。
4. 尽可能高的测试覆盖率（目标 >= 90%）。
5. example 也要还原（`ref/textual/examples` 下的示例对应到 `examples/`）。
6. 库是给 Go 设计的，不保留 Python 兼容层或只在解释型语言中有意义的概念（异常类型/局部变量捕获等）；traceback 只做 Go panic stack trace 与 error 美化。

## 参考与验证

- `ref/textual/src/textual/`：上游 Python 源码，是行为的唯一权威。
- `ref/textual/tests/`：上游测试，作为行为基准。
- 如需 oracle 对照，可直接运行 `ref/textual` 下的 Python 代码生成期望输出。
- 克隆上游仓库时使用代理：`http://127.0.0.1:7897`。

## 工程约定

- Go module：`github.com/chhongzh/go-textualize`，根包 `package textual` 为运行时核心（App、Screen、DOM、Widget、布局、合成器、样式表、内置 widget）。
- 每个 Python 模块对应一个 Go 文件（如 `app.py` -> `app.go`，`widgets/_button.py` -> `widgets_button.go`）。
- 导出标识符尽量与 Python 公共 API 同名（PascalCase）；私有实现保持未导出。
- 优先使用标准库；非必要不引入第三方依赖。
- 测试：`go test ./...`；覆盖率：`go test ./... -coverprofile=cover.out`。
- 示例：`examples/` 下每个示例为独立 `main` 包，可直接 `go run ./examples/<name>`。
- Lint（严格约束）：`golangci-lint run ./...` 必须 0 issues；格式化用 `golangci-lint fmt`。配置见 `.golangci.yml`，仅允许对 API 兼容/有意语义使用带理由的 `//nolint`。
- 包布局：已拆出多个子包，见 `PACKAGES.md`；根包 `textual` 只保留运行时核心，其余 API 直接从子包导入，不设兼容 facade，子包不得导入根包。
- Panic/error 展示使用 Go 原生 traceback（`texterrors` + `go-rich/traceback`），只渲染 Go 栈帧与 error 链，不模拟 Python 异常。
