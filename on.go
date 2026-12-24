package textual

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"unsafe"

	txcss "github.com/chhongzh/go-textualize/css"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// on.go provides Go-native message handler registration and typed dispatch for
// built-in messages and events.
//
// Python textual attaches @on(...) metadata to methods and discovers handlers
// by walking the class MRO and looking up snake_case method names. Go has no
// decorators and no dynamic method lookup, so this port uses two mechanisms:
//
//   - MessagePump.OnMessage[T], OnSelector[T] and OnSelectorTarget[T] register
//     handlers explicitly on a pump and return an unsubscribe function.
//     OnSelector matches a CSS selector against the message's Control()
//     widget; OnSelectorTarget matches a caller-supplied widget accessor.
//   - Built-in handlers keep their idiomatic OnXxx methods (for example
//     OnKey(*Key) or OnMount(*Mount)) and are invoked through the typed
//     handler interfaces declared in this file. A handler may take the
//     concrete message pointer, MessageItem, or no arguments, and may
//     optionally return an error. Dispatch resolves the OnXxx method by name
//     on each node of the embedding chain and checks that its signature has
//     one of those shapes.

// OnDecoratorError indicates an invalid selector handler registration
// (Python textual._on.OnDecoratorError).
type OnDecoratorError struct {
	Message string
}

// NewOnDecoratorError creates an OnDecoratorError.
func NewOnDecoratorError(message string) *OnDecoratorError {
	return &OnDecoratorError{Message: message}
}

// Error implements the error interface.
func (e *OnDecoratorError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// OnNoWidget reports that a selector was applied to a message attribute that
// is not a widget (Python textual._on.OnNoWidget).
type OnNoWidget struct {
	Message string
}

// NewOnNoWidget creates an OnNoWidget error.
func NewOnNoWidget(message string) *OnNoWidget {
	return &OnNoWidget{Message: message}
}

// Error implements the error interface.
func (e *OnNoWidget) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// Typed handler registration
// ---------------------------------------------------------------------------

// registeredHandler is one entry in a pump's handler registry.
type registeredHandler struct {
	id    uint64
	match func(MessageItem) (bool, error)
	call  func(MessageItem) error
}

// handlerRegistry holds the typed handlers registered on a MessagePump. The
// zero value is ready to use. Entries are kept in registration order and
// dispatched in that order; the lock protects concurrent registration,
// removal and dispatch snapshots.
type handlerRegistry struct {
	mu      sync.RWMutex
	entries []*registeredHandler
	nextID  atomic.Uint64
}

func (r *handlerRegistry) add(match func(MessageItem) (bool, error), call func(MessageItem) error) func() {
	if r == nil || match == nil || call == nil {
		return func() {}
	}
	entry := &registeredHandler{
		id:    r.nextID.Add(1),
		match: match,
		call:  call,
	}
	r.mu.Lock()
	r.entries = append(r.entries, entry)
	r.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			for index, candidate := range r.entries {
				if candidate.id == entry.id {
					r.entries = append(r.entries[:index], r.entries[index+1:]...)
					return
				}
			}
		})
	}
}

func (r *handlerRegistry) snapshot() []*registeredHandler {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.entries) == 0 {
		return nil
	}
	return append([]*registeredHandler(nil), r.entries...)
}

// count reports how many handlers are currently registered.
func (r *handlerRegistry) count() int {
	if r == nil {
		return 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.entries)
}

// registeredHandlerCount reports the number of typed handlers registered on
// the pump.
func (p *MessagePump) registeredHandlerCount() int {
	if p == nil {
		return 0
	}
	return p.handlers.count()
}

// runRegisteredHandlers invokes the typed handlers registered on the pump that
// match item, in registration order. A handler error stops dispatch.
func (p *MessagePump) runRegisteredHandlers(item MessageItem) error {
	if p == nil || item == nil {
		return nil
	}
	for _, handler := range p.handlers.snapshot() {
		matched, err := handler.match(item)
		if err != nil {
			return err
		}
		if !matched {
			continue
		}
		if err := handler.call(item); err != nil {
			return err
		}
	}
	return nil
}

// OnMessage registers handler to be called whenever a message matching T is
// dispatched to this pump (directly, or after bubbling from a child). The
// returned function unregisters the handler.
//
// Matching is by Go type: an exact T value matches, and a message that embeds
// the message type T (Go's equivalent of subclassing) also matches, receiving
// the embedded value. Registering the same function twice creates two
// handlers.
//
// Typed handlers run before the owner's OnXxx methods.
func (p *MessagePump) OnMessage[T any](handler func(T)) (unsubscribe func()) {
	if p == nil || handler == nil {
		return func() {}
	}
	return p.handlers.add(
		func(item MessageItem) (bool, error) {
			_, ok := messageAs[T](item)
			return ok, nil
		},
		func(item MessageItem) error {
			value, ok := messageAs[T](item)
			if !ok {
				return nil
			}
			return recoverHandlerCall(func() error {
				handler(value)
				return nil
			})
		},
	)
}

// OnSelector registers a typed handler that only runs when the message
// matches T and selector matches the message's Control() widget.
//
// It is the Go-native equivalent of Python's @on(MessageType, selector). The
// selector is parsed when OnSelector is called; syntax errors are reported as
// *OnDecoratorError. During dispatch, messages without a sender or without a
// control widget do not match, and a control that is not a widget produces an
// *OnNoWidget error (matching Python).
func (p *MessagePump) OnSelector[T any](selector string, handler func(T)) (unsubscribe func(), err error) {
	return p.OnSelectorTarget[T](selector, nil, handler)
}

// OnSelectorTarget is OnSelector with a custom widget accessor: target
// returns the widget a selector should be matched against (when nil,
// message.Control() is used). It covers Python's ALLOW_SELECTOR_MATCH
// attributes without runtime attribute-name lookup.
func (p *MessagePump) OnSelectorTarget[T any](selector string, target func(T) any, handler func(T)) (unsubscribe func(), err error) {
	if p == nil || handler == nil {
		return func() {}, NewOnDecoratorError("selector handler must not be nil")
	}
	parsed, err := txcss.ParseSelectors(selector)
	if err != nil {
		return func() {}, NewOnDecoratorError(fmt.Sprintf(
			"Unable to parse selector %s for control; check for syntax errors",
			txpycompat.StrRepr(selector),
		))
	}
	return p.handlers.add(
		func(item MessageItem) (bool, error) {
			value, ok := messageAs[T](item)
			if !ok {
				return false, nil
			}
			if item.Sender() == nil {
				return false, nil
			}
			var node any
			if target != nil {
				node = target(value)
			} else {
				node = item.Control()
			}
			if node == nil {
				return false, nil
			}
			if domNodeOf(node) == nil {
				return false, NewOnNoWidget(
					"on decorator can't match against 'control' as it is not a widget.")
			}
			return txcss.Match(parsed, node), nil
		},
		func(item MessageItem) error {
			value, ok := messageAs[T](item)
			if !ok {
				return nil
			}
			return recoverHandlerCall(func() error {
				handler(value)
				return nil
			})
		},
	), nil
}

