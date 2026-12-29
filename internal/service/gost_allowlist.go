package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"

	bizerrors "yagp/internal/errors"
	"yagp/internal/model"
	"yagp/pkg/gost"

	"gorm.io/gorm"
)

var relaySharedNATRange = netip.MustParsePrefix("100.64.0.0/10")

type GostAllowlistService struct {
	db *gorm.DB
}

func NewGostAllowlistService(db *gorm.DB) *GostAllowlistService {
	return &GostAllowlistService{db: db}
}

func (s *GostAllowlistService) validateNodeIDs(ctx context.Context, nodeIDs []uint) ([]uint, error) {
	nodeIDs = append([]uint{}, nodeIDs...)
	slices.Sort(nodeIDs)
	nodeIDs = slices.Compact(nodeIDs)
	nodes, err := s.sourceNodes(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	for _, id := range nodeIDs {
		node := nodes[id]
		if node == nil {
			return nil, bizerrors.New(40000, "白名单包含不存在的节点", http.StatusBadRequest)
		}
		if len(node.Addresses) == 0 && len(node.ManualAddresses) == 0 && node.IPv4 == "" && node.IPv6 == "" {
			return nil, bizerrors.New(40000, fmt.Sprintf("节点 %q 暂无来源 IP，请注册节点或等待节点上报", node.Name), http.StatusBadRequest)
		}
	}
	return nodeIDs, nil
}

type sourceNodes map[uint]*model.GostNode

func (s *GostAllowlistService) sourceNodes(ctx context.Context, ids []uint) (sourceNodes, error) {
	result := make(sourceNodes, len(ids))
	for batch := range slices.Chunk(ids, 1000) {
		var nodes []model.GostNode
		if err := s.db.WithContext(ctx).Select("id", "name", "ipv4", "ipv6", "addresses", "manual_addresses", "local_addresses").
			Where("id IN ?", batch).Find(&nodes).Error; err != nil {
			return nil, err
		}
		for i := range nodes {
			result[nodes[i].ID] = &nodes[i]
		}
	}
	return result, nil
}

func (nodes sourceNodes) addresses(ids []uint, includeLocal bool) []string {
	addresses := []string{}
	for _, id := range ids {
		node := nodes[id]
		if node == nil {
			continue
		}
		addresses = append(addresses, node.ManualAddresses...)
		if includeLocal {
			addresses = append(addresses, node.LocalAddresses...)
		}
		if len(node.Addresses) != 0 {
			addresses = append(addresses, node.Addresses...)
			continue
		}
		if node.IPv4 != "" {
			addresses = append(addresses, node.IPv4)
		}
		if node.IPv6 != "" {
			addresses = append(addresses, node.IPv6)
		}
	}
	slices.Sort(addresses)
	return slices.Compact(addresses)
}

func (s *GostAllowlistService) relaySourceNodes(tunnels []*model.GostTunnel) (sourceNodes, error) {
	var ids []uint
	for _, tunnel := range tunnels {
		ids = append(ids, relaySourceIDs(tunnel)...)
	}
	slices.Sort(ids)
	return s.sourceNodes(context.Background(), slices.Compact(ids))
}

func (s *GostAllowlistService) prepareRelay(client *gost.Client, relay *gost.ServiceConfig, tunnel *model.GostTunnel, peers ...*model.GostTunnel) error {
	sharedExit := tunnel.ExitRule != nil && tunnel.ExitRule.Role == model.EndpointRoleExit
	members := []*model.GostTunnel{tunnel}
	if sharedExit {
		members = append(peers, tunnel)
	} else if len(relaySourceIDs(tunnel)) == 0 {
		return nil
	}
	nodes, err := s.relaySourceNodes(members)
	if err != nil {
		return err
	}
	// A new listener must not inherit a former entry's source snapshot.
	desired, known := nodes.relayAdmission(relay.Name, members, nil)
	if !known && !sharedExit {
		return nil
	}
	// Prebind unrestricted exits too, so adding members only updates the admission resource.
	if _, err := client.SetAdmission(desired); err != nil {
		return err
	}
	relay.Admission = desired.Name
	return nil
}

func publicRelayMatchers(addresses []string) []string {
	matchers := make([]string, 0, len(addresses))
	for _, address := range addresses {
		ip, err := netip.ParseAddr(address)
		ip = ip.Unmap()
		if err == nil && ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.IsPrivate() && !relaySharedNATRange.Contains(ip) {
			matchers = append(matchers, ip.String())
		}
	}
	slices.Sort(matchers)
	return slices.Compact(matchers)
}

func relaySourceIDs(tunnel *model.GostTunnel) []uint {
	if tunnel.AutoAllowlist {
		return []uint{tunnel.EntryNodeID}
	}
	return tunnel.AllowlistNodeIDs
}

// The boolean distinguishes a missing source report from an explicit unrestricted selection.
func (nodes sourceNodes) relayAdmission(name string, tunnels []*model.GostTunnel, previous *gost.AdmissionConfig) (gost.AdmissionConfig, bool) {
	admission := gost.AdmissionConfig{Name: gost.TunnelRelayAllowlistName(name), Matchers: []string{}}
	var addresses []string
	known, missing := false, false
	for _, tunnel := range tunnels {
		ids := relaySourceIDs(tunnel)
		if len(ids) == 0 {
			return admission, true
		}
		sources := nodes.addresses(ids, tunnel.AutoAllowlist)
		if tunnel.AutoAllowlist && len(sources) == 0 {
			missing = true
			continue
		}
		known = true
		addresses = append(addresses, sources...)
	}
	// A private-only report is known and still requires an empty whitelist.
	admission.Whitelist = known
	if missing && previous != nil {
		// Keep live sources until every automatic entry has reported its addresses.
		admission.Whitelist = known || previous.Whitelist
		addresses = append(addresses, previous.Matchers...)
		known = true
	}
	admission.Matchers = publicRelayMatchers(addresses)
	return admission, known
}

func (s *GostAllowlistService) writeRelaySources(client *gost.Client, relay *gost.ServiceConfig, tunnels []*model.GostTunnel) error {
	name := gost.TunnelRelayAllowlistName(relay.Name)
	var previous *gost.AdmissionConfig
	if relay.HasAdmission(name) {
		var err error
		previous, err = client.Admission(name)
		if err != nil {
			return err
		}
		if previous == nil {
			return fmt.Errorf("live Relay %s is missing admission %s", relay.Name, name)
		}
	}
	nodes, err := s.relaySourceNodes(tunnels)
	if err != nil {
		return err
	}
	desired, _ := nodes.relayAdmission(relay.Name, tunnels, previous)
	if previous == nil {
		if desired.Whitelist {
			return bizerrors.New(10242, "出口 Relay 尚未绑定 IP 白名单，无法在不重载服务的情况下启用来源限制", http.StatusConflict)
		}
		return nil
	}
	_, err = client.EnsureAdmission(desired, []gost.AdmissionConfig{*previous})
	return err
}

func (nodes sourceNodes) syncRelays(client *gost.Client, current *gost.GostConfig, nodeID uint, tunnels []model.GostTunnel) (bool, error) {
	managed := make(map[string][]*model.GostTunnel)
	for i := range tunnels {
		tunnel := &tunnels[i]
		if tunnel.ExitNodeID != nodeID || tunnel.ServiceID == "" {
			continue
		}
		if tunnel.ExitRuleID == nil {
			if tunnel.ServiceID != model.RelayServiceName(tunnel.ID) {
				continue
			}
		} else if tunnel.Status != model.TunnelStatusRunning {
			continue
		}
		managed[tunnel.ServiceID] = append(managed[tunnel.ServiceID], tunnel)
	}
	if len(managed) == 0 {
		return false, nil
	}

	// Give EnsureAdmission only the matching part of the snapshot, preserving first-match order.
	admissions := make(map[string][]gost.AdmissionConfig, len(current.Admissions))
	for i, admission := range slices.Backward(current.Admissions) {
		admissions[admission.Name] = current.Admissions[i : i+1]
	}
	var changed bool
	var syncError error
	for _, relay := range current.Services {
		members := managed[relay.Name]
		if len(members) == 0 {
			continue
		}
		if relay.Handler != nil && relay.Handler.Auther == relay.Name {
			if members[0].ExitRuleID != nil {
				syncError = errors.Join(syncError, nodes.writeSharedRelayPolicy(client, relay.Name, members))
			}
			continue
		}
		name := gost.TunnelRelayAllowlistName(relay.Name)
		updated, err := nodes.syncRelayAdmission(client, &relay, members, admissions[name])
		changed = changed || updated
		if err != nil {
			syncError = errors.Join(syncError, fmt.Errorf("%s: %w", relay.Name, err))
		}
	}
	return changed, syncError
}

func (nodes sourceNodes) syncRelayAdmission(client *gost.Client, relay *gost.ServiceConfig, members []*model.GostTunnel, current []gost.AdmissionConfig) (bool, error) {
	bound := relay.HasAdmission(gost.TunnelRelayAllowlistName(relay.Name))
	sharedExit := members[0].ExitRule != nil && members[0].ExitRule.Role == model.EndpointRoleExit
	if sharedExit {
		// Older unbound listeners are left intact until their normal stop/start.
		if !bound {
			return false, nil
		}
	} else {
		if relay.Handler == nil || relay.Handler.Type != "relay" {
			return false, nil
		}
		// Legacy listeners use the last matching tunnel, as in the original per-service lookup.
		members = members[len(members)-1:]
	}
	// Keep a per-tunnel binding when clearing the selection to avoid reloading the relay.
	enabled := bound || len(relaySourceIDs(members[0])) != 0
	var changed bool
	if enabled {
		var previous *gost.AdmissionConfig
		if bound && len(current) != 0 {
			previous = &current[0]
		}
		desired, known := nodes.relayAdmission(relay.Name, members, previous)
		if !known && !sharedExit {
			return false, nil
		}
		updated, err := client.EnsureAdmission(desired, current)
		if err != nil || sharedExit {
			return updated, err
		}
		changed = updated
	}
	if relay.HasAdmission(gost.LegacyRelayAllowlistName) || enabled != bound {
		updated, err := client.SetRelayAllowlist(relay.Name, enabled)
		return changed || updated, err
	}
	return changed, nil
}
