package textual

// utils_test.go contains table-driven tests for the small utility modules:
// constants.go, errors.go, features.go, types.go / types_internal.go,
// cache.go, clock.go, eta.go, timer.go, slug.go, two_way_dict.go,
// immutable_sequence_view.go, node_list.go, queue.go, wait.go and time.go.

import (
	"context"
	"errors"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func utilTestIntPtr(value int) *int { return &value }

func utilTestUnsetenv(t *testing.T, name string) {
	t.Helper()
	// t.Setenv records the original state (present/absent) and restores it
	// when the test finishes; unsetting immediately then gives us an absent
	// variable inside the test.
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unsetenv %s: %v", name, err)
	}
}

const utilTestFloatTolerance = 1e-12

func utilTestFloatNear(got, want float64) bool {
	if math.IsNaN(got) || math.IsNaN(want) {
		return false
	}
	return math.Abs(got-want) <= utilTestFloatTolerance
}

func utilTestWaitTimer(t *testing.T, timer *Timer) bool {
	t.Helper()
	done := make(chan struct{})
	go func() {
		timer.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(time.Second):
		return false
	}
}

func utilTestRecvTimerEvent(t *testing.T, ch <-chan *TimerEvent, timeout time.Duration) *TimerEvent {
	t.Helper()
	select {
	case event := <-ch:
		return event
	case <-time.After(timeout):
		t.Fatalf("timed out after %v waiting for timer event", timeout)
		return nil
	}
}

func utilTestRecvSignal(t *testing.T, ch <-chan struct{}, timeout time.Duration) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(timeout):
		t.Fatalf("timed out after %v waiting for callback", timeout)
	}
}

// utilTestTimerTarget is a MessageTarget that records posted timer events.
type utilTestTimerTarget struct {
	mu     sync.Mutex
	events []*TimerEvent
	ch     chan *TimerEvent
	block  time.Duration
}

func (t *utilTestTimerTarget) PostMessage(message any) bool {
	if t.block > 0 {
		time.Sleep(t.block)
	}
	event, ok := message.(*TimerEvent)
	if !ok {
		return false
	}
	t.mu.Lock()
	t.events = append(t.events, event)
	t.mu.Unlock()
	if t.ch != nil {
		select {
		case t.ch <- event:
		default:
		}
	}
	return true
}

func (t *utilTestTimerTarget) count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.events)
}

// utilTestNode is a fake node type for NodeList tests.
type utilTestNode struct {
	id        string
	hasID     bool
	display   bool
	visible   bool
	sortOrder int
}

func utilTestNewNode(id string, sortOrder int) *utilTestNode {
	return &utilTestNode{id: id, hasID: id != "", display: true, visible: true, sortOrder: sortOrder}
}

func utilTestNodeAccessors() NodeListAccessors[*utilTestNode] {
	return NodeListAccessors[*utilTestNode]{
		ID:        func(node *utilTestNode) (string, bool) { return node.id, node.hasID },
		Display:   func(node *utilTestNode) bool { return node.display },
		Visible:   func(node *utilTestNode) bool { return node.visible },
		SortOrder: func(node *utilTestNode) int { return node.sortOrder },
	}
}

func utilTestNodePointers(nodes []*utilTestNode) []string {
	result := make([]string, len(nodes))
	for index, node := range nodes {
		result[index] = node.id
	}
	return result
}

// ---------------------------------------------------------------------------
// constants.go
// ---------------------------------------------------------------------------

func TestConstantsEnvironBool(t *testing.T) {
	const name = "UTIL_TEST_ENV_BOOL"
	cases := []struct {
		name string
		set  bool
		val  string
		want bool
	}{
		{"unset", false, "", false},
		{"one", true, "1", true},
		{"empty", true, "", false},
		{"zero", true, "0", false},
		{"true", true, "true", false},
		{"space", true, " 1", false},
		{"leadingzero", true, "01", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(name, tc.val)
			} else {
				utilTestUnsetenv(t, name)
			}
			if got := getEnvironBool(name); got != tc.want {
				t.Errorf("getEnvironBool(%q) = %v, want %v", tc.val, got, tc.want)
			}
		})
	}
}

func TestConstantsEnvironInt(t *testing.T) {
	const name = "UTIL_TEST_ENV_INT"
	cases := []struct {
		name     string
		set      bool
		val      string
		default_ int
		minimum  *int
		maximum  *int
		want     int
	}{
		{"unset", false, "", 7, nil, nil, 7},
		{"valid", true, "5", 7, nil, nil, 5},
		{"zero", true, "0", 7, nil, nil, 0},
		{"negative", true, "-3", 7, nil, nil, -3},
		{"plus sign", true, "+7", 7, nil, nil, 7},
		{"whitespace", true, " 42 ", 7, nil, nil, 42},
		{"underscores", true, "1_000", 7, nil, nil, 1000},
		{"arabic digits", true, "١٢", 7, nil, nil, 12},
		{"invalid text", true, "abc", 7, nil, nil, 7},
		{"invalid float", true, "1.5", 7, nil, nil, 7},
		{"invalid hex", true, "0x10", 7, nil, nil, 7},
		{"empty", true, "", 7, nil, nil, 7},
		{"blank", true, "   ", 7, nil, nil, 7},
		{"leading underscore", true, "_1", 7, nil, nil, 7},
		{"trailing underscore", true, "1_", 7, nil, nil, 7},
		{"double underscore", true, "1__0", 7, nil, nil, 7},
		{"minimum clamps", true, "-1", 1, utilTestIntPtr(0), nil, 0},
		{"minimum zero", true, "0", 1, utilTestIntPtr(0), nil, 0},
		{"minimum not hit", true, "1", 1, utilTestIntPtr(0), nil, 1},
		{"maximum clamps", true, "100", 5, nil, utilTestIntPtr(10), 10},
		{"maximum not hit", true, "3", 5, nil, utilTestIntPtr(10), 3},
		// Mirrors the Python implementation: when minimum is given it
		// returns before maximum is applied.
		{"minimum wins over maximum", true, "500", 5, utilTestIntPtr(0), utilTestIntPtr(10), 500},
		{"huge positive saturates", true, "999999999999999999999999999", 7, utilTestIntPtr(0), nil, math.MaxInt},
		{"huge negative with maximum is unchanged", true, "-999999999999999999999999999", 7, nil, utilTestIntPtr(0), math.MinInt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(name, tc.val)
			} else {
				utilTestUnsetenv(t, name)
			}
			got := getEnvironInt(name, tc.default_, tc.minimum, tc.maximum)
			if got != tc.want {
				t.Errorf("getEnvironInt(%q, %d, ...) = %d, want %d", tc.val, tc.default_, got, tc.want)
			}
		})
	}
}

func TestConstantsEnvironPort(t *testing.T) {
	const name = "UTIL_TEST_ENV_PORT"
	cases := []struct {
		name string
		set  bool
		val  string
		want int
	}{
		{"unset", false, "", 80},
		{"valid", true, "443", 443},
		{"zero", true, "0", 0},
		{"max", true, "65535", 65535},
		{"too large", true, "65536", 80},
		{"negative", true, "-1", 80},
		{"invalid", true, "abc", 80},
		{"empty", true, "", 80},
		{"whitespace", true, " 8080 ", 8080},
		{"huge", true, "999999999999999999999999", 80},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(name, tc.val)
			} else {
				utilTestUnsetenv(t, name)
			}
			if got := getEnvironPort(name, 80); got != tc.want {
				t.Errorf("getEnvironPort(%q) = %d, want %d", tc.val, got, tc.want)
			}
		})
	}
}

func TestConstantsAnimationLevel(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"none", true},
		{"basic", true},
		{"full", true},
		{"FULL", false},
		{"", false},
		{"all", false},
		{"minimal", false},
	} {
		if got := isValidAnimationLevel(tc.value); got != tc.valid {
			t.Errorf("isValidAnimationLevel(%q) = %v, want %v", tc.value, got, tc.valid)
		}
	}

	const name = "TEXTUAL_ANIMATIONS"
	cases := []struct {
		name string
		set  bool
		val  string
		want txcontracts.AnimationLevel
	}{
		{"unset", false, "", txcontracts.AnimationLevelFull},
		{"upper none", true, "NONE", txcontracts.AnimationLevelNone},
		{"mixed basic", true, "Basic", txcontracts.AnimationLevelBasic},
		{"full", true, "full", txcontracts.AnimationLevelFull},
		{"invalid", true, "sideways", txcontracts.AnimationLevelFull},
		{"empty", true, "", txcontracts.AnimationLevelFull},
	}
	// Save and restore since these subtests run sequentially.
	original := TextualAnimations
	defer func() { TextualAnimations = original }()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(name, tc.val)
			} else {
				utilTestUnsetenv(t, name)
			}
			if got := getTextualAnimations(); got != tc.want {
				t.Errorf("getTextualAnimations() with %q = %q, want %q", tc.val, got, tc.want)
			}
		})
	}
}

func TestConstantsValues(t *testing.T) {
	// Values were computed at package initialisation; check they agree with
	// the environment defaults when those variables are not overridden.
	if Debug != (os.Getenv("TEXTUAL_DEBUG") == "1") {
		t.Errorf("Debug = %v", Debug)
	}
	if DisableKittyKey != (os.Getenv("TEXTUAL_DISABLE_KITTY_KEY") == "1") {
		t.Errorf("DisableKittyKey = %v", DisableKittyKey)
	}
	if ShowReturn != (os.Getenv("TEXTUAL_SHOW_RETURN") == "1") {
		t.Errorf("ShowReturn = %v", ShowReturn)
	}
	if MaxFPS < 1 {
		t.Errorf("MaxFPS = %d, want >= 1", MaxFPS)
	}
	if SlowThreshold < 100 {
		t.Errorf("SlowThreshold = %d, want >= 100", SlowThreshold)
	}
	if EscapeDelay < 0.001 {
		t.Errorf("EscapeDelay = %v, want >= 0.001", EscapeDelay)
	}
	if DevtoolsPort < 0 || DevtoolsPort > 65535 {
		t.Errorf("DevtoolsPort = %d out of range", DevtoolsPort)
	}
	if DimFactor < 0 {
		t.Errorf("DimFactor = %v, want >= 0", DimFactor)
	}
	if DefaultTheme == "" {
		t.Error("DefaultTheme should not be empty")
	}
	if ColorSystem == "" {
		t.Error("ColorSystem should not be empty")
	}
	if !isValidAnimationLevel(string(TextualAnimations)) {
		t.Errorf("TextualAnimations = %q invalid", TextualAnimations)
	}
	if DevtoolsHost == "" {
		t.Error("DevtoolsHost should not be empty")
	}
	// The default values should match the constant helpers' defaults when
	// the relevant environment variables are absent.
	if os.Getenv("TEXTUAL_FPS") == "" && MaxFPS != 60 {
		t.Errorf("default MaxFPS = %d, want 60", MaxFPS)
	}
	if os.Getenv("ESCDELAY") == "" && !utilTestFloatNear(EscapeDelay, 0.1) {
		t.Errorf("default EscapeDelay = %v, want 0.1", EscapeDelay)
	}
	if os.Getenv("TEXTUAL_DIM_FACTOR") == "" && !utilTestFloatNear(DimFactor, 0.66) {
		t.Errorf("default DimFactor = %v, want 0.66", DimFactor)
	}
	if os.Getenv("TEXTUAL_THEME") == "" && DefaultTheme != "textual-dark" {
		t.Errorf("default DefaultTheme = %q", DefaultTheme)
	}
	if os.Getenv("TEXTUAL_DEVTOOLS_HOST") == "" && DevtoolsHost != "127.0.0.1" {
		t.Errorf("default DevtoolsHost = %q", DevtoolsHost)
	}
	if os.Getenv("TEXTUAL_DEVTOOLS_PORT") == "" && DevtoolsPort != 8081 {
		t.Errorf("default DevtoolsPort = %d", DevtoolsPort)
	}
}

// ---------------------------------------------------------------------------
// errors.go
// ---------------------------------------------------------------------------

