# go-textualize

用 Go 重写 Python [textual](https://github.com/Textualize/textual)（上游版本见
`ref/textual/pyproject.toml`，当前 8.2.8）。

- Go module：`github.com/chhongzh/go-textualize`
- 根包：`package textual`（`C:\Users\chhongzh\Projects\go-textualize` 根目录）
- 上游源码：`ref/textual/`（git submodule）；行为以 `ref/textual/src/textual/` 为唯一权威
- Python 对照/验证依赖：`markdown-it-py`、`pygments`

## 快速开始

```go
package main

import (
	"fmt"

	textual "github.com/chhongzh/go-textualize"
)

func main() {
	fmt.Println(textual.FormatKey("ctrl+a"))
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
`css/tokenizer`、`render`、`reactive`、`binding`、`texterrors` 等），
根包 `textual` 通过 `compat_*.go` 兼容 facade 保持原有公共 API 不变。
完整分层、依赖方向、已拆包清单与后续拆分路线图见 [PACKAGES.md](PACKAGES.md)。

要点：

- 子包不得导入根包；依赖只能从上往下（见 PACKAGES.md 分层图）。
- 新代码可直接导入子包；既有代码 / 示例继续使用根包 `textual.*` 即可。
- 每个 Python 模块对应一个 Go 文件（如 `console.py` -> `console.go`，
  `widgets/_button.py` -> `widgets_button.go`）；拆出的包保持同样的文件划分。
- 仅使用标准库 + 本地 `go-rich`（`replace ../go-rich`）。

## 约定

- 导出标识符尽量与 Python 公共 API 同名（PascalCase）；私有实现不导出。
- 行为（ANSI 输出、换行、宽度/裁剪、样式叠加、布局、事件、焦点）与 Python textual 对齐。
- 测试覆盖率目标 >= 90%；`examples/` 对应 `ref/textual/examples`。
- 提交信息遵循 Conventional Commits（`feat:`、`fix:`、`refactor:`、`test:`、`chore:`、`docs:`）。
- Lint 必须通过：`golangci-lint run ./...` 报告 0 issues；`//nolint` 需带理由。

更多移植约定见 [CLAUDE.md](CLAUDE.md) 与 [PORTING.md](PORTING.md)。
