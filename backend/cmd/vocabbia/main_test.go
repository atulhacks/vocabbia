package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

func build(t *testing.T) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "vocabbia")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return program
}

// The real program, started the way Render starts it, with nothing but its settings.
func TestTheServicesWorkTogether(t *testing.T) {
	program := build(t)
	database := dbtest.Empty(t)
	settings := func(port int) []string {
		return []string{"DATABASE_URL=" + database, fmt.Sprintf("PORT=%d", port)}
	}
	apiPort, botPort := freePort(t), freePort(t)

	running := map[string]*exec.Cmd{}
	for name, port := range map[string]int{"api": apiPort, "worker": 0, "bot": botPort} {
		c := exec.CommandContext(t.Context(), program, name)
		c.Env = settings(port)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		running[name] = c
	}

	// The services start first on purpose: on Render, a worker can be up before the migration.
	time.Sleep(time.Second)
	migrate := exec.CommandContext(t.Context(), program, "migrate")
	migrate.Env = settings(0)
	if out, err := migrate.CombinedOutput(); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}

	waitFor(t, fmt.Sprintf("http://127.0.0.1:%d/readyz", apiPort))
	waitFor(t, fmt.Sprintf("http://127.0.0.1:%d/healthz", botPort))
	for name, c := range running {
		if err := c.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := c.Wait(); err != nil {
			t.Errorf("%s did not stop cleanly: %v", name, err)
		}
	}
}

func TestMissingSettingsStopTheProgram(t *testing.T) {
	program := build(t)
	for _, name := range []string{"api", "worker", "migrate"} {
		var output bytes.Buffer
		c := exec.CommandContext(t.Context(), program, name)
		c.Env = []string{"PORT=0"}
		c.Stdout, c.Stderr = &output, &output
		if err := c.Run(); err == nil || !strings.Contains(output.String(), "DATABASE_URL") {
			t.Errorf("%s: %v, %s", name, err, output.String())
		}
	}
}

func waitFor(t *testing.T, address string) {
	t.Helper()
	var last string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		answer, err := http.Get(address) //nolint:gosec // A local test address.
		if err != nil {
			last = err.Error()
			continue
		}
		var body map[string]any
		_ = json.NewDecoder(answer.Body).Decode(&body)
		_ = answer.Body.Close()
		if answer.StatusCode == http.StatusOK {
			return
		}
		last = fmt.Sprint(body)
	}
	t.Fatalf("%s never became healthy: %s", address, last)
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().(*net.TCPAddr).Port
}