func TestTextualErrors(t *testing.T) {
	if got := txtexterrors.NewTextualError("boom").Error(); got != "boom" {
		t.Errorf("TextualError.Error() = %q", got)
	}
	if got := txtexterrors.NewTextualError().Error(); got != "" {
		t.Errorf("empty TextualError.Error() = %q", got)
	}

	constructors := []struct {
		name string
		err  error
		want string
	}{
		{"TextualError", txtexterrors.NewTextualError("base"), "base"},
		{"NoWidget", txtexterrors.NewNoWidget("no widget"), "no widget"},
		{"RenderError", txtexterrors.NewRenderError("render"), "render"},
		{"DuplicateKeyHandlers", txtexterrors.NewDuplicateKeyHandlers("dup"), "dup"},
	}
	for _, tc := range constructors {
		if tc.err.Error() != tc.want {
			t.Errorf("%s Error() = %q, want %q", tc.name, tc.err.Error(), tc.want)
		}
		var base *txtexterrors.TextualError
		if !errors.As(tc.err, &base) {
			t.Errorf("%s should unwrap to *TextualError", tc.name)
		} else if base.Message != tc.want {
			t.Errorf("%s base message = %q", tc.name, base.Message)
		}
	}

	var noWidget *txtexterrors.NoWidget
	if !errors.As(txtexterrors.NewNoWidget("x"), &noWidget) || noWidget.Message != "x" {
		t.Error("errors.As should match *NoWidget")
	}
	// A NoWidget is not a RenderError or DuplicateKeyHandlers.
	var render *txtexterrors.RenderError
	if errors.As(txtexterrors.NewNoWidget("x"), &render) {
		t.Error("NoWidget should not match RenderError")
	}
	var dup *txtexterrors.DuplicateKeyHandlers
	if errors.As(txtexterrors.NewRenderError("x"), &dup) {
		t.Error("RenderError should not match DuplicateKeyHandlers")
	}
	// Zero-message constructors.
	if txtexterrors.NewNoWidget().Error() != "" || txtexterrors.NewRenderError().Error() != "" || txtexterrors.NewDuplicateKeyHandlers().Error() != "" {
		t.Error("zero-argument error constructors should have empty messages")
	}
}

// ---------------------------------------------------------------------------
// features.go
// ---------------------------------------------------------------------------

func TestFeaturesParseFeatures(t *testing.T) {
	cases := []struct {
		input string
		want  []txpycompat.FeatureFlag
	}{
		{"", nil},
		{"   ", nil},
		{",,,", nil},
		{"devtools", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools}},
		{"devtools,debug", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools, txpycompat.FeatureFlagDebug}},
		{" devtools , DEBUG ", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools, txpycompat.FeatureFlagDebug}},
		{"headless", []txpycompat.FeatureFlag{txpycompat.FeatureFlagHeadless}},
		{"devtools,unknown", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools}},
		{"unknown", nil},
		{"devtools,devtools", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools}},
		{"devtools, debug, headless", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools, txpycompat.FeatureFlagDebug, txpycompat.FeatureFlagHeadless}},
		{"DevTools", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools}},
		{"\tdebug\n", []txpycompat.FeatureFlag{txpycompat.FeatureFlagDebug}},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := txpycompat.ParseFeatures(tc.input)
			if got == nil {
				t.Fatal("ParseFeatures returned nil map")
			}
			if len(got) != len(tc.want) {
				t.Fatalf("ParseFeatures(%q) = %v, want %v", tc.input, got, tc.want)
			}
			for _, flag := range tc.want {
				if _, ok := got[flag]; !ok {
					t.Errorf("ParseFeatures(%q) missing %q", tc.input, flag)
				}
			}
		})
	}
	if len(txpycompat.Features) != 3 {
		t.Errorf("Features has %d entries, want 3", len(txpycompat.Features))
	}
	for _, flag := range []txpycompat.FeatureFlag{txpycompat.FeatureFlagDevtools, txpycompat.FeatureFlagDebug, txpycompat.FeatureFlagHeadless} {
		if _, ok := txpycompat.Features[flag]; !ok {
			t.Errorf("Features missing %q", flag)
		}
	}
}

// ---------------------------------------------------------------------------
// types.go / types_internal.go
// ---------------------------------------------------------------------------

type utilTestMessageTarget struct {
	posted []any
}

func (t *utilTestMessageTarget) PostMessage(message any) bool {
	t.posted = append(t.posted, message)
	return true
}

// utilTestCallbackAliases asserts at compile time that the callback aliases
// accept the supported function shapes.
func utilTestCallbackAliases(
	callback txcontracts.CallbackType,
	ignoreReturn txcontracts.IgnoreReturnCallbackType,
	watchBoth txcontracts.WatchCallbackBothValuesType[int],
	watchNew txcontracts.WatchCallbackNewValueType[string],
	watchNoArgs txcontracts.WatchCallbackNoArgsType,
) {
	callback()
	ignoreReturn()
	watchBoth(1, 2)
	watchNew("x")
	watchNoArgs()
}

func TestTypesInternal(t *testing.T) {
	if string(txcontracts.AnimationLevelNone) != "none" || string(txcontracts.AnimationLevelBasic) != "basic" || string(txcontracts.AnimationLevelFull) != "full" {
		t.Error("AnimationLevel constants have unexpected values")
	}
	for _, level := range []txcontracts.AnimationLevel{txcontracts.AnimationLevelNone, txcontracts.AnimationLevelBasic, txcontracts.AnimationLevelFull} {
		if !isValidAnimationLevel(string(level)) {
			t.Errorf("AnimationLevel %q should be valid", level)
		}
	}

	var unused txcontracts.UnusedParameter
	if got := any(unused); got != any(txcontracts.UnusedParameter{}) {
		t.Errorf("UnusedParameter value = %v, want zero value", got)
	}

	target := &utilTestMessageTarget{}
	var messageTarget txcontracts.MessageTarget = target
	var eventTarget txcontracts.EventTarget = target
	if !messageTarget.PostMessage("a") || !eventTarget.PostMessage("b") {
		t.Error("PostMessage returned false")
	}
	if len(target.posted) != 2 || target.posted[0] != "a" || target.posted[1] != "b" {
		t.Errorf("posted = %v", target.posted)
	}

	watchBoth := func(oldValue, newValue int) {
		if oldValue != 1 || newValue != 2 {
			t.Errorf("watch both got %d, %d", oldValue, newValue)
		}
	}
	watchNew := func(newValue string) {
		if newValue != "x" {
			t.Errorf("watch new got %q", newValue)
		}
	}
	// Passing the literals to typed parameters asserts at compile time that
	// each callback alias accepts its function shape.
	utilTestCallbackAliases(func() {}, func() {}, watchBoth, watchNew, func() {})
	watchBoth(1, 2)
	watchNew("x")
	var watchAny txcontracts.WatchCallbackType = watchBoth
	if _, ok := watchAny.(txcontracts.WatchCallbackBothValuesType[int]); !ok {
		t.Errorf("WatchCallbackType should accept callback, got %T", watchAny)
	}

	var lines txcontracts.SegmentLines
	if len(lines) != 0 {
		t.Error("zero SegmentLines should be empty")
	}
}

// ---------------------------------------------------------------------------
// cache.go
// ---------------------------------------------------------------------------

func TestLRUCacheBasics(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](3)
	if got := cache.String(); got != "<LRUCache size=0 maxsize=3 hits=0 misses=0>" {
		t.Fatalf("String() = %q", got)
	}
	if !cache.IsEmpty() || cache.Len() != 0 {
		t.Fatal("new cache should be empty")
	}

	cache.Set("foo", 1)
	cache.Set("bar", 2)
	cache.Set("baz", 3)
	for _, key := range []string{"foo", "bar", "baz"} {
		if !cache.Contains(key) {
			t.Errorf("cache should contain %q", key)
		}
	}
	cache.Set("egg", 4)
	if cache.Contains("foo") {
		t.Error("foo should have been evicted")
	}
	if !cache.Contains("egg") {
		t.Error("egg should be present")
	}

	if value, ok := cache.Get("bar"); !ok || value != 2 {
		t.Errorf("Get(bar) = %d, %v", value, ok)
	}
	if value, ok := cache.Get("baz"); !ok || value != 3 {
		t.Errorf("Get(baz) = %d, %v", value, ok)
	}
	cache.Set("eggegg", 5)
	if cache.Len() != 3 {
		t.Errorf("Len() = %d, want 3", cache.Len())
	}
	if cache.Contains("egg") {
		t.Error("egg should have been evicted")
	}
	if !cache.Contains("eggegg") {
		t.Error("eggegg should be present")
	}
	if got := slices.Sorted(slices.Values(cache.Keys())); !slices.Equal(got, []string{"bar", "baz", "eggegg"}) {
		t.Errorf("Keys() = %v", cache.Keys())
	}
}

func TestLRUCacheHitsMisses(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](4)
	if cache.Hits != 0 || cache.Misses != 0 {
		t.Fatalf("initial hits/misses = %d/%d", cache.Hits, cache.Misses)
	}
	if _, ok := cache.Get("foo"); ok || cache.Hits != 0 || cache.Misses != 1 {
		t.Errorf("missing Get: ok=%v hits=%d misses=%d", ok, cache.Hits, cache.Misses)
	}
	cache.Set("foo", 1)
	if cache.Hits != 0 || cache.Misses != 1 {
		t.Errorf("Set should not change hits/misses: %d/%d", cache.Hits, cache.Misses)
	}
	cache.Get("foo")
	cache.Get("foo")
	if cache.Hits != 2 || cache.Misses != 1 {
		t.Errorf("hits/misses = %d/%d, want 2/1", cache.Hits, cache.Misses)
	}
	if _, ok := cache.Get("bar"); ok || cache.Hits != 2 || cache.Misses != 2 {
		t.Errorf("Get(bar): hits=%d misses=%d", cache.Hits, cache.Misses)
	}
	cache.Get("foo")
	if cache.Hits != 3 || cache.Misses != 2 {
		t.Errorf("hits/misses = %d/%d, want 3/2", cache.Hits, cache.Misses)
	}
	if got := cache.String(); got != "<LRUCache size=1 maxsize=4 hits=3 misses=2>" {
		t.Errorf("String() = %q", got)
	}
	if got := cache.GetDefault("missing", 99); got != 99 {
		t.Errorf("GetDefault missing = %d", got)
	}
	if got := cache.GetDefault("foo", 99); got != 1 {
		t.Errorf("GetDefault present = %d", got)
	}
}

func TestLRUCacheGetEviction(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](3)
	cache.Set("foo", 1)
	cache.Set("bar", 2)
	cache.Set("baz", 3)
	cache.Set("egg", 4)
	if _, ok := cache.Get("foo"); ok {
		t.Error("foo should have been evicted")
	}
	if _, ok := cache.Get("bar"); !ok {
		t.Error("bar should be present")
	}
	if _, ok := cache.Get("baz"); !ok {
		t.Error("baz should be present")
	}
	cache.Set("eggegg", 5)
	if cache.Contains("egg") {
		t.Error("egg should have been evicted")
	}
	if !cache.Contains("eggegg") {
		t.Error("eggegg should be present")
	}
}

func TestLRUCacheMaxSizeAndGrow(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](3)
	if cache.MaxSize != 3 {
		t.Fatalf("MaxSize = %d, want 3", cache.MaxSize)
	}
	cache.MaxSize = 30
	if cache.MaxSize != 30 {
		t.Fatalf("MaxSize after set = %d", cache.MaxSize)
	}
	for spam := 0; spam < cache.MaxSize+10; spam++ {
		cache.Set(string(rune('a'+spam%26))+string(rune('0'+spam%10)), spam)
	}
	if cache.Len() != 30 {
		t.Errorf("Len() = %d, want 30", cache.Len())
	}

	grow := txpycompat.NewLRUCache[string, int](3)
	grow.Grow(5)
	if grow.MaxSize != 5 {
		t.Errorf("Grow(5) -> MaxSize %d", grow.MaxSize)
	}
	grow.Grow(2)
	if grow.MaxSize != 5 {
		t.Errorf("Grow(2) -> MaxSize %d, want 5", grow.MaxSize)
	}
}

func TestLRUCacheMappingAndClear(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](3)
	cache.Set("foo", 1)
	cache.Set("bar", 2)
	cache.Set("baz", 3)
	if value, ok := cache.Get("foo"); !ok || value != 1 {
		t.Errorf("Get(foo) = %d, %v", value, ok)
	}
	if value, ok := cache.Get("bar"); !ok || value != 2 {
		t.Errorf("Get(bar) = %d, %v", value, ok)
	}
	if value, ok := cache.Get("baz"); !ok || value != 3 {
		t.Errorf("Get(baz) = %d, %v", value, ok)
	}
	cache.Clear()
	if cache.Len() != 0 || !cache.IsEmpty() {
		t.Errorf("after Clear Len=%d IsEmpty=%v", cache.Len(), cache.IsEmpty())
	}
	if cache.Contains("foo") {
		t.Error("foo should not be present after Clear")
	}
	// Counters survive Clear, as in Python.
	if cache.Hits != 3 {
		t.Errorf("Hits after Clear = %d, want 3", cache.Hits)
	}
	// Cache is usable after Clear.
	cache.Set("new", 9)
	if value, ok := cache.Get("new"); !ok || value != 9 {
		t.Errorf("after Clear Set/Get = %d, %v", value, ok)
	}
}

func TestLRUCacheEvictionTables(t *testing.T) {
	keySets := []struct {
		keys []string
	}{
		{nil},
		{[]string{"foo"}},
		{[]string{"foo", "bar"}},
		{[]string{"foo", "bar", "baz"}},
		{[]string{"foo", "bar", "baz", "egg"}},
		{[]string{"foo", "bar", "baz", "egg", "bob"}},
	}
	expected := [][]string{
		{},
		{"foo"},
		{"foo", "bar"},
		{"foo", "bar", "baz"},
		{"bar", "baz", "egg"},
		{"baz", "egg", "bob"},
	}
	for index, tc := range keySets {
		cache := txpycompat.NewLRUCache[string, int](3)
		for value, key := range tc.keys {
			cache.Set(key, value)
		}
		if got := cache.Keys(); !slices.Equal(got, expected[index]) {
			t.Errorf("keys %v: Keys() = %v, want %v", tc.keys, got, expected[index])
		}
		wantLen := len(tc.keys)
		if wantLen > 3 {
			wantLen = 3
		}
		if cache.Len() != wantLen {
			t.Errorf("keys %v: Len() = %d, want %d", tc.keys, cache.Len(), wantLen)
		}
	}
}

