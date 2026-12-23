package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(q *http.Request) (*http.Response, error) { return t(q) }
func TestVerifyDashboard(t *testing.T) {
	for _, tc := range []struct {
		body string
		pass bool
	}{{string(page), true}, {"different application", false}, {"", false}} {
		c := &http.Client{Transport: transport(func(q *http.Request) (*http.Response, error) {
			if q.Method != "GET" || q.URL.Host != "127.0.0.1:51753" {
				t.Fatal("wrong request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		if (verifyDashboard(c, "http://127.0.0.1:51753/") == nil) != tc.pass {
			t.Fatal("unexpected verification result")
		}
	}
}

func sharedTest(t *testing.T) {
	old := client
	t.Cleanup(func() { client = old; accounts = map[string]string{}; hosted = false; origin = "" })
	t.Setenv("OBSERVER_DATA", t.TempDir())
	t.Setenv("OBSERVER_ORIGIN", "https://ipo.example.org")
	t.Setenv("OBSERVER_USERS", "alice:aaaaaaaaaaaaaaaaaaaaaaaa,bob:bbbbbbbbbbbbbbbbbbbbbbbb")
	t.Setenv("OBSERVER_DAILY_USD", "1")
	t.Setenv("OPENROUTER_API_KEY", "sk-or-testonly")
	if err := configure(); err != nil {
		t.Fatal(err)
	}
}
func call(n, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	q := httptest.NewRequest(method, "https://ipo.example.org/research", strings.NewReader(body))
	q.Header.Set("Origin", "https://ipo.example.org")
	q.Header.Set("Content-Type", "application/json")
	if n != "" {
		q.SetBasicAuth(n, accounts[n])
	}
	w := httptest.NewRecorder()
	handle(w, q)
	return w
}
func mockProvider(t *testing.T, budget string, calls *int) {
	client = &http.Client{Transport: transport(func(q *http.Request) (*http.Response, error) {
		if q.URL.Host != "openrouter.ai" || q.Header.Get("Authorization") != "Bearer sk-or-testonly" {
			t.Fatal("authentication")
		}
		body := budget
		if q.URL.Path == "/api/v1/responses" {
			*calls++
			b, _ := io.ReadAll(q.Body)
			if !strings.Contains(string(b), "openrouter:web_search") && !strings.Contains(string(b), "input_file") {
				t.Fatal("missing input")
			}
			body = `{"status":"completed","output":[{"content":[{"text":"sample findings","annotations":[{"type":"url_citation","url":"https://example.org"}]}]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}
func TestShared(t *testing.T) {
	sharedTest(t)
	calls := 0
	mockProvider(t, `{"data":{"limit":1,"limit_reset":"daily","usage_daily":0}}`, &calls)
	if call("", "").Code != 401 || call("alice", `{"Key":"anything","Task":"x"}`).Code != 400 {
		t.Fatal("access")
	}
	for i := 0; i < 3; i++ {
		if call("alice", `{"Task":"private report"}`).Code != 200 {
			t.Fatal("submit")
		}
		execute("alice")
	}
	if calls != 3 || call("alice", `{"Task":"fourth"}`).Code != 429 {
		t.Fatal("quota")
	}
	if !strings.Contains(call("alice", "").Body.String(), "sample findings") || strings.Contains(call("bob", "").Body.String(), "private report") {
		t.Fatal("isolation")
	}
	if err := configure(); err != nil || call("alice", `{"Task":"fourth"}`).Code != 429 {
		t.Fatal("restart")
	}
	b, _ := os.ReadFile(root + "/alice.json")
	if strings.Contains(string(b), "sk-or-") || strings.Contains(string(page), "sk-or-") {
		t.Fatal("secret exposure")
	}
}
func TestSharedSchedule(t *testing.T) {
	sharedTest(t)
	a, _ := json.Marshal(request{Task: "study", At: time.Now().Add(time.Hour).Format(time.RFC3339), PDF: "data:application/pdf;base64,JVBERi0="})
	if call("alice", string(a)).Code != 200 || configure() != nil {
		t.Fatal("schedule")
	}
	if strings.Contains(call("alice", "").Body.String(), "JVBER") || call("alice", `{"Cancel":true}`).Code != 200 {
		t.Fatal("cancel")
	}
	saved, _ := loadAccount("alice")
	if saved.PDF != "" {
		t.Fatal("pdf retained")
	}
	if call("bob", `{"Task":"study","PDF":"data:application/pdf;base64,JVBERi0="}`).Code != 200 || configure() != nil {
		t.Fatal("restart")
	}
	calls := 0
	mockProvider(t, `{"data":{"limit":1,"limit_reset":"daily","usage_daily":0}}`, &calls)
	execute("bob")
	execute("bob")
	if calls != 1 {
		t.Fatal("recovery")
	}
}
func TestLimits(t *testing.T) {
	sharedTest(t)
	calls := 0
	for _, b := range []string{`{}`, `{"data":{"usage_daily":0}}`, `{"data":{"limit":1,"limit_reset":"daily","usage_daily":1}}`} {
		mockProvider(t, b, &calls)
		if _, _, err := research(request{Task: "test"}); err == nil || calls != 0 {
			t.Fatal("budget")
		}
	}
	t.Setenv("OPENROUTER_API_KEY", "")
	if configure() == nil {
		t.Fatal("host startup should fail")
	}
}

func TestDailyAvailability(t *testing.T) {
	sharedTest(t)
	tomorrow := time.Now().UTC().Add(24 * time.Hour)
	payload, _ := json.Marshal(request{Task: "future", At: tomorrow.Format(time.RFC3339)})
	check := func(body string, want int) {
		t.Helper()
		w := call("alice", body)
		var result struct {
			Today     string
			Available map[string]int
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Available[result.Today] != 3 || result.Available[day(tomorrow)] != want {
			t.Fatal("wrong availability", w.Body)
		}
	}
	check(string(payload), 2)
	check(`{"Cancel":true}`, 3)
}
