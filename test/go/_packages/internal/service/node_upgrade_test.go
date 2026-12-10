package service

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yagp/internal/dto"
	"yagp/internal/model"
	"yagp/pkg/gost"
	"yagp/pkg/nodegrpc"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestAutomaticNodeUpgradeIncludesNodesWithLegacyDisabledPolicy(t *testing.T) {
	t.Setenv("GH_PROXY", "")
	useLocalReleaseAPI(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("automatic upgrades queried release metadata at %s", r.URL)
		http.NotFound(w, r)
	})
	db := newServiceTestDB(t)
	requireServiceError(t, db.Exec("ALTER TABLE nodes ADD COLUMN auto_upgrade_daemon BOOLEAN NOT NULL DEFAULT FALSE").Error, nil)
	requireServiceError(t, db.Exec("ALTER TABLE nodes ADD COLUMN auto_upgrade_gost BOOLEAN NOT NULL DEFAULT FALSE").Error, nil)
	var nodes [3]model.GostNode
	var fixtures [3]*nodeUpgradeFixture
	for i := range fixtures {
		fixtures[i] = &nodeUpgradeFixture{gost: "3.2.5", daemon: "0.1.72-04dcad1", started: make(chan string, 8)}
		nodes[i] = startServiceTestNode(t, fixtures[i])
	}
	nodes[1].Name = "second"
	nodes[2].Name, nodes[2].Status = "offline", model.NodeStatusOffline
	saveServiceFixtures(t, db, &nodes[0], &nodes[1], &nodes[2])
	requireServiceError(t, db.Exec("UPDATE nodes SET auto_upgrade_gost = TRUE WHERE id = ?", nodes[0].ID).Error, nil)

	ctx := context.Background()
	service := NewNodeUpgradeService(db)
	service.panelVersion = "0.1.73-abcdef0"
	service.runAutomatic(ctx)
	service.runAutomatic(ctx)
	for _, fixture := range fixtures[:2] {
		if len(fixture.started) != 1 || <-fixture.started != "daemon/0.1.73-abcdef0" {
			t.Fatal("each connected node must automatically upgrade only yagp-daemon")
		}
	}
	if len(fixtures[2].started) != 0 {
		t.Fatal("automatic upgrade must skip offline nodes")
	}

	logs, total, err := NewLogService(db).List(&dto.LogListReq{Action: model.ActionAutoUpgrade, ResourceType: model.ResourceTypeNode})
	requireServiceError(t, err, nil)
	if total != 4 {
		t.Fatalf("expected one start and one result per connected node, got %+v", logs)
	}
	names := map[uint]string{nodes[0].ID: nodes[0].Name, nodes[1].ID: nodes[1].Name}
	for _, entry := range logs {
		name, connected := names[entry.ResourceID]
		if !connected || entry.Username != "系统" || entry.IPAddress != "" || entry.UserAgent != "" ||
			!strings.Contains(entry.Details, name) || !strings.Contains(entry.Details, "yagp-daemon") {
			t.Fatalf("automatic event missing attribution or node/component: %+v", entry)
		}
	}
	if !strings.Contains(logs[0].Details, "自动升级成功") || !strings.Contains(logs[1].Details, "自动升级已启动") {
		t.Fatalf("automatic event sequence = %+v", logs)
	}
}

