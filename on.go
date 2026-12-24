package textual

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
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
//     optionally return an error. Dispatch uses interface assertions and type
//     switches, never runtime method-name lookup.

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"unsafe"
)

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

// handlerInvoker calls a typed handler method on a single node of a host's
// embedding chain. handled reports whether the node declares a matching
// method shape.
type handlerInvoker func(node any, item MessageItem) (handled bool, err error)

// builtinHandler binds a built-in message type to the Go handler method that
// receives it and the typed invoker that calls the method.
type builtinHandler struct {
	methodName string
	invoke     handlerInvoker
}

// builtinHandlerFor returns the built-in handler for message, selected by its
// concrete Go type. Custom messages do not appear here; register their
// handlers with MessagePump.OnMessage or OnSelector.
func builtinHandlerFor(message MessageItem) (builtinHandler, bool) {
	switch message.(type) {
	case *Action:
		return builtinHandler{methodName: "OnAction", invoke: invokerOnAction}, true
	case *AppBlur:
		return builtinHandler{methodName: "OnAppBlur", invoke: invokerOnAppBlur}, true
	case *AppFocus:
		return builtinHandler{methodName: "OnAppFocus", invoke: invokerOnAppFocus}, true
	case *Blur:
		return builtinHandler{methodName: "OnBlur", invoke: invokerOnBlur}, true
	case *ButtonPressed:
		return builtinHandler{methodName: "OnButtonPressed", invoke: invokerOnButtonPressed}, true
	case *Callback:
		return builtinHandler{methodName: "OnCallback", invoke: invokerOnCallback}, true
	case *CheckboxChanged:
		return builtinHandler{methodName: "OnCheckboxChanged", invoke: invokerOnCheckboxChanged}, true
	case *Click:
		return builtinHandler{methodName: "OnClick", invoke: invokerOnClick}, true
	case *closeMessagesMessage:
		return builtinHandler{methodName: "OnCloseMessages", invoke: invokerOnCloseMessages}, true
	case *CollapsibleCollapsed:
		return builtinHandler{methodName: "OnCollapsibleCollapsed", invoke: invokerOnCollapsibleCollapsed}, true
	case *CollapsibleExpanded:
		return builtinHandler{methodName: "OnCollapsibleExpanded", invoke: invokerOnCollapsibleExpanded}, true
	case *CollapsibleTitleToggle:
		return builtinHandler{methodName: "OnCollapsibleTitleToggle", invoke: invokerOnCollapsibleTitleToggle}, true
	case *CollapsibleToggled:
		return builtinHandler{methodName: "OnCollapsibleToggled", invoke: invokerOnCollapsibleToggled}, true
	case *CommandPaletteClosed:
		return builtinHandler{methodName: "OnCommandPaletteClosed", invoke: invokerOnCommandPaletteClosed}, true
	case *CommandPaletteOpened:
		return builtinHandler{methodName: "OnCommandPaletteOpened", invoke: invokerOnCommandPaletteOpened}, true
	case *CommandPaletteOptionHighlighted:
		return builtinHandler{methodName: "OnCommandPaletteOptionHighlighted", invoke: invokerOnCommandPaletteOptionHighlighted}, true
	case *Compose:
		return builtinHandler{methodName: "OnCompose", invoke: invokerOnCompose}, true
	case *CursorPosition:
		return builtinHandler{methodName: "OnCursorPosition", invoke: invokerOnCursorPosition}, true
	case *DataTableCellHighlighted:
		return builtinHandler{methodName: "OnDataTableCellHighlighted", invoke: invokerOnDataTableCellHighlighted}, true
	case *DataTableCellSelected:
		return builtinHandler{methodName: "OnDataTableCellSelected", invoke: invokerOnDataTableCellSelected}, true
	case *DataTableColumnHighlighted:
		return builtinHandler{methodName: "OnDataTableColumnHighlighted", invoke: invokerOnDataTableColumnHighlighted}, true
	case *DataTableColumnSelected:
		return builtinHandler{methodName: "OnDataTableColumnSelected", invoke: invokerOnDataTableColumnSelected}, true
	case *DataTableHeaderSelected:
		return builtinHandler{methodName: "OnDataTableHeaderSelected", invoke: invokerOnDataTableHeaderSelected}, true
	case *DataTableRowHighlighted:
		return builtinHandler{methodName: "OnDataTableRowHighlighted", invoke: invokerOnDataTableRowHighlighted}, true
	case *DataTableRowLabelSelected:
		return builtinHandler{methodName: "OnDataTableRowLabelSelected", invoke: invokerOnDataTableRowLabelSelected}, true
	case *DataTableRowSelected:
		return builtinHandler{methodName: "OnDataTableRowSelected", invoke: invokerOnDataTableRowSelected}, true
	case *DeliveryComplete:
		return builtinHandler{methodName: "OnDeliveryComplete", invoke: invokerOnDeliveryComplete}, true
	case *DeliveryFailed:
		return builtinHandler{methodName: "OnDeliveryFailed", invoke: invokerOnDeliveryFailed}, true
	case *DescendantBlur:
		return builtinHandler{methodName: "OnDescendantBlur", invoke: invokerOnDescendantBlur}, true
	case *DescendantFocus:
		return builtinHandler{methodName: "OnDescendantFocus", invoke: invokerOnDescendantFocus}, true
	case *DirectoryTreeDirectorySelected:
		return builtinHandler{methodName: "OnDirectoryTreeDirectorySelected", invoke: invokerOnDirectoryTreeDirectorySelected}, true
	case *DirectoryTreeFileSelected:
		return builtinHandler{methodName: "OnDirectoryTreeFileSelected", invoke: invokerOnDirectoryTreeFileSelected}, true
	case *Enter:
		return builtinHandler{methodName: "OnEnter", invoke: invokerOnEnter}, true
	case *ExitApp:
		return builtinHandler{methodName: "OnExitApp", invoke: invokerOnExitApp}, true
	case *Focus:
		return builtinHandler{methodName: "OnFocus", invoke: invokerOnFocus}, true
	case *Hide:
		return builtinHandler{methodName: "OnHide", invoke: invokerOnHide}, true
	case *Idle:
		return builtinHandler{methodName: "OnIdle", invoke: invokerOnIdle}, true
	case *InBandWindowResize:
		return builtinHandler{methodName: "OnInBandWindowResize", invoke: invokerOnInBandWindowResize}, true
	case *InputBlurred:
		return builtinHandler{methodName: "OnInputBlurred", invoke: invokerOnInputBlurred}, true
	case *InputChanged:
		return builtinHandler{methodName: "OnInputChanged", invoke: invokerOnInputChanged}, true
	case *InputSubmitted:
		return builtinHandler{methodName: "OnInputSubmitted", invoke: invokerOnInputSubmitted}, true
	case *invokeLaterMessage:
		return builtinHandler{methodName: "OnInvokeLater", invoke: invokerOnInvokeLater}, true
	case *Key:
		return builtinHandler{methodName: "OnKey", invoke: invokerOnKey}, true
	case *LayoutMessage:
		return builtinHandler{methodName: "OnLayoutMessage", invoke: invokerOnLayoutMessage}, true
	case *Leave:
		return builtinHandler{methodName: "OnLeave", invoke: invokerOnLeave}, true
	case *ListItemChildClicked:
		return builtinHandler{methodName: "OnListItemChildClicked", invoke: invokerOnListItemChildClicked}, true
	case *ListViewHighlighted:
		return builtinHandler{methodName: "OnListViewHighlighted", invoke: invokerOnListViewHighlighted}, true
	case *ListViewSelected:
		return builtinHandler{methodName: "OnListViewSelected", invoke: invokerOnListViewSelected}, true
	case *LoadEvent:
		return builtinHandler{methodName: "OnLoad", invoke: invokerOnLoad}, true
	case *MarkdownLinkClicked:
		return builtinHandler{methodName: "OnMarkdownLinkClicked", invoke: invokerOnMarkdownLinkClicked}, true
	case *MarkdownTableOfContentsSelected:
		return builtinHandler{methodName: "OnMarkdownTableOfContentsSelected", invoke: invokerOnMarkdownTableOfContentsSelected}, true
	case *MarkdownTableOfContentsUpdated:
		return builtinHandler{methodName: "OnMarkdownTableOfContentsUpdated", invoke: invokerOnMarkdownTableOfContentsUpdated}, true
	case *MarkdownViewerNavigatorUpdated:
		return builtinHandler{methodName: "OnMarkdownViewerNavigatorUpdated", invoke: invokerOnMarkdownViewerNavigatorUpdated}, true
	case *Mount:
		return builtinHandler{methodName: "OnMount", invoke: invokerOnMount}, true
	case *MouseCapture:
		return builtinHandler{methodName: "OnMouseCapture", invoke: invokerOnMouseCapture}, true
	case *MouseDown:
		return builtinHandler{methodName: "OnMouseDown", invoke: invokerOnMouseDown}, true
	case *MouseMove:
		return builtinHandler{methodName: "OnMouseMove", invoke: invokerOnMouseMove}, true
	case *MouseRelease:
		return builtinHandler{methodName: "OnMouseRelease", invoke: invokerOnMouseRelease}, true
	case *MouseScrollDown:
		return builtinHandler{methodName: "OnMouseScrollDown", invoke: invokerOnMouseScrollDown}, true
	case *MouseScrollLeft:
		return builtinHandler{methodName: "OnMouseScrollLeft", invoke: invokerOnMouseScrollLeft}, true
	case *MouseScrollRight:
		return builtinHandler{methodName: "OnMouseScrollRight", invoke: invokerOnMouseScrollRight}, true
	case *MouseScrollUp:
		return builtinHandler{methodName: "OnMouseScrollUp", invoke: invokerOnMouseScrollUp}, true
	case *MouseUp:
		return builtinHandler{methodName: "OnMouseUp", invoke: invokerOnMouseUp}, true
	case *Notify:
		return builtinHandler{methodName: "OnNotify", invoke: invokerOnNotify}, true
	case *OptionListOptionHighlighted:
		return builtinHandler{methodName: "OnOptionListOptionHighlighted", invoke: invokerOnOptionListOptionHighlighted}, true
	case *OptionListOptionMessage:
		return builtinHandler{methodName: "OnOptionListOptionMessage", invoke: invokerOnOptionListOptionMessage}, true
	case *OptionListOptionSelected:
		return builtinHandler{methodName: "OnOptionListOptionSelected", invoke: invokerOnOptionListOptionSelected}, true
	case *Paste:
		return builtinHandler{methodName: "OnPaste", invoke: invokerOnPaste}, true
	case *Print:
		return builtinHandler{methodName: "OnPrint", invoke: invokerOnPrint}, true
	case *promptMessage:
		return builtinHandler{methodName: "OnPrompt", invoke: invokerOnPrompt}, true
	case *Prune:
		return builtinHandler{methodName: "OnPrune", invoke: invokerOnPrune}, true
	case *RadioButtonChanged:
		return builtinHandler{methodName: "OnRadioButtonChanged", invoke: invokerOnRadioButtonChanged}, true
	case *RadioSetChanged:
		return builtinHandler{methodName: "OnRadioSetChanged", invoke: invokerOnRadioSetChanged}, true
	case *Ready:
		return builtinHandler{methodName: "OnReady", invoke: invokerOnReady}, true
	case *Resize:
		return builtinHandler{methodName: "OnResize", invoke: invokerOnResize}, true
	case *ScreenResume:
		return builtinHandler{methodName: "OnScreenResume", invoke: invokerOnScreenResume}, true
	case *ScreenSuspend:
		return builtinHandler{methodName: "OnScreenSuspend", invoke: invokerOnScreenSuspend}, true
	case *ScrollDown:
		return builtinHandler{methodName: "OnScrollDown", invoke: invokerOnScrollDown}, true
	case *ScrollLeft:
		return builtinHandler{methodName: "OnScrollLeft", invoke: invokerOnScrollLeft}, true
	case *ScrollMessage:
		return builtinHandler{methodName: "OnScrollMessage", invoke: invokerOnScrollMessage}, true
	case *ScrollRight:
		return builtinHandler{methodName: "OnScrollRight", invoke: invokerOnScrollRight}, true
	case *ScrollTo:
		return builtinHandler{methodName: "OnScrollTo", invoke: invokerOnScrollTo}, true
	case *ScrollToRegion:
		return builtinHandler{methodName: "OnScrollToRegion", invoke: invokerOnScrollToRegion}, true
	case *ScrollUp:
		return builtinHandler{methodName: "OnScrollUp", invoke: invokerOnScrollUp}, true
	case *SelectChanged:
		return builtinHandler{methodName: "OnSelectChanged", invoke: invokerOnSelectChanged}, true
	case *SelectCurrentToggle:
		return builtinHandler{methodName: "OnSelectCurrentToggle", invoke: invokerOnSelectCurrentToggle}, true
	case *SelectOverlayDismiss:
		return builtinHandler{methodName: "OnSelectOverlayDismiss", invoke: invokerOnSelectOverlayDismiss}, true
	case *SelectOverlayUpdateSelection:
		return builtinHandler{methodName: "OnSelectOverlayUpdateSelection", invoke: invokerOnSelectOverlayUpdateSelection}, true
	case *SelectionListSelectedChanged:
		return builtinHandler{methodName: "OnSelectionListSelectedChanged", invoke: invokerOnSelectionListSelectedChanged}, true
	case *SelectionListSelectionHighlighted:
		return builtinHandler{methodName: "OnSelectionListSelectionHighlighted", invoke: invokerOnSelectionListSelectionHighlighted}, true
	case *SelectionListSelectionMessage:
		return builtinHandler{methodName: "OnSelectionListSelectionMessage", invoke: invokerOnSelectionListSelectionMessage}, true
	case *SelectionListSelectionToggled:
		return builtinHandler{methodName: "OnSelectionListSelectionToggled", invoke: invokerOnSelectionListSelectionToggled}, true
	case *Show:
		return builtinHandler{methodName: "OnShow", invoke: invokerOnShow}, true
	case *DriverSignalResume:
		return builtinHandler{methodName: "OnSignalResume", invoke: invokerOnSignalResume}, true
	case *SuggestionReady:
		return builtinHandler{methodName: "OnSuggestionReady", invoke: invokerOnSuggestionReady}, true
	case *SwitchChanged:
		return builtinHandler{methodName: "OnSwitchChanged", invoke: invokerOnSwitchChanged}, true
	case *TabClicked:
		return builtinHandler{methodName: "OnTabClicked", invoke: invokerOnTabClicked}, true
	case *TabDisabled:
		return builtinHandler{methodName: "OnTabDisabled", invoke: invokerOnTabDisabled}, true
	case *TabEnabled:
		return builtinHandler{methodName: "OnTabEnabled", invoke: invokerOnTabEnabled}, true
	case *TabMessage:
		return builtinHandler{methodName: "OnTabMessage", invoke: invokerOnTabMessage}, true
	case *TabPaneDisabled:
		return builtinHandler{methodName: "OnTabPaneDisabled", invoke: invokerOnTabPaneDisabled}, true
	case *TabPaneEnabled:
		return builtinHandler{methodName: "OnTabPaneEnabled", invoke: invokerOnTabPaneEnabled}, true
	case *TabPaneFocused:
		return builtinHandler{methodName: "OnTabPaneFocused", invoke: invokerOnTabPaneFocused}, true
	case *TabPaneMessage:
		return builtinHandler{methodName: "OnTabPaneMessage", invoke: invokerOnTabPaneMessage}, true
	case *TabRelabelled:
		return builtinHandler{methodName: "OnTabRelabelled", invoke: invokerOnTabRelabelled}, true
	case *TabbedContentCleared:
		return builtinHandler{methodName: "OnTabbedContentCleared", invoke: invokerOnTabbedContentCleared}, true
	case *TabbedContentTabActivated:
		return builtinHandler{methodName: "OnTabbedContentTabActivated", invoke: invokerOnTabbedContentTabActivated}, true
	case *TabsCleared:
		return builtinHandler{methodName: "OnTabsCleared", invoke: invokerOnTabsCleared}, true
	case *TabsTabActivated:
		return builtinHandler{methodName: "OnTabsTabActivated", invoke: invokerOnTabsTabActivated}, true
	case *TabsTabDisabled:
		return builtinHandler{methodName: "OnTabsTabDisabled", invoke: invokerOnTabsTabDisabled}, true
	case *TabsTabEnabled:
		return builtinHandler{methodName: "OnTabsTabEnabled", invoke: invokerOnTabsTabEnabled}, true
	case *TabsTabHidden:
		return builtinHandler{methodName: "OnTabsTabHidden", invoke: invokerOnTabsTabHidden}, true
	case *TabsTabMessage:
		return builtinHandler{methodName: "OnTabsTabMessage", invoke: invokerOnTabsTabMessage}, true
	case *TabsTabShown:
		return builtinHandler{methodName: "OnTabsTabShown", invoke: invokerOnTabsTabShown}, true
	case *TerminalSupportsSynchronizedOutput:
		return builtinHandler{methodName: "OnTerminalSupportsSynchronizedOutput", invoke: invokerOnTerminalSupportsSynchronizedOutput}, true
	case *TextAreaChanged:
		return builtinHandler{methodName: "OnTextAreaChanged", invoke: invokerOnTextAreaChanged}, true
	case *TextAreaSelectionChanged:
		return builtinHandler{methodName: "OnTextAreaSelectionChanged", invoke: invokerOnTextAreaSelectionChanged}, true
	case *TextSelected:
		return builtinHandler{methodName: "OnTextSelected", invoke: invokerOnTextSelected}, true
	case *timerEventMessage:
		return builtinHandler{methodName: "OnTimer", invoke: invokerOnTimer}, true
	case *ToggleButtonChanged:
		return builtinHandler{methodName: "OnToggleButtonChanged", invoke: invokerOnToggleButtonChanged}, true
	case *TreeNodeCollapsed:
		return builtinHandler{methodName: "OnTreeNodeCollapsed", invoke: invokerOnTreeNodeCollapsed}, true
	case *TreeNodeExpanded:
		return builtinHandler{methodName: "OnTreeNodeExpanded", invoke: invokerOnTreeNodeExpanded}, true
	case *TreeNodeHighlighted:
		return builtinHandler{methodName: "OnTreeNodeHighlighted", invoke: invokerOnTreeNodeHighlighted}, true
	case *TreeNodeSelected:
		return builtinHandler{methodName: "OnTreeNodeSelected", invoke: invokerOnTreeNodeSelected}, true
	case *UnderlineClicked:
		return builtinHandler{methodName: "OnUnderlineClicked", invoke: invokerOnUnderlineClicked}, true
	case *Unmount:
		return builtinHandler{methodName: "OnUnmount", invoke: invokerOnUnmount}, true
	case *Update:
		return builtinHandler{methodName: "OnUpdate", invoke: invokerOnUpdate}, true
	case *UpdateScroll:
		return builtinHandler{methodName: "OnUpdateScroll", invoke: invokerOnUpdateScroll}, true
	case *WorkerStateChanged:
		return builtinHandler{methodName: "OnWorkerStateChanged", invoke: invokerOnWorkerStateChanged}, true
	}
	return builtinHandler{}, false
}

