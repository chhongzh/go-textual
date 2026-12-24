package textual

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestNewNotificationDefaults(t *testing.T) {
	before := GetTime()
	notification := NewNotification("hello")
	after := GetTime()

	if notification.Message != "hello" {
		t.Errorf("Message = %q, want hello", notification.Message)
	}
	if notification.Title != "" {
		t.Errorf("Title = %q, want empty", notification.Title)
	}
	if notification.Severity != SeverityInformation {
		t.Errorf("Severity = %q, want information", notification.Severity)
	}
	if notification.Timeout != DefaultNotificationTimeout {
		t.Errorf("Timeout = %v, want %v", notification.Timeout, DefaultNotificationTimeout)
	}
	if notification.Markup {
		t.Error("Markup = true, want false")
	}
	if notification.RaisedAt < before || notification.RaisedAt > after {
		t.Errorf("RaisedAt = %v, want within [%v, %v]", notification.RaisedAt, before, after)
	}
	if notification.Identity == "" {
		t.Error("Identity is empty")
	}
	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidV4.MatchString(notification.Identity) {
		t.Errorf("Identity = %q, want a UUID v4 string", notification.Identity)
	}
	if other := NewNotification("hello"); other.Identity == notification.Identity {
		t.Errorf("two notifications share identity %q", notification.Identity)
	}
	if ValidSeverityLevels[0] != SeverityInformation || ValidSeverityLevels[1] != SeverityWarning || ValidSeverityLevels[2] != SeverityError || len(ValidSeverityLevels) != 3 {
		t.Errorf("ValidSeverityLevels = %v", ValidSeverityLevels)
	}
}

func TestNewNotificationOptions(t *testing.T) {
	raisedAt := GetTime() - 10
	notification := NewNotification("message", nil,
		WithNotificationTitle("Title"),
		WithNotificationSeverity(SeverityWarning),
		WithNotificationTimeout(12),
		WithNotificationMarkup(true),
		WithNotificationRaisedAt(raisedAt),
		WithNotificationIdentity("fixed-id"),
	)
	if notification.Title != "Title" || notification.Severity != SeverityWarning || notification.Timeout != 12 ||
		!notification.Markup || notification.RaisedAt != raisedAt || notification.Identity != "fixed-id" {
		t.Errorf("options not applied: %#v", notification)
	}
	if got := notification.TimeLeft(); got < 1.5 || got > 2.5 {
		t.Errorf("TimeLeft() = %v, want about 2", got)
	}
	if notification.HasExpired() {
		t.Error("HasExpired() = true, want false")
	}
	if got := notification.String(); got != "message" {
		t.Errorf("String() = %q", got)
	}

	// An explicitly empty severity falls back to information (NewNotification
	// never leaves severity unset).
	empty := NewNotification("m", WithNotificationSeverity(""))
	if empty.Severity != SeverityInformation {
		t.Errorf("empty severity = %q, want information", empty.Severity)
	}
}

func TestNotificationTimeLeftAndExpiry(t *testing.T) {
	now := GetTime()
	tests := []struct {
		name    string
		timeout float64
		age     float64
		wantMin float64
		wantMax float64
		expired bool
	}{
		{"fresh", 5, 0, 4.5, 5.1, false},
		{"halfway", 10, 5, 4.5, 5.1, false},
		{"expired", 0.01, 0.05, -0.05, 0.0, true},
		{"zero timeout", 0, 0, -0.001, 0, true},
		{"negative timeout", -1, 0, -1.1, -0.9, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			notification := Notification{
				Message:  test.name,
				Timeout:  test.timeout,
				RaisedAt: now - test.age,
			}
			left := notification.TimeLeft()
			if left < test.wantMin || left > test.wantMax {
				t.Errorf("TimeLeft() = %v, want in [%v, %v]", left, test.wantMin, test.wantMax)
			}
			if got := notification.HasExpired(); got != test.expired {
				t.Errorf("HasExpired() = %t, want %t", got, test.expired)
			}
		})
	}
}

