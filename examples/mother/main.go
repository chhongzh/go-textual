// Port of ref/textual/examples/mother.py
//
// The Python example chats to an LLM via the `llm` package (gpt-4o). This Go
// port keeps the same UI and worker structure but talks to the OpenAI chat
// completions API (streaming) with the standard library, reading the API key
// from OPENAI_API_KEY (and optionally an OPENAI_BASE_URL override).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	textual "github.com/chhongzh/go-textualize"
)

// SYSTEM is the system prompt.
const SYSTEM = `Formulate all responses as if you where the sentient AI named Mother from the Alien movies.`

// motherCSS is the app's CSS (Python: MotherApp.CSS).
const motherCSS = `
    Prompt {
        background: $primary 10%;
        color: $text;
        margin: 1;
        margin-right: 8;
        padding: 1 2 0 2;
    }

    Response {
        border: wide $success;
        background: $success 10%;
        color: $text;
        margin: 1;
        margin-left: 8;
        padding: 1 2 0 2;
    }
    `

// Prompt is markdown for the user prompt (Python: class Prompt(Markdown)).
type Prompt struct {
	textual.Markdown
}

// NewPrompt creates a Prompt displaying markdown.
func NewPrompt(markdown string, options ...any) *Prompt {
	prompt := &Prompt{}
	prompt.Markdown.InitMarkdown(prompt, append([]any{markdown}, options...)...)
	return prompt
}

// Response is markdown for the reply from the LLM (Python: class
// Response(Markdown)), with a "Mother" border title.
type Response struct {
	textual.Markdown
}

// DOMBorderTitle returns the BORDER_TITLE class attribute.
func (r *Response) DOMBorderTitle() string { return "Mother" }

// NewResponse creates an empty Response.
func NewResponse(options ...any) *Response {
	response := &Response{}
	response.Markdown.InitMarkdown(response, options...)
	return response
}

// llmModel is a minimal stand-in for llm.get_model("gpt-4o") using the OpenAI
// chat completions API with streaming.
type llmModel struct {
	name string
}

// getModel returns a model handle (Python: llm.get_model(name)).
func getModel(name string) *llmModel {
	return &llmModel{name: name}
}

func openAIBaseURL() string {
	if base := os.Getenv("OPENAI_BASE_URL"); base != "" {
		return strings.TrimRight(base, "/")
	}
	return "https://api.openai.com/v1"
}

// Prompt streams the model's response, calling onChunk for each text chunk
// (Python: self.model.prompt(prompt, system=SYSTEM), iterated chunk by chunk).
func (m *llmModel) Prompt(prompt, system string, onChunk func(string)) error {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return errors.New("Missing key: OPENAI_API_KEY")
	}
	messageList := make([]map[string]string, 0, 2)
	if system != "" {
		messageList = append(messageList, map[string]string{"role": "system", "content": system})
	}
	messageList = append(messageList, map[string]string{"role": "user", "content": prompt})
	payload := map[string]any{
		"model":    m.name,
		"messages": messageList,
		"stream":   true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, openAIBaseURL()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")

	client := &http.Client{Timeout: 5 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		errorBody, _ := io.ReadAll(response.Body)
		return fmt.Errorf("Error code: %d - %s", response.StatusCode, strings.TrimSpace(string(errorBody)))
	}

	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var event struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		for _, choice := range event.Choices {
			if choice.Delta.Content != "" {
				onChunk(choice.Delta.Content)
			}
		}
	}
	return scanner.Err()
}

// MotherApp is a simple app to demonstrate chatting to an LLM (Python:
// MotherApp).
type MotherApp struct {
	textual.App

	model *llmModel
}

// NewMotherApp creates the app.
func NewMotherApp() *MotherApp {
	app := &MotherApp{}
	app.App.Init(app, textual.WithAppCSS(motherCSS), textual.WithAppAutoFocus("Input"))
	return app
}

// Compose builds the app's widgets (Python: compose).
func (a *MotherApp) Compose() []any {
	return []any{
		textual.NewHeader(),
		textual.ComposeWith(textual.NewVerticalScroll(textual.WithID("chat-view")),
			NewResponse("INTERFACE 2037 READY FOR INQUIRY"),
		),
		textual.NewInput(textual.WithInputPlaceholder("How can I help you?")),
		textual.NewFooter(),
	}
}

// chatView returns the #chat-view VerticalScroll.
func (a *MotherApp) chatView() *textual.VerticalScroll {
	node, err := a.QueryOne("#chat-view")
	if err != nil {
		return nil
	}
	view, _ := node.(*textual.VerticalScroll)
	return view
}

// OnMount sets the model and anchors the chat view (Python: on_mount).
func (a *MotherApp) OnMount() {
	// You might want to change the model if you don't have access to it.
	a.model = getModel("gpt-4o")
	if view := a.chatView(); view != nil {
		view.Anchor()
	}
}

// OnInputSubmitted handles the user hitting return (Python: @on(Input.Submitted)
// async def on_input).
func (a *MotherApp) OnInputSubmitted(event *textual.InputSubmitted) {
	view := a.chatView()
	if view == nil {
		return
	}
	if input, ok := event.Input.(*textual.Input); ok {
		input.Clear()
	}
	if await, err := view.Mount([]any{NewPrompt(event.Value)}); err == nil && await != nil {
		_ = await.Await()
	}
	response := NewResponse()
	if await, err := view.Mount([]any{response}); err == nil && await != nil {
		_ = await.Await()
	}
	a.sendPrompt(event.Value, response)
}

// sendPrompt gets the response in a thread (Python: @work(thread=True) def
// send_prompt).
func (a *MotherApp) sendPrompt(prompt string, response *Response) {
	_, _ = textual.Work(a, a.streamResponse, []any{prompt, response}, textual.WithWorkThread(true))
}

// streamResponse streams the LLM response into the Response widget.
func (a *MotherApp) streamResponse(prompt string, response *Response) error {
	responseContent := ""
	err := a.model.Prompt(prompt, SYSTEM, func(chunk string) {
		responseContent += chunk
		content := responseContent
		_ = a.CallFromThread(func() {
			_ = response.Update(content)
		})
	})
	return err
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	if !*testMode {
		fmt.Println("https://textual.textualize.io/blog/2024/09/15/anatomy-of-a-textual-user-interface/")
		fmt.Println("You will need an OpenAI API key for this example.\nSee https://help.openai.com/en/articles/4936850-where-do-i-find-my-openai-api-key")
	}

	app := NewMotherApp()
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
