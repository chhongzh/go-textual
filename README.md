# go-textual

用 Go 重写 Python [textual](https://github.com/Textualize/textual)（上游版本见
`ref/textual/pyproject.toml`，当前 8.2.8）。

- Go module：`github.com/chhongzh/go-textual`
- 根包：`package textual`（`C:\Users\chhongzh\Projects\go-textualize` 根目录）
- 上游源码：`ref/textual/`（git submodule）；行为以 `ref/textual/src/textual/` 为唯一权威
- Python 对照/验证依赖：`markdown-it-py`、`pygments`

## 快速开始

```go
package main

import (
	"fmt"

	"github.com/chhongzh/go-textual/keys"
)

func main() {
	fmt.Println(keys.FormatKey("ctrl+a"))
}
```

```bash
go build .                      # 根包
go test ./geometry ./color      # 子包测试；全量 go test ./... 较慢，建议带 timeout 分批跑
golangci-lint run ./...         # 严格 lint（.golangci.yml），必须 0 issues
golangci-lint fmt               # gofmt + goimports + gci
go run ./examples/clock         # 运行示例（examples/<name> 均为独立 main 包）
go run ./examples/clock -test   # 无头模式打印首屏
```

## 包结构

本仓库已从单一根包拆出 26 个子包（`geometry`、`keys`、`color`、`css`、
`css/tokenizer`、`render`、`reactive`、`binding`、`texterrors` 等）。
根包 `textual` 只承载运行时核心（`App`、`Screen`、`DOMNode`、`Widget`、
`MessagePump`、布局、合成器、样式表与内置 widget）；其余 API 一律直接从对应
子包导入，根包**不再**提供兼容 facade。完整分层、依赖方向、已拆包清单与后续
拆分路线图见 [PACKAGES.md](PACKAGES.md)。

要点：

- 子包不得导入根包；依赖只能从上往下（见 PACKAGES.md 分层图）。
- 根包与子包之间没有兼容 facade；需要 `keys`、`geometry`、`css` 等能力时直接
  导入 `github.com/chhongzh/go-textual/<pkg>`。
- Panic 与 error 使用 Go 原生 traceback 展示（`texterrors` + `go-rich/traceback`）：
  渲染 Go 栈帧、源码行与 `Unwrap` 错误链，不模拟 Python 异常、局部变量捕获等
  解释型语言概念。
- 每个 Python 模块对应一个 Go 文件（如 `console.py` -> `console.go`，
  `widgets/_button.py` -> `widgets_button.go`）；拆出的包保持同样的文件划分。
- 仅使用标准库 + `go-rich` 模块（`go.mod` 固定到 commit 的伪版本；本地开发通过上层 `go.work` 指向 `../go-rich`）。

## 约定

- 导出标识符尽量与 Python 公共 API 同名（PascalCase）；私有实现不导出。
- 行为（ANSI 输出、换行、宽度/裁剪、样式叠加、布局、事件、焦点）与 Python textual 对齐。
- 测试覆盖率目标 >= 90%；`examples/` 对应 `ref/textual/examples`。
- 提交信息遵循 Conventional Commits（`feat:`、`fix:`、`refactor:`、`test:`、`chore:`、`docs:`）。
- Lint 必须通过：`golangci-lint run ./...` 报告 0 issues；`//nolint` 需带理由。

更多移植约定见 [CLAUDE.md](CLAUDE.md) 与 [PORTING.md](PORTING.md)。
