//go:build linux

package nodebridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"yagp/internal/buildinfo"
	"yagp/pkg/nodegrpc"
	"yagp/pkg/upgrade"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const upgradeStatusFile = ".upgrade-status.json"
const legacyUpgradeStatusFile = ".upgrade-legacy-status.json"

type UpgradeStatus struct {
	Supported             bool   `json:"-"`
	RuntimeUpdateRequired bool   `json:"-"`
	DaemonVersion         string `json:"-"`
	UpgradeHelperVersion  string `json:"-"`
	SystemdVersion        string `json:"-"`
	GostVersion           string `json:"-"`
	Component             string `json:"component"`
	Tag                   string `json:"tag"`
	State                 string `json:"state"`
	Message               string `json:"message"`
}

func (s *controlServer) GetUpgradeStatus(ctx context.Context, _ *emptypb.Empty) (*nodegrpc.NodeUpgradeStatus, error) {
	current, err := ReadUpgradeStatus(ctx, s.config, s.config.ConfigFile)
	if err != nil {
		return nil, status.Error(codes.Internal, "无法读取节点升级状态")
	}
	if current.State == "" {
		current.State = "idle"
	}
	return &nodegrpc.NodeUpgradeStatus{
		Supported: current.Supported, GostVersion: current.GostVersion, DaemonVersion: current.DaemonVersion,
		UpgradeHelperVersion: current.UpgradeHelperVersion, SystemdVersion: current.SystemdVersion,
		RuntimeUpdateRequired: current.RuntimeUpdateRequired,
		Component:             current.Component, TargetVersion: current.Tag, State: current.State, Error: current.Message,
	}, nil
}

func (s *controlServer) StartUpgrade(ctx context.Context, request *nodegrpc.NodeUpgradeRequest) (*nodegrpc.NodeUpgradeStatus, error) {
	component, tag := request.GetComponent(), request.GetVersion()
	if !upgrade.ValidateTag(component, tag) {
		return nil, status.Error(codes.InvalidArgument, "无效的升级组件或版本")
	}
	if !supportsUpgrade(s.config.ConfigFile) {
		return nil, status.Error(codes.Unimplemented, "在线升级需要 Linux systemd 节点")
	}
	if err := StartUpgrade(ctx, s.config, s.config.ConfigFile, component, tag); err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "无法启动节点升级任务: %v", err)
	}
	return &nodegrpc.NodeUpgradeStatus{Supported: true, Component: component, TargetVersion: tag, State: "queued"}, nil
}

// StartUpgrade launches a separate service so restarting yagp-daemon cannot stop the worker.
func StartUpgrade(ctx context.Context, cfg Config, configPath, component, tag string) error {
	if !upgrade.ValidateTag(component, tag) {
		return errors.New("invalid upgrade component or release tag")
	}
	if !supportsUpgrade(configPath) {
		return errors.New("remote upgrades require a systemd-managed Linux node")
	}
	configPath, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(configPath)
	version, err := systemdRunVersion(ctx)
	if err != nil {
		return err
	}
	unit := upgradeUnit(cfg.NodeID)
	args := []string{"--unit=" + unit}
	worker := []string{filepath.Join(dir, "yagp-daemon"), "upgrade-component", "-c", configPath,
		"--component", component, "--tag", tag}
	if version >= 236 {
		args = append(args, "--collect", "--property=WorkingDirectory="+dir)
	} else {
		// Older managers cannot collect failed workers, and systemd 219 cannot set a transient WorkingDirectory.
		_ = upgradeCommand(ctx, "systemctl", "reset-failed", unit)
		worker = append([]string{"/bin/sh", "-c", `cd "$1" && shift && exec "$@"`, "yagp-upgrade", dir}, worker...)
	}
	// Type=exec is available starting with systemd 240.
	if version >= 240 {
		args = append(args, "--property=Type=exec")
	}
	args = append(args, "--")
	return upgradeCommand(ctx, "systemd-run", append(args, worker...)...)
}

