package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTryAcquireJobSlotFullAndRelease(t *testing.T) {
	acquired := 0
	for tryAcquireJobSlot() {
		acquired++
		if acquired > maxConcurrentJobs {
			t.Fatalf("acquired more than %d slots", maxConcurrentJobs)
		}
	}
	if acquired != maxConcurrentJobs {
		t.Fatalf("acquired %d slots, want %d", acquired, maxConcurrentJobs)
	}
	releaseJobSlot()
	if !tryAcquireJobSlot() {
		t.Fatal("slot not reusable after release")
	}
	for i := 0; i < acquired; i++ {
		releaseJobSlot()
	}
}

func TestContactSheetHandlerReturns429WhenSlotsFull(t *testing.T) {
	for i := 0; i < maxConcurrentJobs; i++ {
		if !tryAcquireJobSlot() {
			t.Fatal("could not fill job slots")
		}
	}
	defer func() {
		for i := 0; i < maxConcurrentJobs; i++ {
			releaseJobSlot()
		}
	}()

	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet",
		strings.NewReader("path=/media/movie.mkv"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ContactSheetHandler(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body=%s", rec.Code, rec.Body.String())
	}
}
