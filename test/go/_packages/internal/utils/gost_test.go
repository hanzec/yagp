package utils

import (
	"testing"

	"yagp/internal/model"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGostStatusMapping(t *testing.T) {
	for state, want := range map[string]model.RuleStatus{
		"ready":   model.RuleStatusRunning,
		"running": model.RuleStatusRunning,
		"failed":  model.RuleStatusError,
		"stopped": model.RuleStatusStopped,
		"unknown": model.RuleStatusStopped,
	} {
		if got := GostStateToRuleStatus(state); got != want {
			t.Errorf("rule %q = %q, want %q", state, got, want)
		}
	}
}

func TestGostClientRequiresEnrollment(t *testing.T) {
	node := &model.GostNode{Address: "[::1]", Port: 39000, Username: "node", Password: "password"}
	if err := GetGostClient(node).HealthCheck(); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("node without enrolled certificate returned %v", err)
	}
}