func invokerOnAction(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnAction(*Action) }:
		if message, ok := item.(*Action); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnAction(message)
				return nil
			})
		}
	case interface{ OnAction(*Action) error }:
		if message, ok := item.(*Action); ok {
			return true, recoverHandlerCall(func() error { return handler.OnAction(message) })
		}
	case interface{ OnAction(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnAction(item)
			return nil
		})
	case interface{ OnAction(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnAction(item) })
	case interface{ OnAction() }:
		return true, recoverHandlerCall(func() error {
			handler.OnAction()
			return nil
		})
	case interface{ OnAction() error }:
		return true, recoverHandlerCall(func() error { return handler.OnAction() })
	}
	return false, nil
}

func invokerOnAppBlur(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnAppBlur(*AppBlur) }:
		if message, ok := item.(*AppBlur); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnAppBlur(message)
				return nil
			})
		}
	case interface{ OnAppBlur(*AppBlur) error }:
		if message, ok := item.(*AppBlur); ok {
			return true, recoverHandlerCall(func() error { return handler.OnAppBlur(message) })
		}
	case interface{ OnAppBlur(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnAppBlur(item)
			return nil
		})
	case interface{ OnAppBlur(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnAppBlur(item) })
	case interface{ OnAppBlur() }:
		return true, recoverHandlerCall(func() error {
			handler.OnAppBlur()
			return nil
		})
	case interface{ OnAppBlur() error }:
		return true, recoverHandlerCall(func() error { return handler.OnAppBlur() })
	}
	return false, nil
}

func invokerOnAppFocus(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnAppFocus(*AppFocus) }:
		if message, ok := item.(*AppFocus); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnAppFocus(message)
				return nil
			})
		}
	case interface{ OnAppFocus(*AppFocus) error }:
		if message, ok := item.(*AppFocus); ok {
			return true, recoverHandlerCall(func() error { return handler.OnAppFocus(message) })
		}
	case interface{ OnAppFocus(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnAppFocus(item)
			return nil
		})
	case interface{ OnAppFocus(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnAppFocus(item) })
	case interface{ OnAppFocus() }:
		return true, recoverHandlerCall(func() error {
			handler.OnAppFocus()
			return nil
		})
	case interface{ OnAppFocus() error }:
		return true, recoverHandlerCall(func() error { return handler.OnAppFocus() })
	}
	return false, nil
}

func invokerOnBlur(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnBlur(*Blur) }:
		if message, ok := item.(*Blur); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnBlur(message)
				return nil
			})
		}
	case interface{ OnBlur(*Blur) error }:
		if message, ok := item.(*Blur); ok {
			return true, recoverHandlerCall(func() error { return handler.OnBlur(message) })
		}
	case interface{ OnBlur(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnBlur(item)
			return nil
		})
	case interface{ OnBlur(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnBlur(item) })
	case interface{ OnBlur() }:
		return true, recoverHandlerCall(func() error {
			handler.OnBlur()
			return nil
		})
	case interface{ OnBlur() error }:
		return true, recoverHandlerCall(func() error { return handler.OnBlur() })
	}
	return false, nil
}

func invokerOnButtonPressed(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnButtonPressed(*ButtonPressed) }:
		if message, ok := item.(*ButtonPressed); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnButtonPressed(message)
				return nil
			})
		}
	case interface{ OnButtonPressed(*ButtonPressed) error }:
		if message, ok := item.(*ButtonPressed); ok {
			return true, recoverHandlerCall(func() error { return handler.OnButtonPressed(message) })
		}
	case interface{ OnButtonPressed(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnButtonPressed(item)
			return nil
		})
	case interface{ OnButtonPressed(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnButtonPressed(item) })
	case interface{ OnButtonPressed() }:
		return true, recoverHandlerCall(func() error {
			handler.OnButtonPressed()
			return nil
		})
	case interface{ OnButtonPressed() error }:
		return true, recoverHandlerCall(func() error { return handler.OnButtonPressed() })
	}
	return false, nil
}

func invokerOnCallback(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCallback(*Callback) }:
		if message, ok := item.(*Callback); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCallback(message)
				return nil
			})
		}
	case interface{ OnCallback(*Callback) error }:
		if message, ok := item.(*Callback); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCallback(message) })
		}
	case interface{ OnCallback(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCallback(item)
			return nil
		})
	case interface{ OnCallback(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCallback(item) })
	case interface{ OnCallback() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCallback()
			return nil
		})
	case interface{ OnCallback() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCallback() })
	}
	return false, nil
}

func invokerOnCheckboxChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCheckboxChanged(*CheckboxChanged) }:
		if message, ok := item.(*CheckboxChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCheckboxChanged(message)
				return nil
			})
		}
	case interface{ OnCheckboxChanged(*CheckboxChanged) error }:
		if message, ok := item.(*CheckboxChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCheckboxChanged(message) })
		}
	case interface{ OnCheckboxChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCheckboxChanged(item)
			return nil
		})
	case interface{ OnCheckboxChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCheckboxChanged(item) })
	case interface{ OnCheckboxChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCheckboxChanged()
			return nil
		})
	case interface{ OnCheckboxChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCheckboxChanged() })
	}
	return false, nil
}

func invokerOnClick(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnClick(*Click) }:
		if message, ok := item.(*Click); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnClick(message)
				return nil
			})
		}
	case interface{ OnClick(*Click) error }:
		if message, ok := item.(*Click); ok {
			return true, recoverHandlerCall(func() error { return handler.OnClick(message) })
		}
	case interface{ OnClick(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnClick(item)
			return nil
		})
	case interface{ OnClick(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnClick(item) })
	case interface{ OnClick() }:
		return true, recoverHandlerCall(func() error {
			handler.OnClick()
			return nil
		})
	case interface{ OnClick() error }:
		return true, recoverHandlerCall(func() error { return handler.OnClick() })
	}
	return false, nil
}

func invokerOnCloseMessages(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCloseMessages(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCloseMessages(item)
			return nil
		})
	case interface{ OnCloseMessages(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCloseMessages(item) })
	case interface{ OnCloseMessages() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCloseMessages()
			return nil
		})
	case interface{ OnCloseMessages() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCloseMessages() })
	}
	return false, nil
}

func invokerOnCollapsibleCollapsed(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCollapsibleCollapsed(*CollapsibleCollapsed) }:
		if message, ok := item.(*CollapsibleCollapsed); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCollapsibleCollapsed(message)
				return nil
			})
		}
	case interface {
		OnCollapsibleCollapsed(*CollapsibleCollapsed) error
	}:
		if message, ok := item.(*CollapsibleCollapsed); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCollapsibleCollapsed(message) })
		}
	case interface{ OnCollapsibleCollapsed(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleCollapsed(item)
			return nil
		})
	case interface{ OnCollapsibleCollapsed(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleCollapsed(item) })
	case interface{ OnCollapsibleCollapsed() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleCollapsed()
			return nil
		})
	case interface{ OnCollapsibleCollapsed() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleCollapsed() })
	}
	return false, nil
}

func invokerOnCollapsibleExpanded(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCollapsibleExpanded(*CollapsibleExpanded) }:
		if message, ok := item.(*CollapsibleExpanded); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCollapsibleExpanded(message)
				return nil
			})
		}
	case interface {
		OnCollapsibleExpanded(*CollapsibleExpanded) error
	}:
		if message, ok := item.(*CollapsibleExpanded); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCollapsibleExpanded(message) })
		}
	case interface{ OnCollapsibleExpanded(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleExpanded(item)
			return nil
		})
	case interface{ OnCollapsibleExpanded(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleExpanded(item) })
	case interface{ OnCollapsibleExpanded() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleExpanded()
			return nil
		})
	case interface{ OnCollapsibleExpanded() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleExpanded() })
	}
	return false, nil
}

func invokerOnCollapsibleTitleToggle(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCollapsibleTitleToggle(*CollapsibleTitleToggle) }:
		if message, ok := item.(*CollapsibleTitleToggle); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCollapsibleTitleToggle(message)
				return nil
			})
		}
	case interface {
		OnCollapsibleTitleToggle(*CollapsibleTitleToggle) error
	}:
		if message, ok := item.(*CollapsibleTitleToggle); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCollapsibleTitleToggle(message) })
		}
	case interface{ OnCollapsibleTitleToggle(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleTitleToggle(item)
			return nil
		})
	case interface{ OnCollapsibleTitleToggle(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleTitleToggle(item) })
	case interface{ OnCollapsibleTitleToggle() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleTitleToggle()
			return nil
		})
	case interface{ OnCollapsibleTitleToggle() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleTitleToggle() })
	}
	return false, nil
}