func TestLRUCacheKeysInsertionOrder(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](3)
	cache.Set("a", 1)
	cache.Set("b", 2)
	cache.Set("c", 3)
	cache.Get("a") // moves a to MRU, but dict insertion order is unchanged
	if got := cache.Keys(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("Keys after Get = %v, want [a b c]", got)
	}
	cache.Set("d", 4) // evicts the LRU entry, b
	if got := cache.Keys(); !slices.Equal(got, []string{"a", "c", "d"}) {
		t.Errorf("Keys after evicting b = %v, want [a c d]", got)
	}
}

func TestLRUCacheSetExistingIgnored(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](2)
	cache.Set("a", 1)
	cache.Set("b", 2)
	cache.Set("a", 100) // ignored, and does not refresh recency
	if value, ok := cache.Get("a"); !ok || value != 1 {
		t.Errorf("Get(a) = %d, %v, want 1 (set of existing key is ignored)", value, ok)
	}
	// After Get(a), a is MRU and b is LRU.
	cache.Set("b", 200) // ignored; b remains LRU
	cache.Set("c", 3)   // evicts b
	if cache.Contains("b") {
		t.Error("b should be evicted")
	}
	if !cache.Contains("a") || !cache.Contains("c") {
		t.Error("a and c should remain")
	}
	if value, ok := cache.Get("a"); !ok || value != 1 {
		t.Errorf("Get(a) = %d, %v", value, ok)
	}
}

func TestLRUCacheDiscard(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, string](3)
	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	cache.Set("key3", "value3")
	if cache.Len() != 3 {
		t.Fatalf("Len = %d", cache.Len())
	}
	cache.Discard("key1")
	if cache.Len() != 2 {
		t.Errorf("Len after discard = %d, want 2", cache.Len())
	}
	if _, ok := cache.Get("key1"); ok {
		t.Error("key1 should have been discarded")
	}
	cache.Discard("key4") // missing key is a no-op
	if cache.Len() != 2 {
		t.Errorf("Len after discarding missing = %d, want 2", cache.Len())
	}

	// Regression test from upstream (issue 3537).
	regression := txpycompat.NewLRUCache[int, string](3)
	regression.Set(1, "foo")
	regression.Set(2, "bar")
	regression.Set(3, "baz")
	regression.Set(4, "egg")
	if got := regression.Keys(); !slices.Equal(got, []int{2, 3, 4}) {
		t.Errorf("keys = %v, want [2 3 4]", got)
	}
	regression.Discard(2)
	if got := regression.Keys(); !slices.Equal(got, []int{3, 4}) {
		t.Errorf("keys = %v, want [3 4]", got)
	}
	regression.Set(5, "bob")
	if got := regression.Keys(); !slices.Equal(got, []int{3, 4, 5}) {
		t.Errorf("keys = %v, want [3 4 5]", got)
	}
	regression.Discard(5)
	if got := regression.Keys(); !slices.Equal(got, []int{3, 4}) {
		t.Errorf("keys = %v, want [3 4]", got)
	}
	regression.Discard(4)
	regression.Discard(3)
	if got := regression.Keys(); len(got) != 0 {
		t.Errorf("keys = %v, want empty", got)
	}

	// Discarding resets the full flag.
	resetFull := txpycompat.NewLRUCache[int, int](2)
	resetFull.Set(1, 1)
	resetFull.Set(2, 2)
	resetFull.Set(3, 3) // evicts 1, full = true
	if got := resetFull.Keys(); !slices.Equal(got, []int{2, 3}) {
		t.Fatalf("keys = %v", got)
	}
	resetFull.Discard(2) // full = false
	resetFull.Set(4, 4)  // len is 2, not > maxsize: no eviction
	if got := resetFull.Keys(); !slices.Equal(got, []int{3, 4}) {
		t.Errorf("keys after discard+set = %v, want [3 4]", got)
	}
}

func TestLRUCacheReducedMaxSize(t *testing.T) {
	cache := txpycompat.NewLRUCache[int, int](5)
	for i := 0; i < 5; i++ {
		cache.Set(i, i)
	}
	cache.MaxSize = 2
	cache.Set(5, 5)
	if got := cache.Keys(); !slices.Equal(got, []int{1, 2, 3, 4, 5}) {
		t.Errorf("keys = %v, want [1 2 3 4 5]", got)
	}
	cache.Set(6, 6)
	if got := cache.Keys(); !slices.Equal(got, []int{2, 3, 4, 5, 6}) {
		t.Errorf("keys = %v, want [2 3 4 5 6]", got)
	}
}

func TestLRUCacheMaxSizeZero(t *testing.T) {
	cache := txpycompat.NewLRUCache[string, int](0)
	cache.Set("a", 1)
	if cache.Len() != 0 {
		t.Errorf("maxsize 0: Len = %d, want 0", cache.Len())
	}
	if cache.Contains("a") {
		t.Error("maxsize 0 should not retain a after first insert")
	}
	// The second insert leaves the new key cached (Python raises KeyError
	// trying to delete the missing stale key; the resulting state matches).
	cache.Set("b", 2)
	if cache.Len() != 1 {
		t.Errorf("maxsize 0: Len = %d, want 1", cache.Len())
	}
	if got := cache.Keys(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("maxsize 0: Keys = %v", got)
	}
}

func TestFIFOCache(t *testing.T) {
	cache := txpycompat.NewFIFOCache[string, int](4)
	if cache.Len() != 0 || !cache.IsEmpty() {
		t.Fatal("new FIFO cache should be empty")
	}
	if cache.Contains("foo") {
		t.Fatal("empty cache should not contain foo")
	}
	cache.Set("foo", 1)
	if !cache.Contains("foo") || cache.Len() != 1 || cache.IsEmpty() {
		t.Fatal("after Set foo")
	}
	cache.Set("bar", 2)
	cache.Set("baz", 3)
	cache.Set("egg", 4)
	if got := cache.Keys(); !slices.Equal(got, []string{"foo", "bar", "baz", "egg"}) {
		t.Errorf("Keys = %v", got)
	}
	cache.Set("Paul", 100)
	if got := cache.Keys(); !slices.Equal(got, []string{"bar", "baz", "egg", "Paul"}) {
		t.Errorf("Keys after eviction = %v", got)
	}
	if value, ok := cache.Get("baz"); !ok || value != 3 {
		t.Errorf("Get(baz) = %d, %v", value, ok)
	}
	if value, ok := cache.Get("bar"); !ok || value != 2 {
		t.Errorf("Get(bar) = %d, %v", value, ok)
	}
	cache.Set("Chani", 101)
	if got := cache.Keys(); !slices.Equal(got, []string{"baz", "egg", "Paul", "Chani"}) {
		t.Errorf("Keys after second eviction = %v", got)
	}
	cache.Clear()
	if cache.Len() != 0 || len(cache.Keys()) != 0 {
		t.Errorf("after Clear Len=%d Keys=%v", cache.Len(), cache.Keys())
	}
}

func TestFIFOCacheHitsMisses(t *testing.T) {
	cache := txpycompat.NewFIFOCache[string, int](4)
	if cache.Hits != 0 || cache.Misses != 0 {
		t.Fatal("initial hits/misses should be zero")
	}
	if _, ok := cache.Get("foo"); ok || cache.Hits != 0 || cache.Misses != 1 {
		t.Errorf("miss: hits=%d misses=%d", cache.Hits, cache.Misses)
	}
	cache.Set("foo", 1)
	if cache.Hits != 0 || cache.Misses != 1 {
		t.Errorf("Set changed hits/misses: %d/%d", cache.Hits, cache.Misses)
	}
	cache.Get("foo")
	cache.Get("foo")
	if cache.Hits != 2 || cache.Misses != 1 {
		t.Errorf("hits/misses = %d/%d, want 2/1", cache.Hits, cache.Misses)
	}
	if _, ok := cache.Get("bar"); ok || cache.Hits != 2 || cache.Misses != 2 {
		t.Errorf("after miss: hits=%d misses=%d", cache.Hits, cache.Misses)
	}
	if _, ok := cache.Get("foo"); !ok || cache.Hits != 3 || cache.Misses != 2 {
		t.Errorf("after hit: hits=%d misses=%d", cache.Hits, cache.Misses)
	}
	if got := cache.String(); got != "<FIFOCache maxsize=4 hits=3 misses=2>" {
		t.Errorf("String() = %q", got)
	}
	if got := cache.GetDefault("missing", 42); got != 42 {
		t.Errorf("GetDefault = %d", got)
	}
}

func TestFIFOCacheEvictionTables(t *testing.T) {
	cases := []struct {
		keys []string
		want []string
	}{
		{nil, nil},
		{[]string{"foo"}, []string{"foo"}},
		{[]string{"foo", "bar"}, []string{"foo", "bar"}},
		{[]string{"foo", "bar", "baz"}, []string{"foo", "bar", "baz"}},
		{[]string{"foo", "bar", "baz", "egg"}, []string{"bar", "baz", "egg"}},
		{[]string{"foo", "bar", "baz", "egg", "bob"}, []string{"baz", "egg", "bob"}},
	}
	for _, tc := range cases {
		cache := txpycompat.NewFIFOCache[string, int](3)
		for _, key := range tc.keys {
			cache.Set(key, len(key))
		}
		if got := cache.Keys(); !slices.Equal(got, tc.want) {
			t.Errorf("keys %v: Keys() = %v, want %v", tc.keys, got, tc.want)
		}
	}
}

func TestFIFOCacheUpdateAndEdgeCases(t *testing.T) {
	cache := txpycompat.NewFIFOCache[string, int](2)
	cache.Set("a", 1)
	cache.Set("b", 2)
	cache.Set("a", 10) // update keeps insertion position
	if got := cache.Keys(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Keys after update = %v", got)
	}
	if value, ok := cache.Get("a"); !ok || value != 10 {
		t.Errorf("Get(a) = %d, %v", value, ok)
	}
	cache.Set("c", 3) // evicts a (first added), not updated b
	if got := cache.Keys(); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("Keys after eviction = %v", got)
	}

	zero := txpycompat.NewFIFOCache[string, int](0)
	zero.Set("a", 1)
	if zero.Len() != 1 {
		t.Errorf("maxsize 0: Len = %d, want 1", zero.Len())
	}
	zero.Set("b", 2)
	if got := zero.Keys(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("maxsize 0: Keys = %v, want [b]", got)
	}
	zero.Set("b", 3)
	if value, ok := zero.Get("b"); !ok || value != 3 {
		t.Errorf("maxsize 0 update: %d, %v", value, ok)
	}
}

// ---------------------------------------------------------------------------
// clock.go / time.go
// ---------------------------------------------------------------------------

func TestClock(t *testing.T) {
	now := 100.0
	clock := NewClock(func() float64 { return now })
	if got := clock.Time(); got != 0 {
		t.Errorf("Time() = %v, want 0", got)
	}
	now = 105.5
	if got := clock.Time(); got != 5.5 {
		t.Errorf("Time() = %v, want 5.5", got)
	}
	if got := clock.String(); got != "<Clock 5.5>" {
		t.Errorf("String() = %q", got)
	}
	clock.Reset()
	if got := clock.Time(); got != 0 {
		t.Errorf("after Reset Time() = %v", got)
	}
	now = 107
	if got := clock.Time(); got != 1.5 {
		t.Errorf("Time() = %v, want 1.5", got)
	}
	if got := clock.String(); got != "<Clock 1.5>" {
		t.Errorf("String() = %q", got)
	}
}

func TestClockClone(t *testing.T) {
	now := 0.0
	clock := NewClock(func() float64 { return now })
	now = 10
	clone := clock.Clone()
	if clone.Time() != 0 {
		t.Errorf("fresh clone Time() = %v, want 0", clone.Time())
	}
	now = 15
	if clock.Time() != 15 || clone.Time() != 5 {
		t.Errorf("after advance clock=%v clone=%v, want 15/5", clock.Time(), clone.Time())
	}
	clone.Reset()
	if clone.Time() != 0 {
		t.Errorf("immediately after clone reset Time() = %v, want 0", clone.Time())
	}
	now = 20
	if clock.Time() != 20 || clone.Time() != 5 {
		t.Errorf("after clone reset clock=%v clone=%v, want 20/5", clock.Time(), clone.Time())
	}
}

func TestClockDefaultMonotonic(t *testing.T) {
	clock := NewClock()
	start := clock.Time()
	if start < 0 {
		t.Errorf("Time() = %v, want >= 0", start)
	}
	time.Sleep(5 * time.Millisecond)
	if got := clock.Time(); got <= start {
		t.Errorf("Time() did not advance: %v -> %v", start, got)
	}
}

