package auth

import (
	"context"
	"net/http"
	"testing"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// A 404 on one model leaves the credential's Status at error for the model's 12h cooldown.
// Plugin schedulers such as cpa-key-policy drop candidates whose status is error, so before
// this fix every plugin-routed request for the credential's other models was rejected.
func TestPluginSchedulerCandidateStatusIgnoresSiblingModelCooldown(t *testing.T) {
	m, auth := newCooldownMonotonicManager(t, "model-a", "model-b")
	m.executors["claude"] = schedulerTestExecutor{}
	m.MarkResult(context.Background(), Result{
		AuthID: auth.ID, Provider: auth.Provider, Model: "model-b",
		Success: false, Error: &Error{HTTPStatus: http.StatusNotFound, Message: "model not found"},
	})
	if snap, _ := m.GetByID(auth.ID); snap.Status != StatusError {
		t.Fatalf("precondition: auth Status = %q, want %q", snap.Status, StatusError)
	}

	scheduler := &fakePluginScheduler{resp: pluginapi.SchedulerPickResponse{Handled: true, AuthID: auth.ID}, handled: true}
	m.SetPluginScheduler(scheduler)
	if _, _, errPick := m.pickNext(context.Background(), "claude", "model-a", cliproxyexecutor.Options{}, nil); errPick != nil {
		t.Fatalf("pickNext(model-a) error = %v", errPick)
	}
	if len(scheduler.requests) != 1 || len(scheduler.requests[0].Candidates) != 1 {
		t.Fatalf("scheduler requests = %+v, want one request with one candidate", scheduler.requests)
	}
	if got := scheduler.requests[0].Candidates[0].Status; got != string(StatusActive) {
		t.Fatalf("candidate Status = %q, want %q", got, StatusActive)
	}
}