func invokerOnCollapsibleToggled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCollapsibleToggled(*CollapsibleToggled) }:
		if message, ok := item.(*CollapsibleToggled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCollapsibleToggled(message)
				return nil
			})
		}
	case interface {
		OnCollapsibleToggled(*CollapsibleToggled) error
	}:
		if message, ok := item.(*CollapsibleToggled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCollapsibleToggled(message) })
		}
	case interface{ OnCollapsibleToggled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleToggled(item)
			return nil
		})
	case interface{ OnCollapsibleToggled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleToggled(item) })
	case interface{ OnCollapsibleToggled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCollapsibleToggled()
			return nil
		})
	case interface{ OnCollapsibleToggled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCollapsibleToggled() })
	}
	return false, nil
}

func invokerOnCommandPaletteClosed(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCommandPaletteClosed(*CommandPaletteClosed) }:
		if message, ok := item.(*CommandPaletteClosed); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCommandPaletteClosed(message)
				return nil
			})
		}
	case interface {
		OnCommandPaletteClosed(*CommandPaletteClosed) error
	}:
		if message, ok := item.(*CommandPaletteClosed); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteClosed(message) })
		}
	case interface{ OnCommandPaletteClosed(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteClosed(item)
			return nil
		})
	case interface{ OnCommandPaletteClosed(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteClosed(item) })
	case interface{ OnCommandPaletteClosed() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteClosed()
			return nil
		})
	case interface{ OnCommandPaletteClosed() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteClosed() })
	}
	return false, nil
}

func invokerOnCommandPaletteOpened(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCommandPaletteOpened(*CommandPaletteOpened) }:
		if message, ok := item.(*CommandPaletteOpened); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCommandPaletteOpened(message)
				return nil
			})
		}
	case interface {
		OnCommandPaletteOpened(*CommandPaletteOpened) error
	}:
		if message, ok := item.(*CommandPaletteOpened); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOpened(message) })
		}
	case interface{ OnCommandPaletteOpened(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteOpened(item)
			return nil
		})
	case interface{ OnCommandPaletteOpened(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOpened(item) })
	case interface{ OnCommandPaletteOpened() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteOpened()
			return nil
		})
	case interface{ OnCommandPaletteOpened() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOpened() })
	}
	return false, nil
}

func invokerOnCommandPaletteOptionHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnCommandPaletteOptionHighlighted(*CommandPaletteOptionHighlighted)
	}:
		if message, ok := item.(*CommandPaletteOptionHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCommandPaletteOptionHighlighted(message)
				return nil
			})
		}
	case interface {
		OnCommandPaletteOptionHighlighted(*CommandPaletteOptionHighlighted) error
	}:
		if message, ok := item.(*CommandPaletteOptionHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOptionHighlighted(message) })
		}
	case interface{ OnCommandPaletteOptionHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteOptionHighlighted(item)
			return nil
		})
	case interface{ OnCommandPaletteOptionHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOptionHighlighted(item) })
	case interface{ OnCommandPaletteOptionHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCommandPaletteOptionHighlighted()
			return nil
		})
	case interface{ OnCommandPaletteOptionHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCommandPaletteOptionHighlighted() })
	}
	return false, nil
}

func invokerOnCompose(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCompose(*Compose) }:
		if message, ok := item.(*Compose); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCompose(message)
				return nil
			})
		}
	case interface{ OnCompose(*Compose) error }:
		if message, ok := item.(*Compose); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCompose(message) })
		}
	case interface{ OnCompose(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCompose(item)
			return nil
		})
	case interface{ OnCompose(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCompose(item) })
	case interface{ OnCompose() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCompose()
			return nil
		})
	case interface{ OnCompose() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCompose() })
	}
	return false, nil
}

func invokerOnCursorPosition(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnCursorPosition(*CursorPosition) }:
		if message, ok := item.(*CursorPosition); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnCursorPosition(message)
				return nil
			})
		}
	case interface{ OnCursorPosition(*CursorPosition) error }:
		if message, ok := item.(*CursorPosition); ok {
			return true, recoverHandlerCall(func() error { return handler.OnCursorPosition(message) })
		}
	case interface{ OnCursorPosition(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnCursorPosition(item)
			return nil
		})
	case interface{ OnCursorPosition(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnCursorPosition(item) })
	case interface{ OnCursorPosition() }:
		return true, recoverHandlerCall(func() error {
			handler.OnCursorPosition()
			return nil
		})
	case interface{ OnCursorPosition() error }:
		return true, recoverHandlerCall(func() error { return handler.OnCursorPosition() })
	}
	return false, nil
}

func invokerOnDataTableCellHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableCellHighlighted(*DataTableCellHighlighted)
	}:
		if message, ok := item.(*DataTableCellHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableCellHighlighted(message)
				return nil
			})
		}
	case interface {
		OnDataTableCellHighlighted(*DataTableCellHighlighted) error
	}:
		if message, ok := item.(*DataTableCellHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableCellHighlighted(message) })
		}
	case interface{ OnDataTableCellHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableCellHighlighted(item)
			return nil
		})
	case interface{ OnDataTableCellHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableCellHighlighted(item) })
	case interface{ OnDataTableCellHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableCellHighlighted()
			return nil
		})
	case interface{ OnDataTableCellHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableCellHighlighted() })
	}
	return false, nil
}

func invokerOnDataTableCellSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDataTableCellSelected(*DataTableCellSelected) }:
		if message, ok := item.(*DataTableCellSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableCellSelected(message)
				return nil
			})
		}
	case interface {
		OnDataTableCellSelected(*DataTableCellSelected) error
	}:
		if message, ok := item.(*DataTableCellSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableCellSelected(message) })
		}
	case interface{ OnDataTableCellSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableCellSelected(item)
			return nil
		})
	case interface{ OnDataTableCellSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableCellSelected(item) })
	case interface{ OnDataTableCellSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableCellSelected()
			return nil
		})
	case interface{ OnDataTableCellSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableCellSelected() })
	}
	return false, nil
}

func invokerOnDataTableColumnHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableColumnHighlighted(*DataTableColumnHighlighted)
	}:
		if message, ok := item.(*DataTableColumnHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableColumnHighlighted(message)
				return nil
			})
		}
	case interface {
		OnDataTableColumnHighlighted(*DataTableColumnHighlighted) error
	}:
		if message, ok := item.(*DataTableColumnHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnHighlighted(message) })
		}
	case interface{ OnDataTableColumnHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableColumnHighlighted(item)
			return nil
		})
	case interface{ OnDataTableColumnHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnHighlighted(item) })
	case interface{ OnDataTableColumnHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableColumnHighlighted()
			return nil
		})
	case interface{ OnDataTableColumnHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnHighlighted() })
	}
	return false, nil
}

func invokerOnDataTableColumnSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableColumnSelected(*DataTableColumnSelected)
	}:
		if message, ok := item.(*DataTableColumnSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableColumnSelected(message)
				return nil
			})
		}
	case interface {
		OnDataTableColumnSelected(*DataTableColumnSelected) error
	}:
		if message, ok := item.(*DataTableColumnSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnSelected(message) })
		}
	case interface{ OnDataTableColumnSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableColumnSelected(item)
			return nil
		})
	case interface{ OnDataTableColumnSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnSelected(item) })
	case interface{ OnDataTableColumnSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableColumnSelected()
			return nil
		})
	case interface{ OnDataTableColumnSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableColumnSelected() })
	}
	return false, nil
}

func invokerOnDataTableHeaderSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableHeaderSelected(*DataTableHeaderSelected)
	}:
		if message, ok := item.(*DataTableHeaderSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableHeaderSelected(message)
				return nil
			})
		}
	case interface {
		OnDataTableHeaderSelected(*DataTableHeaderSelected) error
	}:
		if message, ok := item.(*DataTableHeaderSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableHeaderSelected(message) })
		}
	case interface{ OnDataTableHeaderSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableHeaderSelected(item)
			return nil
		})
	case interface{ OnDataTableHeaderSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableHeaderSelected(item) })
	case interface{ OnDataTableHeaderSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableHeaderSelected()
			return nil
		})
	case interface{ OnDataTableHeaderSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableHeaderSelected() })
	}
	return false, nil
}

func invokerOnDataTableRowHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableRowHighlighted(*DataTableRowHighlighted)
	}:
		if message, ok := item.(*DataTableRowHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableRowHighlighted(message)
				return nil
			})
		}
	case interface {
		OnDataTableRowHighlighted(*DataTableRowHighlighted) error
	}:
		if message, ok := item.(*DataTableRowHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableRowHighlighted(message) })
		}
	case interface{ OnDataTableRowHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowHighlighted(item)
			return nil
		})
	case interface{ OnDataTableRowHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowHighlighted(item) })
	case interface{ OnDataTableRowHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowHighlighted()
			return nil
		})
	case interface{ OnDataTableRowHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowHighlighted() })
	}
	return false, nil
}

func invokerOnDataTableRowLabelSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDataTableRowLabelSelected(*DataTableRowLabelSelected)
	}:
		if message, ok := item.(*DataTableRowLabelSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableRowLabelSelected(message)
				return nil
			})
		}
	case interface {
		OnDataTableRowLabelSelected(*DataTableRowLabelSelected) error
	}:
		if message, ok := item.(*DataTableRowLabelSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableRowLabelSelected(message) })
		}
	case interface{ OnDataTableRowLabelSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowLabelSelected(item)
			return nil
		})
	case interface{ OnDataTableRowLabelSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowLabelSelected(item) })
	case interface{ OnDataTableRowLabelSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowLabelSelected()
			return nil
		})
	case interface{ OnDataTableRowLabelSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowLabelSelected() })
	}
	return false, nil
}

func invokerOnDataTableRowSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDataTableRowSelected(*DataTableRowSelected) }:
		if message, ok := item.(*DataTableRowSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDataTableRowSelected(message)
				return nil
			})
		}
	case interface {
		OnDataTableRowSelected(*DataTableRowSelected) error
	}:
		if message, ok := item.(*DataTableRowSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDataTableRowSelected(message) })
		}
	case interface{ OnDataTableRowSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowSelected(item)
			return nil
		})
	case interface{ OnDataTableRowSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowSelected(item) })
	case interface{ OnDataTableRowSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDataTableRowSelected()
			return nil
		})
	case interface{ OnDataTableRowSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDataTableRowSelected() })
	}
	return false, nil
}

func invokerOnDeliveryComplete(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDeliveryComplete(*DeliveryComplete) }:
		if message, ok := item.(*DeliveryComplete); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDeliveryComplete(message)
				return nil
			})
		}
	case interface{ OnDeliveryComplete(*DeliveryComplete) error }:
		if message, ok := item.(*DeliveryComplete); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDeliveryComplete(message) })
		}
	case interface{ OnDeliveryComplete(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDeliveryComplete(item)
			return nil
		})
	case interface{ OnDeliveryComplete(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDeliveryComplete(item) })
	case interface{ OnDeliveryComplete() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDeliveryComplete()
			return nil
		})
	case interface{ OnDeliveryComplete() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDeliveryComplete() })
	}
	return false, nil
}

func invokerOnDeliveryFailed(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDeliveryFailed(*DeliveryFailed) }:
		if message, ok := item.(*DeliveryFailed); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDeliveryFailed(message)
				return nil
			})
		}
	case interface{ OnDeliveryFailed(*DeliveryFailed) error }:
		if message, ok := item.(*DeliveryFailed); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDeliveryFailed(message) })
		}
	case interface{ OnDeliveryFailed(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDeliveryFailed(item)
			return nil
		})
	case interface{ OnDeliveryFailed(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDeliveryFailed(item) })
	case interface{ OnDeliveryFailed() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDeliveryFailed()
			return nil
		})
	case interface{ OnDeliveryFailed() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDeliveryFailed() })
	}
	return false, nil
}

func invokerOnDescendantBlur(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDescendantBlur(*DescendantBlur) }:
		if message, ok := item.(*DescendantBlur); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDescendantBlur(message)
				return nil
			})
		}
	case interface{ OnDescendantBlur(*DescendantBlur) error }:
		if message, ok := item.(*DescendantBlur); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDescendantBlur(message) })
		}
	case interface{ OnDescendantBlur(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDescendantBlur(item)
			return nil
		})
	case interface{ OnDescendantBlur(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDescendantBlur(item) })
	case interface{ OnDescendantBlur() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDescendantBlur()
			return nil
		})
	case interface{ OnDescendantBlur() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDescendantBlur() })
	}
	return false, nil
}

func invokerOnDescendantFocus(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnDescendantFocus(*DescendantFocus) }:
		if message, ok := item.(*DescendantFocus); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDescendantFocus(message)
				return nil
			})
		}
	case interface{ OnDescendantFocus(*DescendantFocus) error }:
		if message, ok := item.(*DescendantFocus); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDescendantFocus(message) })
		}
	case interface{ OnDescendantFocus(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDescendantFocus(item)
			return nil
		})
	case interface{ OnDescendantFocus(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDescendantFocus(item) })
	case interface{ OnDescendantFocus() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDescendantFocus()
			return nil
		})
	case interface{ OnDescendantFocus() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDescendantFocus() })
	}
	return false, nil
}

func invokerOnDirectoryTreeDirectorySelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDirectoryTreeDirectorySelected(*DirectoryTreeDirectorySelected)
	}:
		if message, ok := item.(*DirectoryTreeDirectorySelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDirectoryTreeDirectorySelected(message)
				return nil
			})
		}
	case interface {
		OnDirectoryTreeDirectorySelected(*DirectoryTreeDirectorySelected) error
	}:
		if message, ok := item.(*DirectoryTreeDirectorySelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeDirectorySelected(message) })
		}
	case interface{ OnDirectoryTreeDirectorySelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDirectoryTreeDirectorySelected(item)
			return nil
		})
	case interface{ OnDirectoryTreeDirectorySelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeDirectorySelected(item) })
	case interface{ OnDirectoryTreeDirectorySelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDirectoryTreeDirectorySelected()
			return nil
		})
	case interface{ OnDirectoryTreeDirectorySelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeDirectorySelected() })
	}
	return false, nil
}

func invokerOnDirectoryTreeFileSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnDirectoryTreeFileSelected(*DirectoryTreeFileSelected)
	}:
		if message, ok := item.(*DirectoryTreeFileSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnDirectoryTreeFileSelected(message)
				return nil
			})
		}
	case interface {
		OnDirectoryTreeFileSelected(*DirectoryTreeFileSelected) error
	}:
		if message, ok := item.(*DirectoryTreeFileSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeFileSelected(message) })
		}
	case interface{ OnDirectoryTreeFileSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnDirectoryTreeFileSelected(item)
			return nil
		})
	case interface{ OnDirectoryTreeFileSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeFileSelected(item) })
	case interface{ OnDirectoryTreeFileSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnDirectoryTreeFileSelected()
			return nil
		})
	case interface{ OnDirectoryTreeFileSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnDirectoryTreeFileSelected() })
	}
	return false, nil
}

func invokerOnEnter(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnEnter(*Enter) }:
		if message, ok := item.(*Enter); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnEnter(message)
				return nil
			})
		}
	case interface{ OnEnter(*Enter) error }:
		if message, ok := item.(*Enter); ok {
			return true, recoverHandlerCall(func() error { return handler.OnEnter(message) })
		}
	case interface{ OnEnter(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnEnter(item)
			return nil
		})
	case interface{ OnEnter(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnEnter(item) })
	case interface{ OnEnter() }:
		return true, recoverHandlerCall(func() error {
			handler.OnEnter()
			return nil
		})
	case interface{ OnEnter() error }:
		return true, recoverHandlerCall(func() error { return handler.OnEnter() })
	}
	return false, nil
}

func invokerOnExitApp(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnExitApp(*ExitApp) }:
		if message, ok := item.(*ExitApp); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnExitApp(message)
				return nil
			})
		}
	case interface{ OnExitApp(*ExitApp) error }:
		if message, ok := item.(*ExitApp); ok {
			return true, recoverHandlerCall(func() error { return handler.OnExitApp(message) })
		}
	case interface{ OnExitApp(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnExitApp(item)
			return nil
		})
	case interface{ OnExitApp(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnExitApp(item) })
	case interface{ OnExitApp() }:
		return true, recoverHandlerCall(func() error {
			handler.OnExitApp()
			return nil
		})
	case interface{ OnExitApp() error }:
		return true, recoverHandlerCall(func() error { return handler.OnExitApp() })
	}
	return false, nil
}

func invokerOnFocus(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnFocus(*Focus) }:
		if message, ok := item.(*Focus); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnFocus(message)
				return nil
			})
		}
	case interface{ OnFocus(*Focus) error }:
		if message, ok := item.(*Focus); ok {
			return true, recoverHandlerCall(func() error { return handler.OnFocus(message) })
		}
	case interface{ OnFocus(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnFocus(item)
			return nil
		})
	case interface{ OnFocus(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnFocus(item) })
	case interface{ OnFocus() }:
		return true, recoverHandlerCall(func() error {
			handler.OnFocus()
			return nil
		})
	case interface{ OnFocus() error }:
		return true, recoverHandlerCall(func() error { return handler.OnFocus() })
	}
	return false, nil
}

func invokerOnHide(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnHide(*Hide) }:
		if message, ok := item.(*Hide); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnHide(message)
				return nil
			})
		}
	case interface{ OnHide(*Hide) error }:
		if message, ok := item.(*Hide); ok {
			return true, recoverHandlerCall(func() error { return handler.OnHide(message) })
		}
	case interface{ OnHide(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnHide(item)
			return nil
		})
	case interface{ OnHide(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnHide(item) })
	case interface{ OnHide() }:
		return true, recoverHandlerCall(func() error {
			handler.OnHide()
			return nil
		})
	case interface{ OnHide() error }:
		return true, recoverHandlerCall(func() error { return handler.OnHide() })
	}
	return false, nil
}

func invokerOnIdle(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnIdle(*Idle) }:
		if message, ok := item.(*Idle); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnIdle(message)
				return nil
			})
		}
	case interface{ OnIdle(*Idle) error }:
		if message, ok := item.(*Idle); ok {
			return true, recoverHandlerCall(func() error { return handler.OnIdle(message) })
		}
	case interface{ OnIdle(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnIdle(item)
			return nil
		})
	case interface{ OnIdle(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnIdle(item) })
	case interface{ OnIdle() }:
		return true, recoverHandlerCall(func() error {
			handler.OnIdle()
			return nil
		})
	case interface{ OnIdle() error }:
		return true, recoverHandlerCall(func() error { return handler.OnIdle() })
	}
	return false, nil
}

func invokerOnInBandWindowResize(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnInBandWindowResize(*InBandWindowResize) }:
		if message, ok := item.(*InBandWindowResize); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnInBandWindowResize(message)
				return nil
			})
		}
	case interface {
		OnInBandWindowResize(*InBandWindowResize) error
	}:
		if message, ok := item.(*InBandWindowResize); ok {
			return true, recoverHandlerCall(func() error { return handler.OnInBandWindowResize(message) })
		}
	case interface{ OnInBandWindowResize(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnInBandWindowResize(item)
			return nil
		})
	case interface{ OnInBandWindowResize(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnInBandWindowResize(item) })
	case interface{ OnInBandWindowResize() }:
		return true, recoverHandlerCall(func() error {
			handler.OnInBandWindowResize()
			return nil
		})
	case interface{ OnInBandWindowResize() error }:
		return true, recoverHandlerCall(func() error { return handler.OnInBandWindowResize() })
	}
	return false, nil
}

func invokerOnInputBlurred(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnInputBlurred(*InputBlurred) }:
		if message, ok := item.(*InputBlurred); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnInputBlurred(message)
				return nil
			})
		}
	case interface{ OnInputBlurred(*InputBlurred) error }:
		if message, ok := item.(*InputBlurred); ok {
			return true, recoverHandlerCall(func() error { return handler.OnInputBlurred(message) })
		}
	case interface{ OnInputBlurred(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputBlurred(item)
			return nil
		})
	case interface{ OnInputBlurred(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputBlurred(item) })
	case interface{ OnInputBlurred() }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputBlurred()
			return nil
		})
	case interface{ OnInputBlurred() error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputBlurred() })
	}
	return false, nil
}

func invokerOnInputChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnInputChanged(*InputChanged) }:
		if message, ok := item.(*InputChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnInputChanged(message)
				return nil
			})
		}
	case interface{ OnInputChanged(*InputChanged) error }:
		if message, ok := item.(*InputChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnInputChanged(message) })
		}
	case interface{ OnInputChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputChanged(item)
			return nil
		})
	case interface{ OnInputChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputChanged(item) })
	case interface{ OnInputChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputChanged()
			return nil
		})
	case interface{ OnInputChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputChanged() })
	}
	return false, nil
}

func invokerOnInputSubmitted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnInputSubmitted(*InputSubmitted) }:
		if message, ok := item.(*InputSubmitted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnInputSubmitted(message)
				return nil
			})
		}
	case interface{ OnInputSubmitted(*InputSubmitted) error }:
		if message, ok := item.(*InputSubmitted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnInputSubmitted(message) })
		}
	case interface{ OnInputSubmitted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputSubmitted(item)
			return nil
		})
	case interface{ OnInputSubmitted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputSubmitted(item) })
	case interface{ OnInputSubmitted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnInputSubmitted()
			return nil
		})
	case interface{ OnInputSubmitted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnInputSubmitted() })
	}
	return false, nil
}

func invokerOnInvokeLater(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnInvokeLater(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnInvokeLater(item)
			return nil
		})
	case interface{ OnInvokeLater(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnInvokeLater(item) })
	case interface{ OnInvokeLater() }:
		return true, recoverHandlerCall(func() error {
			handler.OnInvokeLater()
			return nil
		})
	case interface{ OnInvokeLater() error }:
		return true, recoverHandlerCall(func() error { return handler.OnInvokeLater() })
	}
	return false, nil
}

func invokerOnKey(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnKey(*Key) }:
		if message, ok := item.(*Key); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnKey(message)
				return nil
			})
		}
	case interface{ OnKey(*Key) error }:
		if message, ok := item.(*Key); ok {
			return true, recoverHandlerCall(func() error { return handler.OnKey(message) })
		}
	case interface{ OnKey(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnKey(item)
			return nil
		})
	case interface{ OnKey(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnKey(item) })
	case interface{ OnKey() }:
		return true, recoverHandlerCall(func() error {
			handler.OnKey()
			return nil
		})
	case interface{ OnKey() error }:
		return true, recoverHandlerCall(func() error { return handler.OnKey() })
	}
	return false, nil
}

func invokerOnLayoutMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnLayoutMessage(*LayoutMessage) }:
		if message, ok := item.(*LayoutMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnLayoutMessage(message)
				return nil
			})
		}
	case interface{ OnLayoutMessage(*LayoutMessage) error }:
		if message, ok := item.(*LayoutMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnLayoutMessage(message) })
		}
	case interface{ OnLayoutMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnLayoutMessage(item)
			return nil
		})
	case interface{ OnLayoutMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnLayoutMessage(item) })
	case interface{ OnLayoutMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnLayoutMessage()
			return nil
		})
	case interface{ OnLayoutMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnLayoutMessage() })
	}
	return false, nil
}

func invokerOnLeave(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnLeave(*Leave) }:
		if message, ok := item.(*Leave); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnLeave(message)
				return nil
			})
		}
	case interface{ OnLeave(*Leave) error }:
		if message, ok := item.(*Leave); ok {
			return true, recoverHandlerCall(func() error { return handler.OnLeave(message) })
		}
	case interface{ OnLeave(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnLeave(item)
			return nil
		})
	case interface{ OnLeave(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnLeave(item) })
	case interface{ OnLeave() }:
		return true, recoverHandlerCall(func() error {
			handler.OnLeave()
			return nil
		})
	case interface{ OnLeave() error }:
		return true, recoverHandlerCall(func() error { return handler.OnLeave() })
	}
	return false, nil
}

func invokerOnListItemChildClicked(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnListItemChildClicked(*ListItemChildClicked) }:
		if message, ok := item.(*ListItemChildClicked); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnListItemChildClicked(message)
				return nil
			})
		}
	case interface {
		OnListItemChildClicked(*ListItemChildClicked) error
	}:
		if message, ok := item.(*ListItemChildClicked); ok {
			return true, recoverHandlerCall(func() error { return handler.OnListItemChildClicked(message) })
		}
	case interface{ OnListItemChildClicked(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnListItemChildClicked(item)
			return nil
		})
	case interface{ OnListItemChildClicked(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnListItemChildClicked(item) })
	case interface{ OnListItemChildClicked() }:
		return true, recoverHandlerCall(func() error {
			handler.OnListItemChildClicked()
			return nil
		})
	case interface{ OnListItemChildClicked() error }:
		return true, recoverHandlerCall(func() error { return handler.OnListItemChildClicked() })
	}
	return false, nil
}

func invokerOnListViewHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnListViewHighlighted(*ListViewHighlighted) }:
		if message, ok := item.(*ListViewHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnListViewHighlighted(message)
				return nil
			})
		}
	case interface {
		OnListViewHighlighted(*ListViewHighlighted) error
	}:
		if message, ok := item.(*ListViewHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnListViewHighlighted(message) })
		}
	case interface{ OnListViewHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnListViewHighlighted(item)
			return nil
		})
	case interface{ OnListViewHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnListViewHighlighted(item) })
	case interface{ OnListViewHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnListViewHighlighted()
			return nil
		})
	case interface{ OnListViewHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnListViewHighlighted() })
	}
	return false, nil
}

func invokerOnListViewSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnListViewSelected(*ListViewSelected) }:
		if message, ok := item.(*ListViewSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnListViewSelected(message)
				return nil
			})
		}
	case interface{ OnListViewSelected(*ListViewSelected) error }:
		if message, ok := item.(*ListViewSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnListViewSelected(message) })
		}
	case interface{ OnListViewSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnListViewSelected(item)
			return nil
		})
	case interface{ OnListViewSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnListViewSelected(item) })
	case interface{ OnListViewSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnListViewSelected()
			return nil
		})
	case interface{ OnListViewSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnListViewSelected() })
	}
	return false, nil
}

func invokerOnLoad(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnLoad(*LoadEvent) }:
		if message, ok := item.(*LoadEvent); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnLoad(message)
				return nil
			})
		}
	case interface{ OnLoad(*LoadEvent) error }:
		if message, ok := item.(*LoadEvent); ok {
			return true, recoverHandlerCall(func() error { return handler.OnLoad(message) })
		}
	case interface{ OnLoad(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnLoad(item)
			return nil
		})
	case interface{ OnLoad(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnLoad(item) })
	case interface{ OnLoad() }:
		return true, recoverHandlerCall(func() error {
			handler.OnLoad()
			return nil
		})
	case interface{ OnLoad() error }:
		return true, recoverHandlerCall(func() error { return handler.OnLoad() })
	}
	return false, nil
}

func invokerOnMarkdownLinkClicked(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMarkdownLinkClicked(*MarkdownLinkClicked) }:
		if message, ok := item.(*MarkdownLinkClicked); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMarkdownLinkClicked(message)
				return nil
			})
		}
	case interface {
		OnMarkdownLinkClicked(*MarkdownLinkClicked) error
	}:
		if message, ok := item.(*MarkdownLinkClicked); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMarkdownLinkClicked(message) })
		}
	case interface{ OnMarkdownLinkClicked(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownLinkClicked(item)
			return nil
		})
	case interface{ OnMarkdownLinkClicked(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownLinkClicked(item) })
	case interface{ OnMarkdownLinkClicked() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownLinkClicked()
			return nil
		})
	case interface{ OnMarkdownLinkClicked() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownLinkClicked() })
	}
	return false, nil
}

func invokerOnMarkdownTableOfContentsSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnMarkdownTableOfContentsSelected(*MarkdownTableOfContentsSelected)
	}:
		if message, ok := item.(*MarkdownTableOfContentsSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMarkdownTableOfContentsSelected(message)
				return nil
			})
		}
	case interface {
		OnMarkdownTableOfContentsSelected(*MarkdownTableOfContentsSelected) error
	}:
		if message, ok := item.(*MarkdownTableOfContentsSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsSelected(message) })
		}
	case interface{ OnMarkdownTableOfContentsSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownTableOfContentsSelected(item)
			return nil
		})
	case interface{ OnMarkdownTableOfContentsSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsSelected(item) })
	case interface{ OnMarkdownTableOfContentsSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownTableOfContentsSelected()
			return nil
		})
	case interface{ OnMarkdownTableOfContentsSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsSelected() })
	}
	return false, nil
}

