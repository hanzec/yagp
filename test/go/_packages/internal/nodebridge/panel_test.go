package nodebridge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"yagp/pkg/nodegrpc"

	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/proto"
)

func TestPanelDialBypassesActiveTransparentRedirect(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	host, err := nodegrpc.ParsePanelHost("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{ConfigFile: filepath.Join(t.TempDir(), "node.yaml")}
	client, err := NewPanelClient(host, "", "", cfg.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	dial := client.Transport.(*http.Transport).DialContext
	assertMark := func(t *testing.T, address string, want int) {
		t.Helper()
		conn, err := dial(t.Context(), "tcp", address)
		if want != 0 && errors.Is(err, unix.EPERM) {
			if !strings.Contains(err.Error(), "set panel socket mark") {
				t.Fatalf("mark permission error lacks operation context: %v", err)
			}
			t.Skip("socket marking requires network capabilities")
		}
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		raw, err := conn.(*net.TCPConn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		var mark int
		var markErr error
		if err := raw.Control(func(fd uintptr) {
			mark, markErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK)
		}); err != nil {
			t.Fatal(err)
		}
		if markErr != nil || mark != want {
			t.Fatalf("panel socket mark = %#x, %v; want %#x", mark, markErr, want)
		}
	}

	address := listener.Addr().String()
	assertMark(t, address, 0)
	path := redirectStatePath(cfg)
	if err := os.WriteFile(path, []byte(`{"version":3,"revision":1,"owner":"rule-5","port":12345,"mark":1234}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("active IPv4", func(t *testing.T) { assertMark(t, address, 1234) })
	t.Run("active IPv6", func(t *testing.T) {
		listener, err := net.Listen("tcp6", "[::1]:0")
		if errors.Is(err, unix.EAFNOSUPPORT) || errors.Is(err, unix.EADDRNOTAVAIL) {
			t.Skipf("IPv6 loopback is unavailable: %v", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		assertMark(t, listener.Addr().String(), 0)
	})
	if err := os.WriteFile(path, []byte(`{"version":3,"revision":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	assertMark(t, address, 0)
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	assertMark(t, address, 0)
}

func TestPanelSocketMarkErrors(t *testing.T) {
	cfg := Config{ConfigFile: filepath.Join(t.TempDir(), "node.yaml")}
	path := redirectStatePath(cfg)
	if err := os.WriteFile(path, []byte(`{"version":3,"revision":1,"owner":"rule-5","port":12345,"mark":1234}`), 0600); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	t.Cleanup(func() { _ = reader.Close() })
	raw, err := reader.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	// A pipe's real descriptor lets Linux reject SO_MARK regardless of process capabilities.
	if err := bypassPanelRedirect("tcp4", raw, path); !errors.Is(err, unix.ENOTSOCK) || !strings.Contains(err.Error(), "set panel socket mark") {
		t.Fatalf("socket option error = %v, want wrapped ENOTSOCK", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	want := raw.Control(func(uintptr) { t.Error("closed descriptor remained accessible") })
	if err := bypassPanelRedirect("tcp4", raw, path); want == nil || !errors.Is(err, want) {
		t.Fatalf("descriptor access error = %v, want %v", err, want)
	}
}

func TestRefreshRetriesSamePersistedRequestAfterRestart(t *testing.T) {
	configPath := preparePanelCredentials(t)
	path := filepath.Join(filepath.Dir(configPath), PanelCredentialsFile)
	savedPending := path + ".saved"
	now := time.Now()
	old := panelCredentials{
		AccessToken: "expired", RefreshToken: "still-valid",
		AccessExpiresAt: now.Add(30 * time.Second).Unix(), RefreshExpiresAt: now.Add(time.Hour).Unix(),
	}
	if err := writePanelCredentials(path, old); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	requests := make(chan string, 3)
	newCredentials := testCredentials(now.Add(15*time.Minute), "rotated")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := new(nodegrpc.RefreshNodeRequest)
		data, err := io.ReadAll(r.Body)
		if r.URL.Path != nodegrpc.RefreshPath || r.Method != http.MethodPost || err != nil || proto.Unmarshal(data, request) != nil ||
			request.GetNodeId() != 42 || request.GetRefreshToken() != old.RefreshToken || len(request.GetRequestId()) != 32 {
			t.Error("invalid refresh request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		stored, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(stored), "pending_refresh_id: "+request.GetRequestId()) {
			t.Error("refresh request reached the server before its ID was persisted")
		}
		requests <- request.GetRequestId()
		switch calls.Add(1) {
		case 1:
			// Commit at the fixture, then close the connection before sending the response.
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		case 2:
			// A write failure must leave the same pending ID usable after recovery.
			if err := os.Rename(path, savedPending); err != nil {
				t.Error(err)
				return
			}
			if err := os.Mkdir(path, 0700); err != nil {
				t.Error(err)
				return
			}
		}
		writeTestProtobuf(t, w, newCredentials)
	}))
	t.Cleanup(server.Close)
	client := server.Client()
	client.Transport.(*http.Transport).DialContext = dialPanelAt(server.Listener)
	host, err := nodegrpc.ParsePanelHost("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{NodeID: 42, ConfigFile: configPath}
	manager, err := openCredentialManager(cfg, host, client)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err = manager.accessToken(ctx, refreshLeadTime); err == nil {
		t.Fatal("lost refresh response unexpectedly succeeded")
	}
	manager, err = openCredentialManager(cfg, host, client)
	if err != nil {
		t.Fatal(err)
	}
	if delay := manager.nextRefresh(); delay != 0 {
		t.Fatalf("pending rotation is not retried immediately: %v", delay)
	}
	if _, err = manager.accessToken(ctx, 0); err == nil || !strings.Contains(err.Error(), "persist refreshed panel credentials") {
		t.Fatalf("refresh without writable credential file: %v", err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(savedPending, path); err != nil {
		t.Fatal(err)
	}
	if token, err := manager.accessToken(ctx, 0); err != nil || token != "rotated" {
		t.Fatalf("retry failed: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("refresh retry used a different request ID or had an unexpected count: %d", calls.Load())
	}
	if first := <-requests; first != <-requests || first != <-requests {
		t.Fatal("refresh retry used a different request ID")
	}
	manager, err = openCredentialManager(cfg, host, client)
	if err != nil || manager.credentials.RefreshToken != newCredentials.GetRefreshToken() || manager.credentials.PendingRefreshID != "" {
		t.Fatalf("rotation was not saved: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("rotated credentials are not private: %v, %v", info, err)
	}
}

func TestCredentialManagerRejectsInvalidAndExpiredState(t *testing.T) {
	configPath := preparePanelCredentials(t)
	path := filepath.Join(filepath.Dir(configPath), PanelCredentialsFile)
	cfg := Config{NodeID: 42, ConfigFile: configPath}
	if _, err := EncodePanelCredentials(nil); err == nil {
		t.Fatal("empty credentials encoded")
	}
	if err := os.WriteFile(path, []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openCredentialManager(cfg, nodegrpc.PanelHost{}, nil); err == nil || !strings.Contains(err.Error(), "invalid stored") {
		t.Fatalf("invalid state: %v", err)
	}
	now := time.Now()
	if err := writePanelCredentials(path, panelCredentials{
		AccessToken: "old", RefreshToken: "also-old",
		AccessExpiresAt: now.Add(-time.Hour).Unix(), RefreshExpiresAt: now.Add(-time.Minute).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	manager, err := openCredentialManager(cfg, nodegrpc.PanelHost{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.accessToken(t.Context(), 0); err == nil || !strings.Contains(err.Error(), "re-enroll") {
		t.Fatalf("expired state: %v", err)
	}
	if err := WriteNodeFile(filepath.Join(configPath, "missing"), nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("write missing directory: %v", err)
	}
	if err := WriteNodeFile(filepath.Dir(path), nil); err == nil {
		t.Fatal("replacing a directory succeeded")
	}
}

func TestCredentialRefreshRejectsRevocationAndRequiresPersistence(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	client := server.Client()
	client.Transport.(*http.Transport).DialContext = dialPanelAt(server.Listener)
	host, err := nodegrpc.ParsePanelHost("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	configPath := preparePanelCredentials(t)
	manager, err := openCredentialManager(Config{NodeID: 42, ConfigFile: configPath}, host, client)
	if err != nil {
		t.Fatal(err)
	}
	manager.credentials.AccessExpiresAt = time.Now().Add(-time.Second).Unix()
	path := manager.path
	manager.path = filepath.Join(configPath, "missing")
	if _, err := manager.accessToken(t.Context(), 0); err == nil || !strings.Contains(err.Error(), "persist refresh request") {
		t.Fatalf("refresh without persistent storage: %v", err)
	}
	if manager.credentials.PendingRefreshID != "" {
		t.Fatal("a request ID was used without first saving it")
	}
	manager.path = path
	if _, err := manager.accessToken(t.Context(), 0); err == nil || !strings.Contains(err.Error(), "re-enroll the node") {
		t.Fatalf("revoked refresh token: %v", err)
	}
}

type refreshTransport func(*http.Request) (*http.Response, error)

func (f refreshTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBackgroundRefreshBacksOffAndRecoversFromTemporaryFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		configPath := preparePanelCredentials(t)
		path := filepath.Join(filepath.Dir(configPath), PanelCredentialsFile)
		host, err := nodegrpc.ParsePanelHost("127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		credentials, err := parsePanelCredentials(testCredentials(time.Now().Add(refreshLeadTime), "current"))
		if err != nil {
			t.Fatal(err)
		}
		if err = writePanelCredentials(path, credentials); err != nil {
			t.Fatal(err)
		}
		var requests []string
		client := &http.Client{Transport: refreshTransport(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			var request nodegrpc.RefreshNodeRequest
			data, err := io.ReadAll(r.Body)
			if err != nil || proto.Unmarshal(data, &request) != nil || request.GetRefreshToken() != credentials.RefreshToken {
				t.Error("background refresh did not use the last saved credential")
			}
			requests = append(requests, request.GetRequestId())
			response := &http.Response{
				StatusCode: http.StatusServiceUnavailable, Body: http.NoBody,
				Header: http.Header{"Content-Type": {nodegrpc.ProtobufContentType}},
			}
			if len(requests) >= 2 {
				response.StatusCode = http.StatusOK
				issued := testCredentials(time.Now().Add(15*time.Minute), "next")
				if len(requests) == 2 {
					// A syntactically valid reply with missing credentials must not clear the pending request.
					issued.RefreshToken = ""
				}
				body, err := proto.Marshal(issued)
				if err != nil {
					return nil, err
				}
				response.Body = io.NopCloser(bytes.NewReader(body))
			}
			return response, nil
		})}
		cfg := Config{NodeID: 42, ConfigFile: configPath}
		manager, err := openCredentialManager(cfg, host, client)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			maintainCredentials(ctx, manager)
		}()
		synctest.Wait()
		time.Sleep(29 * time.Second)
		synctest.Wait()
		if len(requests) != 1 {
			t.Fatalf("temporary failure retried immediately: %d requests", len(requests))
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(requests) != 2 || requests[0] == "" || requests[1] != requests[0] || manager.credentials.PendingRefreshID != requests[0] {
			t.Fatal("failed refresh did not retain the original request ID")
		}
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if len(requests) != 3 || requests[2] != requests[0] || manager.credentials.AccessToken != "next" || manager.credentials.PendingRefreshID != "" {
			t.Fatal("background refresh did not recover using the original request ID")
		}
		cancel()
		<-done
	})
}
