package service

import (
	"context"
	"errors"
	"time"

	"yagp/internal/model"
	"yagp/internal/utils"
	"yagp/pkg/gost"
	"yagp/pkg/logger"
	"yagp/pkg/upgrade"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const nodeVersionRefreshInterval = 5 * time.Minute

func (s *RuleSyncService) updateNodeHealth(node model.GostNode, configErr error) {
	status := model.NodeStatusOnline
	if configErr != nil && !errors.Is(configErr, gost.ErrInvalidConfig) {
		status = model.NodeStatusOffline
	}
	if status != node.Status {
		logger.Infof("节点 %s 状态变更: %s -> %s", node.Name, node.Status, status)
		if err := s.nodeRepo.UpdateStatus(node.ID, status); err != nil {
			logger.Errorf("更新节点 %s 状态失败: %v", node.Name, err)
		}
	}
	if status == model.NodeStatusOnline {
		s.refreshNodeVersions(node, time.Now())
	} else {
		_ = s.ruleRepo.StopByNodeID(node.ID)
		if tunnels, err := s.tunnelRepo.FindByNodeID(node.ID); err == nil && len(tunnels) > 0 {
			tunnelIDs := make([]uint, 0, len(tunnels))
			for _, tunnel := range tunnels {
				tunnelIDs = append(tunnelIDs, tunnel.ID)
			}
			_ = s.ruleRepo.StopByTunnelIDs(tunnelIDs)
		}
		_ = s.tunnelRepo.StopByNodeID(node.ID)
	}

	_ = s.nodeRepo.UpdateLastCheck(node.ID)
}

func (s *RuleSyncService) refreshNodeVersions(node model.GostNode, now time.Time) {
	// A daemon restart can install an upgrade between two connectivity checks.
	if last := node.GostVersionCheckedAt; last != nil && now.Before(last.Add(nodeVersionRefreshInterval)) &&
		!last.Before(gost.NodeConnectedAt(node.ID)) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	state, err := utils.GetGostClient(&node).GetUpgradeStatus(ctx)
	var daemonUpgradeRequired *bool
	if err == nil && upgrade.ValidateTag("daemon", state.GetDaemonVersion()) {
		required := nodeUpgradeAvailable(state, "daemon", s.panelVersion)
		daemonUpgradeRequired = &required
		if daemonAutoUpgradeRecovered(&node, state) {
			if err := s.nodeRepo.ClearDaemonAutoUpgradeStatus(ctx, node.ID, node.DaemonAutoUpgradeTarget); err != nil {
				logger.Debugf("清除节点 %d 的自动升级状态失败: %v", node.ID, err)
			}
		}
	} else if status.Code(err) == codes.Unimplemented && upgrade.ValidateTag("daemon", s.panelVersion) {
		// The node can still serve traffic, but its daemon predates online upgrades.
		required := true
		daemonUpgradeRequired = &required
	}
	if err := s.nodeRepo.UpdateNodeVersions(node.ID, state.GetGostVersion(), daemonUpgradeRequired, now); err != nil {
		logger.Debugf("更新节点 %d 版本状态失败: %v", node.ID, err)
	}
}
