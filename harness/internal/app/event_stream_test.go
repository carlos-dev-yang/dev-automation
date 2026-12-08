//go:build darwin

package app

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestDaemonDrainsEventSubscriptionsBeforeShutdownDeadline(t *testing.T) {
	config := daemonFixture(t)
	runtime, err := openRuntime(t.Context(), config, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.close()
	// A historical terminal Run needs no process, provider, or active resource.
	repo := t.TempDir()
	req := domain.IntakeRequest{Actor: "owner", Source: "fixture", ExternalKey: "archived", ProjectID: "p", RepoID: "r", Text: "cancelled before execution", Goal: domain.GoalAnswer}
	run := domain.Run{ID: "archived", Status: domain.RunCancelled, Version: 1, PlanRevision: 1, Request: req, InputHash: req.Hash(), CreatedAt: 1}
	if err := runtime.store.Transact(t.Context(), func(tx ports.StateTx) error {
		if err := tx.InsertProject(t.Context(), domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: repo, CommonDir: filepath.Join(repo, ".git"), StableRef: "refs/heads/main", WorkspaceRoot: t.TempDir(), CreatedAt: 1}); err != nil {
			return err
		}
		return tx.InsertRun(t.Context(), run)
	}); err != nil {
		t.Fatal(err)
	}
	work, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- runtime.serve(work, func(address string) { ready <- address }) }()
	var address string
	select {
	case address = <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("not ready")
	}
	client := &http.Client{Timeout: 8 * time.Second}
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/v1/events?run_id=archived", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+os.Getenv(config.TokenEnv))
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(response.Status)
	}
	scanner := bufio.NewScanner(response.Body)
	if !scanner.Scan() || scanner.Text() != ": connected" {
		t.Fatal(scanner.Text(), scanner.Err())
	}
	cancel() // Request has its own lifetime; server must explicitly drain it.
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("subscription exhausted graceful shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("subscription blocked shutdown")
	}
	for scanner.Scan() {
	}
	if err := scanner.Err(); err != nil {
		t.Fatal("subscription was forcibly cut", err)
	}
	lock, err := daemonlock.Acquire(config.StateDir)
	if err != nil {
		t.Fatal("storage ownership not released after stream join", err)
	}
	lock.Close()
}