func TestMockClock(t *testing.T) {
	clock := NewMockClock()
	if got := clock.Time(); got != 0 {
		t.Errorf("default MockClock Time() = %v, want 0", got)
	}
	clock.SetTime(5)
	if got := clock.Time(); got != 5 {
		t.Errorf("Time() = %v, want 5", got)
	}
	if got := clock.String(); got != "<MockClock 5.0>" {
		t.Errorf("String() = %q", got)
	}
	clock.Reset() // null-op
	if got := clock.Time(); got != 5 {
		t.Errorf("after Reset Time() = %v, want 5", got)
	}
	clock.SetTime(-2.5)
	if got := clock.Time(); got != -2.5 {
		t.Errorf("Time() = %v, want -2.5", got)
	}
	custom := NewMockClock(7.25)
	if got := custom.Time(); got != 7.25 {
		t.Errorf("NewMockClock(7.25).Time() = %v", got)
	}
}

func TestMockClockCloneQuirk(t *testing.T) {
	// Mirrors Python: the clone shares the original's get-time closure, so
	// set_time on either clock does not change what the clone's time
	// property reports.
	original := NewMockClock(5)
	clone := original.Clone()
	if original.Time() != 5 || clone.Time() != 5 {
		t.Fatalf("initial original=%v clone=%v", original.Time(), clone.Time())
	}
	original.SetTime(10)
	if original.Time() != 10 || clone.Time() != 10 {
		t.Errorf("after original SetTime(10): original=%v clone=%v", original.Time(), clone.Time())
	}
	clone.SetTime(20)
	if original.Time() != 10 || clone.Time() != 10 {
		t.Errorf("after clone SetTime(20): original=%v clone=%v", original.Time(), clone.Time())
	}
	if clone.current != 20 || original.current != 10 {
		t.Errorf("stored times original=%v clone=%v", original.current, clone.current)
	}
	clone.Reset()
	if clone.Time() != 10 {
		t.Errorf("after clone Reset Time() = %v", clone.Time())
	}
}

func TestTimeModule(t *testing.T) {
	if Windows != (runtime.GOOS == "windows") {
		t.Errorf("Windows = %v on %s", Windows, runtime.GOOS)
	}
	if GetTime == nil || Time == nil {
		t.Fatal("GetTime/Time must not be nil")
	}
	before := GetTime()
	Sleep(0.005)
	after := GetTime()
	if after <= before {
		t.Errorf("GetTime did not advance: %v -> %v", before, after)
	}
	if delta := after - before; delta < 0.003 || delta > 1 {
		t.Errorf("Sleep(0.005) elapsed = %v", delta)
	}
	// Non-positive sleeps return immediately.
	for _, secs := range []float64{0, -1, 0.0001} {
		start := time.Now()
		Sleep(secs)
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			t.Errorf("Sleep(%v) took %v", secs, elapsed)
		}
	}
	// SleepContext obeys cancellation.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := SleepContext(ctx, 1)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("SleepContext error = %v, want DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("SleepContext took %v, should be cancelled quickly", elapsed)
	}
	if err := SleepContext(context.Background(), 0.001); err != nil {
		t.Errorf("SleepContext background = %v", err)
	}
	if err := SleepContext(nil, 0.001); err != nil { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Errorf("SleepContext nil context = %v", err)
	}
	cancelled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if err := SleepContext(cancelled, 0.01); !errors.Is(err, context.Canceled) {
		t.Errorf("SleepContext cancelled = %v", err)
	}
	// GetTime can be replaced (mirroring Python module monkeypatching).
	original := GetTime
	func() {
		defer func() { GetTime = original }()
		GetTime = func() float64 { return 42 }
		if GetTime() != 42 {
			t.Error("GetTime replacement failed")
		}
	}()
}

// ---------------------------------------------------------------------------
// eta.go
// ---------------------------------------------------------------------------

func TestETAOptionsAndDefaults(t *testing.T) {
	eta := NewETA()
	if eta.EstimationPeriod != 60 || eta.MaxExtrapolate != 30 {
		t.Errorf("defaults = %v, %v; want 60, 30", eta.EstimationPeriod, eta.MaxExtrapolate)
	}
	if !eta.HasSamples() || eta.SampleCount() != 1 {
		t.Errorf("initial samples: has=%v count=%d", eta.HasSamples(), eta.SampleCount())
	}
	firstTime, firstProgress := eta.FirstSample()
	if firstTime != 0 || firstProgress != 0 {
		t.Errorf("first sample = (%v, %v), want (0, 0)", firstTime, firstProgress)
	}
	custom := NewETA(WithEstimationPeriod(2), WithExtrapolatePeriod(5))
	if custom.EstimationPeriod != 2 || custom.MaxExtrapolate != 5 {
		t.Errorf("custom = %v, %v; want 2, 5", custom.EstimationPeriod, custom.MaxExtrapolate)
	}
}

func TestETABasics(t *testing.T) {
	eta := NewETA()
	eta.AddSample(1.0, 1.0)
	firstTime, firstProgress := eta.FirstSample()
	if firstTime != 0 || firstProgress != 0 {
		t.Errorf("FirstSample = (%v, %v)", firstTime, firstProgress)
	}
	lastTime, lastProgress := eta.LastSample()
	if lastTime != 1.0 || lastProgress != 1.0 {
		t.Errorf("LastSample = (%v, %v)", lastTime, lastProgress)
	}
	if eta.SampleCount() != 2 {
		t.Errorf("SampleCount = %d, want 2", eta.SampleCount())
	}
	if got := eta.String(); !strings.HasPrefix(got, "<ETA speed=") || !strings.HasSuffix(got, ">") {
		t.Errorf("String() = %q", got)
	}
}

func TestETASpeed(t *testing.T) {
	eta := NewETA()
	if _, ok := eta.Speed(); ok {
		t.Fatal("one sample should not yield speed")
	}
	eta.AddSample(1.0, 0.5)
	if speed, ok := eta.Speed(); !ok || !utilTestFloatNear(speed, 0.5) {
		t.Errorf("speed = %v, %v, want 0.5", speed, ok)
	}
	eta.Reset()
	if eta.HasSamples() || eta.SampleCount() != 0 {
		t.Errorf("after Reset has=%v count=%d", eta.HasSamples(), eta.SampleCount())
	}
	if _, ok := eta.Speed(); ok {
		t.Error("speed after reset should be unavailable")
	}
	eta.AddSample(0.0, 0.0)
	if _, ok := eta.Speed(); ok {
		t.Error("single sample after reset should not yield speed")
	}
	eta.AddSample(1.0, 0.5)
	if speed, ok := eta.Speed(); !ok || !utilTestFloatNear(speed, 0.5) {
		t.Errorf("speed after reset+add = %v, %v", speed, ok)
	}
	// Backwards progress resets calculations.
	eta.AddSample(2.0, 0.0)
	if eta.SampleCount() != 1 {
		t.Errorf("after backwards sample count = %d, want 1", eta.SampleCount())
	}
	if _, ok := eta.Speed(); ok {
		t.Error("speed after backwards sample should be unavailable")
	}
	eta.AddSample(3.0, 1.0)
	if speed, ok := eta.Speed(); !ok || !utilTestFloatNear(speed, 1.0) {
		t.Errorf("speed after recovery = %v, %v", speed, ok)
	}
}

func TestETAGetProgressAt(t *testing.T) {
	eta := NewETA()
	eta.AddSample(1, 2)
	cases := []struct {
		at       float64
		wantTime float64
		wantProg float64
	}{
		{0, 0, 0},
		{0.1, 0.1, 0.2},
		{0.5, 0.5, 1.0},
		{1, 1, 2},
		{2, 1, 2},
		{-1, 0, 0},
	}
	for _, tc := range cases {
		gotTime, gotProg := eta.getProgressAt(tc.at)
		if !utilTestFloatNear(gotTime, tc.wantTime) || !utilTestFloatNear(gotProg, tc.wantProg) {
			t.Errorf("getProgressAt(%v) = (%v, %v), want (%v, %v)", tc.at, gotTime, gotProg, tc.wantTime, tc.wantProg)
		}
	}
}

func TestETAGetETA(t *testing.T) {
	eta := NewETA(WithEstimationPeriod(2), WithExtrapolatePeriod(5))
	eta.AddSample(1, 0.1)
	if speed, ok := eta.Speed(); !ok || !utilTestFloatNear(speed, 0.1) {
		t.Fatalf("speed = %v, %v, want 0.1", speed, ok)
	}
	cases := []struct {
		at   float64
		want int
	}{
		{1, 9},
		{2, 8},
		{3, 7},
		{4, 6},
		{5, 5},
		{6, 4},
		{7, 4},
		{8, 4},
	}
	for _, tc := range cases {
		got, ok := eta.GetETA(tc.at)
		if !ok || got != tc.want {
			t.Errorf("GetETA(%v) = %d, %v; want %d, true", tc.at, got, ok, tc.want)
		}
	}

	// No speed -> no estimate.
	empty := NewETA()
	if _, ok := empty.GetETA(10); ok {
		t.Error("GetETA without samples should not return an estimate")
	}
	// Complete progress -> 0.
	done := NewETA()
	done.AddSample(1, 1.0)
	if got, ok := done.GetETA(5); !ok || got != 0 {
		t.Errorf("complete GetETA = %d, %v; want 0, true", got, ok)
	}
	over := NewETA()
	over.AddSample(1, 1.2)
	if got, ok := over.GetETA(5); !ok || got != 0 {
		t.Errorf("over-complete GetETA = %d, %v; want 0, true", got, ok)
	}
	// Never extrapolates below 1 second.
	slow := NewETA(WithEstimationPeriod(2), WithExtrapolatePeriod(100))
	slow.AddSample(1, 0.01)
	if got, ok := slow.GetETA(1000); !ok || got != 1 {
		t.Errorf("slow GetETA = %d, %v; want 1, true", got, ok)
	}
	// Speed of zero means no estimate.
	zeroSpeed := NewETA(WithEstimationPeriod(1))
	zeroSpeed.AddSample(1, 0.5)
	zeroSpeed.AddSample(2, 0.5)
	if speed, ok := zeroSpeed.Speed(); !ok || speed != 0 {
		t.Fatalf("zero speed = %v, %v", speed, ok)
	}
	if _, ok := zeroSpeed.GetETA(2); ok {
		t.Error("zero speed should not yield an ETA")
	}
}

func TestETAString(t *testing.T) {
	original := GetTime
	defer func() { GetTime = original }()

	if got := NewETA().String(); got != "<ETA speed=None eta=None>" {
		t.Errorf("empty String() = %q", got)
	}
	GetTime = func() float64 { return 1.0 }
	eta := NewETA()
	eta.AddSample(1.0, 0.1)
	if got := eta.String(); got != "<ETA speed=0.1 eta=9>" {
		t.Errorf("String() = %q, want <ETA speed=0.1 eta=9>", got)
	}
}

func TestETAFirstSampleEmptyPanics(t *testing.T) {
	eta := NewETA()
	eta.Reset()
	for _, fn := range []func() (float64, float64){eta.FirstSample, eta.LastSample} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("expected panic on empty samples")
				}
			}()
			fn()
		}()
	}
}

func TestETAPrune(t *testing.T) {
	// At least 10 samples are always kept.
	keep := NewETA(WithEstimationPeriod(100))
	for i := 1; i <= 100; i++ {
		keep.AddSample(float64(i), float64(i)/1000)
	}
	if keep.SampleCount() != 101 {
		t.Errorf("SampleCount = %d, want 101 (prune keeps within period)", keep.SampleCount())
	}

	// Samples older than the estimation period are pruned when addCount hits
	// a multiple of 100.
	pruned := NewETA(WithEstimationPeriod(10))
	for i := 1; i <= 100; i++ {
		pruned.AddSample(float64(i), float64(i)/1000)
	}
	if pruned.SampleCount() != 11 {
		t.Errorf("SampleCount after prune = %d, want 11", pruned.SampleCount())
	}
	firstTime, _ := pruned.FirstSample()
	if firstTime != 90 {
		t.Errorf("first sample time after prune = %v, want 90", firstTime)
	}
}

// ---------------------------------------------------------------------------
// timer.go
// ---------------------------------------------------------------------------

func TestTimerDefaultsAndString(t *testing.T) {
	target := &utilTestTimerTarget{}
	first := NewTimer(target, 1.0)
	second := NewTimer(target, 1.0)
	// Upstream Python increments an instance attribute, so the class
	// counter stays 1 and every unnamed timer is called "Timer#1".
	if first.Name != "Timer#1" || second.Name != "Timer#1" {
		t.Errorf("default names = %q, %q; want Timer#1 both", first.Name, second.Name)
	}
	if got := first.String(); got != "Timer(1.0, name='Timer#1')" {
		t.Errorf("String() = %q", got)
	}
	custom := NewTimer(target, 0.5, WithTimerName("foo"), WithTimerRepeat(3))
	if custom.Name != "foo" {
		t.Errorf("custom name = %q", custom.Name)
	}
	if got := custom.String(); got != "Timer(0.5, name='foo', repeat=3)" {
		t.Errorf("String() = %q", got)
	}
	repeatZero := NewTimer(target, 0.5, WithTimerName(""), WithTimerRepeat(0))
	if repeatZero.Name != "" {
		t.Errorf("explicit empty name = %q", repeatZero.Name)
	}
	if got := repeatZero.String(); got != "Timer(0.5, name='', repeat=0)" {
		t.Errorf("String() = %q", got)
	}

	gotTarget, err := first.Target()
	if err != nil || gotTarget != target {
		t.Errorf("Target() = %v, %v", gotTarget, err)
	}
}

