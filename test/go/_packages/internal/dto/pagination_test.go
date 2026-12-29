package dto

import "testing"

func TestListDefaultsPreserveExplicitPagination(t *testing.T) {
	for _, tc := range []struct {
		input, want, wantLog PageQuery
	}{
		{PageQuery{}, PageQuery{1, 10}, PageQuery{1, 20}},
		{PageQuery{Page: 3}, PageQuery{3, 10}, PageQuery{3, 20}},
		{PageQuery{PageSize: 12}, PageQuery{1, 12}, PageQuery{1, 12}},
		{PageQuery{3, 12}, PageQuery{3, 12}, PageQuery{3, 12}},
	} {
		query := tc.input
		query.SetDefaults()
		logs := LogListReq{PageQuery: tc.input}
		logs.SetDefaults()
		if query != tc.want || logs.PageQuery != tc.wantLog {
			t.Fatalf("defaults for %+v: list %+v, logs %+v", tc.input, query, logs.PageQuery)
		}
	}
}