func TestAutomaticNodeUpgradeRecordsFailuresAndPendingConfirmation(t *testing.T) {
	const old, target, nextTarget = "0.1.72-abcdef0", "0.1.73-abcdef0", "0.1.74-abcdef0"
	for _, tc := range []struct {
		name       string
		start      *nodegrpc.NodeUpgradeStatus
		startError error
		want       string
		wantCount  int64
		wait       bool
	}{
		{"start rejected", nil, status.Error(codes.FailedPrecondition, "worker rejected"), "自动升级启动失败", 1, false},
		{"worker failed", &nodegrpc.NodeUpgradeStatus{State: "failed", Error: "checksum mismatch"}, nil, "自动升级失败：checksum mismatch", 2, false},
		{"confirmation unavailable", &nodegrpc.NodeUpgradeStatus{State: "queued", Component: "daemon", TargetVersion: target}, nil, "自动升级结果待确认", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newServiceTestDB(t)
			remote := &automaticUpgradeAuditNode{
				nodeUpgradeFixture: nodeUpgradeFixture{daemon: old, started: make(chan string, 4)},
				start:              tc.start, startError: tc.startError,
			}
			node := startServiceTestNode(t, remote)
			saveServiceFixtures(t, db, &node)
			s := NewNodeUpgradeService(db)
			s.panelVersion = target
			ctx := context.Background()
			if tc.wait {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Second)
				defer cancel()
			}
			err := s.upgradeAutomatically(ctx, node.ID, target)
			if tc.wait {
				requireServiceError(t, err, context.DeadlineExceeded)
			} else {
				requireServiceError(t, err, nil)
			}
			logs, total, err := NewLogService(db).List(&dto.LogListReq{Action: model.ActionAutoUpgrade})
			requireServiceError(t, err, nil)
			if total != tc.wantCount || !strings.Contains(logs[0].Details, tc.want) ||
				!strings.Contains(logs[0].Details, "0.1.72-abcdef0 → 0.1.73-abcdef0") || logs[0].ResourceID != node.ID {
				t.Fatalf("automatic audit events = %+v", logs)
			}
			for _, entry := range logs {
				if strings.Contains(entry.Details, "自动升级成功") {
					t.Fatalf("unconfirmed or failed upgrade reported success: %+v", entry)
				}
			}
			saved, err := s.findNode(t.Context(), node.ID)
			requireServiceError(t, err, nil)
			wantFailure := !tc.wait
			if saved.DaemonAutoUpgradeTarget != target || s.AutomaticUpgradeFailed(saved) != wantFailure {
				t.Fatalf("persisted target = %q, automatic error = %q", saved.DaemonAutoUpgradeTarget, saved.DaemonAutoUpgradeError)
			}
			if len(remote.started) != 1 || <-remote.started != target {
				t.Fatal("automatic attempt did not start exactly once")
			}
			if tc.wait {
				return
			}
			restarted := NewNodeUpgradeService(db)
			restarted.panelVersion = target
			restarted.runAutomatic(t.Context())
			if len(remote.started) != 0 {
				t.Fatal("automatic upgrade retried the failed target")
			}
			_, _ = restarted.Upgrade(t.Context(), node.ID, "daemon")
			if len(remote.started) != 1 || <-remote.started != target {
				t.Fatal("manual upgrade could not retry a failed automatic target")
			}
			restarted.panelVersion = nextTarget
			restarted.runAutomatic(t.Context())
			if len(remote.started) != 1 || <-remote.started != nextTarget {
				t.Fatal("automatic upgrade did not try the newer release")
			}
		})
	}
}

func TestAutomaticNodeUpgradeReconcilesLateWorkerFailure(t *testing.T) {
	const old, target = "0.1.72-abcdef0", "0.1.73-abcdef0"
	db := newServiceTestDB(t)
	remote := &runtimeMigrationUpgradeNode{
		state: &nodegrpc.NodeUpgradeStatus{
			Supported: true, DaemonVersion: old, Component: "daemon", TargetVersion: target, State: "failed", Error: "checksum mismatch",
		},
	}
	node := startServiceTestNode(t, remote)
	node.DaemonAutoUpgradeTarget = target
	saveServiceFixtures(t, db, &node)
	s := NewNodeUpgradeService(db)
	s.panelVersion = target
	s.runAutomatic(t.Context())
	view, err := s.Get(t.Context(), node.ID)
	requireServiceError(t, err, nil)
	remote.mu.Lock()
	starts := len(remote.starts)
	remote.mu.Unlock()
	if starts != 0 || !view.AutoUpgradeFailed || view.AutoUpgradeError != "checksum mismatch" {
		t.Fatalf("late failure restarted the task or was not reported: starts=%d, view=%+v", starts, view)
	}
}

func TestNodeHealthClearsAutomaticUpgradeFailureAfterRecovery(t *testing.T) {
	const target = "0.1.73-abcdef0"
	db := newServiceTestDB(t)
	remote := &runtimeMigrationUpgradeNode{
		state: &nodegrpc.NodeUpgradeStatus{Supported: true, DaemonVersion: target, RuntimeUpdateRequired: true},
	}
	node := startServiceTestNode(t, remote)
	node.DaemonAutoUpgradeTarget, node.DaemonAutoUpgradeError = target, "worker rejected"
	saveServiceFixtures(t, db, &node)
	s := NewNodeUpgradeService(db)
	s.panelVersion = target
	health := NewRuleSyncService(db)
	health.panelVersion = target
	now := time.Now()
	health.refreshNodeVersions(node, now)
	saved, err := s.findNode(t.Context(), node.ID)
	requireServiceError(t, err, nil)
	if !s.AutomaticUpgradeFailed(saved) {
		t.Fatal("cleared failure while runtime migration was still required")
	}
	remote.mu.Lock()
	remote.state = &nodegrpc.NodeUpgradeStatus{Supported: true, DaemonVersion: target}
	remote.mu.Unlock()
	health.refreshNodeVersions(*saved, now.Add(nodeVersionRefreshInterval))
	saved, err = s.findNode(t.Context(), node.ID)
	requireServiceError(t, err, nil)
	if saved.DaemonAutoUpgradeTarget != "" || saved.DaemonAutoUpgradeError != "" {
		t.Fatalf("failed automatic upgrade was not cleared after recovery: target=%q, error=%q", saved.DaemonAutoUpgradeTarget, saved.DaemonAutoUpgradeError)
	}
}

