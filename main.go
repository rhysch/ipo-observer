package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed index.html
var page []byte

type row struct {
	Key    string     `json:"key"`
	Values [2]float64 `json:"values"`
	Line   int        `json:"line"`
	Source string     `json:"source"`
}
type report struct {
	Name      string   `json:"name"`
	Years     []string `json:"years"`
	Data      []row    `json:"data"`
	Issues    []string `json:"issues"`
	Events    []string `json:"events"`
	Notes     []string `json:"notes"`
	Questions string   `json:"questions,omitempty"`
}

var labels = [][2]string{{"Revenue from operations", "Operating revenue"}, {"Profit after tax", "Net profit"}, {"Operating cash flow", "Net cash from operating activities"}, {"Total debt", "Total borrowings"}, {"Total equity", "Shareholders equity"}}
var year = regexp.MustCompile(`(?i)^FY([0-9]{4}) FY([0-9]{4})$`)
var number = regexp.MustCompile(`^(-?[0-9]{1,15}(\.[0-9]+)?|\([0-9]{1,15}(\.[0-9]+)?\))$`)

func analyze(name, raw string) report {
	r := report{Name: name, Years: []string{}, Data: []row{}, Issues: []string{}, Events: []string{}, Notes: []string{}}
	hits := map[string][]row{}
	units, headers := 0, 0
	for n, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		s := strings.Join(f, " ")
		if s == "" {
			continue
		}
		if strings.EqualFold(s, "INR crore") {
			units++
			continue
		}
		if m := year.FindStringSubmatch(s); m != nil {
			headers++
			r.Years = m[1:]
			continue
		}
		if len(f) < 3 {
			r.Issues = append(r.Issues, fmt.Sprintf("Check line %d", n+1))
			continue
		}
		key := strings.TrimSuffix(strings.Join(f[:len(f)-2], " "), ":")
		matched := false
		for _, pair := range labels {
			if !strings.EqualFold(key, pair[0]) && !strings.EqualFold(key, pair[1]) {
				continue
			}
			matched = true
			v := row{Key: pair[0], Line: n + 1, Source: strings.TrimSpace(line)}
			for i, x := range f[len(f)-2:] {
				if !number.MatchString(x) {
					r.Issues = append(r.Issues, "Check numbers in "+key)
					matched = false
					break
				}
				if x[0] == '(' {
					x = "-" + x[1:len(x)-1]
				}
				v.Values[i], _ = strconv.ParseFloat(x, 64)
			}
			if matched {
				hits[pair[0]] = append(hits[pair[0]], v)
				if strings.EqualFold(key, pair[1]) {
					r.Events = append(r.Events, key+" → "+pair[0])
				}
			}
			break
		}
		if !matched {
			r.Issues = append(r.Issues, fmt.Sprintf("Unrecognized line %d", n+1))
		}
	}
	if headers == 1 {
		a, _ := strconv.Atoi(r.Years[0])
		b, _ := strconv.Atoi(r.Years[1])
		if b != a+1 {
			headers = 0
		}
	}
	if headers != 1 || units != 1 {
		r.Issues = append(r.Issues, "Use INR crore and two consecutive years, oldest first.")
	}
	for _, p := range labels {
		h := hits[p[0]]
		if len(h) != 1 {
			r.Issues = append(r.Issues, "Expected one row for "+p[0])
		} else {
			r.Data = append(r.Data, h[0])
		}
	}
	if len(r.Issues) > 0 {
		return r
	}
	a, p, c, d, e := r.Data[0].Values, r.Data[1].Values, r.Data[2].Values, r.Data[3].Values, r.Data[4].Values
	add := func(s string) { r.Notes = append(r.Notes, s) }
	if a[0] > 0 {
		add(fmt.Sprintf("Revenue change %.1f%%", (a[1]/a[0]-1)*100))
	}
	if a[1] > 0 {
		add(fmt.Sprintf("Net margin %.1f%%", 100*p[1]/a[1]))
	}
	if e[1] > 0 {
		add(fmt.Sprintf("Debt / equity %.2f×", d[1]/e[1]))
	} else {
		add("Review nonpositive equity")
	}
	if c[1] < 0 {
		add("Review negative operating cash flow")
	}
	if p[1] > 0 && c[1] < p[1] {
		add("Cash flow below reported profit")
	}
	if p[1] < p[0] {
		add("Profit declined")
	}
	if d[1] > d[0] {
		add("Debt increased")
	}
	return r
}
func enrich(r *report) error {
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" || len(r.Issues) > 0 {
		return nil
	}
	facts, _ := json.Marshal(r.Data)
	body, _ := json.Marshal(map[string]any{"model": model, "stream": false, "prompt": "Ask three due diligence questions using only these two consecutive years of INR crore data, oldest first. No advice or forecasts. " + string(facts)})
	client := http.Client{Timeout: 90 * time.Second}
	res, err := client.Post("http://127.0.0.1:11434/api/generate", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct{ Response string }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&out) != nil || out.Response == "" {
		return fmt.Errorf("model unavailable")
	}
	r.Questions = out.Response
	return nil
}
func save(path string, r any) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

const maxSize = 128 * 1024

