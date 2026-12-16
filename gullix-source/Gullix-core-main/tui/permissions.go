package tui

import (
	"slices"
	"strings"

	pb "core/core_grpc"
	JettyNat "core/jetty_nat"
)

type permissionInventory struct {
	key    string
	grants []*pb.PeerPermissionGrant
}

func (m *terminal) peerPermissionRow(inventory *permissionInventory) row {
	l := m.prefs.Language
	key := inventory.key
	label := ""
	if m.snapshot != nil {
		label = m.snapshot.config.GetWhitelist()[key]
	}
	peer := peerName(label, key)
	tunGranted := slices.ContainsFunc(inventory.grants, func(grant *pb.PeerPermissionGrant) bool {
		return grant.GetCapability() == JettyNat.CapabilityTunJoin
	})
	action := "grant"
	if tunGranted {
		action = "revoke"
	}
	return row{
		id: key, name: l.format("设备权限 · %s", "Device permissions · %s", peer),
		choices: []choice{m.option(action, []string{key}, true)},
	}
}

func (m *terminal) forwardBlocklistRow(addresses []string) row {
	l := m.prefs.Language
	lines := addresses
	if len(lines) == 0 {
		lines = []string{l.text("黑名单为空", "The blocklist is empty")}
	}
	return row{
		name: lookupCommand("forward-blocklist").title.render(l), detail: lines,
		choices: []choice{m.option("set-forward-blocklist", []string{strings.Join(addresses, ", ")}, false)},
	}
}
