// Port of ref/textual/examples/five_by_five.py
//
// Simple version of 5x5, developed for/with Textual.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"sync/atomic"

	textual "github.com/chhongzh/go-textualize"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// fiveByFiveTCSS is five_by_five.tcss, embedded verbatim.
//
//go:embed five_by_five.tcss
var fiveByFiveTCSS string

// fiveByFiveHelp is five_by_five.md, embedded verbatim (Python reads
// Path(__file__).with_suffix(".md")).
//
//go:embed five_by_five.md
var fiveByFiveHelp string

// Game constants (Python: Game.SIZE, WinnerMessage.MIN_MOVES).
const (
	gameSize         = 5
	winnerMinMoves   = 14
	gameCellIDPrefix = "cell-"
)

// ---------------------------------------------------------------------------
// Help screen
// ---------------------------------------------------------------------------

// Help is the help screen for the application (Python: Help).
type Help struct {
	textual.Screen
}

// NewHelp creates the help screen.
func NewHelp() *Help {
	help := &Help{}
	help.Init(help)
	return help
}

// DOMBindings returns the bindings for the help screen.
func (h *Help) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("escape,space,q,question_mark", "app.pop_screen", txbinding.WithBindingDescription("Close")),
	}
}

// Compose composes the game's help (Python: compose).
func (h *Help) Compose() []any {
	return []any{textual.NewMarkdown(fiveByFiveHelp)}
}

// ---------------------------------------------------------------------------
// Winner message
// ---------------------------------------------------------------------------

// plural returns "" for 1 and "s" otherwise (Python: WinnerMessage._plural).
func plural(value int) string {
	if value == 1 {
		return ""
	}
	return "s"
}

// winnerMessageText builds the winner message (Python: WinnerMessage.show).
func winnerMessageText(moves int) string {
	text := fmt.Sprintf("W I N N E R !\n\n\nYou solved the puzzle in %d move%s.", moves, plural(moves))
	if moves > winnerMinMoves {
		text += fmt.Sprintf(" It is possible to solve the puzzle in %d, you were %d move%s over.",
			winnerMinMoves, moves-winnerMinMoves, plural(moves-winnerMinMoves))
	} else {
		text += " Well done! That's the minimum number of moves to solve the puzzle!"
	}
	return text
}

// WinnerMessage is the widget to tell the user they have won (Python:
// class WinnerMessage(Label)).
type WinnerMessage struct {
	textual.Label
}

// NewWinnerMessage creates an empty WinnerMessage (Python: WinnerMessage()).
func NewWinnerMessage(options ...any) *WinnerMessage {
	winner := &WinnerMessage{}
	widgetOptions := make([]textual.WidgetOption, 0, len(options))
	for _, option := range options {
		if widgetOption, ok := option.(textual.WidgetOption); ok && widgetOption != nil {
			widgetOptions = append(widgetOptions, widgetOption)
		}
	}
	winner.Init(winner, widgetOptions...)
	return winner
}

// Show shows the winner message (Python: WinnerMessage.show).
func (w *WinnerMessage) Show(moves int) {
	if w == nil {
		return
	}
	_ = w.Update(winnerMessageText(moves))
	_ = w.AddClass("visible")
}

// Hide hides the winner message (Python: WinnerMessage.hide).
func (w *WinnerMessage) Hide() {
	if w == nil {
		return
	}
	_ = w.RemoveClass("visible")
}

// ---------------------------------------------------------------------------
// Game header
// ---------------------------------------------------------------------------

// GameHeader is the header for the game (Python: GameHeader).
//
// Comprises of the title (#app-title), the number of moves (#moves) and the
// count of how many cells are turned on (#progress).
type GameHeader struct {
	textual.Widget

	// moves keeps track of how many moves the player has made.
	moves *txreactive.Reactive[int]
	// filled keeps track of how many cells are filled.
	filled *txreactive.Reactive[int]
}