type lostUpgradeReplyNode struct {
	nodeUpgradeFixture
	id            uint
	startedWorker atomic.Bool
}

func (n *lostUpgradeReplyNode) StartUpgrade(_ context.Context, req *nodegrpc.NodeUpgradeRequest) (*nodegrpc.NodeUpgradeStatus, error) {
	n.startedWorker.Store(true)
	gost.DisconnectNode(n.id)
	return &nodegrpc.NodeUpgradeStatus{State: "queued", Component: req.GetComponent(), TargetVersion: req.GetVersion()}, nil
}

func TestAutomaticNodeUpgradeStopsOnUnconfirmedResult(t *testing.T) {
	const old, target = "0.1.72-abc1234", "0.1.73-def1234"
	for _, tc := range []string{"reply lost", "worker reports success on old daemon", "request timed out", "request canceled"} {
		t.Run(tc, func(t *testing.T) {
			db := newServiceTestDB(t)
			lost := &lostUpgradeReplyNode{nodeUpgradeFixture: nodeUpgradeFixture{daemon: old}}
			var remote nodegrpc.V1Server = lost
			switch tc {
			case "worker reports success on old daemon":
				remote = &automaticUpgradeAuditNode{nodeUpgradeFixture: nodeUpgradeFixture{daemon: old},
					start: &nodegrpc.NodeUpgradeStatus{State: "succeeded", DaemonVersion: old, Component: "daemon", TargetVersion: target}}
			case "request timed out", "request canceled":
				code := codes.DeadlineExceeded
				if tc == "request canceled" {
					code = codes.Canceled
				}
				remote = &automaticUpgradeAuditNode{nodeUpgradeFixture: nodeUpgradeFixture{daemon: old}, startError: status.Error(code, tc)}
			}
			first := startServiceTestNode(t, remote)
			lost.id = first.ID
			next := &nodeUpgradeFixture{daemon: old, started: make(chan string, 1)}
			second := startServiceTestNode(t, next)
			second.Name = "next"
			saveServiceFixtures(t, db, &first, &second)
			s := NewNodeUpgradeService(db)
			s.panelVersion = target
			s.runAutomatic(t.Context())
			if tc == "reply lost" && !lost.startedWorker.Load() {
				t.Fatal("first node did not receive the upgrade request")
			}
			if len(next.started) != 0 {
				t.Fatal("next node started before the first upgrade was confirmed")
			}
			logs, _, err := NewLogService(db).List(&dto.LogListReq{Action: model.ActionAutoUpgrade})
			if err != nil || len(logs) == 0 || logs[0].ResourceID != first.ID || !strings.Contains(logs[0].Details, "结果待确认") {
				t.Fatalf("unconfirmed upgrade audit = %+v, err = %v", logs, err)
			}
		})
	}
}

