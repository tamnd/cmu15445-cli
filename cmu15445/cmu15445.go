// Package cmu15445 is the library behind the cmu command line:
// the HTTP client, request shaping, and the typed data models for
// the CMU 15-445/645 Database Systems course.
package cmu15445

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to the course website.
const DefaultUserAgent = "cmu/dev (+https://github.com/tamnd/cmu15445-cli)"

// DefaultSemester is the semester used when none is provided.
const DefaultSemester = "fall2024"

// Config holds constructor parameters.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://15445.courses.cs.cmu.edu",
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the CMU 15-445 course website over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Lecture is a single lecture row from the schedule.
type Lecture struct {
	Number   int    `json:"number"`
	Date     string `json:"date"`
	Topic    string `json:"topic"`
	Slides   string `json:"slides"`
	Notes    string `json:"notes"`
	Video    string `json:"video"`
	URL      string `json:"url"`
	Semester string `json:"semester"`
}

// Lectures fetches the schedule page for the given semester and returns
// parsed lecture rows. semester defaults to DefaultSemester when empty.
// limit <= 0 returns all.
func (c *Client) Lectures(ctx context.Context, semester string, limit int) ([]Lecture, error) {
	if semester == "" {
		semester = DefaultSemester
	}
	rawURL := c.cfg.BaseURL + "/" + semester + "/schedule.html"
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, fmt.Errorf("lectures %s: %w", semester, err)
	}
	lectures := parseSchedule(string(body), semester, c.cfg.BaseURL)
	if limit > 0 && limit < len(lectures) {
		lectures = lectures[:limit]
	}
	return lectures, nil
}