func TestNotificationToastIDAndRepr(t *testing.T) {
	notification := Notification{
		Message:  "line1\nline2",
		Title:    "A title",
		Severity: SeverityError,
		Timeout:  1,
		RaisedAt: GetTime() - 5,
		Identity: "abc",
	}
	if got := notification.ToastID(); got != "--textual-toast-abc" {
		t.Errorf("ToastID() = %q", got)
	}
	if got := (Notification{Message: "x"}).ToastID(); got != "--textual-toast-none" {
		t.Errorf("ToastID() without identity = %q", got)
	}
	repr := notification.Repr()
	for _, want := range []string{
		"Notification(",
		"message='line1\\nline2'",
		"title='A title'",
		"severity='error'",
		"identity='abc'",
		"time_left=",
		"has_expired=true",
	} {
		if !strings.Contains(repr, want) {
			t.Errorf("Repr() = %q, missing %q", repr, want)
		}
	}
	noTitle := Notification{Message: "m", Severity: SeverityInformation, Identity: "i"}.Repr()
	if strings.Contains(noTitle, "title=") {
		t.Errorf("Repr() without title = %q, should omit title", noTitle)
	}
}

func TestNotifyMessage(t *testing.T) {
	notification := NewNotification("hello", WithNotificationIdentity("id"))
	message := NewNotify(notification)
	if message.Notification != notification {
		t.Errorf("Notification = %#v, want %#v", message.Notification, notification)
	}
	if message.HandlerName() != "on_notify" {
		t.Errorf("HandlerName() = %q, want on_notify", message.HandlerName())
	}
	if message.Bubble() {
		t.Error("Bubble() = true, want false")
	}
	if got := message.Repr(); got != "Notify("+notification.Repr()+")" {
		t.Errorf("Repr() = %q", got)
	}
	var nilMessage *Notify
	if got := nilMessage.Repr(); got != "Notify(None)" {
		t.Errorf("nil Repr() = %q", got)
	}
}

func TestNotificationsCollection(t *testing.T) {
	now := GetTime()
	first := Notification{Message: "first", Timeout: 100, RaisedAt: now, Identity: "1"}
	second := Notification{Message: "second", Timeout: 100, RaisedAt: now, Identity: "2"}
	expired := Notification{Message: "expired", Timeout: -1, RaisedAt: now, Identity: "3"}
	replacement := Notification{Message: "first updated", Timeout: 50, RaisedAt: now, Identity: "1"}

	collection := NewNotifications()
	if collection.Len() != 0 {
		t.Errorf("initial Len() = %d, want 0", collection.Len())
	}
	if got := collection.All(); len(got) != 0 {
		t.Errorf("initial All() = %v", got)
	}
	if collection.Contains(first) {
		t.Error("empty collection contains first")
	}

	// Add preserves insertion order and returns the collection.
	if got := collection.Add(first); got != collection {
		t.Error("Add did not return the collection")
	}
	collection.Add(second)
	if collection.Len() != 2 {
		t.Errorf("Len() = %d, want 2", collection.Len())
	}
	all := collection.All()
	if len(all) != 2 || all[0].Identity != "1" || all[1].Identity != "2" {
		t.Errorf("All() = %v, want [1 2]", all)
	}
	if !collection.Contains(first) || !collection.Contains(second) {
		t.Error("Contains() should find added notifications")
	}
	if collection.Contains(replacement) != true {
		t.Error("Contains() should match by identity")
	}
	if collection.Contains(expired) {
		t.Error("Contains() should not find absent notification")
	}

	// Adding the same identity replaces the entry without reordering.
	collection.Add(replacement)
	all = collection.All()
	if len(all) != 2 || all[0].Message != "first updated" || all[1].Identity != "2" {
		t.Errorf("All() after replace = %v", all)
	}

	// Seq iterates in insertion order and honors early stop.
	var seqIDs []string
	for notification := range collection.Seq() {
		seqIDs = append(seqIDs, notification.Identity)
	}
	if strings.Join(seqIDs, ",") != "1,2" {
		t.Errorf("Seq() = %v, want [1 2]", seqIDs)
	}
	stopped := 0
	collection.Seq()(func(Notification) bool {
		stopped++
		return false
	})
	if stopped != 1 {
		t.Errorf("Seq() early stop yielded %d items, want 1", stopped)
	}

	// Expired entries are reaped on inspection.
	collection.Add(expired)
	if collection.Len() != 2 {
		t.Fatalf("Len() with expired = %d, want 2 (expired entries are reaped on read)", collection.Len())
	}
	collection = collection.Reap()
	if collection.Len() != 2 {
		t.Errorf("Len() after Reap = %d, want 2", collection.Len())
	}
	if collection.Contains(expired) {
		t.Error("expired notification survived Reap")
	}
	all = collection.All()
	if len(all) != 2 || all[0].Identity != "1" || all[1].Identity != "2" {
		t.Errorf("All() after Reap = %v, want [1 2]", all)
	}

	// Remove removes by identity and reports whether it was present.
	if !collection.Remove(replacement) {
		t.Error("Remove(existing) = false")
	}
	if collection.Remove(replacement) {
		t.Error("Remove(already removed) = true")
	}
	if collection.Remove(expired) {
		t.Error("Remove(expired/absent) = true")
	}
	all = collection.All()
	if len(all) != 1 || all[0].Identity != "2" {
		t.Errorf("All() after Remove = %v, want [2]", all)
	}

	// Clear empties the collection and returns it.
	if got := collection.Clear(); got != collection {
		t.Error("Clear did not return the collection")
	}
	if collection.Len() != 0 {
		t.Errorf("Len() after Clear = %d, want 0", collection.Len())
	}
	if collection.Contains(second) {
		t.Error("Contains() after Clear = true")
	}
}