func TestAutomaticNodeUpgradeFinishesRuntimeMigrationInSamePass(t *testing.T) {
	const target = "0.1.73-abcdef0"
	for _, test := range []struct {
		name      string
		collision bool
		failed    bool
	}{
		{name: "old worker still exiting", collision: true},
		{name: "migration failed", failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := newServiceTestDB(t)
			remote := &runtimeMigrationUpgradeNode{
				collision: test.collision, failed: test.failed,
				state: &nodegrpc.NodeUpgradeStatus{Supported: true, DaemonVersion: "0.1.72-abcdef0"},
			}
			node := startServiceTestNode(t, remote)
			saveServiceFixtures(t, db, &node)
			remote.mu.Lock()
			remote.nodeID = node.ID
			remote.mu.Unlock()
			s := NewNodeUpgradeService(db)
			s.panelVersion = target
			ctx, cancel := context.WithTimeout(t.Context(), 4*nodeUpgradePoll+3*time.Second)
			defer cancel()
			s.runAutomatic(ctx)
			if err := ctx.Err(); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			starts := append([]string(nil), remote.starts...)
			remote.mu.Unlock()
			wantStarts := 2
			if test.collision {
				wantStarts++
			}
			if len(starts) != wantStarts {
				t.Fatalf("started upgrades = %v, want %d attempts", starts, wantStarts)
			}
			for _, start := range starts {
				if start != "daemon/"+target {
					t.Fatalf("unexpected upgrade %s", start)
				}
			}
			logs, total, err := NewLogService(db).List(&dto.LogListReq{Action: model.ActionAutoUpgrade})
			requireServiceError(t, err, nil)
			wantResult := "自动升级成功"
			if test.failed {
				wantResult = "自动升级失败：file conflict"
			}
			if total != 4 || !strings.Contains(logs[0].Details, wantResult) {
				t.Fatalf("migration audit events = %+v", logs)
			}
		})
	}
}

type runtimeMigrationUpgradeNode struct {
	nodegrpc.UnimplementedV1Server
	mu        sync.Mutex
	state     *nodegrpc.NodeUpgradeStatus
	starts    []string
	finish    bool
	failed    bool
	collision bool
	nodeID    uint
}

func (n *runtimeMigrationUpgradeNode) GetUpgradeStatus(context.Context, *emptypb.Empty) (*nodegrpc.NodeUpgradeStatus, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	current := n.state
	if n.finish {
		n.finish = false
		result := &nodegrpc.NodeUpgradeStatus{Supported: true, Component: current.GetComponent(), TargetVersion: current.GetTargetVersion(),
			DaemonVersion: current.GetDaemonVersion(), State: "succeeded"}
		if n.failed {
			result.State, result.Error, result.RuntimeUpdateRequired = "failed", "file conflict", true
		}
		n.state = result
		// On success, the first poll can still see the previous worker's result.
		if n.failed {
			return result, nil
		}
	}
	return current, nil
}

func (n *runtimeMigrationUpgradeNode) StartUpgrade(_ context.Context, req *nodegrpc.NodeUpgradeRequest) (*nodegrpc.NodeUpgradeStatus, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.starts = append(n.starts, req.GetComponent()+"/"+req.GetVersion())
	if len(n.starts) == 2 && n.collision {
		return nil, status.Errorf(codes.FailedPrecondition, "Unit yagp-upgrade-%d.service was already loaded", n.nodeID)
	}
	if len(n.starts) == 1 {
		n.state = &nodegrpc.NodeUpgradeStatus{Supported: true, Component: req.GetComponent(), TargetVersion: req.GetVersion(),
			DaemonVersion: req.GetVersion(), State: "succeeded", RuntimeUpdateRequired: true}
	} else {
		n.finish = true
	}
	return &nodegrpc.NodeUpgradeStatus{Supported: true, Component: req.GetComponent(), TargetVersion: req.GetVersion(), State: "queued"}, nil
}

type automaticUpgradeAuditNode struct {
	nodeUpgradeFixture
	start      *nodegrpc.NodeUpgradeStatus
	startError error
}

func (n *automaticUpgradeAuditNode) StartUpgrade(_ context.Context, req *nodegrpc.NodeUpgradeRequest) (*nodegrpc.NodeUpgradeStatus, error) {
	if n.started != nil {
		n.started <- req.GetVersion()
	}
	return n.start, n.startError
}

type nodeUpgradeFixture struct {
	nodegrpc.UnimplementedV1Server
	mu           sync.Mutex
	gost, daemon string
	started      chan string
}

func (n *nodeUpgradeFixture) GetUpgradeStatus(context.Context, *emptypb.Empty) (*nodegrpc.NodeUpgradeStatus, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return &nodegrpc.NodeUpgradeStatus{Supported: true, State: "idle", GostVersion: n.gost, DaemonVersion: n.daemon}, nil
}

func (n *nodeUpgradeFixture) StartUpgrade(_ context.Context, req *nodegrpc.NodeUpgradeRequest) (*nodegrpc.NodeUpgradeStatus, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if req.GetComponent() == "gost" {
		n.gost = req.GetVersion()
	} else {
		n.daemon = req.GetVersion()
	}
	n.started <- req.GetComponent() + "/" + req.GetVersion()
	return &nodegrpc.NodeUpgradeStatus{Supported: true, State: "succeeded", GostVersion: n.gost, DaemonVersion: n.daemon}, nil
}