func TestTimerTargetGone(t *testing.T) {
	nilTimer := NewTimer(nil, 1.0)
	if target, err := nilTimer.Target(); target != nil || err == nil {
		t.Errorf("nil target: Target() = %v, %v", target, err)
	} else if !errors.Is(err, ErrEventTargetGone) {
		t.Errorf("Target() error = %v, want ErrEventTargetGone", err)
	}
	var typedNil *utilTestTimerTarget
	typedNilTimer := NewTimer(typedNil, 1.0)
	if _, err := typedNilTimer.Target(); err == nil {
		t.Error("typed nil target should return EventTargetGone")
	} else {
		var gone *EventTargetGone
		if !errors.As(err, &gone) {
			t.Errorf("error %T does not match *EventTargetGone", err)
		}
	}
}

func TestTimerCallbackRepeatCounts(t *testing.T) {
	for _, tc := range []struct {
		repeat int
		ticks  int
	}{
		{0, 1},
		{1, 2},
		{2, 3},
	} {
		t.Run(strings.Repeat("+", tc.repeat), func(t *testing.T) {
			var mu sync.Mutex
			count := 0
			done := make(chan struct{}, 10)
			timer := NewTimer(nil, 0.005, WithTimerCallback(func() {
				mu.Lock()
				count++
				mu.Unlock()
				done <- struct{}{}
			}), WithTimerRepeat(tc.repeat), WithTimerSkip(false))
			timer.Start()
			for i := 0; i < tc.ticks; i++ {
				utilTestRecvSignal(t, done, time.Second)
			}
			if !utilTestWaitTimer(t, timer) {
				t.Fatal("timer did not finish")
			}
			mu.Lock()
			got := count
			mu.Unlock()
			if got != tc.ticks {
				t.Errorf("repeat=%d: ticks=%d, want %d", tc.repeat, got, tc.ticks)
			}
			select {
			case <-done:
				t.Errorf("repeat=%d: unexpected extra tick", tc.repeat)
			case <-time.After(20 * time.Millisecond):
			}
		})
	}
}

func TestTimerPostsEvents(t *testing.T) {
	target := &utilTestTimerTarget{ch: make(chan *TimerEvent, 10)}
	timer := NewTimer(target, 0.005, WithTimerRepeat(1))
	timer.Start()
	first := utilTestRecvTimerEvent(t, target.ch, time.Second)
	second := utilTestRecvTimerEvent(t, target.ch, time.Second)
	if first.Count != 1 || second.Count != 2 {
		t.Errorf("event counts = %d, %d; want 1, 2", first.Count, second.Count)
	}
	if first.Timer != timer || second.Timer != timer {
		t.Error("event Timer should point at the timer")
	}
	if first.Callback != nil {
		t.Error("event callback should be nil without a callback")
	}
	if first.Time <= 0 || second.Time <= first.Time {
		t.Errorf("event times = %v, %v", first.Time, second.Time)
	}
	if got := first.String(); got != "Timer('"+timer.Name+"', count=1)" {
		t.Errorf("TimerEvent String = %q", got)
	}
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not finish")
	}
	if target.count() != 2 {
		t.Errorf("target event count = %d, want 2", target.count())
	}
}

func TestTimerPauseResumeExact(t *testing.T) {
	var ticks int32
	var mu sync.Mutex
	tick := make(chan struct{}, 10)
	timer := NewTimer(nil, 0.01, WithTimerCallback(func() {
		mu.Lock()
		ticks++
		mu.Unlock()
		select {
		case tick <- struct{}{}:
		default:
		}
	}), WithTimerPause(true))
	timer.Start()
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	if ticks != 0 {
		t.Errorf("paused timer ticked %d times", ticks)
	}
	mu.Unlock()
	timer.Resume()
	utilTestRecvSignal(t, tick, time.Second)
	timer.Pause()
	// Allow the scheduled sleep to finish and hit the paused wait.
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	atPause := ticks
	mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if ticks != atPause {
		t.Errorf("ticks changed while paused: %d -> %d", atPause, ticks)
	}
	mu.Unlock()
	timer.Resume()
	utilTestRecvSignal(t, tick, time.Second)
	timer.Stop()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not stop")
	}
}

func TestTimerStopAndStopTimers(t *testing.T) {
	var mu sync.Mutex
	count := 0
	timer := NewTimer(nil, 0.005, WithTimerCallback(func() {
		mu.Lock()
		count++
		mu.Unlock()
	}))
	timer.Start()
	time.Sleep(25 * time.Millisecond)
	timer.Stop()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("Wait after Stop timed out")
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	firstCount := count
	mu.Unlock()
	if firstCount == 0 {
		t.Fatal("timer never ticked")
	}
	time.Sleep(25 * time.Millisecond)
	mu.Lock()
	if count != firstCount {
		t.Errorf("timer ticked after Stop: %d -> %d", firstCount, count)
	}
	mu.Unlock()
	// Stopping twice is safe.
	timer.Stop()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("Wait after second Stop timed out")
	}

	// Stop before Start is a no-op.
	never := NewTimer(nil, 0.005)
	never.Stop()
	never.Wait()

	// StopTimers stops and waits for several timers.
	var waitGroup sync.WaitGroup
	timers := make([]*Timer, 3)
	for i := range timers {
		timer := NewTimer(nil, 0.005, WithTimerCallback(func() {}))
		timer.Start()
		timers[i] = timer
	}
	waitGroup.Add(len(timers))
	for _, timer := range timers {
		go func(timer *Timer) {
			defer waitGroup.Done()
			timer.Wait()
		}(timer)
	}
	StopTimers(timers)
	done := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("StopTimers did not stop timers")
	}
	for _, timer := range timers {
		if !utilTestWaitTimer(t, timer) {
			t.Error("timer still running after StopTimers")
		}
	}
}

func TestTimerResetDelaysFirstTick(t *testing.T) {
	events := make(chan *TimerEvent, 10)
	target := &utilTestTimerTarget{ch: events}
	timer := NewTimer(target, 0.05, WithTimerRepeat(0))
	timer.Reset() // before Start: upstream restarts after the first full interval
	start := time.Now()
	timer.Start()
	event := utilTestRecvTimerEvent(t, events, 2*time.Second)
	elapsed := time.Since(start)
	if event.Count != 1 {
		t.Errorf("event count = %d", event.Count)
	}
	if elapsed < 80*time.Millisecond {
		t.Errorf("first tick after Reset-before-Start took %v, want about two intervals", elapsed)
	}
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not finish")
	}
}

func TestTimerResetWhileRunning(t *testing.T) {
	var mu sync.Mutex
	tickTimes := []time.Time{}
	done := make(chan struct{}, 10)
	var timer *Timer
	timer = NewTimer(nil, 0.03, WithTimerCallback(func() {
		mu.Lock()
		tickTimes = append(tickTimes, time.Now())
		first := len(tickTimes) == 1
		mu.Unlock()
		if first {
			timer.Reset()
		}
		done <- struct{}{}
	}), WithTimerRepeat(1))
	timer.Start()
	utilTestRecvSignal(t, done, time.Second)
	utilTestRecvSignal(t, done, 2*time.Second)
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not finish")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(tickTimes) < 2 || len(tickTimes) > 3 {
		t.Fatalf("tick count = %d, want 2 or 3", len(tickTimes))
	}
	// The second tick happens after reset, so the gap is roughly two
	// intervals (sleep to next scheduled tick, then reset, then full
	// interval).
	if gap := tickTimes[1].Sub(tickTimes[0]); gap < 45*time.Millisecond {
		t.Errorf("gap after Reset = %v, want >= 45ms", gap)
	}
}

func TestTimerSkip(t *testing.T) {
	// When skip is true (default), missed ticks are skipped so the event
	// count jumps.
	skipTarget := &utilTestTimerTarget{ch: make(chan *TimerEvent, 10), block: 25 * time.Millisecond}
	skipTimer := NewTimer(skipTarget, 0.005)
	skipTimer.Start()
	first := utilTestRecvTimerEvent(t, skipTarget.ch, time.Second)
	second := utilTestRecvTimerEvent(t, skipTarget.ch, 2*time.Second)
	if first.Count != 1 {
		t.Errorf("first count = %d, want 1", first.Count)
	}
	if second.Count <= 2 {
		t.Errorf("skip=true: second count = %d, want jumped (>2)", second.Count)
	}
	skipTimer.Stop()
	if !utilTestWaitTimer(t, skipTimer) {
		t.Fatal("skip timer did not stop")
	}

	// With skip disabled, ticks are not skipped (counts remain sequential).
	noSkipTarget := &utilTestTimerTarget{ch: make(chan *TimerEvent, 10), block: 15 * time.Millisecond}
	noSkipTimer := NewTimer(noSkipTarget, 0.005, WithTimerSkip(false))
	noSkipTimer.Start()
	noFirst := utilTestRecvTimerEvent(t, noSkipTarget.ch, time.Second)
	noSecond := utilTestRecvTimerEvent(t, noSkipTarget.ch, 2*time.Second)
	if noFirst.Count != 1 || noSecond.Count != 2 {
		t.Errorf("skip=false counts = %d, %d; want 1, 2", noFirst.Count, noSecond.Count)
	}
	noSkipTimer.Stop()
	if !utilTestWaitTimer(t, noSkipTimer) {
		t.Fatal("no-skip timer did not stop")
	}
}

func TestTimerEventTargetGoneStops(t *testing.T) {
	timer := NewTimer(nil, 0.005)
	timer.Start()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer with nil target should stop on EventTargetGone")
	}
	var gone *EventTargetGone
	if err := ErrEventTargetGone; !errors.As(err, &gone) {
		t.Error("ErrEventTargetGone should match *EventTargetGone")
	}
}

func TestTimerCallbackPanicRecovery(t *testing.T) {
	errs := make(chan error, 1)
	timer := NewTimer(nil, 0.005, WithTimerCallback(func() {
		panic("boom")
	}), WithTimerRepeat(0), WithTimerErrorHandler(func(err error) {
		select {
		case errs <- err:
		default:
		}
	}))
	timer.Start()
	select {
	case err := <-errs:
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Errorf("error handler got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("error handler not called")
	}
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not finish after panic")
	}

	// A panic without an error handler is still recovered.
	noHandler := NewTimer(nil, 0.005, WithTimerCallback(func() {
		panic(errors.New("silent boom"))
	}), WithTimerRepeat(0))
	noHandler.Start()
	if !utilTestWaitTimer(t, noHandler) {
		t.Fatal("timer did not finish after panic without handler")
	}
}

func TestTimerStopBeforeStartAndErrors(t *testing.T) {
	// A timer with a positive interval that never gets a target nor callback
	// stops when it tries to tick.
	timer := NewTimer(nil, 0.005, WithTimerRepeat(0))
	timer.Start()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("timer did not finish")
	}
	// Starting an already finished timer again restarts it.
	timer.Start()
	if !utilTestWaitTimer(t, timer) {
		t.Fatal("restarted timer did not finish")
	}
}

// ---------------------------------------------------------------------------
// slug.go
// ---------------------------------------------------------------------------

