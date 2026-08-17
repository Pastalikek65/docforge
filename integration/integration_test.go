package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "docforge-test-*")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	root, _ := getRepoRoot()
	if env := os.Getenv("DOCFORGE_TEST_BINARY"); env != "" {
		binPath = env
	} else if _, err := os.Stat(filepath.Join(root, "bin", "docforge")); err == nil {
		binPath = filepath.Join(root, "bin", "docforge")
	} else {
		binPath = filepath.Join(tmp, "docforge")
		cmd := exec.Command("go", "build", "-o", binPath, "./cmd/docforge")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=-p=1 -mod=mod")
		out, err := cmd.CombinedOutput()
		if err != nil {
			log.Fatalf("build failed: %v\n%s", err, out)
		}
	}

	code := m.Run()
	pkill()
	os.Exit(code)
}

func getRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

var srvProcs []*exec.Cmd

func pkill() {
	for _, c := range srvProcs {
		if c.Process != nil {
			_ = c.Process.Kill()
		}
	}
}

type liveServer struct {
	baseURL string
	wsURL   string
	dir     string
	cmd     *exec.Cmd
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return fmt.Sprintf("%d", l.Addr().(*net.TCPAddr).Port)
}

func waitUp(t *testing.T, baseURL string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(baseURL + "/")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 500 {
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("server did not come up at %s", baseURL)
}

func startServer(t *testing.T, docsDir, title string) *liveServer {
	t.Helper()
	port := freePort(t)
	cmd := exec.Command(binPath, "--dir", docsDir, "--bind", "127.0.0.1", "--port", port, "--title", title)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	srvProcs = append(srvProcs, cmd)
	baseURL := "http://127.0.0.1:" + port
	waitUp(t, baseURL, 15*time.Second)
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return &liveServer{
		baseURL: baseURL,
		wsURL:   "ws://127.0.0.1:" + port + "/-/ws",
		dir:     docsDir,
		cmd:     cmd,
	}
}

func makeDocs(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.md", "# Home\n\nstart here")
	write("guide/setup.md", "---\ntitle: Setup\ndescription: Setup instructions\n---\n# Setup\n\n```go\nfmt.Println(\"hi\")\n```\n")
	write("guide/extra.md", "---\ndraft: true\n---\n# Draft Only\n")
	write("reference/api.md", "---\ntitle: API\n---\n# API\nendpoints")
	return root
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestServesRenderedMarkdown(t *testing.T) {
	docs := makeDocs(t)
	s := startServer(t, docs, "E2E Docs")

	code, body := get(t, s.baseURL+"/guide/setup")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	for _, want := range []string{
		"<h1",
		"df-nav",
		`content="Setup instructions"`,
		"chroma",
		`href="/guide/setup"`,
		"data-livereload=\"1\"",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}

	code, body = get(t, s.baseURL+"/")
	if code != 200 || !strings.Contains(body, "start here") {
		t.Errorf("root page wrong: %d", code)
	}

	code, body = get(t, s.baseURL+"/guide/extra")
	if code != 404 {
		t.Errorf("draft page status = %d, want 404", code)
	}
	if strings.Contains(body, "Draft Only") {
		t.Error("draft content served")
	}
}

func TestLiveReloadOnFileModify(t *testing.T) {
	docs := makeDocs(t)
	s := startServer(t, docs, "E2E Docs")

	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := d.Dial(s.wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	target := filepath.Join(docs, "guide/setup.md")
	if err := os.WriteFile(target, []byte("---\ntitle: Setup\n---\n# Setup\n\nUPDATED_CONTENT_MARKER\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("no reload message: %v", err)
	}
	if !strings.Contains(string(msg), "reload") {
		t.Fatalf("message = %q, want reload", msg)
	}

	waitForBody(t, s.baseURL+"/guide/setup", "UPDATED_CONTENT_MARKER", 15*time.Second)
}

func TestLiveReloadOnFileCreateAndDelete(t *testing.T) {
	docs := makeDocs(t)
	s := startServer(t, docs, "E2E Docs")

	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := d.Dial(s.wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	// create
	if err := os.WriteFile(filepath.Join(docs, "brand-new.md"), []byte("# Brand New\n\nfreshly created"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatalf("no reload on create: %v", err)
	}
	waitForBody(t, s.baseURL+"/brand-new", "freshly created", 15*time.Second)
	code, body := get(t, s.baseURL+"/")
	if code != 200 || !strings.Contains(body, `href="/brand-new"`) {
		t.Error("new page not in sidebar after reload")
	}

	// delete target + nav link
	if err := os.Remove(filepath.Join(docs, "brand-new.md")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatalf("no reload on delete: %v", err)
	}
	waitForStatus(t, s.baseURL+"/brand-new", 404, 15*time.Second)
	code, body = get(t, s.baseURL+"/")
	if strings.Contains(body, `href="/brand-new"`) {
		t.Error("deleted page still in sidebar")
	}
}

func TestSearchIndexReflectsChanges(t *testing.T) {
	docs := makeDocs(t)
	s := startServer(t, docs, "E2E Docs")

	_, body := get(t, s.baseURL+"/-/search.json")
	if strings.Contains(body, "ZANZIBAR_TOKEN") {
		t.Fatal("token present before write")
	}
	if strings.Contains(body, `"path":"guide/extra"`) {
		t.Fatal("draft in initial index")
	}

	if err := os.WriteFile(filepath.Join(docs, "tokens.md"), []byte("# Tokens\n\nZANZIBAR_TOKEN lives here\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for {
		_, body = get(t, s.baseURL+"/-/search.json")
		if strings.Contains(body, "ZANZIBAR_TOKEN") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("search.json never contained the token:\n%.400s", body)
		}
		time.Sleep(300 * time.Millisecond)
	}

	var entries []struct {
		Path  string `json:"path"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(body), &entries); err != nil {
		t.Fatalf("search.json not valid JSON: %v", err)
	}
	var found bool
	for _, e := range entries {
		if e.Path == "tokens" {
			found = true
		}
	}
	if !found {
		t.Errorf("tokens entry missing: %+v", entries)
	}
}

func TestGracefulShutdown(t *testing.T) {
	docs := makeDocs(t)
	s := startServer(t, docs, "E2E Docs")

	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = s.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down within 10s")
	}
}

func waitForBody(t *testing.T, url, substr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		code, body := get(t, url)
		if code == 200 && strings.Contains(body, substr) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never contained %q (last status %d)", url, substr, code)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func waitForStatus(t *testing.T, url string, status int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var got int
	for {
		got, _ = get(t, url)
		if got == status {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s stuck at status %d, want %d", url, got, status)
		}
		time.Sleep(300 * time.Millisecond)
	}
}