// NewGameHeader creates the game header.
func NewGameHeader() *GameHeader {
	header := &GameHeader{}
	header.Init(header)

	// moves = reactive(0); watch_moves
	header.moves = txreactive.NewReactive(0)
	if err := header.moves.Bind(header, "moves"); err != nil {
		panic(err)
	}
	_ = header.moves.Watch(func(moves int) {
		header.setLabelText("#moves", fmt.Sprintf("Moves: %d", moves))
	})

	// filled = reactive(0); watch_filled
	header.filled = txreactive.NewReactive(0)
	if err := header.filled.Bind(header, "filled"); err != nil {
		panic(err)
	}
	_ = header.filled.Watch(func(filled int) {
		header.setLabelText("#progress", fmt.Sprintf("Filled: %d", filled))
	})
	return header
}

// setLabelText updates a label child if it is available.
func (h *GameHeader) setLabelText(selector, text string) {
	node, err := h.QueryOne(selector)
	if err != nil {
		return
	}
	if label, ok := node.(*textual.Label); ok {
		_ = label.Update(text)
	}
}

// Moves returns the number of moves made.
func (h *GameHeader) Moves() int { return h.moves.Get() }

// SetMoves sets the number of moves (Python: header.moves = n).
func (h *GameHeader) SetMoves(moves int) error { return h.moves.Set(moves) }

// Filled returns the number of cells filled.
func (h *GameHeader) Filled() int { return h.filled.Get() }

// SetFilled sets the number of filled cells (Python: header.filled = n).
func (h *GameHeader) SetFilled(filled int) error { return h.filled.Set(filled) }

// appTitle returns the app title, or "".
func (h *GameHeader) appTitle() string {
	if titler, ok := h.App().(interface{ Title() string }); ok {
		return titler.Title()
	}
	return ""
}

// Compose composes the game header (Python: compose).
func (h *GameHeader) Compose() []any {
	return []any{
		textual.ComposeWith(textual.NewHorizontal(),
			textual.NewLabel(h.appTitle(), textual.WithID("app-title")),
			// Python yields empty labels and relies on the initial reactive
			// watcher run on mount to fill them ("Moves: 0", "Filled: 0"). In
			// Go the initial watcher run can happen before these composed
			// labels exist, so seed the text the watchers would produce; any
			// later change is applied by the watchers.
			textual.NewLabel("Moves: 0", textual.WithID("moves")),
			textual.NewLabel("Filled: 0", textual.WithID("progress")),
		),
	}
}

// ---------------------------------------------------------------------------
// Game grid and cells
// ---------------------------------------------------------------------------

// gameCellID returns the ID of the cell at the given location (Python:
// GameCell.at).
func gameCellID(row, col int) string {
	return fmt.Sprintf("%s%d-%d", gameCellIDPrefix, row, col)
}

// GameCell is an individual playable cell in the game (Python:
// class GameCell(Button)).
type GameCell struct {
	textual.Button

	// Row and Col are the location of the cell in the grid.
	Row int
	Col int
}

// NewGameCell creates the game cell at the given location (Python:
// GameCell(row, col)).
func NewGameCell(row, col int) *GameCell {
	cell := &GameCell{Row: row, Col: col}
	cell.Init(cell, textual.WithID(gameCellID(row, col)))
	// Python: super().__init__("", id=self.at(row, col)) — the button label is
	// the empty string (Button.Init defaults to the styled CSS identifier).
	if err := cell.SetLabel(""); err != nil {
		panic(err)
	}
	return cell
}

// GameGrid is the main playable grid of game cells (Python: GameGrid).
type GameGrid struct {
	textual.Widget
}

// NewGameGrid creates the game grid.
func NewGameGrid() *GameGrid {
	grid := &GameGrid{}
	grid.Init(grid)
	return grid
}

// OnMount starts the game once the grid's cells exist.
//
// Note: the Go port raises the screen's Mount event before the composed
// GameGrid has run its own Compose (which creates the GameCell buttons), so the
// initial new game is triggered from GameGrid.OnMount instead; whichever runs
// first with the cells in place wins.
func (g *GameGrid) OnMount(_ *textual.Mount) {
	if game, ok := g.Parent().(*Game); ok {
		game.startInitialGame()
	}
}

// Compose composes the game grid (Python: compose).
func (g *GameGrid) Compose() []any {
	cells := make([]any, 0, gameSize*gameSize)
	for row := 0; row < gameSize; row++ {
		for col := 0; col < gameSize; col++ {
			cells = append(cells, NewGameCell(row, col))
		}
	}
	return cells
}