func systemdRunVersion(ctx context.Context) (int, error) {
	out, err := exec.CommandContext(ctx, "systemd-run", "--version").Output()
	if err != nil {
		return 0, fmt.Errorf("read systemd-run version: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) >= 2 && fields[0] == "systemd" {
		// Development builds can report a version such as 259~rc1.
		value, _, _ := strings.Cut(fields[1], "~")
		if version, err := strconv.Atoi(value); err == nil {
			return version, nil
		}
	}
	return 0, errors.New("unexpected systemd-run version output")
}

// ReadUpgradeStatus returns installed versions and the latest upgrade operation.
func ReadUpgradeStatus(ctx context.Context, cfg Config, configPath string) (UpgradeStatus, error) {
	status := UpgradeStatus{}
	supported := supportsUpgrade(configPath)
	if configPath != "" {
		dir, err := filepath.Abs(filepath.Dir(configPath))
		if err != nil {
			return UpgradeStatus{}, err
		}
		legacyDir := ""
		if configPath == filepath.Join(DefaultNodeStateDir, "node.yaml") && cfg.RuntimeLayout >= RuntimeLayoutVersion {
			legacyDir = filepath.Join(dir, strconv.FormatUint(cfg.NodeID, 10))
		}
		if status, err = readCurrentUpgradeOperation(dir, legacyDir); err != nil {
			return UpgradeStatus{}, err
		}
		if supported && status.State == "running" && upgradeWorkerStopped(ctx, cfg.NodeID) {
			// The worker writes the result before exiting, so check once more after it stops.
			if status, err = readCurrentUpgradeOperation(dir, legacyDir); err != nil {
				return UpgradeStatus{}, err
			}
			if status.State == "running" {
				status.State, status.Message = "failed", "upgrade worker stopped before reporting its result"
			}
		}
		status.GostVersion, _ = executableVersion(ctx, filepath.Join(dir, "gost"), "gost")
		// The transient upgrade service starts a fresh process from the installed binary.
		status.UpgradeHelperVersion, _ = executableVersion(ctx, filepath.Join(dir, "yagp-daemon"), "daemon")
		status.SystemdVersion = runningSystemdVersion(ctx)
	}
	status.Supported = supported
	status.RuntimeUpdateRequired = runtimeUpdateRequired(cfg, configPath, systemdUnitDir)
	status.DaemonVersion = buildinfo.Version
	return status, nil
}

func runningSystemdVersion(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "--property=Version").Output()
	if err != nil {
		return ""
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "Version=")
	if !ok {
		return ""
	}
	return version
}

func readCurrentUpgradeOperation(dir, legacyDir string) (UpgradeStatus, error) {
	current := filepath.Join(dir, upgradeStatusFile)
	if legacyDir != "" {
		legacy := filepath.Join(dir, legacyUpgradeStatusFile)
		if err := collectLegacyUpgradeStatus(legacyDir, legacy); err != nil {
			return UpgradeStatus{}, err
		}
		if previous, err := os.Stat(legacy); err == nil {
			latest, err := os.Stat(current)
			if errors.Is(err, os.ErrNotExist) || (err == nil && previous.ModTime().After(latest.ModTime())) {
				current = legacy
			} else if err != nil {
				return UpgradeStatus{}, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return UpgradeStatus{}, err
		}
	}
	return readUpgradeStatusFile(current)
}

func collectLegacyUpgradeStatus(dir, destination string) error {
	oldStatus := filepath.Join(dir, upgradeStatusFile)
	operation, err := readUpgradeStatusFile(oldStatus)
	if err != nil || (operation.State != "succeeded" && operation.State != "failed") {
		return err
	}
	// Keep the completed result without replacing the file used by new workers.
	if err := os.Rename(oldStatus, destination); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.Remove(dir)
	return nil
}

func readUpgradeOperation(dir string) (UpgradeStatus, error) {
	return readUpgradeStatusFile(filepath.Join(dir, upgradeStatusFile))
}

func readUpgradeStatusFile(path string) (UpgradeStatus, error) {
	var status UpgradeStatus
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	err = json.Unmarshal(data, &status)
	return status, err
}

func upgradeWorkerStopped(ctx context.Context, nodeID uint64) bool {
	// systemctl prints the state even when a transient unit is inactive or collected.
	out, _ := exec.CommandContext(ctx, "systemctl", "is-active", upgradeUnit(nodeID)).Output()
	switch strings.TrimSpace(string(out)) {
	case "inactive", "failed", "unknown":
		return true
	default:
		return false
	}
}

func supportsUpgrade(configPath string) bool {
	if configPath == "" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		return false
	}
	if info, err := os.Stat("/run/systemd/system"); err != nil || !info.IsDir() {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

func upgradeUnit(id uint64) string {
	return fmt.Sprintf("yagp-upgrade-%d.service", id)
}

func executableVersion(ctx context.Context, path, component string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	flag := "--version"
	if component == "gost" {
		flag = "-V"
	}
	out, err := exec.CommandContext(ctx, path, flag).Output()
	if err != nil {
		return "", err
	}
	if component == "daemon" {
		return strings.TrimSpace(string(out)), nil
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[0] != "gost" {
		return "", errors.New("unexpected Gost version output")
	}
	return "v" + strings.TrimPrefix(fields[1], "v"), nil
}

func upgradeCommand(ctx context.Context, command string, args ...string) error {
	out, err := exec.CommandContext(ctx, command, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", command, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func writeUpgradeStatus(dir string, status UpgradeStatus) error {
	file, err := os.CreateTemp(dir, ".upgrade-status-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(status)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, upgradeStatusFile))
}