func invokerOnMarkdownTableOfContentsUpdated(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnMarkdownTableOfContentsUpdated(*MarkdownTableOfContentsUpdated)
	}:
		if message, ok := item.(*MarkdownTableOfContentsUpdated); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMarkdownTableOfContentsUpdated(message)
				return nil
			})
		}
	case interface {
		OnMarkdownTableOfContentsUpdated(*MarkdownTableOfContentsUpdated) error
	}:
		if message, ok := item.(*MarkdownTableOfContentsUpdated); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsUpdated(message) })
		}
	case interface{ OnMarkdownTableOfContentsUpdated(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownTableOfContentsUpdated(item)
			return nil
		})
	case interface{ OnMarkdownTableOfContentsUpdated(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsUpdated(item) })
	case interface{ OnMarkdownTableOfContentsUpdated() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownTableOfContentsUpdated()
			return nil
		})
	case interface{ OnMarkdownTableOfContentsUpdated() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownTableOfContentsUpdated() })
	}
	return false, nil
}

func invokerOnMarkdownViewerNavigatorUpdated(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnMarkdownViewerNavigatorUpdated(*MarkdownViewerNavigatorUpdated)
	}:
		if message, ok := item.(*MarkdownViewerNavigatorUpdated); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMarkdownViewerNavigatorUpdated(message)
				return nil
			})
		}
	case interface {
		OnMarkdownViewerNavigatorUpdated(*MarkdownViewerNavigatorUpdated) error
	}:
		if message, ok := item.(*MarkdownViewerNavigatorUpdated); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMarkdownViewerNavigatorUpdated(message) })
		}
	case interface{ OnMarkdownViewerNavigatorUpdated(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownViewerNavigatorUpdated(item)
			return nil
		})
	case interface{ OnMarkdownViewerNavigatorUpdated(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownViewerNavigatorUpdated(item) })
	case interface{ OnMarkdownViewerNavigatorUpdated() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMarkdownViewerNavigatorUpdated()
			return nil
		})
	case interface{ OnMarkdownViewerNavigatorUpdated() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMarkdownViewerNavigatorUpdated() })
	}
	return false, nil
}

func invokerOnMount(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMount(*Mount) }:
		if message, ok := item.(*Mount); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMount(message)
				return nil
			})
		}
	case interface{ OnMount(*Mount) error }:
		if message, ok := item.(*Mount); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMount(message) })
		}
	case interface{ OnMount(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMount(item)
			return nil
		})
	case interface{ OnMount(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMount(item) })
	case interface{ OnMount() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMount()
			return nil
		})
	case interface{ OnMount() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMount() })
	}
	return false, nil
}

func invokerOnMouseCapture(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseCapture(*MouseCapture) }:
		if message, ok := item.(*MouseCapture); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseCapture(message)
				return nil
			})
		}
	case interface{ OnMouseCapture(*MouseCapture) error }:
		if message, ok := item.(*MouseCapture); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseCapture(message) })
		}
	case interface{ OnMouseCapture(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseCapture(item)
			return nil
		})
	case interface{ OnMouseCapture(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseCapture(item) })
	case interface{ OnMouseCapture() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseCapture()
			return nil
		})
	case interface{ OnMouseCapture() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseCapture() })
	}
	return false, nil
}

func invokerOnMouseDown(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseDown(*MouseDown) }:
		if message, ok := item.(*MouseDown); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseDown(message)
				return nil
			})
		}
	case interface{ OnMouseDown(*MouseDown) error }:
		if message, ok := item.(*MouseDown); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseDown(message) })
		}
	case interface{ OnMouseDown(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseDown(item)
			return nil
		})
	case interface{ OnMouseDown(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseDown(item) })
	case interface{ OnMouseDown() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseDown()
			return nil
		})
	case interface{ OnMouseDown() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseDown() })
	}
	return false, nil
}

func invokerOnMouseMove(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseMove(*MouseMove) }:
		if message, ok := item.(*MouseMove); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseMove(message)
				return nil
			})
		}
	case interface{ OnMouseMove(*MouseMove) error }:
		if message, ok := item.(*MouseMove); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseMove(message) })
		}
	case interface{ OnMouseMove(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseMove(item)
			return nil
		})
	case interface{ OnMouseMove(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseMove(item) })
	case interface{ OnMouseMove() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseMove()
			return nil
		})
	case interface{ OnMouseMove() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseMove() })
	}
	return false, nil
}

func invokerOnMouseRelease(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseRelease(*MouseRelease) }:
		if message, ok := item.(*MouseRelease); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseRelease(message)
				return nil
			})
		}
	case interface{ OnMouseRelease(*MouseRelease) error }:
		if message, ok := item.(*MouseRelease); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseRelease(message) })
		}
	case interface{ OnMouseRelease(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseRelease(item)
			return nil
		})
	case interface{ OnMouseRelease(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseRelease(item) })
	case interface{ OnMouseRelease() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseRelease()
			return nil
		})
	case interface{ OnMouseRelease() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseRelease() })
	}
	return false, nil
}

func invokerOnMouseScrollDown(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseScrollDown(*MouseScrollDown) }:
		if message, ok := item.(*MouseScrollDown); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseScrollDown(message)
				return nil
			})
		}
	case interface{ OnMouseScrollDown(*MouseScrollDown) error }:
		if message, ok := item.(*MouseScrollDown); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseScrollDown(message) })
		}
	case interface{ OnMouseScrollDown(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollDown(item)
			return nil
		})
	case interface{ OnMouseScrollDown(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollDown(item) })
	case interface{ OnMouseScrollDown() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollDown()
			return nil
		})
	case interface{ OnMouseScrollDown() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollDown() })
	}
	return false, nil
}

func invokerOnMouseScrollLeft(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseScrollLeft(*MouseScrollLeft) }:
		if message, ok := item.(*MouseScrollLeft); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseScrollLeft(message)
				return nil
			})
		}
	case interface{ OnMouseScrollLeft(*MouseScrollLeft) error }:
		if message, ok := item.(*MouseScrollLeft); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseScrollLeft(message) })
		}
	case interface{ OnMouseScrollLeft(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollLeft(item)
			return nil
		})
	case interface{ OnMouseScrollLeft(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollLeft(item) })
	case interface{ OnMouseScrollLeft() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollLeft()
			return nil
		})
	case interface{ OnMouseScrollLeft() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollLeft() })
	}
	return false, nil
}

func invokerOnMouseScrollRight(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseScrollRight(*MouseScrollRight) }:
		if message, ok := item.(*MouseScrollRight); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseScrollRight(message)
				return nil
			})
		}
	case interface{ OnMouseScrollRight(*MouseScrollRight) error }:
		if message, ok := item.(*MouseScrollRight); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseScrollRight(message) })
		}
	case interface{ OnMouseScrollRight(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollRight(item)
			return nil
		})
	case interface{ OnMouseScrollRight(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollRight(item) })
	case interface{ OnMouseScrollRight() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollRight()
			return nil
		})
	case interface{ OnMouseScrollRight() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollRight() })
	}
	return false, nil
}

func invokerOnMouseScrollUp(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseScrollUp(*MouseScrollUp) }:
		if message, ok := item.(*MouseScrollUp); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseScrollUp(message)
				return nil
			})
		}
	case interface{ OnMouseScrollUp(*MouseScrollUp) error }:
		if message, ok := item.(*MouseScrollUp); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseScrollUp(message) })
		}
	case interface{ OnMouseScrollUp(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollUp(item)
			return nil
		})
	case interface{ OnMouseScrollUp(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollUp(item) })
	case interface{ OnMouseScrollUp() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseScrollUp()
			return nil
		})
	case interface{ OnMouseScrollUp() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseScrollUp() })
	}
	return false, nil
}

func invokerOnMouseUp(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnMouseUp(*MouseUp) }:
		if message, ok := item.(*MouseUp); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnMouseUp(message)
				return nil
			})
		}
	case interface{ OnMouseUp(*MouseUp) error }:
		if message, ok := item.(*MouseUp); ok {
			return true, recoverHandlerCall(func() error { return handler.OnMouseUp(message) })
		}
	case interface{ OnMouseUp(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseUp(item)
			return nil
		})
	case interface{ OnMouseUp(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseUp(item) })
	case interface{ OnMouseUp() }:
		return true, recoverHandlerCall(func() error {
			handler.OnMouseUp()
			return nil
		})
	case interface{ OnMouseUp() error }:
		return true, recoverHandlerCall(func() error { return handler.OnMouseUp() })
	}
	return false, nil
}

func invokerOnNotify(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnNotify(*Notify) }:
		if message, ok := item.(*Notify); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnNotify(message)
				return nil
			})
		}
	case interface{ OnNotify(*Notify) error }:
		if message, ok := item.(*Notify); ok {
			return true, recoverHandlerCall(func() error { return handler.OnNotify(message) })
		}
	case interface{ OnNotify(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnNotify(item)
			return nil
		})
	case interface{ OnNotify(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnNotify(item) })
	case interface{ OnNotify() }:
		return true, recoverHandlerCall(func() error {
			handler.OnNotify()
			return nil
		})
	case interface{ OnNotify() error }:
		return true, recoverHandlerCall(func() error { return handler.OnNotify() })
	}
	return false, nil
}

func invokerOnOptionListOptionHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnOptionListOptionHighlighted(*OptionListOptionHighlighted)
	}:
		if message, ok := item.(*OptionListOptionHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnOptionListOptionHighlighted(message)
				return nil
			})
		}
	case interface {
		OnOptionListOptionHighlighted(*OptionListOptionHighlighted) error
	}:
		if message, ok := item.(*OptionListOptionHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionHighlighted(message) })
		}
	case interface{ OnOptionListOptionHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionHighlighted(item)
			return nil
		})
	case interface{ OnOptionListOptionHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionHighlighted(item) })
	case interface{ OnOptionListOptionHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionHighlighted()
			return nil
		})
	case interface{ OnOptionListOptionHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionHighlighted() })
	}
	return false, nil
}

func invokerOnOptionListOptionMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnOptionListOptionMessage(*OptionListOptionMessage)
	}:
		if message, ok := item.(*OptionListOptionMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnOptionListOptionMessage(message)
				return nil
			})
		}
	case interface {
		OnOptionListOptionMessage(*OptionListOptionMessage) error
	}:
		if message, ok := item.(*OptionListOptionMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionMessage(message) })
		}
	case interface{ OnOptionListOptionMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionMessage(item)
			return nil
		})
	case interface{ OnOptionListOptionMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionMessage(item) })
	case interface{ OnOptionListOptionMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionMessage()
			return nil
		})
	case interface{ OnOptionListOptionMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionMessage() })
	}
	return false, nil
}

func invokerOnOptionListOptionSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnOptionListOptionSelected(*OptionListOptionSelected)
	}:
		if message, ok := item.(*OptionListOptionSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnOptionListOptionSelected(message)
				return nil
			})
		}
	case interface {
		OnOptionListOptionSelected(*OptionListOptionSelected) error
	}:
		if message, ok := item.(*OptionListOptionSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionSelected(message) })
		}
	case interface{ OnOptionListOptionSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionSelected(item)
			return nil
		})
	case interface{ OnOptionListOptionSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionSelected(item) })
	case interface{ OnOptionListOptionSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnOptionListOptionSelected()
			return nil
		})
	case interface{ OnOptionListOptionSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnOptionListOptionSelected() })
	}
	return false, nil
}

func invokerOnPaste(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnPaste(*Paste) }:
		if message, ok := item.(*Paste); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnPaste(message)
				return nil
			})
		}
	case interface{ OnPaste(*Paste) error }:
		if message, ok := item.(*Paste); ok {
			return true, recoverHandlerCall(func() error { return handler.OnPaste(message) })
		}
	case interface{ OnPaste(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnPaste(item)
			return nil
		})
	case interface{ OnPaste(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnPaste(item) })
	case interface{ OnPaste() }:
		return true, recoverHandlerCall(func() error {
			handler.OnPaste()
			return nil
		})
	case interface{ OnPaste() error }:
		return true, recoverHandlerCall(func() error { return handler.OnPaste() })
	}
	return false, nil
}

func invokerOnPrint(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnPrint(*Print) }:
		if message, ok := item.(*Print); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnPrint(message)
				return nil
			})
		}
	case interface{ OnPrint(*Print) error }:
		if message, ok := item.(*Print); ok {
			return true, recoverHandlerCall(func() error { return handler.OnPrint(message) })
		}
	case interface{ OnPrint(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrint(item)
			return nil
		})
	case interface{ OnPrint(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrint(item) })
	case interface{ OnPrint() }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrint()
			return nil
		})
	case interface{ OnPrint() error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrint() })
	}
	return false, nil
}

func invokerOnPrompt(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnPrompt(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrompt(item)
			return nil
		})
	case interface{ OnPrompt(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrompt(item) })
	case interface{ OnPrompt() }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrompt()
			return nil
		})
	case interface{ OnPrompt() error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrompt() })
	}
	return false, nil
}

func invokerOnPrune(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnPrune(*Prune) }:
		if message, ok := item.(*Prune); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnPrune(message)
				return nil
			})
		}
	case interface{ OnPrune(*Prune) error }:
		if message, ok := item.(*Prune); ok {
			return true, recoverHandlerCall(func() error { return handler.OnPrune(message) })
		}
	case interface{ OnPrune(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrune(item)
			return nil
		})
	case interface{ OnPrune(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrune(item) })
	case interface{ OnPrune() }:
		return true, recoverHandlerCall(func() error {
			handler.OnPrune()
			return nil
		})
	case interface{ OnPrune() error }:
		return true, recoverHandlerCall(func() error { return handler.OnPrune() })
	}
	return false, nil
}

func invokerOnRadioButtonChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnRadioButtonChanged(*RadioButtonChanged) }:
		if message, ok := item.(*RadioButtonChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnRadioButtonChanged(message)
				return nil
			})
		}
	case interface {
		OnRadioButtonChanged(*RadioButtonChanged) error
	}:
		if message, ok := item.(*RadioButtonChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnRadioButtonChanged(message) })
		}
	case interface{ OnRadioButtonChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnRadioButtonChanged(item)
			return nil
		})
	case interface{ OnRadioButtonChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnRadioButtonChanged(item) })
	case interface{ OnRadioButtonChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnRadioButtonChanged()
			return nil
		})
	case interface{ OnRadioButtonChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnRadioButtonChanged() })
	}
	return false, nil
}

func invokerOnRadioSetChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnRadioSetChanged(*RadioSetChanged) }:
		if message, ok := item.(*RadioSetChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnRadioSetChanged(message)
				return nil
			})
		}
	case interface{ OnRadioSetChanged(*RadioSetChanged) error }:
		if message, ok := item.(*RadioSetChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnRadioSetChanged(message) })
		}
	case interface{ OnRadioSetChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnRadioSetChanged(item)
			return nil
		})
	case interface{ OnRadioSetChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnRadioSetChanged(item) })
	case interface{ OnRadioSetChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnRadioSetChanged()
			return nil
		})
	case interface{ OnRadioSetChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnRadioSetChanged() })
	}
	return false, nil
}

func invokerOnReady(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnReady(*Ready) }:
		if message, ok := item.(*Ready); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnReady(message)
				return nil
			})
		}
	case interface{ OnReady(*Ready) error }:
		if message, ok := item.(*Ready); ok {
			return true, recoverHandlerCall(func() error { return handler.OnReady(message) })
		}
	case interface{ OnReady(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnReady(item)
			return nil
		})
	case interface{ OnReady(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnReady(item) })
	case interface{ OnReady() }:
		return true, recoverHandlerCall(func() error {
			handler.OnReady()
			return nil
		})
	case interface{ OnReady() error }:
		return true, recoverHandlerCall(func() error { return handler.OnReady() })
	}
	return false, nil
}

func invokerOnResize(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnResize(*Resize) }:
		if message, ok := item.(*Resize); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnResize(message)
				return nil
			})
		}
	case interface{ OnResize(*Resize) error }:
		if message, ok := item.(*Resize); ok {
			return true, recoverHandlerCall(func() error { return handler.OnResize(message) })
		}
	case interface{ OnResize(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnResize(item)
			return nil
		})
	case interface{ OnResize(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnResize(item) })
	case interface{ OnResize() }:
		return true, recoverHandlerCall(func() error {
			handler.OnResize()
			return nil
		})
	case interface{ OnResize() error }:
		return true, recoverHandlerCall(func() error { return handler.OnResize() })
	}
	return false, nil
}

func invokerOnScreenResume(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScreenResume(*ScreenResume) }:
		if message, ok := item.(*ScreenResume); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScreenResume(message)
				return nil
			})
		}
	case interface{ OnScreenResume(*ScreenResume) error }:
		if message, ok := item.(*ScreenResume); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScreenResume(message) })
		}
	case interface{ OnScreenResume(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScreenResume(item)
			return nil
		})
	case interface{ OnScreenResume(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScreenResume(item) })
	case interface{ OnScreenResume() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScreenResume()
			return nil
		})
	case interface{ OnScreenResume() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScreenResume() })
	}
	return false, nil
}

func invokerOnScreenSuspend(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScreenSuspend(*ScreenSuspend) }:
		if message, ok := item.(*ScreenSuspend); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScreenSuspend(message)
				return nil
			})
		}
	case interface{ OnScreenSuspend(*ScreenSuspend) error }:
		if message, ok := item.(*ScreenSuspend); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScreenSuspend(message) })
		}
	case interface{ OnScreenSuspend(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScreenSuspend(item)
			return nil
		})
	case interface{ OnScreenSuspend(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScreenSuspend(item) })
	case interface{ OnScreenSuspend() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScreenSuspend()
			return nil
		})
	case interface{ OnScreenSuspend() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScreenSuspend() })
	}
	return false, nil
}

func invokerOnScrollDown(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollDown(*ScrollDown) }:
		if message, ok := item.(*ScrollDown); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollDown(message)
				return nil
			})
		}
	case interface{ OnScrollDown(*ScrollDown) error }:
		if message, ok := item.(*ScrollDown); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollDown(message) })
		}
	case interface{ OnScrollDown(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollDown(item)
			return nil
		})
	case interface{ OnScrollDown(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollDown(item) })
	case interface{ OnScrollDown() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollDown()
			return nil
		})
	case interface{ OnScrollDown() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollDown() })
	}
	return false, nil
}

func invokerOnScrollLeft(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollLeft(*ScrollLeft) }:
		if message, ok := item.(*ScrollLeft); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollLeft(message)
				return nil
			})
		}
	case interface{ OnScrollLeft(*ScrollLeft) error }:
		if message, ok := item.(*ScrollLeft); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollLeft(message) })
		}
	case interface{ OnScrollLeft(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollLeft(item)
			return nil
		})
	case interface{ OnScrollLeft(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollLeft(item) })
	case interface{ OnScrollLeft() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollLeft()
			return nil
		})
	case interface{ OnScrollLeft() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollLeft() })
	}
	return false, nil
}

func invokerOnScrollMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollMessage(*ScrollMessage) }:
		if message, ok := item.(*ScrollMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollMessage(message)
				return nil
			})
		}
	case interface{ OnScrollMessage(*ScrollMessage) error }:
		if message, ok := item.(*ScrollMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollMessage(message) })
		}
	case interface{ OnScrollMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollMessage(item)
			return nil
		})
	case interface{ OnScrollMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollMessage(item) })
	case interface{ OnScrollMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollMessage()
			return nil
		})
	case interface{ OnScrollMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollMessage() })
	}
	return false, nil
}

func invokerOnScrollRight(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollRight(*ScrollRight) }:
		if message, ok := item.(*ScrollRight); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollRight(message)
				return nil
			})
		}
	case interface{ OnScrollRight(*ScrollRight) error }:
		if message, ok := item.(*ScrollRight); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollRight(message) })
		}
	case interface{ OnScrollRight(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollRight(item)
			return nil
		})
	case interface{ OnScrollRight(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollRight(item) })
	case interface{ OnScrollRight() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollRight()
			return nil
		})
	case interface{ OnScrollRight() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollRight() })
	}
	return false, nil
}

func invokerOnScrollTo(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollTo(*ScrollTo) }:
		if message, ok := item.(*ScrollTo); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollTo(message)
				return nil
			})
		}
	case interface{ OnScrollTo(*ScrollTo) error }:
		if message, ok := item.(*ScrollTo); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollTo(message) })
		}
	case interface{ OnScrollTo(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollTo(item)
			return nil
		})
	case interface{ OnScrollTo(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollTo(item) })
	case interface{ OnScrollTo() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollTo()
			return nil
		})
	case interface{ OnScrollTo() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollTo() })
	}
	return false, nil
}

func invokerOnScrollToRegion(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollToRegion(*ScrollToRegion) }:
		if message, ok := item.(*ScrollToRegion); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollToRegion(message)
				return nil
			})
		}
	case interface{ OnScrollToRegion(*ScrollToRegion) error }:
		if message, ok := item.(*ScrollToRegion); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollToRegion(message) })
		}
	case interface{ OnScrollToRegion(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollToRegion(item)
			return nil
		})
	case interface{ OnScrollToRegion(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollToRegion(item) })
	case interface{ OnScrollToRegion() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollToRegion()
			return nil
		})
	case interface{ OnScrollToRegion() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollToRegion() })
	}
	return false, nil
}

func invokerOnScrollUp(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnScrollUp(*ScrollUp) }:
		if message, ok := item.(*ScrollUp); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnScrollUp(message)
				return nil
			})
		}
	case interface{ OnScrollUp(*ScrollUp) error }:
		if message, ok := item.(*ScrollUp); ok {
			return true, recoverHandlerCall(func() error { return handler.OnScrollUp(message) })
		}
	case interface{ OnScrollUp(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollUp(item)
			return nil
		})
	case interface{ OnScrollUp(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollUp(item) })
	case interface{ OnScrollUp() }:
		return true, recoverHandlerCall(func() error {
			handler.OnScrollUp()
			return nil
		})
	case interface{ OnScrollUp() error }:
		return true, recoverHandlerCall(func() error { return handler.OnScrollUp() })
	}
	return false, nil
}

func invokerOnSelectChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSelectChanged(*SelectChanged) }:
		if message, ok := item.(*SelectChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectChanged(message)
				return nil
			})
		}
	case interface{ OnSelectChanged(*SelectChanged) error }:
		if message, ok := item.(*SelectChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectChanged(message) })
		}
	case interface{ OnSelectChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectChanged(item)
			return nil
		})
	case interface{ OnSelectChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectChanged(item) })
	case interface{ OnSelectChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectChanged()
			return nil
		})
	case interface{ OnSelectChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectChanged() })
	}
	return false, nil
}

func invokerOnSelectCurrentToggle(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSelectCurrentToggle(*SelectCurrentToggle) }:
		if message, ok := item.(*SelectCurrentToggle); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectCurrentToggle(message)
				return nil
			})
		}
	case interface {
		OnSelectCurrentToggle(*SelectCurrentToggle) error
	}:
		if message, ok := item.(*SelectCurrentToggle); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectCurrentToggle(message) })
		}
	case interface{ OnSelectCurrentToggle(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectCurrentToggle(item)
			return nil
		})
	case interface{ OnSelectCurrentToggle(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectCurrentToggle(item) })
	case interface{ OnSelectCurrentToggle() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectCurrentToggle()
			return nil
		})
	case interface{ OnSelectCurrentToggle() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectCurrentToggle() })
	}
	return false, nil
}

func invokerOnSelectOverlayDismiss(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSelectOverlayDismiss(*SelectOverlayDismiss) }:
		if message, ok := item.(*SelectOverlayDismiss); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectOverlayDismiss(message)
				return nil
			})
		}
	case interface {
		OnSelectOverlayDismiss(*SelectOverlayDismiss) error
	}:
		if message, ok := item.(*SelectOverlayDismiss); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayDismiss(message) })
		}
	case interface{ OnSelectOverlayDismiss(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectOverlayDismiss(item)
			return nil
		})
	case interface{ OnSelectOverlayDismiss(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayDismiss(item) })
	case interface{ OnSelectOverlayDismiss() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectOverlayDismiss()
			return nil
		})
	case interface{ OnSelectOverlayDismiss() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayDismiss() })
	}
	return false, nil
}

func invokerOnSelectOverlayUpdateSelection(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnSelectOverlayUpdateSelection(*SelectOverlayUpdateSelection)
	}:
		if message, ok := item.(*SelectOverlayUpdateSelection); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectOverlayUpdateSelection(message)
				return nil
			})
		}
	case interface {
		OnSelectOverlayUpdateSelection(*SelectOverlayUpdateSelection) error
	}:
		if message, ok := item.(*SelectOverlayUpdateSelection); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayUpdateSelection(message) })
		}
	case interface{ OnSelectOverlayUpdateSelection(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectOverlayUpdateSelection(item)
			return nil
		})
	case interface{ OnSelectOverlayUpdateSelection(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayUpdateSelection(item) })
	case interface{ OnSelectOverlayUpdateSelection() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectOverlayUpdateSelection()
			return nil
		})
	case interface{ OnSelectOverlayUpdateSelection() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectOverlayUpdateSelection() })
	}
	return false, nil
}

func invokerOnSelectionListSelectedChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnSelectionListSelectedChanged(*SelectionListSelectedChanged)
	}:
		if message, ok := item.(*SelectionListSelectedChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectionListSelectedChanged(message)
				return nil
			})
		}
	case interface {
		OnSelectionListSelectedChanged(*SelectionListSelectedChanged) error
	}:
		if message, ok := item.(*SelectionListSelectedChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectedChanged(message) })
		}
	case interface{ OnSelectionListSelectedChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectedChanged(item)
			return nil
		})
	case interface{ OnSelectionListSelectedChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectedChanged(item) })
	case interface{ OnSelectionListSelectedChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectedChanged()
			return nil
		})
	case interface{ OnSelectionListSelectedChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectedChanged() })
	}
	return false, nil
}

func invokerOnSelectionListSelectionHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnSelectionListSelectionHighlighted(*SelectionListSelectionHighlighted)
	}:
		if message, ok := item.(*SelectionListSelectionHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectionListSelectionHighlighted(message)
				return nil
			})
		}
	case interface {
		OnSelectionListSelectionHighlighted(*SelectionListSelectionHighlighted) error
	}:
		if message, ok := item.(*SelectionListSelectionHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionHighlighted(message) })
		}
	case interface{ OnSelectionListSelectionHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionHighlighted(item)
			return nil
		})
	case interface{ OnSelectionListSelectionHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionHighlighted(item) })
	case interface{ OnSelectionListSelectionHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionHighlighted()
			return nil
		})
	case interface{ OnSelectionListSelectionHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionHighlighted() })
	}
	return false, nil
}

func invokerOnSelectionListSelectionMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnSelectionListSelectionMessage(*SelectionListSelectionMessage)
	}:
		if message, ok := item.(*SelectionListSelectionMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectionListSelectionMessage(message)
				return nil
			})
		}
	case interface {
		OnSelectionListSelectionMessage(*SelectionListSelectionMessage) error
	}:
		if message, ok := item.(*SelectionListSelectionMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionMessage(message) })
		}
	case interface{ OnSelectionListSelectionMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionMessage(item)
			return nil
		})
	case interface{ OnSelectionListSelectionMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionMessage(item) })
	case interface{ OnSelectionListSelectionMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionMessage()
			return nil
		})
	case interface{ OnSelectionListSelectionMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionMessage() })
	}
	return false, nil
}