// ---------------------------------------------------------------------------
// Game screen
// ---------------------------------------------------------------------------

// Game is the main 5x5 game grid screen (Python: Game).
type Game struct {
	textual.Screen

	// started ensures the initial new game runs once.
	started atomic.Bool
}

// NewGame creates the game screen.
func NewGame() *Game {
	game := &Game{}
	game.Init(game)
	return game
}

// DOMBindings returns the bindings for the main game grid.
func (g *Game) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("n", "new_game", txbinding.WithBindingDescription("New Game")),
		txbinding.NewBinding("question_mark", "app.push_screen('help')", txbinding.WithBindingDescription("Help"), txbinding.WithBindingKeyDisplay("?")),
		txbinding.NewBinding("q", "app.quit", txbinding.WithBindingDescription("Quit")),
		txbinding.NewBinding("up,w,k", "navigate(-1,0)", txbinding.WithBindingDescription("Move Up"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("down,s,j", "navigate(1,0)", txbinding.WithBindingDescription("Move Down"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("left,a,h", "navigate(0,-1)", txbinding.WithBindingDescription("Move Left"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("right,d,l", "navigate(0,1)", txbinding.WithBindingDescription("Move Right"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("space", "move", txbinding.WithBindingDescription("Toggle"), txbinding.WithBindingShow(false)),
	}
}

// filledCells returns the collection of cells that are currently turned on
// (Python: Game.filled_cells).
func (g *Game) filledCells() *textual.DOMQuery {
	query, err := g.Query("GameCell.filled")
	if err != nil {
		return nil
	}
	return query
}

// filledCount returns the number of cells that are currently filled (Python:
// Game.filled_count).
func (g *Game) filledCount() int {
	query := g.filledCells()
	if query == nil {
		return 0
	}
	return query.Len()
}

// allFilled reports whether all the cells are filled (Python: Game.all_filled).
func (g *Game) allFilled() bool {
	return g.filledCount() == gameSize*gameSize
}

// gamePlayable marks the game as playable, or not (Python: game_playable).
func (g *Game) gamePlayable(playable bool) {
	node, err := g.QueryOne(textual.QueryTypeOf[*GameGrid]())
	if err != nil {
		return
	}
	if grid, ok := node.(*GameGrid); ok {
		_ = grid.SetDisabled(!playable)
	}
}

// cell returns the cell at a given location (Python: Game.cell).
func (g *Game) cell(row, col int) *GameCell {
	node, err := g.QueryOne("#"+gameCellID(row, col), textual.QueryTypeOf[*GameCell]())
	if err != nil {
		return nil
	}
	cell, _ := node.(*GameCell)
	return cell
}

// header returns the GameHeader widget.
func (g *Game) header() *GameHeader {
	node, err := g.QueryOne(textual.QueryTypeOf[*GameHeader]())
	if err != nil {
		return nil
	}
	header, _ := node.(*GameHeader)
	return header
}

// winnerMessage returns the winner message widget.
func (g *Game) winnerMessage() *WinnerMessage {
	node, err := g.QueryOne(textual.QueryTypeOf[*WinnerMessage]())
	if err != nil {
		return nil
	}
	winner, _ := node.(*WinnerMessage)
	return winner
}

// Compose composes the game screen (Python: compose).
func (g *Game) Compose() []any {
	return []any{
		NewGameHeader(),
		NewGameGrid(),
		textual.NewFooter(),
		NewWinnerMessage(),
	}
}

// toggleCell toggles an individual cell, but only if it's in bounds (Python:
// toggle_cell).
func (g *Game) toggleCell(row, col int) {
	if 0 <= row && row <= gameSize-1 && 0 <= col && col <= gameSize-1 {
		if cell := g.cell(row, col); cell != nil {
			_ = cell.ToggleClass("filled")
		}
	}
}

// gamePattern is Game._PATTERN.
var gamePattern = []int{-1, 1, 0, 0, 0}

// toggleCells toggles a 5x5 pattern around the given cell (Python:
// toggle_cells).
func (g *Game) toggleCells(cell *GameCell) {
	if cell == nil {
		return
	}
	for index, rowOffset := range gamePattern {
		colOffset := gamePattern[len(gamePattern)-1-index]
		g.toggleCell(cell.Row+rowOffset, cell.Col+colOffset)
	}
	if header := g.header(); header != nil {
		_ = header.SetFilled(g.filledCount())
	}
}

// makeMoveOn makes a move on the given cell (Python: make_move_on).
func (g *Game) makeMoveOn(cell *GameCell) {
	g.toggleCells(cell)
	header := g.header()
	if header == nil {
		return
	}
	_ = header.SetMoves(header.Moves() + 1)
	if g.allFilled() {
		if winner := g.winnerMessage(); winner != nil {
			winner.Show(header.Moves())
		}
		g.gamePlayable(false)
	}
}

// OnButtonPressed reacts to a press of a button on the game grid (Python:
// on_button_pressed).
func (g *Game) OnButtonPressed(event *textual.ButtonPressed) {
	if event == nil || event.Button == nil {
		return
	}
	// GameCell embeds Button; ButtonPressed.Button is the embedded *Button and
	// its owner is the outer *GameCell.
	cell, ok := event.Button.Owner().(*GameCell)
	if !ok || cell == nil {
		return
	}
	g.makeMoveOn(cell)
}

// ActionNewGame starts a new game (Python: action_new_game).
func (g *Game) ActionNewGame() {
	if header := g.header(); header != nil {
		_ = header.SetMoves(0)
	}
	if cells := g.filledCells(); cells != nil {
		cells.RemoveClass("filled")
	}
	if winner := g.winnerMessage(); winner != nil {
		winner.Hide()
	}
	middle := g.cell(gameSize/2, gameSize/2)
	if middle != nil {
		g.toggleCells(middle)
		g.SetFocus(middle)
	}
	g.gamePlayable(true)
}

// focusedCell returns the focused cell, if the focused widget is a game cell.
func (g *Game) focusedCell() (*GameCell, int, int, bool) {
	cell, ok := g.Focused.(*GameCell)
	if !ok || cell == nil {
		return nil, 0, 0, false
	}
	return cell, cell.Row, cell.Col, true
}

// ActionNavigate navigates to a new cell by the given offsets (Python:
// action_navigate).
func (g *Game) ActionNavigate(row, col int) {
	_, currentRow, currentCol, ok := g.focusedCell()
	if !ok {
		return
	}
	newRow := ((currentRow+row)%gameSize + gameSize) % gameSize
	newCol := ((currentCol+col)%gameSize + gameSize) % gameSize
	if target := g.cell(newRow, newCol); target != nil {
		g.SetFocus(target)
	}
}

// ActionMove makes a move on the current cell (Python: action_move).
func (g *Game) ActionMove() {
	cell, _, _, ok := g.focusedCell()
	if !ok {
		return
	}
	cell.Press()
}

// startInitialGame starts the initial game once the cells exist (Python:
// Game.on_mount -> action_new_game).
func (g *Game) startInitialGame() {
	if g.cell(gameSize/2, gameSize/2) == nil {
		// The GameGrid has not composed its cells yet; GameGrid.OnMount calls
		// this again once they exist.
		return
	}
	if g.started.CompareAndSwap(false, true) {
		g.ActionNewGame()
	}
}

// OnMount gets the game started when we first mount (Python: on_mount).
func (g *Game) OnMount(_ *textual.Mount) {
	g.startInitialGame()
}

// ---------------------------------------------------------------------------
// App
// ---------------------------------------------------------------------------

// FiveByFive is the main 5x5 application class (Python: FiveByFive).
type FiveByFive struct {
	textual.App
}

// NewFiveByFive creates the 5x5 app.
func NewFiveByFive() *FiveByFive {
	app := &FiveByFive{}
	app.Init(app,
		textual.WithAppCSS(fiveByFiveTCSS),
		textual.WithAppTitle("5x5 -- A little annoying puzzle"),
		textual.WithAppScreens(map[string]any{
			"help": func() any { return NewHelp() },
		}),
		textual.WithAppBindings(
			txbinding.NewBinding("ctrl+d", "toggle_dark", txbinding.WithBindingDescription("Toggle Dark Mode")),
		),
	)
	return app
}

// OnMount sets up the application on startup (Python: on_mount).
func (a *FiveByFive) OnMount(_ *textual.Mount) {
	_, _ = a.PushScreen(NewGame(), nil, false)
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewFiveByFive()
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