func TestSlug(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"test", "test"},
		{"Test", "test"},
		{" Test ", "test"},
		{"-test-", "-test-"},
		{"!test!", "test"},
		{"test!!test", "testtest"},
		{"test! !test", "test-test"},
		{"test test", "test-test"},
		{"test  test", "test--test"},
		{"test          test", "test----------test"},
		{"--test", "--test"},
		{"test--", "test--"},
		{"--test--test--", "--test--test--"},
		{"test!\"#$%&'()*+,-./:;<=>?@[]^_`{|}~test", "test-_test"},
		{"tëst", "t%C3%ABst"},
		{"test🙂test", "testtest"},
		{"test🤷test", "testtest"},
		{"test🤷🏻‍♀️test", "testtest"},
		{"test🤖test", "testtest"},
		{"test🧠test", "testtest"},
		{"", ""},
		{"   ", ""},
		{"Hello, World!", "hello-world"},
		{"a\tb", "a-b"},
		{"a\nb", "a-b"},
		{"a\u00a0b", "a-b"},
		{"a_b", "a_b"},
		{"a~b", "ab"},
		{"a/b", "ab"},
		{"Café", "caf%C3%A9"},
		{"İ", "i%CC%87"},
		{"ΟΣ", "%CE%BF%CF%82"},
		{"ΟΣΑ", "%CE%BF%CF%83%CE%B1"},
		{"A Σ", "a-%CF%83"},
		{"A.Σ", "a%CF%82"},
		{"ꭰ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			if got := txpycompat.Slug(tc.text); got != tc.want {
				t.Errorf("Slug(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
	if txpycompat.Removable != "!\"#$%&'()*+,./:;<=>?@[\\]^`{|}~" {
		t.Errorf("Removable = %q", txpycompat.Removable)
	}
	if txpycompat.WhitespaceReplacement != "-" {
		t.Errorf("WhitespaceReplacement = %q", txpycompat.WhitespaceReplacement)
	}
}

func TestTrackedSlugs(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"test", "test"},
		{"test", "test-1"},
		{"test", "test-2"},
		{"-test-", "-test-"},
		{"-test-", "-test--1"},
		{"test!\"#$%&'()*+,-./:;<=>?@[]^_`{|}~test", "test-_test"},
		{"test!\"#$%&'()*+,-./:;<=>?@[]^_`{|}~test", "test-_test-1"},
		{"tëst", "t%C3%ABst"},
		{"tëst", "t%C3%ABst-1"},
		{"tëst", "t%C3%ABst-2"},
		{"test🙂test", "testtest"},
		{"test🤷test", "testtest-1"},
		{"test🤷🏻‍♀️test", "testtest-2"},
		{"test", "test-3"},
		{"test", "test-4"},
		{" test ", "test-5"},
	}
	tracker := txpycompat.NewTrackedSlugs()
	for _, tc := range cases {
		if got := tracker.Slug(tc.text); got != tc.want {
			t.Errorf("TrackedSlugs.Slug(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
	// Zero value is usable too.
	var zero txpycompat.TrackedSlugs
	if got := zero.Slug("a"); got != "a" {
		t.Errorf("zero TrackedSlugs first = %q", got)
	}
	if got := zero.Slug("a"); got != "a-1" {
		t.Errorf("zero TrackedSlugs second = %q", got)
	}
}

func TestSlugForTCSSID(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"", "_"},
		{" ", "-"},
		{"5", "_5"},
		{"a", "a"},
		{"hello world", "hello-world"},
		{"🙂", "_1f642"},
		{"🙂🙂", "_1f6421f642"},
		{"Foo🙂", "foo1f642"},
		{"ß", "ss"},
		{"Hello World", "hello-world"},
		{"a_b", "a5fb"},
		{".", "_2e"},
		{"9", "_9"},
		{"İ", "i307"},
		{"ΟΣ", "_3bf3c3"},
		{"ﬀ", "ff"},
		{"ς", "_3c3"},
		{"ꭰ", "_13a0"},
		{"ꮿ", "_13ef"},
		{"A.Σ", "a2e3c3"},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			if got := txpycompat.SlugForTCSSID(tc.text); got != tc.want {
				t.Errorf("SlugForTCSSID(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
	for _, r := range "abcdefghijklmnopqrstuvwxyz0123456789-" {
		if _, ok := txpycompat.ValidIDCharacters[r]; !ok {
			t.Errorf("ValidIDCharacters missing %q", r)
		}
	}
	for _, r := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ_." {
		if _, ok := txpycompat.ValidIDCharacters[r]; ok {
			t.Errorf("ValidIDCharacters should not contain %q", r)
		}
	}
}

func TestSlugCaseFoldMatchesPython(t *testing.T) {
	// Spot checks for full Unicode case folding mappings not handled by
	// simple lowercasing.
	cases := map[rune]string{
		0x00B5: "μ",
		0x00DF: "ss",
		0x1E9E: "ss",
		0x03C2: "σ",
		0x0130: "i\u0307",
		0xFB00: "ff",
		0xFB03: "ffi",
		0x1F80: "ἀι",
		0x13A0: "Ꭰ",
		0xAB70: "Ꭰ",
		0x13F8: "Ᏸ",
	}
	for r, want := range cases {
		if got := txpycompat.SlugCaseFold(string(r)); got != want {
			t.Errorf("slugCaseFold(%U) = %q, want %q", r, got, want)
		}
	}
	if got := txpycompat.SlugQuote("a b/c~_.-"); got != "a%20b/c~_.-" {
		t.Errorf("slugQuote = %q", got)
	}
}

// ---------------------------------------------------------------------------
// two_way_dict.go
// ---------------------------------------------------------------------------

func TestTwoWayDict(t *testing.T) {
	dict := txpycompat.NewTwoWayDict(map[int]int{1: 10, 2: 20, 3: 30})
	if value, ok := dict.Get(1); !ok || value != 10 {
		t.Errorf("Get(1) = %d, %v", value, ok)
	}
	if key, ok := dict.GetKey(30); !ok || key != 3 {
		t.Errorf("GetKey(30) = %d, %v", key, ok)
	}
	if _, ok := dict.Get(99); ok {
		t.Error("Get(99) should be missing")
	}
	if _, ok := dict.GetKey(99); ok {
		t.Error("GetKey(99) should be missing")
	}
	dict.Set(40, 400)
	if value, ok := dict.Get(40); !ok || value != 400 {
		t.Errorf("Get(40) = %d, %v", value, ok)
	}
	if key, ok := dict.GetKey(400); !ok || key != 40 {
		t.Errorf("GetKey(400) = %d, %v", key, ok)
	}
	if dict.Len() != 4 {
		t.Errorf("Len() = %d, want 4", dict.Len())
	}
	if !dict.Contains(1) || dict.Contains(10) {
		t.Error("Contains should test keys only")
	}
	if !dict.ContainsValue(10) || dict.ContainsValue(1) {
		t.Error("ContainsValue should test values only")
	}
	if !dict.Delete(3) {
		t.Error("Delete(3) should report true")
	}
	if _, ok := dict.Get(3); ok {
		t.Error("Get(3) should be missing after Delete")
	}
	if _, ok := dict.GetKey(30); ok {
		t.Error("GetKey(30) should be missing after Delete")
	}
	if dict.Delete(3) {
		t.Error("Delete missing key should report false")
	}
	keys := dict.Keys()
	slices.Sort(keys)
	if !slices.Equal(keys, []int{1, 2, 40}) {
		t.Errorf("Keys() = %v", keys)
	}
}

func TestTwoWayDictQuirks(t *testing.T) {
	// Duplicate values: the reverse map keeps the last assigned key.
	dict := txpycompat.NewTwoWayDict(map[int]string{})
	dict.Set(1, "a")
	dict.Set(2, "a")
	if key, ok := dict.GetKey("a"); !ok || key != 2 {
		t.Errorf("GetKey(a) = %d, %v; want 2", key, ok)
	}
	// Deleting the first key also deletes the reverse mapping.
	dict.Delete(1)
	if _, ok := dict.GetKey("a"); ok {
		t.Error("reverse mapping for a should have been removed")
	}
	if value, ok := dict.Get(2); !ok || value != "a" {
		t.Errorf("forward mapping for 2 = %q, %v", value, ok)
	}

	// Updating an existing key leaves the old reverse entry in place.
	update := txpycompat.NewTwoWayDict(map[int]string{1: "old"})
	update.Set(1, "new")
	if value, ok := update.Get(1); !ok || value != "new" {
		t.Errorf("Get(1) = %q, %v", value, ok)
	}
	if key, ok := update.GetKey("new"); !ok || key != 1 {
		t.Errorf("GetKey(new) = %d, %v", key, ok)
	}
	if key, ok := update.GetKey("old"); !ok || key != 1 {
		t.Errorf("GetKey(old) = %d, %v (upstream keeps stale reverse entry)", key, ok)
	}

	// Zero value works.
	var zero txpycompat.TwoWayDict[int, int]
	zero.Set(1, 2)
	if value, ok := zero.Get(1); !ok || value != 2 {
		t.Errorf("zero value Get = %d, %v", value, ok)
	}
	if key, ok := zero.GetKey(2); !ok || key != 1 {
		t.Errorf("zero value GetKey = %d, %v", key, ok)
	}
	if zero.Len() != 1 {
		t.Errorf("zero value Len = %d", zero.Len())
	}
}

// ---------------------------------------------------------------------------
// immutable_sequence_view.go
// ---------------------------------------------------------------------------

func TestImmutableSequenceView(t *testing.T) {
	empty := txpycompat.NewImmutableSequenceView([]int{})
	if empty.Len() != 0 || !empty.IsEmpty() || empty.LenHint() != 0 {
		t.Errorf("empty: Len=%d IsEmpty=%v LenHint=%d", empty.Len(), empty.IsEmpty(), empty.LenHint())
	}
	if got := slices.Collect(empty.All()); len(got) != 0 {
		t.Errorf("empty All = %v", got)
	}
	if got := slices.Collect(empty.Reverse()); len(got) != 0 {
		t.Errorf("empty Reverse = %v", got)
	}
	if values := empty.Values(); len(values) != 0 {
		t.Errorf("empty Values = %v", values)
	}

	single := txpycompat.NewImmutableSequenceView([]int{0})
	if single.Len() != 1 || single.IsEmpty() || single.At(0) != 0 || single.At(-1) != 0 {
		t.Errorf("single view: Len=%d At(0)=%d", single.Len(), single.At(0))
	}

	source := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	view := txpycompat.NewImmutableSequenceView(source)
	if view.At(0) != 0 || view.At(-1) != 9 {
		t.Errorf("At: %d, %d", view.At(0), view.At(-1))
	}
	if got := slices.Collect(view.All()); !slices.Equal(got, source) {
		t.Errorf("All = %v", got)
	}
	if got := slices.Collect(view.Reverse()); !slices.Equal(got, []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}) {
		t.Errorf("Reverse = %v", got)
	}
	if got := view.Values(); !slices.Equal(got, source) {
		t.Errorf("Values = %v", got)
	}
	// Values returns a copy.
	copied := view.Values()
	copied[0] = 99
	if view.At(0) != 0 {
		t.Error("Values should return a copy")
	}
	// The view wraps the original slice (not a copy).
	source[1] = 111
	if view.At(1) != 111 {
		t.Error("view should observe mutations of the wrapped slice")
	}
	source[1] = 1

	if !view.Contains(3) || view.Contains(11) {
		t.Error("Contains failed")
	}
	if view.Index(1) != 1 || view.Index(11) != -1 {
		t.Errorf("Index: %d, %d", view.Index(1), view.Index(11))
	}
	if got := view.Index(3, 2); got != 3 {
		t.Errorf("Index(3, 2) = %d", got)
	}
	if got := view.Index(3, 4); got != -1 {
		t.Errorf("Index(3, 4) = %d", got)
	}
	if got := view.Index(3, -2); got != -1 {
		t.Errorf("Index(3, -2) = %d, want -1", got)
	}
	if got := view.Index(1, 0, 1); got != -1 {
		t.Errorf("Index(1, 0, 1) = %d", got)
	}
	if got := view.Index(3, 0, -2); got != 3 {
		t.Errorf("Index(3, 0, -2) = %d", got)
	}
}

func TestImmutableSequenceViewSlices(t *testing.T) {
	view := txpycompat.NewImmutableSequenceView([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	cases := []struct {
		name  string
		start int
		stop  int
		want  []int
	}{
		{"first two", 0, 2, []int{0, 1}},
		{"stop negative", 0, -1, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}},
		{"all", 0, 10, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{"negative start", -3, 10, []int{7, 8, 9}},
		{"out of range clamp", -100, 100, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{"empty range", 5, 2, []int{}},
		{"empty bounds", 10, 10, []int{}},
		{"middle", 2, 5, []int{2, 3, 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sliced := view.Slice(tc.start, tc.stop)
			if got := slices.Collect(sliced.All()); !slices.Equal(got, tc.want) {
				t.Errorf("Slice(%d, %d) = %v, want %v", tc.start, tc.stop, got, tc.want)
			}
		})
	}
	// Slices are independent copies of the element list.
	slice := view.Slice(1, 3)
	if got := slices.Collect(slice.All()); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("slice = %v", got)
	}

	stepCases := []struct {
		name  string
		start int
		stop  int
		step  int
		want  []int
	}{
		{"even", 0, 10, 2, []int{0, 2, 4, 6, 8}},
		{"odd", 1, 10, 2, []int{1, 3, 5, 7, 9}},
		{"reverse full", 9, -11, -1, []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}},
		{"reverse partial", 5, 1, -2, []int{5, 3}},
		{"reverse empty", 1, 5, -1, []int{}},
		{"negative stop normalized", 8, -2, 2, []int{}},
		{"negative bounds", -8, -2, 2, []int{2, 4, 6}},
	}
	for _, tc := range stepCases {
		t.Run(tc.name, func(t *testing.T) {
			sliced := view.SliceStep(tc.start, tc.stop, tc.step)
			if got := slices.Collect(sliced.All()); !slices.Equal(got, tc.want) {
				t.Errorf("SliceStep(%d, %d, %d) = %v, want %v", tc.start, tc.stop, tc.step, got, tc.want)
			}
		})
	}
}

func TestImmutableSequenceViewPanics(t *testing.T) {
	view := txpycompat.NewImmutableSequenceView([]int{1, 2, 3})

	expectPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: expected panic", name)
			}
		}()
		fn()
	}
	expectPanic("At too large", func() { view.At(3) })
	expectPanic("At too small", func() { view.At(-4) })
	expectPanic("Index too many bounds", func() { view.Index(1, 0, 1, 2) })
	expectPanic("SliceStep zero", func() { view.SliceStep(0, 3, 0) })
	// Breaking out of an iterator early is safe.
	count := 0
	for range view.All() {
		count++
		break
	}
	if count != 1 {
		t.Errorf("early break count = %d", count)
	}
	count = 0
	for range view.Reverse() {
		count++
		break
	}
	if count != 1 {
		t.Errorf("early break reverse count = %d", count)
	}
}