func invokerOnSelectionListSelectionToggled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnSelectionListSelectionToggled(*SelectionListSelectionToggled)
	}:
		if message, ok := item.(*SelectionListSelectionToggled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSelectionListSelectionToggled(message)
				return nil
			})
		}
	case interface {
		OnSelectionListSelectionToggled(*SelectionListSelectionToggled) error
	}:
		if message, ok := item.(*SelectionListSelectionToggled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionToggled(message) })
		}
	case interface{ OnSelectionListSelectionToggled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionToggled(item)
			return nil
		})
	case interface{ OnSelectionListSelectionToggled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionToggled(item) })
	case interface{ OnSelectionListSelectionToggled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSelectionListSelectionToggled()
			return nil
		})
	case interface{ OnSelectionListSelectionToggled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSelectionListSelectionToggled() })
	}
	return false, nil
}

func invokerOnShow(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnShow(*Show) }:
		if message, ok := item.(*Show); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnShow(message)
				return nil
			})
		}
	case interface{ OnShow(*Show) error }:
		if message, ok := item.(*Show); ok {
			return true, recoverHandlerCall(func() error { return handler.OnShow(message) })
		}
	case interface{ OnShow(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnShow(item)
			return nil
		})
	case interface{ OnShow(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnShow(item) })
	case interface{ OnShow() }:
		return true, recoverHandlerCall(func() error {
			handler.OnShow()
			return nil
		})
	case interface{ OnShow() error }:
		return true, recoverHandlerCall(func() error { return handler.OnShow() })
	}
	return false, nil
}

func invokerOnSignalResume(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSignalResume(*DriverSignalResume) }:
		if message, ok := item.(*DriverSignalResume); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSignalResume(message)
				return nil
			})
		}
	case interface {
		OnSignalResume(*DriverSignalResume) error
	}:
		if message, ok := item.(*DriverSignalResume); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSignalResume(message) })
		}
	case interface{ OnSignalResume(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSignalResume(item)
			return nil
		})
	case interface{ OnSignalResume(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSignalResume(item) })
	case interface{ OnSignalResume() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSignalResume()
			return nil
		})
	case interface{ OnSignalResume() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSignalResume() })
	}
	return false, nil
}

func invokerOnSuggestionReady(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSuggestionReady(*SuggestionReady) }:
		if message, ok := item.(*SuggestionReady); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSuggestionReady(message)
				return nil
			})
		}
	case interface{ OnSuggestionReady(*SuggestionReady) error }:
		if message, ok := item.(*SuggestionReady); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSuggestionReady(message) })
		}
	case interface{ OnSuggestionReady(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSuggestionReady(item)
			return nil
		})
	case interface{ OnSuggestionReady(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSuggestionReady(item) })
	case interface{ OnSuggestionReady() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSuggestionReady()
			return nil
		})
	case interface{ OnSuggestionReady() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSuggestionReady() })
	}
	return false, nil
}

func invokerOnSwitchChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnSwitchChanged(*SwitchChanged) }:
		if message, ok := item.(*SwitchChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnSwitchChanged(message)
				return nil
			})
		}
	case interface{ OnSwitchChanged(*SwitchChanged) error }:
		if message, ok := item.(*SwitchChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnSwitchChanged(message) })
		}
	case interface{ OnSwitchChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnSwitchChanged(item)
			return nil
		})
	case interface{ OnSwitchChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnSwitchChanged(item) })
	case interface{ OnSwitchChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnSwitchChanged()
			return nil
		})
	case interface{ OnSwitchChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnSwitchChanged() })
	}
	return false, nil
}

func invokerOnTabClicked(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabClicked(*TabClicked) }:
		if message, ok := item.(*TabClicked); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabClicked(message)
				return nil
			})
		}
	case interface{ OnTabClicked(*TabClicked) error }:
		if message, ok := item.(*TabClicked); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabClicked(message) })
		}
	case interface{ OnTabClicked(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabClicked(item)
			return nil
		})
	case interface{ OnTabClicked(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabClicked(item) })
	case interface{ OnTabClicked() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabClicked()
			return nil
		})
	case interface{ OnTabClicked() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabClicked() })
	}
	return false, nil
}

func invokerOnTabDisabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabDisabled(*TabDisabled) }:
		if message, ok := item.(*TabDisabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabDisabled(message)
				return nil
			})
		}
	case interface{ OnTabDisabled(*TabDisabled) error }:
		if message, ok := item.(*TabDisabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabDisabled(message) })
		}
	case interface{ OnTabDisabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabDisabled(item)
			return nil
		})
	case interface{ OnTabDisabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabDisabled(item) })
	case interface{ OnTabDisabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabDisabled()
			return nil
		})
	case interface{ OnTabDisabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabDisabled() })
	}
	return false, nil
}

func invokerOnTabEnabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabEnabled(*TabEnabled) }:
		if message, ok := item.(*TabEnabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabEnabled(message)
				return nil
			})
		}
	case interface{ OnTabEnabled(*TabEnabled) error }:
		if message, ok := item.(*TabEnabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabEnabled(message) })
		}
	case interface{ OnTabEnabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabEnabled(item)
			return nil
		})
	case interface{ OnTabEnabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabEnabled(item) })
	case interface{ OnTabEnabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabEnabled()
			return nil
		})
	case interface{ OnTabEnabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabEnabled() })
	}
	return false, nil
}

func invokerOnTabMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabMessage(*TabMessage) }:
		if message, ok := item.(*TabMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabMessage(message)
				return nil
			})
		}
	case interface{ OnTabMessage(*TabMessage) error }:
		if message, ok := item.(*TabMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabMessage(message) })
		}
	case interface{ OnTabMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabMessage(item)
			return nil
		})
	case interface{ OnTabMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabMessage(item) })
	case interface{ OnTabMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabMessage()
			return nil
		})
	case interface{ OnTabMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabMessage() })
	}
	return false, nil
}

func invokerOnTabPaneDisabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabPaneDisabled(*TabPaneDisabled) }:
		if message, ok := item.(*TabPaneDisabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabPaneDisabled(message)
				return nil
			})
		}
	case interface{ OnTabPaneDisabled(*TabPaneDisabled) error }:
		if message, ok := item.(*TabPaneDisabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabPaneDisabled(message) })
		}
	case interface{ OnTabPaneDisabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneDisabled(item)
			return nil
		})
	case interface{ OnTabPaneDisabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneDisabled(item) })
	case interface{ OnTabPaneDisabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneDisabled()
			return nil
		})
	case interface{ OnTabPaneDisabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneDisabled() })
	}
	return false, nil
}

func invokerOnTabPaneEnabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabPaneEnabled(*TabPaneEnabled) }:
		if message, ok := item.(*TabPaneEnabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabPaneEnabled(message)
				return nil
			})
		}
	case interface{ OnTabPaneEnabled(*TabPaneEnabled) error }:
		if message, ok := item.(*TabPaneEnabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabPaneEnabled(message) })
		}
	case interface{ OnTabPaneEnabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneEnabled(item)
			return nil
		})
	case interface{ OnTabPaneEnabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneEnabled(item) })
	case interface{ OnTabPaneEnabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneEnabled()
			return nil
		})
	case interface{ OnTabPaneEnabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneEnabled() })
	}
	return false, nil
}

func invokerOnTabPaneFocused(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabPaneFocused(*TabPaneFocused) }:
		if message, ok := item.(*TabPaneFocused); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabPaneFocused(message)
				return nil
			})
		}
	case interface{ OnTabPaneFocused(*TabPaneFocused) error }:
		if message, ok := item.(*TabPaneFocused); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabPaneFocused(message) })
		}
	case interface{ OnTabPaneFocused(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneFocused(item)
			return nil
		})
	case interface{ OnTabPaneFocused(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneFocused(item) })
	case interface{ OnTabPaneFocused() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneFocused()
			return nil
		})
	case interface{ OnTabPaneFocused() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneFocused() })
	}
	return false, nil
}

func invokerOnTabPaneMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabPaneMessage(*TabPaneMessage) }:
		if message, ok := item.(*TabPaneMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabPaneMessage(message)
				return nil
			})
		}
	case interface{ OnTabPaneMessage(*TabPaneMessage) error }:
		if message, ok := item.(*TabPaneMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabPaneMessage(message) })
		}
	case interface{ OnTabPaneMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneMessage(item)
			return nil
		})
	case interface{ OnTabPaneMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneMessage(item) })
	case interface{ OnTabPaneMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabPaneMessage()
			return nil
		})
	case interface{ OnTabPaneMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabPaneMessage() })
	}
	return false, nil
}

func invokerOnTabRelabelled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabRelabelled(*TabRelabelled) }:
		if message, ok := item.(*TabRelabelled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabRelabelled(message)
				return nil
			})
		}
	case interface{ OnTabRelabelled(*TabRelabelled) error }:
		if message, ok := item.(*TabRelabelled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabRelabelled(message) })
		}
	case interface{ OnTabRelabelled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabRelabelled(item)
			return nil
		})
	case interface{ OnTabRelabelled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabRelabelled(item) })
	case interface{ OnTabRelabelled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabRelabelled()
			return nil
		})
	case interface{ OnTabRelabelled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabRelabelled() })
	}
	return false, nil
}

func invokerOnTabbedContentCleared(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabbedContentCleared(*TabbedContentCleared) }:
		if message, ok := item.(*TabbedContentCleared); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabbedContentCleared(message)
				return nil
			})
		}
	case interface {
		OnTabbedContentCleared(*TabbedContentCleared) error
	}:
		if message, ok := item.(*TabbedContentCleared); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabbedContentCleared(message) })
		}
	case interface{ OnTabbedContentCleared(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabbedContentCleared(item)
			return nil
		})
	case interface{ OnTabbedContentCleared(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabbedContentCleared(item) })
	case interface{ OnTabbedContentCleared() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabbedContentCleared()
			return nil
		})
	case interface{ OnTabbedContentCleared() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabbedContentCleared() })
	}
	return false, nil
}

func invokerOnTabbedContentTabActivated(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnTabbedContentTabActivated(*TabbedContentTabActivated)
	}:
		if message, ok := item.(*TabbedContentTabActivated); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabbedContentTabActivated(message)
				return nil
			})
		}
	case interface {
		OnTabbedContentTabActivated(*TabbedContentTabActivated) error
	}:
		if message, ok := item.(*TabbedContentTabActivated); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabbedContentTabActivated(message) })
		}
	case interface{ OnTabbedContentTabActivated(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabbedContentTabActivated(item)
			return nil
		})
	case interface{ OnTabbedContentTabActivated(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabbedContentTabActivated(item) })
	case interface{ OnTabbedContentTabActivated() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabbedContentTabActivated()
			return nil
		})
	case interface{ OnTabbedContentTabActivated() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabbedContentTabActivated() })
	}
	return false, nil
}

func invokerOnTabsCleared(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsCleared(*TabsCleared) }:
		if message, ok := item.(*TabsCleared); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsCleared(message)
				return nil
			})
		}
	case interface{ OnTabsCleared(*TabsCleared) error }:
		if message, ok := item.(*TabsCleared); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsCleared(message) })
		}
	case interface{ OnTabsCleared(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsCleared(item)
			return nil
		})
	case interface{ OnTabsCleared(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsCleared(item) })
	case interface{ OnTabsCleared() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsCleared()
			return nil
		})
	case interface{ OnTabsCleared() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsCleared() })
	}
	return false, nil
}

func invokerOnTabsTabActivated(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabActivated(*TabsTabActivated) }:
		if message, ok := item.(*TabsTabActivated); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabActivated(message)
				return nil
			})
		}
	case interface{ OnTabsTabActivated(*TabsTabActivated) error }:
		if message, ok := item.(*TabsTabActivated); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabActivated(message) })
		}
	case interface{ OnTabsTabActivated(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabActivated(item)
			return nil
		})
	case interface{ OnTabsTabActivated(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabActivated(item) })
	case interface{ OnTabsTabActivated() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabActivated()
			return nil
		})
	case interface{ OnTabsTabActivated() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabActivated() })
	}
	return false, nil
}

func invokerOnTabsTabDisabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabDisabled(*TabsTabDisabled) }:
		if message, ok := item.(*TabsTabDisabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabDisabled(message)
				return nil
			})
		}
	case interface{ OnTabsTabDisabled(*TabsTabDisabled) error }:
		if message, ok := item.(*TabsTabDisabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabDisabled(message) })
		}
	case interface{ OnTabsTabDisabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabDisabled(item)
			return nil
		})
	case interface{ OnTabsTabDisabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabDisabled(item) })
	case interface{ OnTabsTabDisabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabDisabled()
			return nil
		})
	case interface{ OnTabsTabDisabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabDisabled() })
	}
	return false, nil
}

func invokerOnTabsTabEnabled(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabEnabled(*TabsTabEnabled) }:
		if message, ok := item.(*TabsTabEnabled); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabEnabled(message)
				return nil
			})
		}
	case interface{ OnTabsTabEnabled(*TabsTabEnabled) error }:
		if message, ok := item.(*TabsTabEnabled); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabEnabled(message) })
		}
	case interface{ OnTabsTabEnabled(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabEnabled(item)
			return nil
		})
	case interface{ OnTabsTabEnabled(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabEnabled(item) })
	case interface{ OnTabsTabEnabled() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabEnabled()
			return nil
		})
	case interface{ OnTabsTabEnabled() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabEnabled() })
	}
	return false, nil
}

