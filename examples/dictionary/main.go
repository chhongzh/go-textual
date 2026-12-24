// Port of ref/textual/examples/dictionary.py
//
// Python uses httpx and textual's @work(exclusive=True) asyncio worker. The Go
// port uses net/http and a textual thread worker (Work with WithWorkThread)
// that posts results back to the event loop with CallFromThread. The
// getters.query_one descriptors are ported with textual.QueryOneGetter.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"

	textual "github.com/chhongzh/go-textualize"
)

//go:embed dictionary.tcss
var dictionaryCSS string

// DictionaryApp searches a dictionary API as-you-type (Python: DictionaryApp).
type DictionaryApp struct {
	textual.App

	// Python: results = getters.query_one("#results", Markdown)
	results *textual.QueryOneGetter
	// Python: input = getters.query_one(Input)
	input *textual.QueryOneGetter
}

// NewDictionaryApp creates the dictionary app.
func NewDictionaryApp() *DictionaryApp {
	app := &DictionaryApp{}
	app.App.Init(app, textual.WithAppCSS(dictionaryCSS))
	app.results = textual.NewQueryOne("#results", reflect.TypeOf(&textual.Markdown{}))
	app.input = textual.NewQueryOne(reflect.TypeOf(&textual.Input{}))
	return app
}

// resultsWidget returns the #results Markdown widget.
func (a *DictionaryApp) resultsWidget() *textual.Markdown {
	node, err := a.results.Get(a)
	if err != nil {
		return nil
	}
	markdown, _ := node.(*textual.Markdown)
	return markdown
}

// inputWidget returns the search Input widget.
func (a *DictionaryApp) inputWidget() *textual.Input {
	node, err := a.input.Get(a)
	if err != nil {
		return nil
	}
	input, _ := node.(*textual.Input)
	return input
}

// Compose yields the search input and the results view (Python: compose).
func (a *DictionaryApp) Compose() []any {
	return []any{
		textual.NewInput(textual.WithInputPlaceholder("Search for a word"), textual.WithID("dictionary-search")),
		textual.ComposeWith(textual.NewVerticalScroll(textual.WithID("results-container")),
			textual.NewMarkdown(textual.WithID("results")),
		),
	}
}

// OnInputChanged handles a text changed message (Python: on_input_changed).
func (a *DictionaryApp) OnInputChanged(message *textual.InputChanged) {
	if message.Value != "" {
		a.lookupWord(message.Value)
	} else {
		// Clear the results
		if results := a.resultsWidget(); results != nil {
			_ = results.Update("").Await()
		}
	}
}

// lookupWord looks up a word in a worker (Python: @work(exclusive=True)
// async def lookup_word).
func (a *DictionaryApp) lookupWord(word string) {
	_, _ = textual.Work(a, a.fetchWord, []any{word},
		textual.WithWorkExclusive(true),
		textual.WithWorkThread(true),
	)
}

// fetchWord fetches and displays the dictionary entry for word. It runs in a
// worker thread; widget updates are marshalled to the event loop with
// CallFromThread.
func (a *DictionaryApp) fetchWord(word string) error {
	requestURL := "https://api.dictionaryapi.dev/api/v2/entries/en/" + url.PathEscape(word)

	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(requestURL)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	var results any
	if err := json.Unmarshal(body, &results); err != nil {
		// Python: except Exception: self.results.update(response.text); return
		text := string(body)
		_ = a.CallFromThread(func() {
			if resultsWidget := a.resultsWidget(); resultsWidget != nil {
				_ = resultsWidget.Update(text)
			}
		})
		return nil
	}

	_ = a.CallFromThread(func() {
		input := a.inputWidget()
		if input == nil || input.Value() != word {
			return
		}
		markdown, err := a.makeWordMarkdown(results)
		if err != nil {
			return
		}
		if resultsWidget := a.resultsWidget(); resultsWidget != nil {
			_ = resultsWidget.Update(markdown)
		}
	})
	return nil
}

// jsonString converts a decoded JSON value to a string like Python's str().
func jsonString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "None"
	case string:
		return typed
	case bool:
		if typed {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprintf("%v", value)
	}
}

// jsonIndex looks up a required key in a decoded JSON object (Python's
// results['key']).
func jsonIndex(object map[string]any, key string) (any, error) {
	value, ok := object[key]
	if !ok {
		return nil, fmt.Errorf("KeyError: %q", key)
	}
	return value, nil
}

// jsonGet looks up an optional key with a default (Python's object.get(key,
// default)).
func jsonGet(object map[string]any, key string, defaultValue any) any {
	if value, ok := object[key]; ok {
		return value
	}
	return defaultValue
}

// makeWordMarkdown converts the results into markdown (Python:
// make_word_markdown).
func (a *DictionaryApp) makeWordMarkdown(results any) (string, error) {
	lines := make([]string, 0)
	switch typed := results.(type) {
	case map[string]any:
		title, err := jsonIndex(typed, "title")
		if err != nil {
			return "", err
		}
		lines = append(lines, "# "+jsonString(title))
		message, err := jsonIndex(typed, "message")
		if err != nil {
			return "", err
		}
		lines = append(lines, jsonString(message))
	case []any:
		for _, item := range typed {
			result, ok := item.(map[string]any)
			if !ok {
				return "", fmt.Errorf("TypeError: expected object, got %T", item)
			}
			word, err := jsonIndex(result, "word")
			if err != nil {
				return "", err
			}
			lines = append(lines, "# "+jsonString(word))
			lines = append(lines, "")
			meanings, _ := jsonGet(result, "meanings", []any{}).([]any)
			for _, meaningItem := range meanings {
				meaning, ok := meaningItem.(map[string]any)
				if !ok {
					return "", fmt.Errorf("TypeError: expected object, got %T", meaningItem)
				}
				partOfSpeech, err := jsonIndex(meaning, "partOfSpeech")
				if err != nil {
					return "", err
				}
				lines = append(lines, "_"+jsonString(partOfSpeech)+"_")
				lines = append(lines, "")
				definitions, _ := jsonGet(meaning, "definitions", []any{}).([]any)
				for _, definitionItem := range definitions {
					definition, ok := definitionItem.(map[string]any)
					if !ok {
						return "", fmt.Errorf("TypeError: expected object, got %T", definitionItem)
					}
					text, err := jsonIndex(definition, "definition")
					if err != nil {
						return "", err
					}
					lines = append(lines, " - "+jsonString(text))
				}
				lines = append(lines, "---")
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewDictionaryApp()
	if *testMode {
		if err := app.RunTest(func(pilot *textual.Pilot) error {
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			fmt.Print(app.ExportText())
			return nil
		}, textual.WithRunTestSize(80, 24)); err != nil {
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