// ---------------------------------------------------------------------------
// node_list.go
// ---------------------------------------------------------------------------

func TestNodeListBasics(t *testing.T) {
	var zero NodeList[*utilTestNode]
	if zero.Len() != 0 || !zero.IsEmpty() || zero.LenHint() != 0 {
		t.Errorf("zero list: Len=%d", zero.Len())
	}
	if got := zero.String(); got != "<NodeList []>" {
		t.Errorf("String() = %q", got)
	}
	nodes := NewNodeList(utilTestNodeAccessors())
	if nodes.Len() != 0 || !nodes.IsEmpty() || nodes.LenHint() != 0 {
		t.Fatalf("empty list len=%d", nodes.Len())
	}
	if got := nodes.String(); got != "<NodeList []>" {
		t.Errorf("String() = %q", got)
	}

	widget := utilTestNewNode("widget", 1)
	if err := nodes.Append(widget); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if nodes.Len() != 1 || nodes.IsEmpty() || nodes.LenHint() != 1 {
		t.Errorf("after Append: Len=%d", nodes.Len())
	}
	if !nodes.Contains(widget) || nodes.Contains(utilTestNewNode("other", 2)) {
		t.Error("Contains failed")
	}
	if got, ok := nodes.GetByID("widget"); !ok || got != widget {
		t.Errorf("GetByID(widget) = %v, %v", got, ok)
	}
	if _, ok := nodes.GetByID("missing"); ok {
		t.Error("GetByID(missing) should be false")
	}
	if got := nodes.String(); !strings.HasPrefix(got, "<NodeList [") || !strings.HasSuffix(got, "]>") {
		t.Errorf("String() = %q", got)
	}
	if nodes.Updates() != 1 {
		t.Errorf("Updates() = %d, want 1", nodes.Updates())
	}

	// Adding the same node repeatedly is ignored.
	for i := 0; i < 1000; i++ {
		if err := nodes.Append(widget); err != nil {
			t.Fatalf("repeat Append: %v", err)
		}
	}
	if nodes.Len() != 1 {
		t.Errorf("Len after repeats = %d, want 1", nodes.Len())
	}
	if nodes.Updates() != 1 {
		t.Errorf("Updates after repeated same Append = %d, want 1", nodes.Updates())
	}
}

func TestNodeListNoAccessorsAndZeroValue(t *testing.T) {
	nodes := NewNodeList[*utilTestNode]()
	node1 := utilTestNewNode("a", 5)
	node2 := utilTestNewNode("b", 1)
	if err := nodes.Append(node1); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := nodes.Append(node2); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if _, ok := nodes.GetByID("a"); ok {
		t.Error("without an ID accessor nodes should not be indexed by ID")
	}
	nodes.Sort(false) // default sort order is 0 for all: stable, unchanged
	if got := nodes.Values(); !slices.Equal(got, []*utilTestNode{node1, node2}) {
		t.Errorf("Values after default Sort = %v", got)
	}
	if got := nodes.Displayed(); !slices.Equal(got, []*utilTestNode{node1, node2}) {
		t.Errorf("Displayed with defaults = %v", got)
	}
	if got := nodes.DisplayedAndVisible(); !slices.Equal(got, []*utilTestNode{node1, node2}) {
		t.Errorf("DisplayedAndVisible with defaults = %v", got)
	}

	var zero NodeList[*utilTestNode]
	if err := zero.Append(node1); err != nil {
		t.Fatalf("zero Append: %v", err)
	}
	if zero.Len() != 1 || zero.Contains(node1) != true {
		t.Error("zero NodeList Append failed")
	}
	if got := zero.Displayed(); len(got) != 1 || got[0] != node1 {
		t.Errorf("zero Displayed = %v", got)
	}
	zero.Remove(node1)
	if zero.Len() != 0 {
		t.Error("zero NodeList Remove failed")
	}
}

func TestNodeListInsert(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	w1 := utilTestNewNode("w1", 1)
	w2 := utilTestNewNode("w2", 2)
	w3 := utilTestNewNode("w3", 3)
	if err := nodes.Append(w1); err != nil {
		t.Fatal(err)
	}
	if err := nodes.Append(w3); err != nil {
		t.Fatal(err)
	}
	if err := nodes.Insert(1, w2); err != nil {
		t.Fatal(err)
	}
	if got := nodes.Values(); !slices.Equal(got, []*utilTestNode{w1, w2, w3}) {
		t.Errorf("Values = %v", got)
	}
	// Re-inserting an existing node is a no-op.
	if err := nodes.Insert(0, w2); err != nil {
		t.Fatal(err)
	}
	if got := nodes.Values(); !slices.Equal(got, []*utilTestNode{w1, w2, w3}) {
		t.Errorf("Values after duplicate insert = %v", got)
	}

	// Python list.insert index normalization.
	cases := []struct {
		name  string
		index int
		want  []string
	}{
		{"negative before last", -1, []string{"w1", "w2", "w3"}},
		{"negative front", -100, []string{"w2", "w1", "w3"}},
		{"past end", 100, []string{"w1", "w3", "w2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list := NewNodeList(utilTestNodeAccessors())
			a := utilTestNewNode("w1", 1)
			b := utilTestNewNode("w3", 3)
			c := utilTestNewNode("w2", 2)
			if err := list.Append(a); err != nil {
				t.Fatal(err)
			}
			if err := list.Append(b); err != nil {
				t.Fatal(err)
			}
			if err := list.Insert(tc.index, c); err != nil {
				t.Fatal(err)
			}
			if got := utilTestNodePointers(list.Values()); !slices.Equal(got, tc.want) {
				t.Errorf("insert(%d) = %v, want %v", tc.index, got, tc.want)
			}
		})
	}
	// Explicit negative index test with a fresh list.
	list := NewNodeList(utilTestNodeAccessors())
	a := utilTestNewNode("a", 1)
	b := utilTestNewNode("b", 2)
	c := utilTestNewNode("c", 3)
	_ = list.Append(a)
	_ = list.Append(b)
	_ = list.Append(c)
	if err := list.Insert(-1, utilTestNewNode("x", 4)); err != nil {
		t.Fatal(err)
	}
	if got := utilTestNodePointers(list.Values()); !slices.Equal(got, []string{"a", "b", "x", "c"}) {
		t.Errorf("insert(-1) = %v, want [a b x c]", got)
	}
}

func TestNodeListIndexAtSlice(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	w1 := utilTestNewNode("w1", 1)
	w2 := utilTestNewNode("w2", 2)
	w3 := utilTestNewNode("w3", 3)
	_ = nodes.Append(w1)
	_ = nodes.Append(w2)
	_ = nodes.Append(w3)

	if got := nodes.Index(w1); got != 0 {
		t.Errorf("Index(w1) = %d", got)
	}
	if got := nodes.Index(w2); got != 1 {
		t.Errorf("Index(w2) = %d", got)
	}
	if got := nodes.Index(utilTestNewNode("missing", 0)); got != -1 {
		t.Errorf("Index(missing) = %d, want -1", got)
	}
	if got := nodes.Index(w2, 2); got != -1 {
		t.Errorf("Index(w2, 2) = %d, want -1", got)
	}
	if got := nodes.Index(w3, 0, -1); got != -1 {
		t.Errorf("Index(w3, 0, -1) = %d, want -1", got)
	}
	if got := nodes.At(0); got != w1 {
		t.Errorf("At(0) = %v", got)
	}
	if got := nodes.At(-1); got != w3 {
		t.Errorf("At(-1) = %v", got)
	}
	if got := nodes.Slice(0, 2); !slices.Equal(got, []*utilTestNode{w1, w2}) {
		t.Errorf("Slice(0,2) = %v", got)
	}
	if got := nodes.Slice(-2, 10); !slices.Equal(got, []*utilTestNode{w2, w3}) {
		t.Errorf("Slice(-2,10) = %v", got)
	}
	if got := nodes.Slice(2, 1); len(got) != 0 {
		t.Errorf("Slice(2,1) = %v", got)
	}
	// Reverse iterator.
	var reversed []*utilTestNode
	for node := range nodes.Reverse() {
		reversed = append(reversed, node)
	}
	if !slices.Equal(reversed, []*utilTestNode{w3, w2, w1}) {
		t.Errorf("Reverse = %v", reversed)
	}

	// Out-of-range access panics.
	for _, index := range []int{3, -4} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("At(%d) expected panic", index)
				}
			}()
			_ = nodes.At(index)
		}()
	}
}

func TestNodeListRemoveAndClear(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	widgets := make([]*utilTestNode, 1000)
	for i := range widgets {
		widgets[i] = utilTestNewNode("", i)
	}
	for _, widget := range widgets {
		if err := nodes.Append(widget); err != nil {
			t.Fatal(err)
		}
	}
	if nodes.Len() != 1000 {
		t.Fatalf("Len = %d", nodes.Len())
	}
	updatesBefore := nodes.Updates()
	nodes.Clear()
	if nodes.Len() != 0 {
		t.Errorf("Len after Clear = %d", nodes.Len())
	}
	for _, widget := range widgets {
		if nodes.Contains(widget) {
			t.Error("widget still present after Clear")
		}
	}
	if nodes.Updates() != updatesBefore+1 {
		t.Errorf("Updates after Clear = %d, want %d", nodes.Updates(), updatesBefore+1)
	}
	nodes.Clear() // clearing empty list does not update
	if nodes.Updates() != updatesBefore+1 {
		t.Errorf("Clearing empty list changed Updates to %d", nodes.Updates())
	}

	list := NewNodeList(utilTestNodeAccessors())
	a := utilTestNewNode("a", 1)
	b := utilTestNewNode("b", 2)
	c := utilTestNewNode("c", 3)
	_ = list.Append(a)
	_ = list.Append(b)
	_ = list.Append(c)
	updates := list.Updates()
	list.Remove(b)
	if list.Contains(b) || list.Len() != 2 {
		t.Error("Remove(b) failed")
	}
	if _, ok := list.GetByID("b"); ok {
		t.Error("GetByID(b) should be false after Remove")
	}
	if list.Updates() != updates+1 {
		t.Errorf("Updates after Remove = %d", list.Updates())
	}
	// Removing a missing node is a null-op.
	list.Remove(utilTestNewNode("missing", 0))
	if list.Updates() != updates+1 {
		t.Errorf("Removing missing node changed Updates to %d", list.Updates())
	}
	if got := list.Values(); !slices.Equal(got, []*utilTestNode{a, c}) {
		t.Errorf("Values = %v", got)
	}
	list.Remove(a)
	if list.Contains(a) || list.Len() != 1 {
		t.Error("Remove(a) failed")
	}
	if _, ok := list.GetByID("a"); ok {
		t.Error("GetByID(a) should be false")
	}
	list.Remove(c)
	if list.Len() != 0 {
		t.Error("Remove(c) failed")
	}
}

func TestNodeListDuplicateIDs(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	w1 := utilTestNewNode("dup", 1)
	w2 := utilTestNewNode("dup", 2)
	if err := nodes.Append(w1); err != nil {
		t.Fatalf("Append w1: %v", err)
	}
	updates := nodes.Updates()
	err := nodes.Append(w2)
	if err == nil {
		t.Fatal("Append with duplicate ID should fail")
	}
	var duplicate *DuplicateIDs
	if !errors.As(err, &duplicate) {
		t.Errorf("error %T is not *DuplicateIDs", err)
	}
	if duplicate.WidgetID != "dup" {
		t.Errorf("WidgetID = %q", duplicate.WidgetID)
	}
	if duplicate.Existing != any(w1) {
		t.Errorf("Existing = %v, want w1", duplicate.Existing)
	}
	message := err.Error()
	if !strings.HasPrefix(message, "Tried to insert a widget with ID 'dup', but a widget already exists with that ID (") ||
		!strings.HasSuffix(message, "); ensure all child widgets have a unique ID.") {
		t.Errorf("DuplicateIDs message = %q", message)
	}
	// Python leaves the node appended even though the ID check raised.
	if nodes.Len() != 2 || !nodes.Contains(w2) {
		t.Errorf("after failed Append: Len=%d contains w2=%v", nodes.Len(), nodes.Contains(w2))
	}
	if nodes.Updates() != updates {
		t.Errorf("failed Append should not call updated: Updates=%d want %d", nodes.Updates(), updates)
	}
	if got, ok := nodes.GetByID("dup"); !ok || got != w1 {
		t.Errorf("GetByID(dup) = %v, %v; want w1", got, ok)
	}

	// The DuplicateIds alias refers to the same type.
	toDuplicateIds := func(err *DuplicateIDs) *DuplicateIds { return err }
	aliasErr := toDuplicateIds(&DuplicateIDs{WidgetID: "x"})
	if aliasErr.WidgetID != "x" {
		t.Error("DuplicateIds alias failed")
	}

	// Insert with a duplicate ID also leaves the node inserted.
	list := NewNodeList(utilTestNodeAccessors())
	if err := list.Append(w1); err != nil {
		t.Fatal(err)
	}
	if err := list.Insert(0, w2); err == nil {
		t.Error("Insert with duplicate ID should fail")
	}
	if list.Len() != 2 {
		t.Errorf("after failed Insert Len = %d, want 2", list.Len())
	}
}