func invokerOnTabsTabHidden(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabHidden(*TabsTabHidden) }:
		if message, ok := item.(*TabsTabHidden); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabHidden(message)
				return nil
			})
		}
	case interface{ OnTabsTabHidden(*TabsTabHidden) error }:
		if message, ok := item.(*TabsTabHidden); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabHidden(message) })
		}
	case interface{ OnTabsTabHidden(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabHidden(item)
			return nil
		})
	case interface{ OnTabsTabHidden(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabHidden(item) })
	case interface{ OnTabsTabHidden() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabHidden()
			return nil
		})
	case interface{ OnTabsTabHidden() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabHidden() })
	}
	return false, nil
}

func invokerOnTabsTabMessage(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabMessage(*TabsTabMessage) }:
		if message, ok := item.(*TabsTabMessage); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabMessage(message)
				return nil
			})
		}
	case interface{ OnTabsTabMessage(*TabsTabMessage) error }:
		if message, ok := item.(*TabsTabMessage); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabMessage(message) })
		}
	case interface{ OnTabsTabMessage(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabMessage(item)
			return nil
		})
	case interface{ OnTabsTabMessage(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabMessage(item) })
	case interface{ OnTabsTabMessage() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabMessage()
			return nil
		})
	case interface{ OnTabsTabMessage() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabMessage() })
	}
	return false, nil
}

func invokerOnTabsTabShown(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTabsTabShown(*TabsTabShown) }:
		if message, ok := item.(*TabsTabShown); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTabsTabShown(message)
				return nil
			})
		}
	case interface{ OnTabsTabShown(*TabsTabShown) error }:
		if message, ok := item.(*TabsTabShown); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTabsTabShown(message) })
		}
	case interface{ OnTabsTabShown(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabShown(item)
			return nil
		})
	case interface{ OnTabsTabShown(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabShown(item) })
	case interface{ OnTabsTabShown() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTabsTabShown()
			return nil
		})
	case interface{ OnTabsTabShown() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTabsTabShown() })
	}
	return false, nil
}

func invokerOnTerminalSupportsSynchronizedOutput(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnTerminalSupportsSynchronizedOutput(*TerminalSupportsSynchronizedOutput)
	}:
		if message, ok := item.(*TerminalSupportsSynchronizedOutput); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTerminalSupportsSynchronizedOutput(message)
				return nil
			})
		}
	case interface {
		OnTerminalSupportsSynchronizedOutput(*TerminalSupportsSynchronizedOutput) error
	}:
		if message, ok := item.(*TerminalSupportsSynchronizedOutput); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTerminalSupportsSynchronizedOutput(message) })
		}
	case interface{ OnTerminalSupportsSynchronizedOutput(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTerminalSupportsSynchronizedOutput(item)
			return nil
		})
	case interface{ OnTerminalSupportsSynchronizedOutput(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTerminalSupportsSynchronizedOutput(item) })
	case interface{ OnTerminalSupportsSynchronizedOutput() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTerminalSupportsSynchronizedOutput()
			return nil
		})
	case interface{ OnTerminalSupportsSynchronizedOutput() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTerminalSupportsSynchronizedOutput() })
	}
	return false, nil
}

func invokerOnTextAreaChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTextAreaChanged(*TextAreaChanged) }:
		if message, ok := item.(*TextAreaChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTextAreaChanged(message)
				return nil
			})
		}
	case interface{ OnTextAreaChanged(*TextAreaChanged) error }:
		if message, ok := item.(*TextAreaChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTextAreaChanged(message) })
		}
	case interface{ OnTextAreaChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextAreaChanged(item)
			return nil
		})
	case interface{ OnTextAreaChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextAreaChanged(item) })
	case interface{ OnTextAreaChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextAreaChanged()
			return nil
		})
	case interface{ OnTextAreaChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextAreaChanged() })
	}
	return false, nil
}

func invokerOnTextAreaSelectionChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface {
		OnTextAreaSelectionChanged(*TextAreaSelectionChanged)
	}:
		if message, ok := item.(*TextAreaSelectionChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTextAreaSelectionChanged(message)
				return nil
			})
		}
	case interface {
		OnTextAreaSelectionChanged(*TextAreaSelectionChanged) error
	}:
		if message, ok := item.(*TextAreaSelectionChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTextAreaSelectionChanged(message) })
		}
	case interface{ OnTextAreaSelectionChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextAreaSelectionChanged(item)
			return nil
		})
	case interface{ OnTextAreaSelectionChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextAreaSelectionChanged(item) })
	case interface{ OnTextAreaSelectionChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextAreaSelectionChanged()
			return nil
		})
	case interface{ OnTextAreaSelectionChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextAreaSelectionChanged() })
	}
	return false, nil
}

func invokerOnTextSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTextSelected(*TextSelected) }:
		if message, ok := item.(*TextSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTextSelected(message)
				return nil
			})
		}
	case interface{ OnTextSelected(*TextSelected) error }:
		if message, ok := item.(*TextSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTextSelected(message) })
		}
	case interface{ OnTextSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextSelected(item)
			return nil
		})
	case interface{ OnTextSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextSelected(item) })
	case interface{ OnTextSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTextSelected()
			return nil
		})
	case interface{ OnTextSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTextSelected() })
	}
	return false, nil
}

func invokerOnTimer(node any, item MessageItem) (bool, error) {
	message, ok := item.(*timerEventMessage)
	if !ok || message == nil {
		return false, nil
	}
	payload := message.Payload
	switch handler := node.(type) {
	case interface{ OnTimer(*TimerEvent) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTimer(payload)
			return nil
		})
	case interface{ OnTimer(*TimerEvent) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTimer(payload) })
	case interface{ OnTimer(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTimer(item)
			return nil
		})
	case interface{ OnTimer(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTimer(item) })
	case interface{ OnTimer() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTimer()
			return nil
		})
	case interface{ OnTimer() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTimer() })
	}
	return false, nil
}

func invokerOnToggleButtonChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnToggleButtonChanged(*ToggleButtonChanged) }:
		if message, ok := item.(*ToggleButtonChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnToggleButtonChanged(message)
				return nil
			})
		}
	case interface {
		OnToggleButtonChanged(*ToggleButtonChanged) error
	}:
		if message, ok := item.(*ToggleButtonChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnToggleButtonChanged(message) })
		}
	case interface{ OnToggleButtonChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnToggleButtonChanged(item)
			return nil
		})
	case interface{ OnToggleButtonChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnToggleButtonChanged(item) })
	case interface{ OnToggleButtonChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnToggleButtonChanged()
			return nil
		})
	case interface{ OnToggleButtonChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnToggleButtonChanged() })
	}
	return false, nil
}

func invokerOnTreeNodeCollapsed(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTreeNodeCollapsed(*TreeNodeCollapsed) }:
		if message, ok := item.(*TreeNodeCollapsed); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTreeNodeCollapsed(message)
				return nil
			})
		}
	case interface {
		OnTreeNodeCollapsed(*TreeNodeCollapsed) error
	}:
		if message, ok := item.(*TreeNodeCollapsed); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTreeNodeCollapsed(message) })
		}
	case interface{ OnTreeNodeCollapsed(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeCollapsed(item)
			return nil
		})
	case interface{ OnTreeNodeCollapsed(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeCollapsed(item) })
	case interface{ OnTreeNodeCollapsed() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeCollapsed()
			return nil
		})
	case interface{ OnTreeNodeCollapsed() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeCollapsed() })
	}
	return false, nil
}

func invokerOnTreeNodeExpanded(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTreeNodeExpanded(*TreeNodeExpanded) }:
		if message, ok := item.(*TreeNodeExpanded); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTreeNodeExpanded(message)
				return nil
			})
		}
	case interface{ OnTreeNodeExpanded(*TreeNodeExpanded) error }:
		if message, ok := item.(*TreeNodeExpanded); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTreeNodeExpanded(message) })
		}
	case interface{ OnTreeNodeExpanded(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeExpanded(item)
			return nil
		})
	case interface{ OnTreeNodeExpanded(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeExpanded(item) })
	case interface{ OnTreeNodeExpanded() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeExpanded()
			return nil
		})
	case interface{ OnTreeNodeExpanded() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeExpanded() })
	}
	return false, nil
}

func invokerOnTreeNodeHighlighted(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTreeNodeHighlighted(*TreeNodeHighlighted) }:
		if message, ok := item.(*TreeNodeHighlighted); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTreeNodeHighlighted(message)
				return nil
			})
		}
	case interface {
		OnTreeNodeHighlighted(*TreeNodeHighlighted) error
	}:
		if message, ok := item.(*TreeNodeHighlighted); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTreeNodeHighlighted(message) })
		}
	case interface{ OnTreeNodeHighlighted(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeHighlighted(item)
			return nil
		})
	case interface{ OnTreeNodeHighlighted(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeHighlighted(item) })
	case interface{ OnTreeNodeHighlighted() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeHighlighted()
			return nil
		})
	case interface{ OnTreeNodeHighlighted() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeHighlighted() })
	}
	return false, nil
}

func invokerOnTreeNodeSelected(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnTreeNodeSelected(*TreeNodeSelected) }:
		if message, ok := item.(*TreeNodeSelected); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnTreeNodeSelected(message)
				return nil
			})
		}
	case interface{ OnTreeNodeSelected(*TreeNodeSelected) error }:
		if message, ok := item.(*TreeNodeSelected); ok {
			return true, recoverHandlerCall(func() error { return handler.OnTreeNodeSelected(message) })
		}
	case interface{ OnTreeNodeSelected(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeSelected(item)
			return nil
		})
	case interface{ OnTreeNodeSelected(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeSelected(item) })
	case interface{ OnTreeNodeSelected() }:
		return true, recoverHandlerCall(func() error {
			handler.OnTreeNodeSelected()
			return nil
		})
	case interface{ OnTreeNodeSelected() error }:
		return true, recoverHandlerCall(func() error { return handler.OnTreeNodeSelected() })
	}
	return false, nil
}

func invokerOnUnderlineClicked(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnUnderlineClicked(*UnderlineClicked) }:
		if message, ok := item.(*UnderlineClicked); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnUnderlineClicked(message)
				return nil
			})
		}
	case interface{ OnUnderlineClicked(*UnderlineClicked) error }:
		if message, ok := item.(*UnderlineClicked); ok {
			return true, recoverHandlerCall(func() error { return handler.OnUnderlineClicked(message) })
		}
	case interface{ OnUnderlineClicked(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnUnderlineClicked(item)
			return nil
		})
	case interface{ OnUnderlineClicked(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnUnderlineClicked(item) })
	case interface{ OnUnderlineClicked() }:
		return true, recoverHandlerCall(func() error {
			handler.OnUnderlineClicked()
			return nil
		})
	case interface{ OnUnderlineClicked() error }:
		return true, recoverHandlerCall(func() error { return handler.OnUnderlineClicked() })
	}
	return false, nil
}

func invokerOnUnmount(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnUnmount(*Unmount) }:
		if message, ok := item.(*Unmount); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnUnmount(message)
				return nil
			})
		}
	case interface{ OnUnmount(*Unmount) error }:
		if message, ok := item.(*Unmount); ok {
			return true, recoverHandlerCall(func() error { return handler.OnUnmount(message) })
		}
	case interface{ OnUnmount(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnUnmount(item)
			return nil
		})
	case interface{ OnUnmount(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnUnmount(item) })
	case interface{ OnUnmount() }:
		return true, recoverHandlerCall(func() error {
			handler.OnUnmount()
			return nil
		})
	case interface{ OnUnmount() error }:
		return true, recoverHandlerCall(func() error { return handler.OnUnmount() })
	}
	return false, nil
}

func invokerOnUpdate(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnUpdate(*Update) }:
		if message, ok := item.(*Update); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnUpdate(message)
				return nil
			})
		}
	case interface{ OnUpdate(*Update) error }:
		if message, ok := item.(*Update); ok {
			return true, recoverHandlerCall(func() error { return handler.OnUpdate(message) })
		}
	case interface{ OnUpdate(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnUpdate(item)
			return nil
		})
	case interface{ OnUpdate(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnUpdate(item) })
	case interface{ OnUpdate() }:
		return true, recoverHandlerCall(func() error {
			handler.OnUpdate()
			return nil
		})
	case interface{ OnUpdate() error }:
		return true, recoverHandlerCall(func() error { return handler.OnUpdate() })
	}
	return false, nil
}

func invokerOnUpdateScroll(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnUpdateScroll(*UpdateScroll) }:
		if message, ok := item.(*UpdateScroll); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnUpdateScroll(message)
				return nil
			})
		}
	case interface{ OnUpdateScroll(*UpdateScroll) error }:
		if message, ok := item.(*UpdateScroll); ok {
			return true, recoverHandlerCall(func() error { return handler.OnUpdateScroll(message) })
		}
	case interface{ OnUpdateScroll(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnUpdateScroll(item)
			return nil
		})
	case interface{ OnUpdateScroll(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnUpdateScroll(item) })
	case interface{ OnUpdateScroll() }:
		return true, recoverHandlerCall(func() error {
			handler.OnUpdateScroll()
			return nil
		})
	case interface{ OnUpdateScroll() error }:
		return true, recoverHandlerCall(func() error { return handler.OnUpdateScroll() })
	}
	return false, nil
}

func invokerOnWorkerStateChanged(node any, item MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnWorkerStateChanged(*WorkerStateChanged) }:
		if message, ok := item.(*WorkerStateChanged); ok {
			return true, recoverHandlerCall(func() error {
				handler.OnWorkerStateChanged(message)
				return nil
			})
		}
	case interface {
		OnWorkerStateChanged(*WorkerStateChanged) error
	}:
		if message, ok := item.(*WorkerStateChanged); ok {
			return true, recoverHandlerCall(func() error { return handler.OnWorkerStateChanged(message) })
		}
	case interface{ OnWorkerStateChanged(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnWorkerStateChanged(item)
			return nil
		})
	case interface{ OnWorkerStateChanged(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnWorkerStateChanged(item) })
	case interface{ OnWorkerStateChanged() }:
		return true, recoverHandlerCall(func() error {
			handler.OnWorkerStateChanged()
			return nil
		})
	case interface{ OnWorkerStateChanged() error }:
		return true, recoverHandlerCall(func() error { return handler.OnWorkerStateChanged() })
	}
	return false, nil
}
