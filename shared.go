package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var accounts = map[string]string{}
var hosted bool
var origin, root string
var dailyUSD = 1.0
var lock sync.Mutex
var nameRE = regexp.MustCompile("^[a-z][a-z0-9_-]{0,31}$")

func ownerKey() string { return strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")) }
func configured() bool { return strings.HasPrefix(ownerKey(), "sk-or-") && len(ownerKey()) > 6 }
func createInvite(name string) {
	if !nameRE.MatchString(name) {
		log.Fatal("Use a lowercase account name, up to 32 characters.")
	}
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		log.Fatal(err)
	}
	fmt.Println(name + ":" + base64.RawURLEncoding.EncodeToString(b[:]))
}
func configure() error {
	origin = strings.TrimSuffix(os.Getenv("OBSERVER_ORIGIN"), "/")
	hosted = origin != ""
	root = os.Getenv("OBSERVER_DATA")
	if root == "" {
		root = "observer-data"
	}
	if s := os.Getenv("OBSERVER_DAILY_USD"); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return errors.New("invalid daily budget")
		}
		dailyUSD = v
	}
	accounts = map[string]string{}
	for _, v := range strings.Split(os.Getenv("OBSERVER_USERS"), ",") {
		if v == "" {
			continue
		}
		n, p, ok := strings.Cut(strings.TrimSpace(v), ":")
		if !ok || !nameRE.MatchString(n) || len(p) < 24 || accounts[n] != "" || strings.HasPrefix(p, "sk-or-") {
			return errors.New("use unique accounts generated with -invite")
		}
		accounts[n] = p
	}
	if hosted {
		u, e := url.Parse(origin)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || len(accounts) == 0 || !configured() {
			return errors.New("shared mode requires HTTPS OBSERVER_ORIGIN, OBSERVER_USERS and OPENROUTER_API_KEY")
		}
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	for _, name := range users() {
		a, err := loadAccount(name)
		if err != nil {
			return err
		}
		if a.Job.State == "Researching" {
			a.Job.State = "Interrupted"
			a.Job.Text = "Server restarted during research. Check usage before submitting again."
			a.PDF = ""
			if err := storeAccount(name, a); err != nil {
				return err
			}
		}
	}
	return nil
}
func users() []string {
	if len(accounts) == 0 {
		return []string{"_local"}
	}
	names := []string{}
	for n := range accounts {
		names = append(names, n)
	}
	return names
}
func authorize(w http.ResponseWriter, q *http.Request) (string, bool) {
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	expected := origin
	if !hosted {
		port := "8787"
		if addr, ok := q.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
			_, port, _ = net.SplitHostPort(addr.String())
		}
		if q.Host != "127.0.0.1:"+port && q.Host != "localhost:"+port {
			http.Error(w, "Local access only", 403)
			return "", false
		}
		expected = "http://" + q.Host
	} else if "https://"+q.Host != origin {
		http.Error(w, "Invalid host", 403)
		return "", false
	}
	if o := q.Header.Get("Origin"); (o != "" && o != expected) || (hosted && q.Method == "POST" && o == "") {
		http.Error(w, "Invalid origin", 403)
		return "", false
	}
	if len(accounts) == 0 {
		return "_local", true
	}
	n, p, ok := q.BasicAuth()
	if !ok || accounts[n] == "" || subtle.ConstantTimeCompare([]byte(accounts[n]), []byte(p)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="IPO Observer", charset="UTF-8"`)
		http.Error(w, "Sign in with your IPO Observer account.", 401)
		return "", false
	}
	return n, true
}

type account struct {
	Job    job
	PDF    string
	Counts map[string]int
}

func loadAccount(n string) (account, error) {
	a := account{Counts: map[string]int{}}
	b, err := os.ReadFile(filepath.Join(root, n+".json"))
	if os.IsNotExist(err) {
		return a, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &a)
	}
	if a.Counts == nil {
		a.Counts = map[string]int{}
	}
	return a, err
}
func storeAccount(n string, a account) error {
	a.Job.Updated = time.Now().UTC().Format(time.RFC3339Nano)
	return save(filepath.Join(root, n+".json"), a)
}

const quota = 3

func day(t time.Time) string { return t.UTC().Format("2006-01-02") }
func jobs(w http.ResponseWriter, q *http.Request, n string) {
	var in request
	if q.Method == "POST" {
		if q.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Expected JSON", 415)
			return
		}
		d := json.NewDecoder(http.MaxBytesReader(w, q.Body, 12<<20))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil {
			http.Error(w, "Check the request or refresh the dashboard.", 400)
			return
		}
	} else if q.Method != "GET" {
		http.Error(w, "Invalid method", 405)
		return
	}
	lock.Lock()
	defer lock.Unlock()
	a, err := loadAccount(n)
	if err != nil {
		http.Error(w, "Report storage unavailable", 500)
		return
	}
	now := time.Now().UTC()
	if q.Method == "POST" {
		if in.Cancel {
			if a.Job.State != "Scheduled" {
				http.Error(w, "Already started", 409)
				return
			}
			at, _ := time.Parse(time.RFC3339, a.Job.At)
			if a.Counts[day(at)] > 0 {
				a.Counts[day(at)]--
			}
			a.Job.State = "Cancelled"
			a.PDF = ""
		} else {
			if !configured() {
				http.Error(w, "Research is disabled until the host configures billing.", 503)
				return
			}
			if a.Job.State == "Scheduled" || a.Job.State == "Researching" {
				http.Error(w, "A task is active.", 409)
				return
			}
			if strings.TrimSpace(in.Task) == "" || len(in.Task) > 3000 || (in.PDF != "" && (!strings.HasPrefix(in.PDF, "data:application/pdf;base64,JVBER") || len(in.PDF) > 11184850)) {
				http.Error(w, "Check task or PDF size.", 400)
				return
			}
			at := now
			if in.At != "" {
				at, err = time.Parse(time.RFC3339, in.At)
				if err != nil || at.Before(now) || at.After(now.Add(48*time.Hour)) {
					http.Error(w, "Choose a future time within 48 hours.", 400)
					return
				}
			}
			if a.Counts[day(at)] >= quota {
				http.Error(w, "Three requests already reserved for that UTC day.", 429)
				return
			}
			a.Counts[day(at)]++
			a.Job = job{Task: in.Task, At: at.UTC().Format(time.RFC3339), State: "Scheduled"}
			a.PDF = in.PDF
		}
		if err = storeAccount(n, a); err != nil {
			http.Error(w, "Could not save the job.", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	available := map[string]int{}
	for i := 0; i <= 2; i++ {
		date := day(now.AddDate(0, 0, i))
		available[date] = quota - a.Counts[date]
	}
	json.NewEncoder(w).Encode(map[string]any{"job": a.Job, "remaining": available[day(now)], "available": available, "today": day(now), "configured": configured(), "hosted": hosted})
}
func claim(n string) (account, bool) {
	lock.Lock()
	defer lock.Unlock()
	a, e := loadAccount(n)
	if e != nil || a.Job.State != "Scheduled" {
		return a, false
	}
	at, e := time.Parse(time.RFC3339, a.Job.At)
	now := time.Now()
	if e != nil || at.After(now) {
		return a, false
	}
	if day(at) != day(now) {
		if a.Counts[day(now)] >= quota || now.Sub(at) > 24*time.Hour {
			a.Job.State = "Failed"
			a.Job.Text = "Missed schedule. Please resubmit."
			a.PDF = ""
			if storeAccount(n, a) != nil {
				log.Print("Save failed")
			}
			return a, false
		}
		a.Counts[day(now)]++
	}
	a.Job.State = "Researching"
	return a, storeAccount(n, a) == nil
}
func execute(n string) {
	a, ok := claim(n)
	if !ok {
		return
	}
	text, links, err := research(request{Task: a.Job.Task, PDF: a.PDF})
	a.PDF = ""
	a.Job.State = "Ready"
	a.Job.Text = text
	a.Job.Links = links
	if err != nil {
		a.Job.State = "Failed"
		a.Job.Text = err.Error()
	}
	lock.Lock()
	defer lock.Unlock()
	if storeAccount(n, a) != nil {
		log.Print("Report save failed")
	}
}
func worker() {
	for {
		if configured() {
			for _, n := range users() {
				execute(n)
			}
		}
		time.Sleep(2 * time.Second)
	}
}
func checkBudget() error {
	if !configured() {
		return errors.New("Research unavailable. Contact the host.")
	}
	q, _ := http.NewRequest("GET", "https://openrouter.ai/api/v1/key", nil)
	q.Header.Set("Authorization", "Bearer "+ownerKey())
	c := *client
	c.Timeout = 15 * time.Second
	res, e := c.Do(q)
	if e != nil {
		return errors.New("Could not verify the research budget.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New(apiProblem(res.StatusCode))
	}
	var v struct {
		Data struct {
			Usage     *float64 `json:"usage_daily"`
			Limit     *float64 `json:"limit"`
			Reset     string   `json:"limit_reset"`
			Remaining *float64 `json:"limit_remaining"`
		}
	}
	if json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&v) != nil || v.Data.Usage == nil {
		return errors.New("No daily usage data. Research paused.")
	}
	d := v.Data
	if hosted && (d.Limit == nil || *d.Limit > dailyUSD || d.Reset != "daily") {
		return errors.New("The host must set a daily OpenRouter key limit within the server budget.")
	}
	if *d.Usage >= dailyUSD || (d.Remaining != nil && *d.Remaining <= 0) {
		return errors.New("Research budget exhausted. Try tomorrow.")
	}
	return nil
}
