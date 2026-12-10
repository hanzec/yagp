package handler

import (
	"fmt"
	"net/http"
	"testing"

	"yagp/internal/model"
)

func TestNodeHTTPHealthStatusReflectsUpgradeAndConnectivity(t *testing.T) {
	f := newHandlerHTTPFixture(t)
	f.registerNodes()
	nodes := []model.GostNode{
		{Name: "outdated", Status: model.NodeStatusOnline, DaemonUpgradeRequired: true},
		{Name: "current", Status: model.NodeStatusOnline},
		{Name: "disconnected", Status: model.NodeStatusOffline, DaemonUpgradeRequired: true},
	}
	if err := f.db.Create(&nodes).Error; err != nil {
		t.Fatal(err)
	}
	type healthFields struct {
		ID           uint             `json:"id"`
		Status       model.NodeStatus `json:"status"`
		HealthStatus string           `json:"health_status"`
	}
	for i, health := range []string{"upgrade_required", "online", "offline"} {
		want := healthFields{ID: nodes[i].ID, Status: nodes[i].Status, HealthStatus: health}
		path := "/nodes?pageSize=1&status=" + health
		page := handlerData[handlerPage[healthFields]](t, f.request(t, "GET", path, "", http.StatusOK))
		if page.Total != 1 || len(page.List) != 1 || page.List[0] != want {
			t.Fatalf("list for %q = %+v, want only %+v", health, page, want)
		}
		path = fmt.Sprintf("/nodes/%d", nodes[i].ID)
		if detail := handlerData[healthFields](t, f.request(t, "GET", path, "", http.StatusOK)); detail != want {
			t.Fatalf("detail for %q = %+v, want %+v", health, detail, want)
		}
	}
}