// recoverHandlerCall invokes call, converting a panic into an error that
// carries the panic value and Go stack (see textualPanicError).
func recoverHandlerCall(call func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	return call()
}

// messageAs converts item to T. An exact type assertion succeeds first; if
// that fails, a message that embeds the target message type is searched for
// the embedded value (Go's analogue of Python's subclass matching).
func messageAs[T any](item MessageItem) (T, bool) {
	var zero T
	if item == nil {
		return zero, false
	}
	if value, ok := item.(T); ok {
		return value, true
	}
	targetType := reflect.TypeOf((*T)(nil)).Elem()
	if targetType == nil {
		return zero, false
	}
	if !MessageEmbeds(item, targetType) {
		return zero, false
	}
	if field, ok := findMessageFieldValue(reflect.ValueOf(item), targetType); ok {
		if value, ok := field.Interface().(T); ok {
			return value, true
		}
	}
	return zero, false
}

// findMessageFieldValue searches the anonymous (embedded) fields of value for
// a value assignable to target and returns it (or its address). Only embedded
// fields are considered: Go embedding is the analogue of message inheritance.
func findMessageFieldValue(value reflect.Value, target reflect.Type) (reflect.Value, bool) {
	if !value.IsValid() {
		return reflect.Value{}, false
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	valueType := value.Type()
	for index := 0; index < value.NumField(); index++ {
		if !valueType.Field(index).Anonymous {
			continue
		}
		field := value.Field(index)
		// Access unexported embedded fields through an addressable view so
		// that their values can be returned as interfaces.
		if field.CanAddr() && !field.CanInterface() {
			field = reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
		}
		if field.CanInterface() && field.Type().AssignableTo(target) {
			return field, true
		}
		if field.CanAddr() && field.Addr().Type().AssignableTo(target) {
			return field.Addr(), true
		}
		if found, ok := findMessageFieldValue(field, target); ok {
			return found, true
		}
	}
	return reflect.Value{}, false
}

// ---------------------------------------------------------------------------
// Built-in handler interfaces
// ---------------------------------------------------------------------------
// ActionHandler is implemented by hosts that handle Action messages with a
// typed OnAction method.
type ActionHandler interface {
	OnAction(*Action)
}

// AppBlurHandler is implemented by hosts that handle AppBlur messages with a
// typed OnAppBlur method.
type AppBlurHandler interface {
	OnAppBlur(*AppBlur)
}

// AppFocusHandler is implemented by hosts that handle AppFocus messages with a
// typed OnAppFocus method.
type AppFocusHandler interface {
	OnAppFocus(*AppFocus)
}

// BlurHandler is implemented by hosts that handle Blur messages with a
// typed OnBlur method.
type BlurHandler interface {
	OnBlur(*Blur)
}

// ButtonPressedHandler is implemented by hosts that handle ButtonPressed messages with a
// typed OnButtonPressed method.
type ButtonPressedHandler interface {
	OnButtonPressed(*ButtonPressed)
}

// CallbackHandler is implemented by hosts that handle Callback messages with a
// typed OnCallback method.
type CallbackHandler interface {
	OnCallback(*Callback)
}

// CheckboxChangedHandler is implemented by hosts that handle CheckboxChanged messages with a
// typed OnCheckboxChanged method.
type CheckboxChangedHandler interface {
	OnCheckboxChanged(*CheckboxChanged)
}

// ClickHandler is implemented by hosts that handle Click messages with a
// typed OnClick method.
type ClickHandler interface {
	OnClick(*Click)
}

// CollapsibleCollapsedHandler is implemented by hosts that handle CollapsibleCollapsed messages with a
// typed OnCollapsibleCollapsed method.
type CollapsibleCollapsedHandler interface {
	OnCollapsibleCollapsed(*CollapsibleCollapsed)
}

// CollapsibleExpandedHandler is implemented by hosts that handle CollapsibleExpanded messages with a
// typed OnCollapsibleExpanded method.
type CollapsibleExpandedHandler interface {
	OnCollapsibleExpanded(*CollapsibleExpanded)
}

// CollapsibleTitleToggleHandler is implemented by hosts that handle CollapsibleTitleToggle messages with a
// typed OnCollapsibleTitleToggle method.
type CollapsibleTitleToggleHandler interface {
	OnCollapsibleTitleToggle(*CollapsibleTitleToggle)
}

// CollapsibleToggledHandler is implemented by hosts that handle CollapsibleToggled messages with a
// typed OnCollapsibleToggled method.
type CollapsibleToggledHandler interface {
	OnCollapsibleToggled(*CollapsibleToggled)
}

// CommandPaletteClosedHandler is implemented by hosts that handle CommandPaletteClosed messages with a
// typed OnCommandPaletteClosed method.
type CommandPaletteClosedHandler interface {
	OnCommandPaletteClosed(*CommandPaletteClosed)
}

// CommandPaletteOpenedHandler is implemented by hosts that handle CommandPaletteOpened messages with a
// typed OnCommandPaletteOpened method.
type CommandPaletteOpenedHandler interface {
	OnCommandPaletteOpened(*CommandPaletteOpened)
}

// CommandPaletteOptionHighlightedHandler is implemented by hosts that handle CommandPaletteOptionHighlighted messages with a
// typed OnCommandPaletteOptionHighlighted method.
type CommandPaletteOptionHighlightedHandler interface {
	OnCommandPaletteOptionHighlighted(*CommandPaletteOptionHighlighted)
}

// ComposeHandler is implemented by hosts that handle Compose messages with a
// typed OnCompose method.
type ComposeHandler interface {
	OnCompose(*Compose)
}

// CursorPositionHandler is implemented by hosts that handle CursorPosition messages with a
// typed OnCursorPosition method.
type CursorPositionHandler interface {
	OnCursorPosition(*CursorPosition)
}

// DataTableCellHighlightedHandler is implemented by hosts that handle DataTableCellHighlighted messages with a
// typed OnDataTableCellHighlighted method.
type DataTableCellHighlightedHandler interface {
	OnDataTableCellHighlighted(*DataTableCellHighlighted)
}

// DataTableCellSelectedHandler is implemented by hosts that handle DataTableCellSelected messages with a
// typed OnDataTableCellSelected method.
type DataTableCellSelectedHandler interface {
	OnDataTableCellSelected(*DataTableCellSelected)
}

// DataTableColumnHighlightedHandler is implemented by hosts that handle DataTableColumnHighlighted messages with a
// typed OnDataTableColumnHighlighted method.
type DataTableColumnHighlightedHandler interface {
	OnDataTableColumnHighlighted(*DataTableColumnHighlighted)
}

// DataTableColumnSelectedHandler is implemented by hosts that handle DataTableColumnSelected messages with a
// typed OnDataTableColumnSelected method.
type DataTableColumnSelectedHandler interface {
	OnDataTableColumnSelected(*DataTableColumnSelected)
}

// DataTableHeaderSelectedHandler is implemented by hosts that handle DataTableHeaderSelected messages with a
// typed OnDataTableHeaderSelected method.
type DataTableHeaderSelectedHandler interface {
	OnDataTableHeaderSelected(*DataTableHeaderSelected)
}

// DataTableRowHighlightedHandler is implemented by hosts that handle DataTableRowHighlighted messages with a
// typed OnDataTableRowHighlighted method.
type DataTableRowHighlightedHandler interface {
	OnDataTableRowHighlighted(*DataTableRowHighlighted)
}

// DataTableRowLabelSelectedHandler is implemented by hosts that handle DataTableRowLabelSelected messages with a
// typed OnDataTableRowLabelSelected method.
type DataTableRowLabelSelectedHandler interface {
	OnDataTableRowLabelSelected(*DataTableRowLabelSelected)
}

// DataTableRowSelectedHandler is implemented by hosts that handle DataTableRowSelected messages with a
// typed OnDataTableRowSelected method.
type DataTableRowSelectedHandler interface {
	OnDataTableRowSelected(*DataTableRowSelected)
}

// DeliveryCompleteHandler is implemented by hosts that handle DeliveryComplete messages with a
// typed OnDeliveryComplete method.
type DeliveryCompleteHandler interface {
	OnDeliveryComplete(*DeliveryComplete)
}

// DeliveryFailedHandler is implemented by hosts that handle DeliveryFailed messages with a
// typed OnDeliveryFailed method.
type DeliveryFailedHandler interface {
	OnDeliveryFailed(*DeliveryFailed)
}

// DescendantBlurHandler is implemented by hosts that handle DescendantBlur messages with a
// typed OnDescendantBlur method.
type DescendantBlurHandler interface {
	OnDescendantBlur(*DescendantBlur)
}

// DescendantFocusHandler is implemented by hosts that handle DescendantFocus messages with a
// typed OnDescendantFocus method.
type DescendantFocusHandler interface {
	OnDescendantFocus(*DescendantFocus)
}

// DirectoryTreeDirectorySelectedHandler is implemented by hosts that handle DirectoryTreeDirectorySelected messages with a
// typed OnDirectoryTreeDirectorySelected method.
type DirectoryTreeDirectorySelectedHandler interface {
	OnDirectoryTreeDirectorySelected(*DirectoryTreeDirectorySelected)
}

// DirectoryTreeFileSelectedHandler is implemented by hosts that handle DirectoryTreeFileSelected messages with a
// typed OnDirectoryTreeFileSelected method.
type DirectoryTreeFileSelectedHandler interface {
	OnDirectoryTreeFileSelected(*DirectoryTreeFileSelected)
}

// EnterHandler is implemented by hosts that handle Enter messages with a
// typed OnEnter method.
type EnterHandler interface {
	OnEnter(*Enter)
}

// ExitAppHandler is implemented by hosts that handle ExitApp messages with a
// typed OnExitApp method.
type ExitAppHandler interface {
	OnExitApp(*ExitApp)
}

// FocusHandler is implemented by hosts that handle Focus messages with a
// typed OnFocus method.
type FocusHandler interface {
	OnFocus(*Focus)
}

// HideHandler is implemented by hosts that handle Hide messages with a
// typed OnHide method.
type HideHandler interface {
	OnHide(*Hide)
}

// IdleHandler is implemented by hosts that handle Idle messages with a
// typed OnIdle method.
type IdleHandler interface {
	OnIdle(*Idle)
}

// InBandWindowResizeHandler is implemented by hosts that handle InBandWindowResize messages with a
// typed OnInBandWindowResize method.
type InBandWindowResizeHandler interface {
	OnInBandWindowResize(*InBandWindowResize)
}

// InputBlurredHandler is implemented by hosts that handle InputBlurred messages with a
// typed OnInputBlurred method.
type InputBlurredHandler interface {
	OnInputBlurred(*InputBlurred)
}

// InputChangedHandler is implemented by hosts that handle InputChanged messages with a
// typed OnInputChanged method.
type InputChangedHandler interface {
	OnInputChanged(*InputChanged)
}

// InputSubmittedHandler is implemented by hosts that handle InputSubmitted messages with a
// typed OnInputSubmitted method.
type InputSubmittedHandler interface {
	OnInputSubmitted(*InputSubmitted)
}

// KeyMessageHandler is implemented by hosts that handle Key messages with a
// typed OnKey method.
type KeyMessageHandler interface {
	OnKey(*Key)
}

// LayoutMessageHandler is implemented by hosts that handle LayoutMessage messages with a
// typed OnLayoutMessage method.
type LayoutMessageHandler interface {
	OnLayoutMessage(*LayoutMessage)
}

// LeaveHandler is implemented by hosts that handle Leave messages with a
// typed OnLeave method.
type LeaveHandler interface {
	OnLeave(*Leave)
}

// ListItemChildClickedHandler is implemented by hosts that handle ListItemChildClicked messages with a
// typed OnListItemChildClicked method.
type ListItemChildClickedHandler interface {
	OnListItemChildClicked(*ListItemChildClicked)
}

// ListViewHighlightedHandler is implemented by hosts that handle ListViewHighlighted messages with a
// typed OnListViewHighlighted method.
type ListViewHighlightedHandler interface {
	OnListViewHighlighted(*ListViewHighlighted)
}

// ListViewSelectedHandler is implemented by hosts that handle ListViewSelected messages with a
// typed OnListViewSelected method.
type ListViewSelectedHandler interface {
	OnListViewSelected(*ListViewSelected)
}

// LoadHandler is implemented by hosts that handle LoadEvent messages with a
// typed OnLoad method.
type LoadHandler interface {
	OnLoad(*LoadEvent)
}

// MarkdownLinkClickedHandler is implemented by hosts that handle MarkdownLinkClicked messages with a
// typed OnMarkdownLinkClicked method.
type MarkdownLinkClickedHandler interface {
	OnMarkdownLinkClicked(*MarkdownLinkClicked)
}

// MarkdownTableOfContentsSelectedHandler is implemented by hosts that handle MarkdownTableOfContentsSelected messages with a
// typed OnMarkdownTableOfContentsSelected method.
type MarkdownTableOfContentsSelectedHandler interface {
	OnMarkdownTableOfContentsSelected(*MarkdownTableOfContentsSelected)
}

// MarkdownTableOfContentsUpdatedHandler is implemented by hosts that handle MarkdownTableOfContentsUpdated messages with a
// typed OnMarkdownTableOfContentsUpdated method.
type MarkdownTableOfContentsUpdatedHandler interface {
	OnMarkdownTableOfContentsUpdated(*MarkdownTableOfContentsUpdated)
}

// MarkdownViewerNavigatorUpdatedHandler is implemented by hosts that handle MarkdownViewerNavigatorUpdated messages with a
// typed OnMarkdownViewerNavigatorUpdated method.
type MarkdownViewerNavigatorUpdatedHandler interface {
	OnMarkdownViewerNavigatorUpdated(*MarkdownViewerNavigatorUpdated)
}

// MountHandler is implemented by hosts that handle Mount messages with a
// typed OnMount method.
type MountHandler interface {
	OnMount(*Mount)
}

// MouseCaptureHandler is implemented by hosts that handle MouseCapture messages with a
// typed OnMouseCapture method.
type MouseCaptureHandler interface {
	OnMouseCapture(*MouseCapture)
}

// MouseDownHandler is implemented by hosts that handle MouseDown messages with a
// typed OnMouseDown method.
type MouseDownHandler interface {
	OnMouseDown(*MouseDown)
}

// MouseMoveHandler is implemented by hosts that handle MouseMove messages with a
// typed OnMouseMove method.
type MouseMoveHandler interface {
	OnMouseMove(*MouseMove)
}

// MouseReleaseHandler is implemented by hosts that handle MouseRelease messages with a
// typed OnMouseRelease method.
type MouseReleaseHandler interface {
	OnMouseRelease(*MouseRelease)
}

// MouseScrollDownHandler is implemented by hosts that handle MouseScrollDown messages with a
// typed OnMouseScrollDown method.
type MouseScrollDownHandler interface {
	OnMouseScrollDown(*MouseScrollDown)
}

// MouseScrollLeftHandler is implemented by hosts that handle MouseScrollLeft messages with a
// typed OnMouseScrollLeft method.
type MouseScrollLeftHandler interface {
	OnMouseScrollLeft(*MouseScrollLeft)
}

// MouseScrollRightHandler is implemented by hosts that handle MouseScrollRight messages with a
// typed OnMouseScrollRight method.
type MouseScrollRightHandler interface {
	OnMouseScrollRight(*MouseScrollRight)
}

// MouseScrollUpHandler is implemented by hosts that handle MouseScrollUp messages with a
// typed OnMouseScrollUp method.
type MouseScrollUpHandler interface {
	OnMouseScrollUp(*MouseScrollUp)
}

// MouseUpHandler is implemented by hosts that handle MouseUp messages with a
// typed OnMouseUp method.
type MouseUpHandler interface {
	OnMouseUp(*MouseUp)
}

// NotifyHandler is implemented by hosts that handle Notify messages with a
// typed OnNotify method.
type NotifyHandler interface {
	OnNotify(*Notify)
}

// OptionListOptionHighlightedHandler is implemented by hosts that handle OptionListOptionHighlighted messages with a
// typed OnOptionListOptionHighlighted method.
type OptionListOptionHighlightedHandler interface {
	OnOptionListOptionHighlighted(*OptionListOptionHighlighted)
}

// OptionListOptionMessageHandler is implemented by hosts that handle OptionListOptionMessage messages with a
// typed OnOptionListOptionMessage method.
type OptionListOptionMessageHandler interface {
	OnOptionListOptionMessage(*OptionListOptionMessage)
}

// OptionListOptionSelectedHandler is implemented by hosts that handle OptionListOptionSelected messages with a
// typed OnOptionListOptionSelected method.
type OptionListOptionSelectedHandler interface {
	OnOptionListOptionSelected(*OptionListOptionSelected)
}

// PasteHandler is implemented by hosts that handle Paste messages with a
// typed OnPaste method.
type PasteHandler interface {
	OnPaste(*Paste)
}

// PrintHandler is implemented by hosts that handle Print messages with a
// typed OnPrint method.
type PrintHandler interface {
	OnPrint(*Print)
}

// PruneHandler is implemented by hosts that handle Prune messages with a
// typed OnPrune method.
type PruneHandler interface {
	OnPrune(*Prune)
}

// RadioButtonChangedHandler is implemented by hosts that handle RadioButtonChanged messages with a
// typed OnRadioButtonChanged method.
type RadioButtonChangedHandler interface {
	OnRadioButtonChanged(*RadioButtonChanged)
}

// RadioSetChangedHandler is implemented by hosts that handle RadioSetChanged messages with a
// typed OnRadioSetChanged method.
type RadioSetChangedHandler interface {
	OnRadioSetChanged(*RadioSetChanged)
}

// ReadyHandler is implemented by hosts that handle Ready messages with a
// typed OnReady method.
type ReadyHandler interface {
	OnReady(*Ready)
}

// ResizeHandler is implemented by hosts that handle Resize messages with a
// typed OnResize method.
type ResizeHandler interface {
	OnResize(*Resize)
}

// ScreenResumeHandler is implemented by hosts that handle ScreenResume messages with a
// typed OnScreenResume method.
type ScreenResumeHandler interface {
	OnScreenResume(*ScreenResume)
}

// ScreenSuspendHandler is implemented by hosts that handle ScreenSuspend messages with a
// typed OnScreenSuspend method.
type ScreenSuspendHandler interface {
	OnScreenSuspend(*ScreenSuspend)
}

// ScrollDownHandler is implemented by hosts that handle ScrollDown messages with a
// typed OnScrollDown method.
type ScrollDownHandler interface {
	OnScrollDown(*ScrollDown)
}

// ScrollLeftHandler is implemented by hosts that handle ScrollLeft messages with a
// typed OnScrollLeft method.
type ScrollLeftHandler interface {
	OnScrollLeft(*ScrollLeft)
}

// ScrollMessageHandler is implemented by hosts that handle ScrollMessage messages with a
// typed OnScrollMessage method.
type ScrollMessageHandler interface {
	OnScrollMessage(*ScrollMessage)
}

// ScrollRightHandler is implemented by hosts that handle ScrollRight messages with a
// typed OnScrollRight method.
type ScrollRightHandler interface {
	OnScrollRight(*ScrollRight)
}

// ScrollToHandler is implemented by hosts that handle ScrollTo messages with a
// typed OnScrollTo method.
type ScrollToHandler interface {
	OnScrollTo(*ScrollTo)
}

// ScrollToRegionHandler is implemented by hosts that handle ScrollToRegion messages with a
// typed OnScrollToRegion method.
type ScrollToRegionHandler interface {
	OnScrollToRegion(*ScrollToRegion)
}

// ScrollUpHandler is implemented by hosts that handle ScrollUp messages with a
// typed OnScrollUp method.
type ScrollUpHandler interface {
	OnScrollUp(*ScrollUp)
}

// SelectChangedHandler is implemented by hosts that handle SelectChanged messages with a
// typed OnSelectChanged method.
type SelectChangedHandler interface {
	OnSelectChanged(*SelectChanged)
}

// SelectCurrentToggleHandler is implemented by hosts that handle SelectCurrentToggle messages with a
// typed OnSelectCurrentToggle method.
type SelectCurrentToggleHandler interface {
	OnSelectCurrentToggle(*SelectCurrentToggle)
}

// SelectOverlayDismissHandler is implemented by hosts that handle SelectOverlayDismiss messages with a
// typed OnSelectOverlayDismiss method.
type SelectOverlayDismissHandler interface {
	OnSelectOverlayDismiss(*SelectOverlayDismiss)
}

// SelectOverlayUpdateSelectionHandler is implemented by hosts that handle SelectOverlayUpdateSelection messages with a
// typed OnSelectOverlayUpdateSelection method.
type SelectOverlayUpdateSelectionHandler interface {
	OnSelectOverlayUpdateSelection(*SelectOverlayUpdateSelection)
}

// SelectionListSelectedChangedHandler is implemented by hosts that handle SelectionListSelectedChanged messages with a
// typed OnSelectionListSelectedChanged method.
type SelectionListSelectedChangedHandler interface {
	OnSelectionListSelectedChanged(*SelectionListSelectedChanged)
}

// SelectionListSelectionHighlightedHandler is implemented by hosts that handle SelectionListSelectionHighlighted messages with a
// typed OnSelectionListSelectionHighlighted method.
type SelectionListSelectionHighlightedHandler interface {
	OnSelectionListSelectionHighlighted(*SelectionListSelectionHighlighted)
}

// SelectionListSelectionMessageHandler is implemented by hosts that handle SelectionListSelectionMessage messages with a
// typed OnSelectionListSelectionMessage method.
type SelectionListSelectionMessageHandler interface {
	OnSelectionListSelectionMessage(*SelectionListSelectionMessage)
}

// SelectionListSelectionToggledHandler is implemented by hosts that handle SelectionListSelectionToggled messages with a
// typed OnSelectionListSelectionToggled method.
type SelectionListSelectionToggledHandler interface {
	OnSelectionListSelectionToggled(*SelectionListSelectionToggled)
}

// ShowHandler is implemented by hosts that handle Show messages with a
// typed OnShow method.
type ShowHandler interface {
	OnShow(*Show)
}

// SignalResumeHandler is implemented by hosts that handle DriverSignalResume messages with a
// typed OnSignalResume method.
type SignalResumeHandler interface {
	OnSignalResume(*DriverSignalResume)
}

// SuggestionReadyHandler is implemented by hosts that handle SuggestionReady messages with a
// typed OnSuggestionReady method.
type SuggestionReadyHandler interface {
	OnSuggestionReady(*SuggestionReady)
}

// SwitchChangedHandler is implemented by hosts that handle SwitchChanged messages with a
// typed OnSwitchChanged method.
type SwitchChangedHandler interface {
	OnSwitchChanged(*SwitchChanged)
}

// TabClickedHandler is implemented by hosts that handle TabClicked messages with a
// typed OnTabClicked method.
type TabClickedHandler interface {
	OnTabClicked(*TabClicked)
}

// TabDisabledHandler is implemented by hosts that handle TabDisabled messages with a
// typed OnTabDisabled method.
type TabDisabledHandler interface {
	OnTabDisabled(*TabDisabled)
}

// TabEnabledHandler is implemented by hosts that handle TabEnabled messages with a
// typed OnTabEnabled method.
type TabEnabledHandler interface {
	OnTabEnabled(*TabEnabled)
}

// TabMessageHandler is implemented by hosts that handle TabMessage messages with a
// typed OnTabMessage method.
type TabMessageHandler interface {
	OnTabMessage(*TabMessage)
}

// TabPaneDisabledHandler is implemented by hosts that handle TabPaneDisabled messages with a
// typed OnTabPaneDisabled method.
type TabPaneDisabledHandler interface {
	OnTabPaneDisabled(*TabPaneDisabled)
}

// TabPaneEnabledHandler is implemented by hosts that handle TabPaneEnabled messages with a
// typed OnTabPaneEnabled method.
type TabPaneEnabledHandler interface {
	OnTabPaneEnabled(*TabPaneEnabled)
}

// TabPaneFocusedHandler is implemented by hosts that handle TabPaneFocused messages with a
// typed OnTabPaneFocused method.
type TabPaneFocusedHandler interface {
	OnTabPaneFocused(*TabPaneFocused)
}

// TabPaneMessageHandler is implemented by hosts that handle TabPaneMessage messages with a
// typed OnTabPaneMessage method.
type TabPaneMessageHandler interface {
	OnTabPaneMessage(*TabPaneMessage)
}

// TabRelabelledHandler is implemented by hosts that handle TabRelabelled messages with a
// typed OnTabRelabelled method.
type TabRelabelledHandler interface {
	OnTabRelabelled(*TabRelabelled)
}

// TabbedContentClearedHandler is implemented by hosts that handle TabbedContentCleared messages with a
// typed OnTabbedContentCleared method.
type TabbedContentClearedHandler interface {
	OnTabbedContentCleared(*TabbedContentCleared)
}

// TabbedContentTabActivatedHandler is implemented by hosts that handle TabbedContentTabActivated messages with a
// typed OnTabbedContentTabActivated method.
type TabbedContentTabActivatedHandler interface {
	OnTabbedContentTabActivated(*TabbedContentTabActivated)
}

// TabsClearedHandler is implemented by hosts that handle TabsCleared messages with a
// typed OnTabsCleared method.
type TabsClearedHandler interface {
	OnTabsCleared(*TabsCleared)
}

// TabsTabActivatedHandler is implemented by hosts that handle TabsTabActivated messages with a
// typed OnTabsTabActivated method.
type TabsTabActivatedHandler interface {
	OnTabsTabActivated(*TabsTabActivated)
}

// TabsTabDisabledHandler is implemented by hosts that handle TabsTabDisabled messages with a
// typed OnTabsTabDisabled method.
type TabsTabDisabledHandler interface {
	OnTabsTabDisabled(*TabsTabDisabled)
}

// TabsTabEnabledHandler is implemented by hosts that handle TabsTabEnabled messages with a
// typed OnTabsTabEnabled method.
type TabsTabEnabledHandler interface {
	OnTabsTabEnabled(*TabsTabEnabled)
}

// TabsTabHiddenHandler is implemented by hosts that handle TabsTabHidden messages with a
// typed OnTabsTabHidden method.
type TabsTabHiddenHandler interface {
	OnTabsTabHidden(*TabsTabHidden)
}

// TabsTabMessageHandler is implemented by hosts that handle TabsTabMessage messages with a
// typed OnTabsTabMessage method.
type TabsTabMessageHandler interface {
	OnTabsTabMessage(*TabsTabMessage)
}

// TabsTabShownHandler is implemented by hosts that handle TabsTabShown messages with a
// typed OnTabsTabShown method.
type TabsTabShownHandler interface {
	OnTabsTabShown(*TabsTabShown)
}

// TerminalSupportsSynchronizedOutputHandler is implemented by hosts that handle TerminalSupportsSynchronizedOutput messages with a
// typed OnTerminalSupportsSynchronizedOutput method.
type TerminalSupportsSynchronizedOutputHandler interface {
	OnTerminalSupportsSynchronizedOutput(*TerminalSupportsSynchronizedOutput)
}

// TextAreaChangedHandler is implemented by hosts that handle TextAreaChanged messages with a
// typed OnTextAreaChanged method.
type TextAreaChangedHandler interface {
	OnTextAreaChanged(*TextAreaChanged)
}

// TextAreaSelectionChangedHandler is implemented by hosts that handle TextAreaSelectionChanged messages with a
// typed OnTextAreaSelectionChanged method.
type TextAreaSelectionChangedHandler interface {
	OnTextAreaSelectionChanged(*TextAreaSelectionChanged)
}

// TextSelectedHandler is implemented by hosts that handle TextSelected messages with a
// typed OnTextSelected method.
type TextSelectedHandler interface {
	OnTextSelected(*TextSelected)
}

// TimerHandler is implemented by hosts that handle timerEventMessage messages with a
// typed OnTimer method.
type TimerHandler interface {
	OnTimer(*TimerEvent)
}

// ToggleButtonChangedHandler is implemented by hosts that handle ToggleButtonChanged messages with a
// typed OnToggleButtonChanged method.
type ToggleButtonChangedHandler interface {
	OnToggleButtonChanged(*ToggleButtonChanged)
}

// TreeNodeCollapsedHandler is implemented by hosts that handle TreeNodeCollapsed messages with a
// typed OnTreeNodeCollapsed method.
type TreeNodeCollapsedHandler interface {
	OnTreeNodeCollapsed(*TreeNodeCollapsed)
}

// TreeNodeExpandedHandler is implemented by hosts that handle TreeNodeExpanded messages with a
// typed OnTreeNodeExpanded method.
type TreeNodeExpandedHandler interface {
	OnTreeNodeExpanded(*TreeNodeExpanded)
}

// TreeNodeHighlightedHandler is implemented by hosts that handle TreeNodeHighlighted messages with a
// typed OnTreeNodeHighlighted method.
type TreeNodeHighlightedHandler interface {
	OnTreeNodeHighlighted(*TreeNodeHighlighted)
}

// TreeNodeSelectedHandler is implemented by hosts that handle TreeNodeSelected messages with a
// typed OnTreeNodeSelected method.
type TreeNodeSelectedHandler interface {
	OnTreeNodeSelected(*TreeNodeSelected)
}

// UnderlineClickedHandler is implemented by hosts that handle UnderlineClicked messages with a
// typed OnUnderlineClicked method.
type UnderlineClickedHandler interface {
	OnUnderlineClicked(*UnderlineClicked)
}

// UnmountHandler is implemented by hosts that handle Unmount messages with a
// typed OnUnmount method.
type UnmountHandler interface {
	OnUnmount(*Unmount)
}

// UpdateHandler is implemented by hosts that handle Update messages with a
// typed OnUpdate method.
type UpdateHandler interface {
	OnUpdate(*Update)
}

// UpdateScrollHandler is implemented by hosts that handle UpdateScroll messages with a
// typed OnUpdateScroll method.
type UpdateScrollHandler interface {
	OnUpdateScroll(*UpdateScroll)
}

// WorkerStateChangedHandler is implemented by hosts that handle WorkerStateChanged messages with a
// typed OnWorkerStateChanged method.
type WorkerStateChangedHandler interface {
	OnWorkerStateChanged(*WorkerStateChanged)
}

// ---------------------------------------------------------------------------
// Built-in handler dispatch
// ---------------------------------------------------------------------------

// builtinErrorType and builtinMessageItemType are the reflected types matched
// by built-in handler methods.
var (
	builtinErrorType       = reflect.TypeFor[error]()
	builtinMessageItemType = reflect.TypeFor[MessageItem]()
)

// builtinHandler binds a built-in message type to the Go handler method that
// receives it.
type builtinHandler struct {
	methodName string
}

// invoke calls the handler method on a single node of a host's embedding
// chain. handled reports whether the node declares a matching method shape.
func (h builtinHandler) invoke(node any, item MessageItem) (handled bool, err error) {
	return invokeBuiltinHandler(node, item, h.methodName)
}

// builtinHandlerNames maps each built-in message pointer type to the name of
// the OnXxx handler method that receives it.
var builtinHandlerNames = map[reflect.Type]string{
	reflect.TypeFor[*Action]():                             "OnAction",
	reflect.TypeFor[*AppBlur]():                            "OnAppBlur",
	reflect.TypeFor[*AppFocus]():                           "OnAppFocus",
	reflect.TypeFor[*Blur]():                               "OnBlur",
	reflect.TypeFor[*ButtonPressed]():                      "OnButtonPressed",
	reflect.TypeFor[*Callback]():                           "OnCallback",
	reflect.TypeFor[*CheckboxChanged]():                    "OnCheckboxChanged",
	reflect.TypeFor[*Click]():                              "OnClick",
	reflect.TypeFor[*closeMessagesMessage]():               "OnCloseMessages",
	reflect.TypeFor[*CollapsibleCollapsed]():               "OnCollapsibleCollapsed",
	reflect.TypeFor[*CollapsibleExpanded]():                "OnCollapsibleExpanded",
	reflect.TypeFor[*CollapsibleTitleToggle]():             "OnCollapsibleTitleToggle",
	reflect.TypeFor[*CollapsibleToggled]():                 "OnCollapsibleToggled",
	reflect.TypeFor[*CommandPaletteClosed]():               "OnCommandPaletteClosed",
	reflect.TypeFor[*CommandPaletteOpened]():               "OnCommandPaletteOpened",
	reflect.TypeFor[*CommandPaletteOptionHighlighted]():    "OnCommandPaletteOptionHighlighted",
	reflect.TypeFor[*Compose]():                            "OnCompose",
	reflect.TypeFor[*CursorPosition]():                     "OnCursorPosition",
	reflect.TypeFor[*DataTableCellHighlighted]():           "OnDataTableCellHighlighted",
	reflect.TypeFor[*DataTableCellSelected]():              "OnDataTableCellSelected",
	reflect.TypeFor[*DataTableColumnHighlighted]():         "OnDataTableColumnHighlighted",
	reflect.TypeFor[*DataTableColumnSelected]():            "OnDataTableColumnSelected",
	reflect.TypeFor[*DataTableHeaderSelected]():            "OnDataTableHeaderSelected",
	reflect.TypeFor[*DataTableRowHighlighted]():            "OnDataTableRowHighlighted",
	reflect.TypeFor[*DataTableRowLabelSelected]():          "OnDataTableRowLabelSelected",
	reflect.TypeFor[*DataTableRowSelected]():               "OnDataTableRowSelected",
	reflect.TypeFor[*DeliveryComplete]():                   "OnDeliveryComplete",
	reflect.TypeFor[*DeliveryFailed]():                     "OnDeliveryFailed",
	reflect.TypeFor[*DescendantBlur]():                     "OnDescendantBlur",
	reflect.TypeFor[*DescendantFocus]():                    "OnDescendantFocus",
	reflect.TypeFor[*DirectoryTreeDirectorySelected]():     "OnDirectoryTreeDirectorySelected",
	reflect.TypeFor[*DirectoryTreeFileSelected]():          "OnDirectoryTreeFileSelected",
	reflect.TypeFor[*Enter]():                              "OnEnter",
	reflect.TypeFor[*ExitApp]():                            "OnExitApp",
	reflect.TypeFor[*Focus]():                              "OnFocus",
	reflect.TypeFor[*Hide]():                               "OnHide",
	reflect.TypeFor[*Idle]():                               "OnIdle",
	reflect.TypeFor[*InBandWindowResize]():                 "OnInBandWindowResize",
	reflect.TypeFor[*InputBlurred]():                       "OnInputBlurred",
	reflect.TypeFor[*InputChanged]():                       "OnInputChanged",
	reflect.TypeFor[*InputSubmitted]():                     "OnInputSubmitted",
	reflect.TypeFor[*invokeLaterMessage]():                 "OnInvokeLater",
	reflect.TypeFor[*Key]():                                "OnKey",
	reflect.TypeFor[*LayoutMessage]():                      "OnLayoutMessage",
	reflect.TypeFor[*Leave]():                              "OnLeave",
	reflect.TypeFor[*ListItemChildClicked]():               "OnListItemChildClicked",
	reflect.TypeFor[*ListViewHighlighted]():                "OnListViewHighlighted",
	reflect.TypeFor[*ListViewSelected]():                   "OnListViewSelected",
	reflect.TypeFor[*LoadEvent]():                          "OnLoad",
	reflect.TypeFor[*MarkdownLinkClicked]():                "OnMarkdownLinkClicked",
	reflect.TypeFor[*MarkdownTableOfContentsSelected]():    "OnMarkdownTableOfContentsSelected",
	reflect.TypeFor[*MarkdownTableOfContentsUpdated]():     "OnMarkdownTableOfContentsUpdated",
	reflect.TypeFor[*MarkdownViewerNavigatorUpdated]():     "OnMarkdownViewerNavigatorUpdated",
	reflect.TypeFor[*Mount]():                              "OnMount",
	reflect.TypeFor[*MouseCapture]():                       "OnMouseCapture",
	reflect.TypeFor[*MouseDown]():                          "OnMouseDown",
	reflect.TypeFor[*MouseMove]():                          "OnMouseMove",
	reflect.TypeFor[*MouseRelease]():                       "OnMouseRelease",
	reflect.TypeFor[*MouseScrollDown]():                    "OnMouseScrollDown",
	reflect.TypeFor[*MouseScrollLeft]():                    "OnMouseScrollLeft",
	reflect.TypeFor[*MouseScrollRight]():                   "OnMouseScrollRight",
	reflect.TypeFor[*MouseScrollUp]():                      "OnMouseScrollUp",
	reflect.TypeFor[*MouseUp]():                            "OnMouseUp",
	reflect.TypeFor[*Notify]():                             "OnNotify",
	reflect.TypeFor[*OptionListOptionHighlighted]():        "OnOptionListOptionHighlighted",
	reflect.TypeFor[*OptionListOptionMessage]():            "OnOptionListOptionMessage",
	reflect.TypeFor[*OptionListOptionSelected]():           "OnOptionListOptionSelected",
	reflect.TypeFor[*Paste]():                              "OnPaste",
	reflect.TypeFor[*Print]():                              "OnPrint",
	reflect.TypeFor[*promptMessage]():                      "OnPrompt",
	reflect.TypeFor[*Prune]():                              "OnPrune",
	reflect.TypeFor[*RadioButtonChanged]():                 "OnRadioButtonChanged",
	reflect.TypeFor[*RadioSetChanged]():                    "OnRadioSetChanged",
	reflect.TypeFor[*Ready]():                              "OnReady",
	reflect.TypeFor[*Resize]():                             "OnResize",
	reflect.TypeFor[*ScreenResume]():                       "OnScreenResume",
	reflect.TypeFor[*ScreenSuspend]():                      "OnScreenSuspend",
	reflect.TypeFor[*ScrollDown]():                         "OnScrollDown",
	reflect.TypeFor[*ScrollLeft]():                         "OnScrollLeft",
	reflect.TypeFor[*ScrollMessage]():                      "OnScrollMessage",
	reflect.TypeFor[*ScrollRight]():                        "OnScrollRight",
	reflect.TypeFor[*ScrollTo]():                           "OnScrollTo",
	reflect.TypeFor[*ScrollToRegion]():                     "OnScrollToRegion",
	reflect.TypeFor[*ScrollUp]():                           "OnScrollUp",
	reflect.TypeFor[*SelectChanged]():                      "OnSelectChanged",
	reflect.TypeFor[*SelectCurrentToggle]():                "OnSelectCurrentToggle",
	reflect.TypeFor[*SelectOverlayDismiss]():               "OnSelectOverlayDismiss",
	reflect.TypeFor[*SelectOverlayUpdateSelection]():       "OnSelectOverlayUpdateSelection",
	reflect.TypeFor[*SelectionListSelectedChanged]():       "OnSelectionListSelectedChanged",
	reflect.TypeFor[*SelectionListSelectionHighlighted]():  "OnSelectionListSelectionHighlighted",
	reflect.TypeFor[*SelectionListSelectionMessage]():      "OnSelectionListSelectionMessage",
	reflect.TypeFor[*SelectionListSelectionToggled]():      "OnSelectionListSelectionToggled",
	reflect.TypeFor[*Show]():                               "OnShow",
	reflect.TypeFor[*DriverSignalResume]():                 "OnSignalResume",
	reflect.TypeFor[*SuggestionReady]():                    "OnSuggestionReady",
	reflect.TypeFor[*SwitchChanged]():                      "OnSwitchChanged",
	reflect.TypeFor[*TabClicked]():                         "OnTabClicked",
	reflect.TypeFor[*TabDisabled]():                        "OnTabDisabled",
	reflect.TypeFor[*TabEnabled]():                         "OnTabEnabled",
	reflect.TypeFor[*TabMessage]():                         "OnTabMessage",
	reflect.TypeFor[*TabPaneDisabled]():                    "OnTabPaneDisabled",
	reflect.TypeFor[*TabPaneEnabled]():                     "OnTabPaneEnabled",
	reflect.TypeFor[*TabPaneFocused]():                     "OnTabPaneFocused",
	reflect.TypeFor[*TabPaneMessage]():                     "OnTabPaneMessage",
	reflect.TypeFor[*TabRelabelled]():                      "OnTabRelabelled",
	reflect.TypeFor[*TabbedContentCleared]():               "OnTabbedContentCleared",
	reflect.TypeFor[*TabbedContentTabActivated]():          "OnTabbedContentTabActivated",
	reflect.TypeFor[*TabsCleared]():                        "OnTabsCleared",
	reflect.TypeFor[*TabsTabActivated]():                   "OnTabsTabActivated",
	reflect.TypeFor[*TabsTabDisabled]():                    "OnTabsTabDisabled",
	reflect.TypeFor[*TabsTabEnabled]():                     "OnTabsTabEnabled",
	reflect.TypeFor[*TabsTabHidden]():                      "OnTabsTabHidden",
	reflect.TypeFor[*TabsTabMessage]():                     "OnTabsTabMessage",
	reflect.TypeFor[*TabsTabShown]():                       "OnTabsTabShown",
	reflect.TypeFor[*TerminalSupportsSynchronizedOutput](): "OnTerminalSupportsSynchronizedOutput",
	reflect.TypeFor[*TextAreaChanged]():                    "OnTextAreaChanged",
	reflect.TypeFor[*TextAreaSelectionChanged]():           "OnTextAreaSelectionChanged",
	reflect.TypeFor[*TextSelected]():                       "OnTextSelected",
	reflect.TypeFor[*timerEventMessage]():                  "OnTimer",
	reflect.TypeFor[*ToggleButtonChanged]():                "OnToggleButtonChanged",
	reflect.TypeFor[*TreeNodeCollapsed]():                  "OnTreeNodeCollapsed",
	reflect.TypeFor[*TreeNodeExpanded]():                   "OnTreeNodeExpanded",
	reflect.TypeFor[*TreeNodeHighlighted]():                "OnTreeNodeHighlighted",
	reflect.TypeFor[*TreeNodeSelected]():                   "OnTreeNodeSelected",
	reflect.TypeFor[*UnderlineClicked]():                   "OnUnderlineClicked",
	reflect.TypeFor[*Unmount]():                            "OnUnmount",
	reflect.TypeFor[*Update]():                             "OnUpdate",
	reflect.TypeFor[*UpdateScroll]():                       "OnUpdateScroll",
	reflect.TypeFor[*WorkerStateChanged]():                 "OnWorkerStateChanged",
}

// builtinHandlerFor returns the built-in handler for message, selected by its
// concrete Go type. Custom messages do not appear here; register their
// handlers with MessagePump.OnMessage or OnSelector.
func builtinHandlerFor(message MessageItem) (builtinHandler, bool) {
	methodName, ok := builtinHandlerNames[reflect.TypeOf(message)]
	if !ok {
		return builtinHandler{}, false
	}
	return builtinHandler{methodName: methodName}, true
}

// builtinHandlerArg converts item into the argument value for a built-in
// handler whose single parameter has type param. Timer handlers may take the
// *TimerEvent payload instead of the timerEventMessage adapter.
func builtinHandlerArg(item MessageItem, param reflect.Type, methodName string) (reflect.Value, bool) {
	itemType := reflect.TypeOf(item)
	if param == builtinMessageItemType || (itemType != nil && param == itemType) {
		if itemType == nil {
			return reflect.Zero(param), true
		}
		return reflect.ValueOf(item), true
	}
	if methodName == "OnTimer" && param == reflect.TypeFor[*TimerEvent]() {
		typed, ok := item.(*timerEventMessage)
		if !ok || typed == nil {
			return reflect.Value{}, false
		}
		if typed.Payload == nil {
			return reflect.Zero(param), true
		}
		return reflect.ValueOf(typed.Payload), true
	}
	return reflect.Value{}, false
}

// invokeBuiltinHandler calls methodName on node, supporting the Go handler
// shapes accepted for built-in messages: OnXxx(*T), OnXxx(*T) error,
// OnXxx(MessageItem), OnXxx(MessageItem) error, OnXxx() and OnXxx() error.
// Any other signature does not match, and the node is treated as not handling
// the message.
func invokeBuiltinHandler(node any, item MessageItem, methodName string) (handled bool, err error) {
	if node == nil {
		return false, nil
	}
	method := reflect.ValueOf(node).MethodByName(methodName)
	if !method.IsValid() {
		return false, nil
	}
	methodType := method.Type()
	numIn := methodType.NumIn()
	if numIn > 1 {
		return false, nil
	}
	numOut := methodType.NumOut()
	if numOut > 1 || (numOut == 1 && methodType.Out(0) != builtinErrorType) {
		return false, nil
	}
	var args []reflect.Value
	if numIn == 1 {
		arg, ok := builtinHandlerArg(item, methodType.In(0), methodName)
		if !ok {
			return false, nil
		}
		args = []reflect.Value{arg}
	}
	if numOut == 0 {
		return true, recoverHandlerCall(func() error {
			method.Call(args)
			return nil
		})
	}
	return true, recoverHandlerCall(func() error {
		results := method.Call(args)
		result, _ := results[0].Interface().(error)
		return result
	})
}
