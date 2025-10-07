package testutil

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// AssertEqual fails the test if got != want using reflect.DeepEqual.
func AssertEqual(t *testing.T, got, want interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		msg := formatMessage("Values not equal", msgAndArgs...)
		t.Fatalf("%s\n  got:  %#v\n  want: %#v", msg, got, want)
	}
}

// AssertNotEqual fails the test if got == want.
func AssertNotEqual(t *testing.T, got, unwanted interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if reflect.DeepEqual(got, unwanted) {
		msg := formatMessage("Values should not be equal", msgAndArgs...)
		t.Fatalf("%s\n  got (unexpected): %#v", msg, got)
	}
}

// AssertNil fails the test if value is not nil.
func AssertNil(t *testing.T, value interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if !isNil(value) {
		msg := formatMessage("Expected nil", msgAndArgs...)
		t.Fatalf("%s\n  got: %#v", msg, value)
	}
}

// AssertNotNil fails the test if value is nil.
func AssertNotNil(t *testing.T, value interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if isNil(value) {
		msg := formatMessage("Expected non-nil value", msgAndArgs...)
		t.Fatalf("%s\n  got: nil", msg)
	}
}

// AssertNoError fails the test if err is not nil.
func AssertNoError(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	if err != nil {
		msg := formatMessage("Expected no error", msgAndArgs...)
		t.Fatalf("%s\n  error: %v", msg, err)
	}
}

// AssertError fails the test if err is nil.
func AssertError(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	if err == nil {
		msg := formatMessage("Expected an error", msgAndArgs...)
		t.Fatalf("%s\n  got: nil", msg)
	}
}

// AssertErrorContains fails if err is nil or doesn't contain the substring.
func AssertErrorContains(t *testing.T, err error, substring string, msgAndArgs ...interface{}) {
	t.Helper()
	if err == nil {
		msg := formatMessage("Expected error containing substring", msgAndArgs...)
		t.Fatalf("%s\n  wanted substring: %q\n  got: nil", msg, substring)
	}
	if !strings.Contains(err.Error(), substring) {
		msg := formatMessage("Error doesn't contain expected substring", msgAndArgs...)
		t.Fatalf("%s\n  wanted substring: %q\n  got error: %v", msg, substring, err)
	}
}

// AssertTrue fails the test if condition is false.
func AssertTrue(t *testing.T, condition bool, msgAndArgs ...interface{}) {
	t.Helper()
	if !condition {
		msg := formatMessage("Expected condition to be true", msgAndArgs...)
		t.Fatalf("%s", msg)
	}
}

// AssertFalse fails the test if condition is true.
func AssertFalse(t *testing.T, condition bool, msgAndArgs ...interface{}) {
	t.Helper()
	if condition {
		msg := formatMessage("Expected condition to be false", msgAndArgs...)
		t.Fatalf("%s", msg)
	}
}

// AssertLen fails if the length of value doesn't match expected.
func AssertLen(t *testing.T, value interface{}, expectedLen int, msgAndArgs ...interface{}) {
	t.Helper()
	v := reflect.ValueOf(value)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array && v.Kind() != reflect.Map && v.Kind() != reflect.String && v.Kind() != reflect.Chan {
		msg := formatMessage("Value doesn't have a length", msgAndArgs...)
		t.Fatalf("%s\n  type: %T", msg, value)
	}

	actualLen := v.Len()
	if actualLen != expectedLen {
		msg := formatMessage("Unexpected length", msgAndArgs...)
		t.Fatalf("%s\n  got:  %d\n  want: %d", msg, actualLen, expectedLen)
	}
}

// AssertContains fails if haystack doesn't contain needle.
func AssertContains(t *testing.T, haystack, needle string, msgAndArgs ...interface{}) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		msg := formatMessage("String doesn't contain substring", msgAndArgs...)
		t.Fatalf("%s\n  haystack: %q\n  needle:   %q", msg, haystack, needle)
	}
}

// AssertNotContains fails if haystack contains needle.
func AssertNotContains(t *testing.T, haystack, needle string, msgAndArgs ...interface{}) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		msg := formatMessage("String should not contain substring", msgAndArgs...)
		t.Fatalf("%s\n  haystack: %q\n  found:    %q", msg, haystack, needle)
	}
}

// AssertPanics fails if fn doesn't panic.
func AssertPanics(t *testing.T, fn func(), msgAndArgs ...interface{}) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			msg := formatMessage("Expected function to panic", msgAndArgs...)
			t.Fatalf("%s", msg)
		}
	}()
	fn()
}

// AssertNoPanic fails if fn panics.
func AssertNoPanic(t *testing.T, fn func(), msgAndArgs ...interface{}) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			msg := formatMessage("Expected function not to panic", msgAndArgs...)
			t.Fatalf("%s\n  panic: %v", msg, r)
		}
	}()
	fn()
}

// Helper functions

func formatMessage(defaultMsg string, msgAndArgs ...interface{}) string {
	if len(msgAndArgs) == 0 {
		return defaultMsg
	}
	if format, ok := msgAndArgs[0].(string); ok {
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}
	return fmt.Sprintf("%v", msgAndArgs[0])
}

func isNil(value interface{}) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	}
	return false
}
