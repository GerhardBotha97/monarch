package api

import (
	"testing"
	"time"
)

func TestCursorRoundTrip(t *testing.T) {
	created := time.Date(2026, 12, 12, 8, 0, 0, 123456789, time.UTC)
	id := "3f2504e0-4f89-11d3-9a0c-0305e82c3301"

	cursor := encodeCursor(created, id)
	decodedTime, decodedID, err := decodeCursor(cursor)
	if err != nil {
		t.Fatalf("decode cursor: %v", err)
	}
	if !decodedTime.Equal(created) {
		t.Fatalf("expected %s, got %s", created, decodedTime)
	}
	if decodedID != id {
		t.Fatalf("expected %s, got %s", id, decodedID)
	}
}

func TestCursorRejectsMalformedInput(t *testing.T) {
	for _, cursor := range []string{"not-base64!", "bm90LWEtY3Vyc29y"} {
		if _, _, err := decodeCursor(cursor); err == nil {
			t.Fatalf("expected %q to be rejected", cursor)
		}
	}
}
