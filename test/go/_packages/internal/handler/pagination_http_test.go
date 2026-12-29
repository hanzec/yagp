package handler

import (
	"fmt"
	"math"
	"testing"
	"time"

	"yagp/internal/model"
)

func TestHTTPListPagination(t *testing.T) {
	f := newHandlerHTTPFixture(t)
	f.registerNodes()
	f.registerForwarding()
	f.registerSettings()

	// Batch creation can put many rows on the same timestamp across a page boundary.
	created := time.Unix(100, 0)
	nodes := make([]model.GostNode, 22)
	for i := range nodes {
		nodes[i] = model.GostNode{Name: fmt.Sprintf("node-%d", i), CreatedAt: created}
	}
	mustSucceed(t, f.db.Create(&nodes).Error)
	var tunnels []model.GostTunnel
	var rules []model.GostRule
	var logs []model.OperationLog
	for _, exit := range nodes[1:] {
		tunnels = append(tunnels, model.GostTunnel{Name: exit.Name, CreatedAt: created, EntryNodeID: nodes[0].ID, ExitNodeID: exit.ID})
		rules = append(rules, model.GostRule{Name: exit.Name, CreatedAt: created, NodeID: &exit.ID, ListenPort: 8080})
		logs = append(logs, model.OperationLog{CreatedAt: created, Action: model.ActionCreate, ResourceType: model.ResourceTypeNode, ResourceID: exit.ID})
	}
	mustSucceed(t, f.db.Create(&tunnels).Error)
	f.migrateTunnelGroups(t)
	mustSucceed(t, f.db.Create(&rules).Error)
	mustSucceed(t, f.db.Create(&logs).Error)

	for _, tc := range []struct {
		path        string
		size, total int
	}{
		{"/nodes", 10, len(nodes)},
		{"/logs", 20, len(logs)},
		{"/tunnels", 10, len(tunnels)},
		{"/rules", 10, len(rules)},
	} {
		t.Run(tc.path[1:], func(t *testing.T) {
			check := func(query string, page, size, count int) {
				t.Helper()
				got := handlerData[handlerPage[struct{ ID int }]](t, f.request(t, "GET", tc.path+query, "", 200))
				if got.Page != page || got.PageSize != size || got.Total != int64(tc.total) || got.List == nil || len(got.List) != count {
					t.Fatalf("%s%s: page=%d size=%d total=%d rows=%d", tc.path, query, got.Page, got.PageSize, got.Total, len(got.List))
				}
				for i, row := range got.List {
					if want := tc.total - (page-1)*size - i; row.ID != want {
						t.Fatalf("%s%s: row %d has ID %d, want %d for equal timestamps", tc.path, query, i, row.ID, want)
					}
				}
			}
			check("", 1, tc.size, tc.size)
			check("?page=0&pageSize=0", 1, tc.size, tc.size)
			check("?page=2&pageSize=15", 2, 15, tc.total-15)
			check("?page=3&pageSize=15", 3, 15, 0)
			// A direct offset multiplication would wrap around to the first page.
			huge := math.MaxInt/2 + 2
			check(fmt.Sprintf("?page=%d&pageSize=4", huge), huge, 4, 0)
			for _, query := range []string{"?page=invalid", "?page=-1", "?pageSize=invalid", "?pageSize=-1", "?pageSize=101"} {
				f.request(t, "GET", tc.path+query, "", 400)
			}
		})
	}
}

func TestRuleListEnforcesItsAdvertisedPageSize(t *testing.T) {
	f := newHandlerHTTPFixture(t)
	f.registerForwarding()
	rules := make([]model.GostRule, 101)
	for i := range rules {
		rules[i] = model.GostRule{Name: fmt.Sprintf("rule-%d", i), Type: model.RuleTypeForward, ListenPort: 10000 + i, CreatedAt: time.Unix(int64(i+1), 0)}
	}
	if err := f.db.Create(&rules).Error; err != nil {
		t.Fatal(err)
	}
	first := handlerData[handlerPage[model.GostRule]](t, f.request(t, "GET", "/rules?pageSize=100", "", 200))
	second := handlerData[handlerPage[model.GostRule]](t, f.request(t, "GET", "/rules?pageSize=100&page=2", "", 200))
	if first.Total != 101 || first.PageSize != 100 || len(first.List) != 100 || second.PageSize != 100 || second.Page != 2 || len(second.List) != 1 || second.List[0].ID != rules[0].ID {
		t.Fatalf("page contract: first length=%d size=%d total=%d; second=%+v", len(first.List), first.PageSize, first.Total, second)
	}
	last := handlerData[handlerPage[model.GostRule]](t, f.request(t, "GET", "/rules?pageSize=1&page=101", "", 200))
	if last.Page != 101 || last.PageSize != 1 || last.Total != 101 || len(last.List) != 1 || last.List[0].ID != rules[0].ID {
		t.Fatalf("minimum page size skipped the final row: %+v", last)
	}
	empty := handlerData[handlerPage[model.GostRule]](t, f.request(t, "GET", "/rules?pageSize=100&page=3", "", 200))
	if empty.Page != 3 || empty.PageSize != 100 || empty.Total != 101 || len(empty.List) != 0 {
		t.Fatalf("past-last page changed the total or page size: %+v", empty)
	}
}

func TestRuleListFiltersLegacyListenersByEntryNode(t *testing.T) {
	f := newHandlerHTTPFixture(t)
	f.registerForwarding()
	entry, exit := model.GostNode{Name: "entry"}, model.GostNode{Name: "exit"}
	for _, node := range []*model.GostNode{&entry, &exit} {
		if err := f.db.Create(node).Error; err != nil {
			t.Fatal(err)
		}
	}
	tunnel := model.GostTunnel{Name: "path", EntryNodeID: entry.ID, ExitNodeID: exit.ID}
	if err := f.db.Create(&tunnel).Error; err != nil {
		t.Fatal(err)
	}
	rules := []model.GostRule{
		{Name: "legacy", Type: model.RuleTypeTunnel, TunnelID: &tunnel.ID},
		{Name: "direct", Type: model.RuleTypeForward, NodeID: &entry.ID},
		{Name: "other", Type: model.RuleTypeForward, NodeID: &exit.ID},
	}
	if err := f.db.Create(&rules).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		node  uint
		query string
		count int
		want  string
	}{
		{entry.ID, "&type=tunnel", 1, "legacy"},
		{entry.ID, "&pageSize=1", 2, ""},
		{exit.ID, "&type=tunnel", 0, ""},
		{exit.ID, "", 1, "other"},
	} {
		path := fmt.Sprintf("/rules?node_id=%d%s", tc.node, tc.query)
		page := handlerData[handlerPage[model.GostRule]](t, f.request(t, "GET", path, "", 200))
		if int(page.Total) != tc.count || len(page.List) != min(tc.count, 1) || tc.want != "" && page.List[0].Name != tc.want {
			t.Fatalf("%s returned %+v", path, page)
		}
	}
}
