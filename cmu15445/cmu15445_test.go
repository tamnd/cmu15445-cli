package cmu15445_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tamnd/cmu15445-cli/cmu15445"
)

// minScheduleHTML is a minimal excerpt with two real lectures and one holiday.
const minScheduleHTML = `<!DOCTYPE html>
<html>
<body>
<table>
<tr>
  <th>Date</th><th>Topic</th><th class="d-none d-lg-table-cell">Slides</th>
  <th class="d-none d-lg-table-cell">Notes</th><th class="d-none d-lg-table-cell">Video</th>
</tr>
<tr class="" id="aug-26-2024">
  <td class="calendar-date" title="Mon Aug 26 2024">Aug 26</td>
  <td class="calendar-activity"><span class="lecture-title"><span class="d-none d-lg-inline">Lecture </span>#01: Relational Model &amp; Algebra</span></td>
  <td class="d-none d-lg-table-cell calendar-slides"><a href="https://example.com/slides/01.pdf" title="SLIDES (Lecture #01)"></a></td>
  <td class="d-none d-lg-table-cell calendar-notes"><a href="https://example.com/notes/01.pdf" title="NOTES (Lecture #01)"></a></td>
  <td class="d-none d-lg-table-cell calendar-video"><a href="https://www.youtube.com/watch?v=TEST1" title="VIDEO (Lecture #01)"></a></td>
</tr>
<tr class="bg-info" id="sep-02-2024">
  <td class="calendar-date" title="Mon Sep 02 2024">Sep 02</td>
  <td class="calendar-activity"><em><span class="lecture-title">Labor Day &mdash; No Class</span></em></td>
  <td class="d-none d-lg-table-cell calendar-slides"></td>
  <td class="d-none d-lg-table-cell calendar-notes"></td>
  <td class="d-none d-lg-table-cell calendar-video"></td>
</tr>
<tr class="" id="sep-04-2024">
  <td class="calendar-date" title="Wed Sep 04 2024">Sep 04</td>
  <td class="calendar-activity"><span class="lecture-title"><span class="d-none d-lg-inline">Lecture </span>#03: Database Storage I</span></td>
  <td class="d-none d-lg-table-cell calendar-slides"><a href="https://example.com/slides/03.pdf" title="SLIDES (Lecture #03)"></a></td>
  <td class="d-none d-lg-table-cell calendar-notes"></td>
  <td class="d-none d-lg-table-cell calendar-video"><a href="https://www.youtube.com/watch?v=TEST3" title="VIDEO (Lecture #03)"></a></td>
</tr>
</table>
</body>
</html>`

func newTestServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request missing User-Agent")
		}
		_, _ = w.Write([]byte(body))
	}))
}

func newTestClient(baseURL string) *cmu15445.Client {
	cfg := cmu15445.DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.Rate = 0
	cfg.Retries = 0
	cfg.Timeout = 5 * time.Second
	return cmu15445.NewClient(cfg)
}

func TestLectures(t *testing.T) {
	srv := newTestServer(t, minScheduleHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	lectures, err := c.Lectures(context.Background(), "fall2024", 0)
	if err != nil {
		t.Fatalf("Lectures: %v", err)
	}

	// Should have 2 real lectures (holiday filtered out)
	if len(lectures) != 2 {
		t.Fatalf("got %d lectures, want 2", len(lectures))
	}

	l0 := lectures[0]
	if !strings.Contains(l0.Topic, "Relational Model") {
		t.Errorf("lecture 0 topic = %q, want Relational Model", l0.Topic)
	}
	if l0.Date != "Mon Aug 26 2024" {
		t.Errorf("lecture 0 date = %q, want Mon Aug 26 2024", l0.Date)
	}
	if l0.Slides == "" {
		t.Error("lecture 0 slides URL is empty")
	}
	if l0.Notes == "" {
		t.Error("lecture 0 notes URL is empty")
	}
	if l0.Video == "" {
		t.Error("lecture 0 video URL is empty")
	}
	if l0.Semester != "fall2024" {
		t.Errorf("lecture 0 semester = %q, want fall2024", l0.Semester)
	}

	l1 := lectures[1]
	if !strings.Contains(l1.Topic, "Database Storage") {
		t.Errorf("lecture 1 topic = %q, want Database Storage", l1.Topic)
	}
	// Notes absent for lecture #03 in fixture
	if l1.Notes != "" {
		t.Errorf("lecture 1 notes = %q, want empty", l1.Notes)
	}
}

func TestLecturesLimit(t *testing.T) {
	srv := newTestServer(t, minScheduleHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	lectures, err := c.Lectures(context.Background(), "fall2024", 1)
	if err != nil {
		t.Fatalf("Lectures: %v", err)
	}
	if len(lectures) != 1 {
		t.Fatalf("got %d lectures with limit 1, want 1", len(lectures))
	}
}

func TestSearch(t *testing.T) {
	srv := newTestServer(t, minScheduleHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "storage", "fall2024", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if !strings.Contains(results[0].Topic, "Storage") {
		t.Errorf("result topic = %q, want Storage", results[0].Topic)
	}
}

func TestSearchNoMatch(t *testing.T) {
	srv := newTestServer(t, minScheduleHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "zzznomatch", "fall2024", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("got %d results for no-match query, want 0", len(results))
	}
}

func TestRetryOn503(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(minScheduleHTML))
	}))
	defer srv.Close()

	cfg := cmu15445.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	cfg.Timeout = 10 * time.Second
	c := cmu15445.NewClient(cfg)

	_, err := c.Lectures(context.Background(), "fall2024", 0)
	if err != nil {
		t.Fatalf("expected retry to succeed: %v", err)
	}
	if hits < 3 {
		t.Errorf("expected at least 3 hits, got %d", hits)
	}
}

func TestDefaultSemester(t *testing.T) {
	srv := newTestServer(t, minScheduleHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	// empty semester should default to fall2024
	lectures, err := c.Lectures(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("Lectures with empty semester: %v", err)
	}
	if len(lectures) == 0 {
		t.Error("expected lectures with default semester")
	}
	if lectures[0].Semester != cmu15445.DefaultSemester {
		t.Errorf("semester = %q, want %q", lectures[0].Semester, cmu15445.DefaultSemester)
	}
}