func process(name string) error {
	f, err := os.Open(filepath.Join("inbox", name))
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	if len(b) > maxSize {
		return fmt.Errorf("excerpt too large")
	}
	base := fmt.Sprintf("runs/%x", sha256.Sum256(append([]byte(name+"\x00"+os.Getenv("OLLAMA_MODEL")+"\x00"), b...)))
	if _, err = os.Stat(base + ".json"); err == nil {
		return nil
	}
	var r report
	if checkpoint, err := os.ReadFile(base + ".checkpoint"); err != nil || json.Unmarshal(checkpoint, &r) != nil {
		r = analyze(name, string(b))
		if err = save(base+".checkpoint", r); err != nil {
			return err
		}
		log.Printf("Extracted %q", name)
	} else {
		log.Printf("Resumed %q", name)
	}
	if err = enrich(&r); err != nil {
		return err
	}
	if err = save(base+".json", r); err != nil {
		return err
	}
	log.Printf("Saved %q to %s.json with %d issues", name, base, len(r.Issues))
	return nil
}
func scan() {
	entries, err := os.ReadDir("inbox")
	if err != nil {
		log.Print(err)
		return
	}
	log.Printf("Checking %d entries", len(entries))
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			if err := process(e.Name()); err != nil {
				log.Printf("%q: %v", e.Name(), err)
			}
		}
	}
}
func handle(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if q.URL.Path == "/healthz" {
		w.WriteHeader(200)
		return
	}
	user, ok := authorize(w, q)
	if !ok {
		return
	}
	if q.URL.Path == "/research" {
		jobs(w, q, user)
		return
	}
	if q.URL.Path == "/" && q.Method == "GET" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if q.URL.Path != "/analyze" || q.Method != "POST" || q.Header.Get("Content-Type") != "application/json" {
		http.NotFound(w, q)
		return
	}
	var in struct{ Name, Raw string }
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 2*maxSize)).Decode(&in) != nil {
		http.Error(w, "Invalid input", 400)
		return
	}
	r := analyze(in.Name, in.Raw)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(r)
}
func main() {
	once := flag.Bool("once", false, "scan inbox and exit")
	watch := flag.Duration("watch", 0, "scan every five minutes for this duration")
	diagnose := flag.Bool("diagnose", false, "test local startup and connectivity without sending credentials")
	launch := flag.Bool("open", false, "open the dashboard after startup")
	fresh := flag.Bool("fresh", false, "request a fresh loopback port")
	invite := flag.String("invite", "", "generate a random sign-in for an account name")
	flag.Parse()
	if *invite != "" {
		createInvite(*invite)
		return
	}
	for _, d := range []string{"runs", "inbox"} {
		if err := os.MkdirAll(d, 0700); err != nil {
			log.Fatal(err)
		}
	}
	if *once || *watch > 0 {
		f, err := os.OpenFile("runs/activity.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, f))
		end := time.Now().Add(*watch)
		for {
			scan()
			if *once || !time.Now().Before(end) {
				break
			}
			time.Sleep(min(5*time.Minute, time.Until(end)))
		}
		log.Print("Finished")
		return
	}

	if *diagnose {
		diagnostics()
		return
	}
	if err := configure(); err != nil {
		log.Fatal(err)
	}
	var listener net.Listener
	var err error
	if hosted {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		listener, err = net.Listen("tcp", ":"+port)
	} else if *fresh {
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
	} else {
		listener, err = listenLocal()
	}
	if err != nil {
		log.Fatalf("Could not open a local port (%v). Run the executable from your own terminal. Offline.html works without a server.", err)
	}
	go worker()
	address := "http://" + listener.Addr().String() + "/"
	server := http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second}
	if hosted {
		log.Print("IPO Observer shared server started")
		log.Fatal(server.Serve(listener))
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	c := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if err := verifyDashboard(c, address); err != nil && len(accounts) == 0 {
		server.Close()
		log.Fatalf("Local check FAILED at %s (%v). No browser was opened.", address, err)
	}
	log.Printf("IPO Observer · Local check PASSED on %s. Open %s and keep this window open.", runtime.GOOS, address)
	if *launch {
		openBrowser(address)
	}
	log.Fatal(<-done)
}
func verifyDashboard(c *http.Client, address string) error {
	res, err := c.Get(address)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(len(page)+1)))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(body, page) {
		return fmt.Errorf("unexpected dashboard response (HTTP %d)", res.StatusCode)
	}
	return nil
}
func listenLocal() (net.Listener, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:8787")
	if errors.Is(err, syscall.EADDRINUSE) {
		return net.Listen("tcp4", "127.0.0.1:0")
	}
	return l, err
}
func openBrowser(address string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", address)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	default:
		if os.Getenv("WSL_DISTRO_NAME") != "" {
			cmd = exec.Command("explorer.exe", address)
		} else {
			cmd = exec.Command("xdg-open", address)
		}
	}
	if err := cmd.Start(); err != nil {
		log.Print("Open the printed URL manually.")
	} else {
		go cmd.Wait()
	}
}
func diagnostics() {
	fmt.Println("System", runtime.GOOS, runtime.GOARCH)
	if f, err := os.CreateTemp("runs", "probe-"); err != nil {
		fmt.Println("Report storage failed:", err)
	} else {
		f.Close()
		os.Remove(f.Name())
		fmt.Println("Report storage OK")
	}
	if l, err := listenLocal(); err != nil {
		fmt.Println("Local listener failed:", err)
	} else {
		fmt.Println("Local listener OK", l.Addr())
		l.Close()
	}
	if os.Getenv("OPENROUTER_API_KEY") == "" {
		fmt.Println("Host key missing. Use bash setup-owner.sh and bash start.sh.")
	} else {
		fmt.Println("Terminal key present, not verified")
	}
	c := http.Client{Timeout: 8 * time.Second}
	res, err := c.Get("https://openrouter.ai/api/v1/models")
	if err != nil {
		fmt.Println("OpenRouter connectivity failed:", err)
	} else {
		res.Body.Close()
		fmt.Println("OpenRouter public endpoint HTTP", res.StatusCode)
	}
}
