package utils

import "yagp/internal/model"

// GostStateToRuleStatus 将 Gost 服务状态转换为规则状态
func GostStateToRuleStatus(state string) model.RuleStatus {
	switch state {
	case "ready", "running":
		return model.RuleStatusRunning
	case "failed":
		return model.RuleStatusError
	default:
		return model.RuleStatusStopped
	}
}
