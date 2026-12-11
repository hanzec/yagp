package nodebridge

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"yagp/pkg/gost"
	"yagp/pkg/nodegrpc"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestConfigureTransparentRedirectSelectsPersistsAndRemoves(t *testing.T) {
	const prepare = nodegrpc.TransparentRedirectAction_TRANSPARENT_REDIRECT_ACTION_PREPARE
	const apply = nodegrpc.TransparentRedirectAction_TRANSPARENT_REDIRECT_ACTION_APPLY
	const remove = nodegrpc.TransparentRedirectAction_TRANSPARENT_REDIRECT_ACTION_REMOVE
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	applied := filepath.Join(bin, "applied")
	t.Setenv("YAGP_TEST_NFT_APPLIED", applied)
	live := filepath.Join(bin, "live")
	t.Setenv("YAGP_TEST_NFT_LIVE", live)
	nft := filepath.Join(bin, "nft")
	writeUpgradeFixture(t, nft, `#!/bin/sh
case "$1" in
  -j) if [ -f "$YAGP_TEST_NFT_LIVE" ]; then /bin/cat "$YAGP_TEST_NFT_LIVE";
      else echo '{"nftables":[{"rule":{"family":"inet","table":"existing","expr":[{"match":{"op":"==","left":{"&":[{"meta":{"key":"mark"}},4278190080]},"right":1493172224}}]}}]}'; fi ;;
  -c) /bin/cat >/dev/null ;;
  -f) /bin/cat >"$YAGP_TEST_NFT_APPLIED" ;;
  *) exit 1 ;;
esac
`)
	control := &controlServer{config: Config{NodeID: 42, ConfigFile: filepath.Join(t.TempDir(), "node.yaml")}}
	path := redirectStatePath(control.config)
	ctx := t.Context()
	req := &nodegrpc.TransparentRedirectRequest{Action: prepare, Owner: "rule-5", Port: 12345, RelayHost: "203.0.113.7"}
	plan, err := control.ConfigureTransparentRedirect(ctx, req)
	if err != nil || plan.GetMark() == 0 || plan.GetMark()&0xff000000 == gost.ClashRedirectMark&0xff000000 || plan.GetActive() || !plan.GetMultiRelaySupported() {
		t.Fatalf("prepare returned %v, %v", plan, err)
	}
	for _, p := range []string{applied, path} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("prepare wrote %s: %v", p, err)
		}
	}
	req.Action, req.DockerAddress, req.Mark = apply, plan.GetDockerAddress(), gost.ClashRedirectMark
	if _, err := control.ConfigureTransparentRedirect(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("apply conflicting mark returned %v", err)
	}

	req.Mark = plan.GetMark()
	reply, err := control.ConfigureTransparentRedirect(ctx, req)
	if err != nil || !reply.GetActive() {
		t.Fatalf("apply returned %v, %v", reply, err)
	}
	batch, err := os.ReadFile(applied)
	if err != nil || !strings.Contains(string(batch), "203.0.113.7") || !strings.Contains(string(batch), redirectTableComment(redirectRulesVersion, 1)) {
		t.Fatalf("initial batch = %s, %v", batch, err)
	}
	req.RequireActive, req.RelayHost = true, "203.0.113.8"
	req.RelayHosts = []string{"203.0.113.9", "203.0.113.8", "2001:db8::1"}
	if _, err := control.ConfigureTransparentRedirect(ctx, req); err != nil {
		t.Fatal(err)
	}
	state, err := readRedirectState(path)
	wantIPs := []netip.Addr{netip.MustParseAddr("203.0.113.8"), netip.MustParseAddr("203.0.113.9")}
	if err != nil || state.Revision != 2 || state.Mark != plan.GetMark() || !slices.Equal(state.RelayIPs, wantIPs) {
		t.Fatalf("updated state = %+v, %v", state, err)
	}
	if err := os.Remove(applied); err != nil {
		t.Fatal(err)
	}
	if _, err := control.ConfigureTransparentRedirect(ctx, req); err != nil {
		t.Fatal(err)
	}
	if batch, err := os.ReadFile(applied); err != nil || !strings.Contains(string(batch), redirectTableComment(state.Version, state.Revision)) {
		t.Fatalf("reapplying lost rules should keep their revision: %s, %v", batch, err)
	}
	if err := os.WriteFile(live, []byte(`{"nftables":[`+managedRedirectTestRules(state)+`]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(applied); err != nil {
		t.Fatal(err)
	}
	if _, err := control.ConfigureTransparentRedirect(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(applied); !os.IsNotExist(err) {
		t.Fatalf("unchanged live policy was reapplied: %v", err)
	}
	req.Action = prepare
	if active, err := control.ConfigureTransparentRedirect(ctx, req); err != nil || !active.GetActive() || active.GetMark() != state.Mark {
		t.Fatalf("preparing active ingress returned %v, %v", active, err)
	}
	if _, err := control.ConfigureTransparentRedirect(ctx, &nodegrpc.TransparentRedirectRequest{
		Action: prepare, Owner: "rule-6", Port: 12346, RelayHost: req.RelayHost,
	}); status.Code(err) != codes.AlreadyExists {
		t.Fatalf("preparing second ingress returned %v", err)
	}

	const foreignTable = `{"nftables":[{"table":{"family":"inet","name":"yagp_redirect_42","comment":"unmanaged"}}]}`
	if err := os.WriteFile(live, []byte(foreignTable), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []nodegrpc.TransparentRedirectAction{apply, remove} {
		req.Action = action
		if _, err := control.ConfigureTransparentRedirect(ctx, req); status.Code(err) != codes.FailedPrecondition {
			t.Fatalf("%s with an unmanaged table returned %v", action, err)
		}
	}
	if _, err := os.Stat(applied); !os.IsNotExist(err) {
		t.Fatalf("an unmanaged table reached nft apply: %v", err)
	}
	if saved, err := readRedirectState(path); err != nil || !saved.sameRules(state) || saved.Revision != state.Revision {
		t.Fatalf("unmanaged table changed the saved policy: %+v, %v", saved, err)
	}

	stale := state
	stale.Version, stale.Revision = 2, 1
	if err := os.WriteFile(live, []byte(`{"nftables":[`+managedRedirectTestRules(stale)+`]}`), 0600); err != nil {
		t.Fatal(err)
	}
	req.Action = apply
	reply, err = control.ConfigureTransparentRedirect(ctx, req)
	if err != nil || !reply.GetActive() {
		t.Fatalf("reapplying over a stale managed table returned %v, %v", reply, err)
	}
	repaired, err := readRedirectState(path)
	if err != nil || !repaired.sameRules(state) || repaired.Revision != state.Revision+1 {
		t.Fatalf("repaired state = %+v, %v", repaired, err)
	}
	const clearTable = "add table inet yagp_redirect_42\ndelete table inet yagp_redirect_42\n"
	batch, err = os.ReadFile(applied)
	if err != nil || !strings.HasPrefix(string(batch), clearTable) ||
		!strings.Contains(string(batch), redirectTableComment(repaired.Version, repaired.Revision)) ||
		!strings.Contains(string(batch), "203.0.113.9") {
		t.Fatalf("stale replacement batch = %s, %v", batch, err)
	}

	// The fixture still reports a stale policy, so removal must recover from the mismatch too.
	req.Action = remove
	if _, err := control.ConfigureTransparentRedirect(ctx, req); err != nil {
		t.Fatal(err)
	}
	batch, err = os.ReadFile(applied)
	if err != nil || string(batch) != clearTable {
		t.Fatalf("removal batch = %s, %v", batch, err)
	}
	state, err = readRedirectState(path)
	if err != nil || state.Owner != "" || state.Revision != repaired.Revision+1 {
		t.Fatalf("removed state = %+v, %v", state, err)
	}
	req.Action = apply
	if _, err := control.ConfigureTransparentRedirect(ctx, req); status.Code(err) != codes.NotFound {
		t.Fatalf("stale sync returned %v", err)
	}
	req.Action = remove
	if _, err := control.ConfigureTransparentRedirect(ctx, req); err != nil {
		t.Fatalf("repeat removal returned %v", err)
	}
}

func legacyRedirectTestRuleset(table string, mark, port uint32) string {
	objects := []string{
		`{"metainfo":{"version":"1.0.4","json_schema_version":1}}`,
		fmt.Sprintf(`{"table":{"family":"inet","name":%q,"handle":1}}`, table),
		fmt.Sprintf(`{"chain":{"family":"inet","table":%q,"name":"output","handle":2,"type":"nat","hook":"output","prio":-101,"policy":"accept"}}`, table),
		fmt.Sprintf(`{"chain":{"family":"inet","table":%q,"name":"proxy_output","handle":3}}`, table),
		fmt.Sprintf(`{"set":{"family":"inet","table":%q,"name":"bypass4","type":"ipv4_addr","handle":1,"flags":["interval"],"elem":[{"prefix":{"addr":"0.0.0.0","len":8}}]}}`, table),
		fmt.Sprintf(redirectTestOutput, table, "output", "", "proxy_output"),
	}
	if mark != 0 {
		objects = append(objects, fmt.Sprintf(`{"rule":{"family":"inet","table":%q,"chain":"proxy_output","handle":6,"expr":[{"match":{"op":"==","left":{"meta":{"key":"mark"}},"right":%d}},{"counter":{"packets":12,"bytes":1400}},{"return":null}]}}`, table, mark))
	}
	objects = append(objects,
		fmt.Sprintf(`{"rule":{"family":"inet","table":%q,"chain":"proxy_output","handle":7,"expr":[{"match":{"op":"==","left":{"meta":{"key":"nfproto"}},"right":10}},{"counter":{"packets":0,"bytes":0}},{"return":null}]}}`, table),
		fmt.Sprintf(`{"rule":{"family":"inet","table":%q,"chain":"proxy_output","handle":8,"expr":[{"match":{"op":"==","left":{"payload":{"protocol":"ip","field":"daddr"}},"right":"@bypass4"}},{"counter":{"packets":0,"bytes":0}},{"return":null}]}}`, table),
		fmt.Sprintf(`{"rule":{"family":"inet","table":%q,"chain":"proxy_output","handle":9,"expr":[{"match":{"op":"==","left":{"fib":{"result":"type","flags":["daddr"]}},"right":2}},{"counter":{"packets":0,"bytes":0}},{"return":null}]}}`, table),
	)
	if port != 0 {
		objects = append(objects, fmt.Sprintf(`{"rule":{"family":"inet","table":%q,"chain":"proxy_output","handle":10,"expr":[{"match":{"op":"==","left":{"meta":{"key":"nfproto"}},"right":2}},{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":6}},{"counter":{"packets":0,"bytes":0}},{"redirect":{"port":%d}}]}}`, table, port))
	}
	return `{"nftables":[` + strings.Join(objects, ",") + `]}`
}

func TestRemoveLegacyTransparentRedirectWithMissingJSONTableComment(t *testing.T) {
	const expected = "yagp redirect version 1 revision 1"
	const table = "yagp_redirect_4"
	const mark, port = 1493172224, 12345
	for _, tc := range []struct {
		name         string
		table        string
		comment      string
		lookupErr    string
		newerVersion bool
		mark, port   uint32
		wantOK       bool
	}{
		{name: "matching table comment", table: table, comment: "\tcomment \"" + expected + "\"\n", wantOK: true},
		{name: "no comment and matching saved rules", table: table, mark: mark, port: port, wantOK: true},
		{name: "no comment and missing mark rule", table: table, port: port},
		{name: "no comment and mismatched mark", table: table, mark: mark + 1, port: port},
		{name: "no comment and missing redirect rule", table: table, mark: mark},
		{name: "no comment and mismatched port", table: table, mark: mark, port: port + 1},
		{name: "no comment and non-legacy saved version", table: table, mark: mark, port: port, newerVersion: true},
		{name: "different revision", table: table, comment: "\tcomment \"yagp redirect version 1 revision 2\"\n", wantOK: true},
		{name: "older live version", table: table, comment: "\tcomment \"" + expected + "\"\n", newerVersion: true, wantOK: true},
		{name: "foreign table comment", table: table, comment: "\tcomment \"unmanaged\"\n", mark: mark, port: port},
		{name: "foreign table comment after flags", table: table, comment: "\tflags dormant\n\tcomment \"unmanaged\"\n", mark: mark, port: port},
		{name: "nested rule comment", table: table, comment: "\tchain output {\n\t\tcomment \"" + expected + "\"\n\t}\n"},
		{name: "different table", table: "outside", mark: mark, port: port},
		{name: "text lookup fails", table: table, lookupErr: "No such file or directory", mark: mark, port: port},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			applied := filepath.Join(dir, "applied")
			t.Setenv("YAGP_TEST_NFT_APPLIED", applied)
			t.Setenv("YAGP_TEST_NFT_TABLE", "table inet "+tc.table+" {\n"+tc.comment+"}\n")
			t.Setenv("YAGP_TEST_NFT_RULESET", legacyRedirectTestRuleset(table, tc.mark, tc.port))
			t.Setenv("YAGP_TEST_NFT_LOOKUP_ERROR", tc.lookupErr)
			const program = `#!/bin/sh
case "$*" in
  '-j -nn list ruleset') printf '%s\n' "$YAGP_TEST_NFT_RULESET" ;;
  '-nn list table inet yagp_redirect_4')
    if [ -n "$YAGP_TEST_NFT_LOOKUP_ERROR" ]; then
      printf '%s\n' "$YAGP_TEST_NFT_LOOKUP_ERROR" >&2
      exit 1
    fi
    printf '%s' "$YAGP_TEST_NFT_TABLE" ;;
  '-c -f -') /bin/cat >/dev/null ;;
  '-f -') /bin/cat >"$YAGP_TEST_NFT_APPLIED" ;;
  *) exit 1 ;;
esac
`
			writeUpgradeFixture(t, filepath.Join(dir, "nft"), program)
			control := &controlServer{config: Config{NodeID: 4, ConfigFile: filepath.Join(dir, "node.yaml")}}
			path := redirectStatePath(control.config)
			var savedVersion uint32 = 1
			if tc.newerVersion {
				savedVersion = redirectRulesVersion
			}
			previous := fmt.Sprintf(`{"version":%d,"revision":1,"owner":"rule-4","port":%d,"mark":%d}`, savedVersion, port, mark)
			if err := os.WriteFile(path, []byte(previous), 0600); err != nil {
				t.Fatal(err)
			}

			_, err := control.ConfigureTransparentRedirect(t.Context(), &nodegrpc.TransparentRedirectRequest{
				Action: nodegrpc.TransparentRedirectAction_TRANSPARENT_REDIRECT_ACTION_REMOVE, Owner: "rule-4",
			})
			if !tc.wantOK {
				if status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), redirectTableComment(savedVersion, 1)) {
					t.Fatalf("remove error = %v, want revision conflict", err)
				}
				if tc.lookupErr != "" && !strings.Contains(err.Error(), "read table comment in nft text: "+tc.lookupErr) {
					t.Fatalf("remove error = %v, want text lookup failure", err)
				}
				if _, statErr := os.Stat(applied); !os.IsNotExist(statErr) {
					t.Fatalf("unverified table reached nft apply: %v", statErr)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != previous {
					t.Fatalf("state after failed removal = %q, %v", data, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("remove legacy redirect: %v", err)
			}
			batch, err := os.ReadFile(applied)
			if err != nil || string(batch) != "add table inet yagp_redirect_4\ndelete table inet yagp_redirect_4\n" {
				t.Fatalf("removal batch = %q, %v", batch, err)
			}
			state, err := readRedirectState(path)
			if err != nil || state.Owner != "" || state.Version != redirectRulesVersion || state.Revision != 2 {
				t.Fatalf("removed state = %+v, %v", state, err)
			}
		})
	}
}

func TestConfigureTransparentRedirectRejectsInvalidRequestsAndNodeState(t *testing.T) {
	const prepare = nodegrpc.TransparentRedirectAction_TRANSPARENT_REDIRECT_ACTION_PREPARE
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	control := &controlServer{}
	ctx := t.Context()
	if _, err := control.ConfigureTransparentRedirect(ctx, nil); status.Code(err) != codes.Unimplemented {
		t.Fatalf("unconfigured node returned %v", err)
	}
	control.config = Config{NodeID: 42, ConfigFile: filepath.Join(t.TempDir(), "node.yaml")}
	valid := &nodegrpc.TransparentRedirectRequest{Action: prepare, Owner: "rule-5", Port: 12345, RelayHost: "192.0.2.42"}
	for _, invalid := range []*nodegrpc.TransparentRedirectRequest{
		{Action: prepare, Owner: "../../node.yaml", Port: valid.Port, RelayHost: valid.RelayHost},
		{Owner: valid.Owner, Port: valid.Port, RelayHost: valid.RelayHost},
		{Action: prepare, Owner: valid.Owner, Port: 65536, RelayHost: valid.RelayHost},
	} {
		if _, err := control.ConfigureTransparentRedirect(ctx, invalid); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid request %v returned %v", invalid, err)
		}
	}
	if _, err := control.ConfigureTransparentRedirect(ctx, valid); status.Code(err) != codes.Unimplemented {
		t.Fatalf("missing nft binary returned %v", err)
	}
	path := redirectStatePath(control.config)
	for _, invalid := range []string{`{`, `{"version":1,"owner":"rule-5","port":12345,"mark":0}`} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ConfigureTransparentRedirect(ctx, valid); status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), "read transparent redirect state") {
			t.Fatalf("invalid saved state returned %v", err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	nft := filepath.Join(bin, "nft")
	for _, tc := range []struct{ fixture, message string }{
		{"echo 'permission denied' >&2; exit 1", "read nftables rules"},
		{`echo '{"nftables":[{"table":{"family":"inet","name":"yagp_redirect_42"}}]}'`, "does not match"},
		{`echo '{"nftables":[{"rule":{"family":"inet","table":"other","expr":[{"match":{"op":"!=","left":{"meta":{"key":"mark"}},"right":0}}]}}]}'`, "select transparent redirect mark"},
	} {
		writeUpgradeFixture(t, nft, "#!/bin/sh\n"+tc.fixture+"\n")
		if _, err := control.ConfigureTransparentRedirect(ctx, valid); status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("rule listing with %q returned %v", tc.message, err)
		}
	}
}