func TestNotificationsExpiryOnRead(t *testing.T) {
	collection := NewNotifications()
	short := Notification{Message: "short", Timeout: 0.05, RaisedAt: GetTime(), Identity: "short"}
	long := Notification{Message: "long", Timeout: 100, RaisedAt: GetTime(), Identity: "long"}
	collection.Add(short)
	collection.Add(long)
	if collection.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", collection.Len())
	}
	deadline := GetTime() + 0.5
	for collection.Len() != 1 && GetTime() < deadline {
		// Wait briefly until the short notification expires on the package
		// clock.
		time.Sleep(5 * time.Millisecond)
	}
	if collection.Len() != 1 {
		t.Fatalf("Len() after expiry = %d, want 1", collection.Len())
	}
	if got := collection.All(); len(got) != 1 || got[0].Identity != "long" {
		t.Errorf("All() after expiry = %v, want [long]", got)
	}
}

func TestNotificationsNilReceivers(t *testing.T) {
	var collection *Notifications
	if got := collection.Reap(); got != nil {
		t.Errorf("nil Reap() = %v", got)
	}
	if got := collection.Add(Notification{Message: "x"}); got != nil {
		t.Errorf("nil Add() = %v", got)
	}
	if got := collection.Clear(); got != nil {
		t.Errorf("nil Clear() = %v", got)
	}
	if got := collection.Len(); got != 0 {
		t.Errorf("nil Len() = %d", got)
	}
	if got := collection.All(); got != nil {
		t.Errorf("nil All() = %v", got)
	}
	if collection.Contains(Notification{}) {
		t.Error("nil Contains() = true")
	}
	if collection.Remove(Notification{}) {
		t.Error("nil Remove() = true")
	}
	count := 0
	for range collection.Seq() {
		count++
	}
	if count != 0 {
		t.Errorf("nil Seq() yielded %d items", count)
	}
}

func TestPostNotifyNilApp(t *testing.T) {
	var app *App
	if app.PostNotify(NewNotification("x")) {
		t.Error("nil App.PostNotify() = true")
	}
}