func TestNodeListSort(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	a := utilTestNewNode("a", 3)
	b := utilTestNewNode("b", 1)
	c := utilTestNewNode("c", 2)
	d := utilTestNewNode("d", 2) // ties with c
	for _, node := range []*utilTestNode{a, b, c, d} {
		if err := nodes.Append(node); err != nil {
			t.Fatal(err)
		}
	}
	nodes.Sort(false)
	if got := utilTestNodePointers(nodes.Values()); !slices.Equal(got, []string{"b", "c", "d", "a"}) {
		t.Errorf("Sort(false) = %v", got)
	}
	nodes.Sort(true)
	if got := utilTestNodePointers(nodes.Values()); !slices.Equal(got, []string{"a", "c", "d", "b"}) {
		t.Errorf("Sort(true) = %v, want [a c d b] (stable descending)", got)
	}

	// SortFunc with a custom comparison and reverse.
	nodes.SortFunc(func(left, right *utilTestNode) int {
		return strings.Compare(left.id, right.id)
	}, false)
	if got := utilTestNodePointers(nodes.Values()); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("SortFunc(false) = %v", got)
	}
	nodes.SortFunc(func(left, right *utilTestNode) int {
		return strings.Compare(left.id, right.id)
	}, true)
	if got := utilTestNodePointers(nodes.Values()); !slices.Equal(got, []string{"d", "c", "b", "a"}) {
		t.Errorf("SortFunc(true) = %v", got)
	}
	// nil compare falls back to Sort.
	nodes.SortFunc(nil, false)
	if got := utilTestNodePointers(nodes.Values()); !slices.Equal(got, []string{"b", "d", "c", "a"}) {
		t.Errorf("SortFunc(nil) = %v, want [b d c a] (stable from prior order)", got)
	}
}

func TestNodeListDisplayedAndVisible(t *testing.T) {
	nodes := NewNodeList(utilTestNodeAccessors())
	a := utilTestNewNode("a", 1)
	a.visible = false
	b := utilTestNewNode("b", 2)
	c := utilTestNewNode("c", 3)
	c.display = false
	for _, node := range []*utilTestNode{a, b, c} {
		if err := nodes.Append(node); err != nil {
			t.Fatal(err)
		}
	}
	if got := utilTestNodePointers(nodes.Displayed()); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Displayed = %v", got)
	}
	// Upstream quirk: DisplayedAndVisible overwrites the displayed cache.
	if got := utilTestNodePointers(nodes.DisplayedAndVisible()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("DisplayedAndVisible = %v", got)
	}
	if got := utilTestNodePointers(nodes.Displayed()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("Displayed after DisplayedAndVisible = %v, want [b] (upstream cache bug)", got)
	}
	// After an update, Displayed is recomputed.
	nodes.Updated()
	if got := utilTestNodePointers(nodes.Displayed()); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Displayed after Updated = %v", got)
	}
	if got := utilTestNodePointers(nodes.DisplayedAndVisible()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("DisplayedAndVisible again = %v", got)
	}

	// DisplayedReverse yields displayed nodes in reverse order.
	var reversed []*utilTestNode
	for node := range nodes.DisplayedReverse() {
		reversed = append(reversed, node)
	}
	if !slices.Equal(reversed, []*utilTestNode{b, a}) {
		t.Errorf("DisplayedReverse = %v", reversed)
	}
	// Cache invalidation: changing display without Updated keeps old cache.
	b.display = false
	if got := utilTestNodePointers(nodes.Displayed()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("Displayed before Updated = %v", got)
	}
	nodes.Updated()
	if got := utilTestNodePointers(nodes.Displayed()); !slices.Equal(got, []string{"a"}) {
		t.Errorf("Displayed after b hidden = %v, want [a]", got)
	}
}

func TestNodeListOnUpdatedHookAndAccessorsDefaults(t *testing.T) {
	hooks := 0
	accessors := utilTestNodeAccessors()
	accessors.OnUpdated = func() { hooks++ }
	nodes := NewNodeList(accessors)
	a := utilTestNewNode("a", 1)
	_ = nodes.Append(a)
	if hooks != 1 {
		t.Errorf("hooks after Append = %d, want 1", hooks)
	}
	nodes.Updated()
	if hooks != 2 {
		t.Errorf("hooks after Updated = %d, want 2", hooks)
	}
	nodes.Remove(a)
	if hooks != 3 {
		t.Errorf("hooks after Remove = %d, want 3", hooks)
	}
	_ = nodes.Append(a)
	nodes.Clear()
	if hooks != 5 {
		t.Errorf("hooks after Append+Clear = %d, want 5", hooks)
	}

	// Nodes whose ID accessor reports hasID false are not cached by ID.
	list := NewNodeList(utilTestNodeAccessors())
	node := &utilTestNode{id: "ignored", hasID: false, display: true, visible: true}
	if err := list.Append(node); err != nil {
		t.Fatal(err)
	}
	if _, ok := list.GetByID("ignored"); ok {
		t.Error("node with hasID=false should not be indexed")
	}
	// A node whose ID accessor reports hasID true with empty ID is cached.
	node2 := &utilTestNode{id: "", hasID: true, display: true, visible: true}
	if err := list.Append(node2); err != nil {
		t.Fatal(err)
	}
	if got, ok := list.GetByID(""); !ok || got != node2 {
		t.Errorf("GetByID(empty) = %v, %v", got, ok)
	}
}

func TestNodeListReadOnlyError(t *testing.T) {
	err := NewReadOnlyError()
	if err.Message != ChildrenReadOnlyMessage {
		t.Errorf("default ReadOnlyError message = %q", err.Message)
	}
	if err.Error() != ChildrenReadOnlyMessage {
		t.Errorf("Error() = %q", err.Error())
	}
	custom := NewReadOnlyError("custom")
	if custom.Error() != "custom" {
		t.Errorf("custom Error() = %q", custom.Error())
	}
	var asError error = &ReadOnlyError{Message: "m"}
	if asError.Error() != "m" {
		t.Errorf("ReadOnlyError as error = %q", asError.Error())
	}
}

// ---------------------------------------------------------------------------
// queue.go
// ---------------------------------------------------------------------------

func TestQueueBasic(t *testing.T) {
	queue := txpycompat.NewQueue[int]()
	if queue.QSize() != 0 || queue.Len() != 0 || !queue.Empty() {
		t.Fatal("new queue should be empty")
	}
	if _, err := queue.GetNowait(); !errors.Is(err, txpycompat.ErrQueueEmpty) {
		t.Errorf("GetNowait empty error = %v, want ErrQueueEmpty", err)
	}
	queue.PutNowait(1)
	queue.PutNowait(2)
	if queue.QSize() != 2 || queue.Len() != 2 || queue.Empty() {
		t.Errorf("after puts: size=%d empty=%v", queue.QSize(), queue.Empty())
	}
	value, err := queue.GetNowait()
	if err != nil || value != 1 {
		t.Errorf("GetNowait = %d, %v; want 1", value, err)
	}
	if queue.QSize() != 1 {
		t.Errorf("size after get = %d", queue.QSize())
	}
	queue.TaskDone()
	value, err = queue.GetNowait()
	if err != nil || value != 2 {
		t.Errorf("GetNowait = %d, %v; want 2", value, err)
	}
	if !queue.Empty() {
		t.Error("queue should be empty")
	}
	if _, err := queue.GetNowait(); !errors.Is(err, txpycompat.ErrQueueEmpty) {
		t.Errorf("GetNowait empty error = %v", err)
	}

	// Zero value is usable.
	var zero txpycompat.Queue[string]
	zero.PutNowait("a")
	if got, err := zero.GetNowait(); err != nil || got != "a" {
		t.Errorf("zero queue get = %q, %v", got, err)
	}
	// Put after draining works again.
	zero.PutNowait("b")
	if got := zero.Get(); got != "b" {
		t.Errorf("zero queue Get = %q", got)
	}
}

func TestQueueBlockingGet(t *testing.T) {
	queue := txpycompat.NewQueue[int]()
	got := make(chan int, 1)
	go func() {
		got <- queue.Get()
	}()
	select {
	case value := <-got:
		t.Fatalf("Get returned %d before any value was put", value)
	case <-time.After(20 * time.Millisecond):
	}
	queue.PutNowait(42)
	select {
	case value := <-got:
		if value != 42 {
			t.Errorf("Get = %d, want 42", value)
		}
	case <-time.After(time.Second):
		t.Fatal("Get did not wake up")
	}

	// FIFO ordering.
	fifo := txpycompat.NewQueue[int]()
	for i := 0; i < 5; i++ {
		fifo.PutNowait(i)
	}
	for i := 0; i < 5; i++ {
		if value := fifo.Get(); value != i {
			t.Errorf("FIFO Get = %d, want %d", value, i)
		}
	}
}

func TestQueueContext(t *testing.T) {
	queue := txpycompat.NewQueue[int]()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if value, err := queue.GetContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("GetContext timeout = %d, %v", value, err)
	}
	// Already canceled context fails immediately.
	cancelled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, err := queue.GetContext(cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("GetContext cancelled = %v", err)
	}
	// Context waiter wakes when a value arrives.
	result := make(chan int, 1)
	go func() {
		value, err := queue.GetContext(context.Background())
		if err == nil {
			result <- value
		}
	}()
	time.Sleep(10 * time.Millisecond)
	queue.PutNowait(7)
	select {
	case value := <-result:
		if value != 7 {
			t.Errorf("GetContext = %d", value)
		}
	case <-time.After(time.Second):
		t.Fatal("context waiter did not wake")
	}

	// Multiple consumers each receive one value.
	multi := txpycompat.NewQueue[int]()
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			value, err := multi.GetContext(context.Background())
			if err != nil {
				t.Errorf("GetContext: %v", err)
				return
			}
			results <- value
		}()
	}
	time.Sleep(10 * time.Millisecond)
	multi.PutNowait(10)
	multi.PutNowait(20)
	seen := map[int]bool{}
	for i := 0; i < 2; i++ {
		select {
		case value := <-results:
			seen[value] = true
		case <-time.After(time.Second):
			t.Fatal("consumer did not receive a value")
		}
	}
	if !seen[10] || !seen[20] {
		t.Errorf("consumers got %v", seen)
	}
}

// ---------------------------------------------------------------------------
// wait.go
// ---------------------------------------------------------------------------

func TestWaitForIdleConstants(t *testing.T) {
	if SleepGranularity != 0.02 {
		t.Errorf("SleepGranularity = %v, want 0.02", SleepGranularity)
	}
	if SleepIdle != 0.001 {
		t.Errorf("SleepIdle = %v, want 0.001", SleepIdle)
	}
}

func TestWaitForIdle(t *testing.T) {
	// Default options return after the process is detected idle.
	start := time.Now()
	if err := WaitForIdle(context.Background(), WithMaxSleep(0.2)); err != nil {
		t.Fatalf("WaitForIdle: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed < 15*time.Millisecond || elapsed > time.Second {
		t.Errorf("WaitForIdle elapsed = %v", elapsed)
	}

	// Max sleep bounds the wait.
	start = time.Now()
	if err := WaitForIdle(context.Background(), WithMinSleep(1), WithMaxSleep(0.05)); err != nil {
		t.Fatalf("WaitForIdle: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond || elapsed > time.Second {
		t.Errorf("WaitForIdle with max sleep elapsed = %v", elapsed)
	}

	// Cancelled context returns the context error promptly.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := WaitForIdle(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForIdle cancelled = %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start = time.Now()
	err := WaitForIdle(ctx, WithMinSleep(1), WithMaxSleep(2))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("WaitForIdle timeout = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("WaitForIdle timeout took %v", elapsed)
	}
}

func TestProcessTimeSeconds(t *testing.T) {
	first := processTimeSeconds()
	if first < 0 || math.IsNaN(first) || math.IsInf(first, 0) {
		t.Errorf("processTimeSeconds = %v", first)
	}
	// Burn some CPU; the process time should not go backwards.
	deadline := time.Now().Add(5 * time.Millisecond)
	for time.Now().Before(deadline) {
	}
	second := processTimeSeconds()
	if second < first {
		t.Errorf("processTimeSeconds went backwards: %v -> %v", first, second)
	}
}
