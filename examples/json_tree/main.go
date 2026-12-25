// Port of ref/textual/examples/json_tree.py
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	richcore "github.com/chhongzh/go-rich/core"
	textual "github.com/chhongzh/go-textualize"
	txbinding "github.com/chhongzh/go-textualize/binding"
)

// foodJSON is the content of food.json from ref/textual/examples.
//
//go:embed food.json
var foodJSON []byte

// jsonMember is one key/value pair of a JSON object.
type jsonMember struct {
	Key   string
	Value any
}

// jsonObject is a JSON object that preserves key order (Python's dict from
// json.load does).
type jsonObject []jsonMember

// parseJSON decodes JSON data, preserving object key order and distinguishing
// integers from floats like Python's json.load.
func parseJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := parseJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	return value, nil
}

// parseJSONValue decodes the next JSON value from decoder.
func parseJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	return parseJSONToken(decoder, token)
}

// parseJSONToken converts a decoded token, recursing into objects and arrays.
func parseJSONToken(decoder *json.Decoder, token json.Token) (any, error) {
	switch typed := token.(type) {
	case json.Delim:
		switch typed {
		case '{':
			object := jsonObject{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, fmt.Errorf("invalid object key %v", keyToken)
				}
				value, err := parseJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				object = append(object, jsonMember{Key: key, Value: value})
			}
			if _, err := decoder.Token(); err != nil { // closing '}'
				return nil, err
			}
			return object, nil
		case '[':
			items := []any{}
			for decoder.More() {
				item, err := parseJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			}
			if _, err := decoder.Token(); err != nil { // closing ']'
				return nil, err
			}
			return items, nil
		}
		return nil, fmt.Errorf("unexpected delimiter %v", typed)
	case json.Number:
		text := typed.String()
		if !strings.ContainsAny(text, ".eE") {
			if integer, err := strconv.ParseInt(text, 10, 64); err == nil {
				return integer, nil
			}
		}
		return strconv.ParseFloat(text, 64)
	default:
		return token, nil // string, bool, nil
	}
}

// pyStringRepr formats a string like Python's repr.
func pyStringRepr(text string) string {
	quote := byte('\'')
	if strings.ContainsRune(text, '\'') && !strings.ContainsRune(text, '"') {
		quote = '"'
	}
	var builder strings.Builder
	builder.WriteByte(quote)
	for _, r := range text {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		default:
			switch {
			case r == rune(quote):
				builder.WriteByte('\\')
				builder.WriteRune(r)
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&builder, `\x%02x`, r)
			default:
				builder.WriteRune(r)
			}
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

// pyRepr formats a JSON-decoded value like Python's repr.
func pyRepr(value any) string {
	switch typed := value.(type) {
	case nil:
		return "None"
	case bool:
		if typed {
			return "True"
		}
		return "False"
	case string:
		return pyStringRepr(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		text := strconv.FormatFloat(typed, 'g', -1, 64)
		if !strings.ContainsAny(text, ".eE") {
			// Python's repr of an integral float includes ".0".
			text += ".0"
		}
		return text
	case jsonObject:
		parts := make([]string, len(typed))
		for index, member := range typed {
			parts[index] = pyStringRepr(member.Key) + ": " + pyRepr(member.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			parts[index] = pyRepr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprint(value)
}

// addJSON adds JSON data to a node (Python: TreeApp.add_json).
func addJSON(node *textual.TreeNode, jsonData any) {
	highlighter := richcore.NewReprHighlighter()

	var addNode func(name string, node *textual.TreeNode, data any)
	addNode = func(name string, node *textual.TreeNode, data any) {
		switch typed := data.(type) {
		case jsonObject:
			node.SetLabel(richcore.NewText("{} " + name))
			for _, member := range typed {
				newNode := node.Add("", nil)
				addNode(member.Key, newNode, member.Value)
			}
		case []any:
			node.SetLabel(richcore.NewText("[] " + name))
			for index, value := range typed {
				newNode := node.Add("", nil)
				addNode(strconv.Itoa(index), newNode, value)
			}
		default:
			node.SetAllowExpand(false)
			var label *richcore.Text
			if name != "" {
				markup, err := richcore.TextFromMarkup("[b]" + name + "[/b]=")
				if err != nil {
					panic(err)
				}
				highlighted, err := richcore.ApplyHighlighter(highlighter, pyRepr(data))
				if err != nil {
					panic(err)
				}
				label = richcore.TextAssemble([]any{markup, highlighted})
			} else {
				label = richcore.NewText(pyRepr(data))
			}
			node.SetLabel(label)
		}
	}

	addNode("JSON", node, jsonData)
}

// TreeApp is the Go port of TreeApp.
type TreeApp struct {
	textual.App

	jsonData any
}

// NewTreeApp creates a TreeApp.
func NewTreeApp() *TreeApp {
	app := &TreeApp{}
	app.Init(app)
	return app
}

// DOMBindings returns the app's key bindings (Python: BINDINGS).
func (a *TreeApp) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.BindingTuple3{"a", "add", "Add node"},
		txbinding.BindingTuple3{"c", "clear", "Clear"},
		txbinding.BindingTuple3{"t", "toggle_root", "Toggle root"},
	}
}

// Compose builds the app's widgets (Python: compose).
func (a *TreeApp) Compose() []any {
	return []any{
		textual.NewHeader(),
		textual.NewFooter(),
		textual.NewTree("Root", nil),
	}
}

// OnMount loads some JSON when the app starts (Python: on_mount).
func (a *TreeApp) OnMount(_ *textual.Mount) {
	data, err := parseJSON(foodJSON)
	if err != nil {
		panic(err)
	}
	a.jsonData = data
}

// ActionAdd adds a node to the tree (Python: action_add).
func (a *TreeApp) ActionAdd() {
	tree := a.tree()
	if tree == nil {
		return
	}
	jsonNode := tree.Root.Add("JSON", nil)
	addJSON(jsonNode, a.jsonData)
	tree.Root.Expand()
}

// ActionClear clears the tree, removing all nodes (Python: action_clear).
func (a *TreeApp) ActionClear() {
	if tree := a.tree(); tree != nil {
		tree.Clear()
	}
}

// ActionToggleRoot toggles the root node (Python: action_toggle_root).
func (a *TreeApp) ActionToggleRoot() {
	tree := a.tree()
	if tree == nil {
		return
	}
	_ = tree.SetShowRoot(!tree.ShowRoot())
}

// tree returns the app's Tree widget.
func (a *TreeApp) tree() *textual.Tree {
	node, err := a.QueryOne("Tree")
	if err != nil {
		return nil
	}
	tree, _ := node.(*textual.Tree)
	return tree
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewTreeApp()
	if *testMode {
		err := app.RunTest(func(pilot *textual.Pilot) error {
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			// Exercise the "a" binding (add node) before exporting.
			if err := pilot.Press("a"); err != nil {
				return err
			}
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			fmt.Print(app.ExportText())
			return nil
		}, textual.WithRunTestSize(80, 24))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