// Search filters lectures whose Topic contains query (case-insensitive).
// semester defaults to DefaultSemester when empty. limit <= 0 returns all matches.
func (c *Client) Search(ctx context.Context, query, semester string, limit int) ([]Lecture, error) {
	all, err := c.Lectures(ctx, semester, 0)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var out []Lecture
	for _, l := range all {
		if strings.Contains(strings.ToLower(l.Topic), q) ||
			strings.Contains(strings.ToLower(l.Notes), q) {
			out = append(out, l)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// ─── HTTP ────────────────────────────────────────────────────────────────────

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,*/*")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ─── HTML parsing ─────────────────────────────────────────────────────────────

// parseSchedule parses the schedule HTML and returns lectures.
// It uses only stdlib strings methods — no golang.org/x/net/html.
func parseSchedule(html, semester, baseURL string) []Lecture {
	// Split into <tr>...</tr> blocks.
	var lectures []Lecture
	lectureNum := 0

	rows := splitTR(html)
	for _, row := range rows {
		// Skip header row (has <th> not <td>)
		if strings.Contains(row, "<th") {
			continue
		}
		// Must have calendar-date td
		if !strings.Contains(row, `class="calendar-date"`) {
			continue
		}
		// Skip non-lecture rows (holiday, exam, etc.)
		if !strings.Contains(row, `class="calendar-activity"`) {
			continue
		}

		// Extract date from title attribute: title="Mon Aug 26 2024"
		date := attrVal(row, "calendar-date", "title")

		// Extract topic from lecture-title span
		topic := extractLectureTitle(row)
		if topic == "" {
			continue
		}

		// Skip rows that are not real lectures (e.g. "Labor Day", "No Class", "Exam")
		if !isLecture(topic) {
			continue
		}

		// Extract slides URL from calendar-slides td (d-none d-lg-table-cell)
		slides := extractResourceURL(row, "calendar-slides", baseURL)
		notes := extractResourceURL(row, "calendar-notes", baseURL)
		video := extractResourceURL(row, "calendar-video", "")

		// Build anchor URL from row id
		rowID := tagAttr(row, "tr", "id")
		pageURL := ""
		if rowID != "" {
			pageURL = baseURL + "/" + semester + "/schedule.html#" + rowID
		}

		lectures = append(lectures, Lecture{
			Number:   lectureNum,
			Date:     date,
			Topic:    cleanText(topic),
			Slides:   slides,
			Notes:    notes,
			Video:    video,
			URL:      pageURL,
			Semester: semester,
		})
		lectureNum++
	}
	return lectures
}

// splitTR returns the content of each <tr>...</tr> block.
func splitTR(html string) []string {
	var rows []string
	for {
		start := strings.Index(html, "<tr")
		if start == -1 {
			break
		}
		end := strings.Index(html[start:], "</tr>")
		if end == -1 {
			break
		}
		rows = append(rows, html[start:start+end+5])
		html = html[start+end+5:]
	}
	return rows
}

// tagAttr returns the value of attrName on the first tag named tagName in s.
func tagAttr(s, tagName, attrName string) string {
	open := "<" + tagName
	idx := strings.Index(s, open)
	if idx == -1 {
		return ""
	}
	// find end of opening tag
	end := strings.Index(s[idx:], ">")
	if end == -1 {
		return ""
	}
	tag := s[idx : idx+end+1]
	return extractAttr(tag, attrName)
}

// attrVal returns the title attribute of the first td with the given class.
func attrVal(row, class, attr string) string {
	marker := `class="` + class + `"`
	idx := strings.Index(row, marker)
	if idx == -1 {
		return ""
	}
	// find the enclosing <td ...>
	tdStart := strings.LastIndex(row[:idx], "<td")
	if tdStart == -1 {
		return ""
	}
	tdEnd := strings.Index(row[tdStart:], ">")
	if tdEnd == -1 {
		return ""
	}
	tag := row[tdStart : tdStart+tdEnd+1]
	return extractAttr(tag, attr)
}

// extractAttr returns the value of attrName="..." from a single HTML tag string.
func extractAttr(tag, attrName string) string {
	needle := attrName + `="`
	idx := strings.Index(tag, needle)
	if idx == -1 {
		return ""
	}
	start := idx + len(needle)
	end := strings.Index(tag[start:], `"`)
	if end == -1 {
		return ""
	}
	return tag[start : start+end]
}

// extractLectureTitle gets the text inside <span class="lecture-title">...</span>.
func extractLectureTitle(row string) string {
	const marker = `class="lecture-title"`
	idx := strings.Index(row, marker)
	if idx == -1 {
		return ""
	}
	// find the closing > of the opening span
	open := strings.Index(row[idx:], ">")
	if open == -1 {
		return ""
	}
	content := row[idx+open+1:]
	// lecture-title spans may contain nested spans; collect all text until </span>
	// We want the text content of the entire lecture-title span.
	// Find matching </span> at the same nesting level.
	depth := 1
	pos := 0
	for pos < len(content) && depth > 0 {
		nextOpen := strings.Index(content[pos:], "<span")
		nextClose := strings.Index(content[pos:], "</span>")
		if nextClose == -1 {
			break
		}
		if nextOpen != -1 && nextOpen < nextClose {
			depth++
			pos += nextOpen + 5
		} else {
			depth--
			if depth == 0 {
				content = content[:pos+nextClose]
				break
			}
			pos += nextClose + 7
		}
	}
	return stripHTMLTags(content)
}

// isLecture returns true when the topic looks like a real lecture (has "#NN:" pattern).
func isLecture(topic string) bool {
	return strings.Contains(topic, "#")
}

// extractResourceURL finds the href in the desktop-version td with the given class.
func extractResourceURL(row, class, baseURL string) string {
	// The desktop columns have class "d-none d-lg-table-cell <class>"
	marker := `class="d-none d-lg-table-cell ` + class + `"`
	idx := strings.Index(row, marker)
	if idx == -1 {
		return ""
	}
	// find the td end
	tdStart := strings.LastIndex(row[:idx], "<td")
	if tdStart == -1 {
		return ""
	}
	tdClose := strings.Index(row[idx:], "</td>")
	if tdClose == -1 {
		return ""
	}
	cell := row[tdStart : idx+tdClose+5]

	// Look for href in the cell
	hrefIdx := strings.Index(cell, `href="`)
	if hrefIdx == -1 {
		return ""
	}
	start := hrefIdx + 6
	end := strings.Index(cell[start:], `"`)
	if end == -1 {
		return ""
	}
	href := cell[start : start+end]
	if href == "" {
		return ""
	}
	// For slides/notes, the href is absolute. For video it's already full.
	// If relative, prepend baseURL.
	if !strings.HasPrefix(href, "http") && baseURL != "" {
		href = baseURL + "/" + href
	}
	return href
}

// stripHTMLTags removes all HTML tags and decodes common entities.
func stripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '<':
			inTag = true
		case ch == '>':
			inTag = false
		case !inTag:
			b.WriteByte(ch)
		}
	}
	out := b.String()
	out = strings.ReplaceAll(out, "&amp;", "&")
	out = strings.ReplaceAll(out, "&lt;", "<")
	out = strings.ReplaceAll(out, "&gt;", ">")
	out = strings.ReplaceAll(out, "&quot;", `"`)
	out = strings.ReplaceAll(out, "&#39;", "'")
	out = strings.ReplaceAll(out, "&apos;", "'")
	out = strings.ReplaceAll(out, "&mdash;", "-")
	out = strings.ReplaceAll(out, "&ndash;", "-")
	return strings.TrimSpace(out)
}

// cleanText normalises whitespace in a string.
func cleanText(s string) string {
	// collapse multiple spaces/tabs/newlines
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '\t'
	})
	for i, p := range parts {
		parts[i] = strings.Join(strings.Fields(p), " ")
	}
	out := strings.Join(parts, " ")
	return strings.TrimSpace(out)
}
