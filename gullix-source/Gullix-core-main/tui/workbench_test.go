package tui

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	pb "core/core_grpc"
	"core/desktopinit"
	"github.com/gdamore/tcell/v2"
	"google.golang.org/grpc"
)

func simulatedTerminal(t *testing.T, w, h int) (tcell.SimulationScreen, *terminal) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	m := &terminal{host: &localCore{dir: t.TempDir()}, version: "0.7.3", pending: make(map[string]*pb.ConnEvent), jobs: make(map[string]bool)}
	m.prefs, _ = loadPreferences(m.host.dir, chinese)
	return s, m
}

func screenText(s tcell.SimulationScreen) string {
	var b strings.Builder
	w, h := s.Size()
	for y := 0; y < h; y++ {
		b.WriteByte('\n')
		for x := 0; x < w; {
			text, _, width := s.Get(x, y)
			b.WriteString(text)
			x += max(1, width)
		}
	}
	return b.String()
}

func press(m *terminal, key tcell.Key, r rune) { m.handleKey(tcell.NewEventKey(key, r, tcell.ModNone)) }

func TestWorkbenchNavigationAndSecretInput(t *testing.T) {
	for _, width := range []int{46, 116} {
		s, m := simulatedTerminal(t, width, 26)
		m.draw(s)
		if !strings.Contains(screenText(s), "GULLIX  /  TUI") {
			t.Fatal("identity header missing")
		}
		press(m, tcell.KeyRune, '2')
		press(m, tcell.KeyTab, 0)
		m.draw(s)
		if m.page != devicesPage || m.tabs[devicesPage] != 1 {
			t.Fatal("keyboard navigation did not switch to peer history")
		}
		press(m, tcell.KeyRune, 'f')
		for _, r := range "测试" {
			press(m, tcell.KeyRune, r)
		}
		press(m, tcell.KeyEnter, 0)
		if m.filters[devicesPage] != "测试" {
			t.Fatal("filter was not applied")
		}
		m.invoke("activate", nil, false)
		for _, r := range "GX1-hidden" {
			press(m, tcell.KeyRune, r)
		}
		m.draw(s)
		visible := screenText(s)
		if strings.Contains(visible, "GX1-hidden") || !strings.Contains(visible, "••••") {
			t.Fatal("activation form exposed the typed key")
		}
		press(m, tcell.KeyEsc, 0)
		if m.overlay != nil {
			t.Fatal("Escape did not close the overlay")
		}
	}
}

func TestLanguageSwitchBeforeIdentity(t *testing.T) {
	s, m := simulatedTerminal(t, 46, 26)
	m.record("INFO", tr("已连接本机控制接口", "Connected to the local control interface"))
	press(m, tcell.KeyRune, '7')
	m.draw(s)
	if !strings.Contains(screenText(s), "界面语言") {
		t.Fatal("Chinese settings did not show the language row")
	}
	press(m, tcell.KeyEnter, 0)
	m.draw(s)
	if screen := screenText(s); !strings.Contains(screen, "简体中文") || !strings.Contains(screen, "English") {
		t.Fatalf("language menu did not show both choices:\n%s", screen)
	}
	press(m, tcell.KeyDown, 0)
	press(m, tcell.KeyEnter, 0)
	m.draw(s)
	if screen := screenText(s); !strings.Contains(screen, "[7 Settings]") || !strings.Contains(screen, "Interface language · Saved") {
		t.Fatalf("English did not appear immediately:\n%s", screen)
	}
	prefs, err := loadPreferences(m.host.dir, chinese)
	if err != nil || prefs.Language != english {
		t.Fatalf("reopening preferences loaded %q, %v", prefs.Language, err)
	}
	if _, err := os.Stat(filepath.Join(m.host.dir, "config", "core.ini")); !os.IsNotExist(err) {
		t.Fatalf("switching language unexpectedly touched the identity: %v", err)
	}
	press(m, tcell.KeyRune, '6')
	if rows := m.rows(); len(rows) < 2 || rows[1].info != "Connected to the local control interface" {
		t.Fatalf("activity from before the language change: %+v", rows)
	}
	press(m, tcell.KeyF1, 0)
	m.draw(s)
	if !strings.Contains(screenText(s), "Gullix keyboard shortcuts") {
		t.Fatal("help did not switch to English")
	}
	press(m, tcell.KeyEsc, 0)
	press(m, tcell.KeyRune, ':')
	for _, r := range "Language" {
		press(m, tcell.KeyRune, r)
	}
	m.draw(s)
	if !strings.Contains(screenText(s), "Interface language") {
		t.Fatal("English command search did not find the language action")
	}
	press(m, tcell.KeyEsc, 0)
	if err := m.parseCommand(":language de"); err != nil {
		t.Fatal(err)
	}
	if m.prefs.Language != english || m.notice.render(english) != "Enter zh-CN or en" {
		t.Fatalf("unsupported language was accepted: %q, %s", m.prefs.Language, m.notice.render(english))
	}
	if err := m.parseCommand(":language zh-CN"); err != nil {
		t.Fatal(err)
	}
	prefs, err = loadPreferences(m.host.dir, english)
	if err != nil || prefs.Language != chinese || m.prefs.Language != chinese {
		t.Fatalf("Chinese preference did not override the installer default: %q, %v", prefs.Language, err)
	}
}

func TestLanguagePreferenceFallback(t *testing.T) {
	for _, tc := range []struct {
		name, config   string
		fallback, want language
	}{
		{"new portable profile", "", "", chinese},
		{"English installer default", "", english, english},
		{"legacy preferences", "{\"layout\":\"stack\"}", chinese, chinese},
		{"unsupported saved language", "{\"language\":\"de\"}", chinese, chinese},
		{"saved choice takes precedence", "{\"language\":\"en\"}", chinese, english},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.config != "" {
				config := filepath.Join(dir, "config")
				if err := os.Mkdir(config, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(config, "tui.json"), []byte(tc.config), 0600); err != nil {
					t.Fatal(err)
				}
			}
			prefs, err := loadPreferences(dir, tc.fallback)
			if err != nil || prefs.Language != tc.want {
				t.Fatalf("loaded language %q, want %q: %v", prefs.Language, tc.want, err)
			}
			if tc.name == "legacy preferences" && prefs.Layout != "stack" {
				t.Fatalf("legacy layout was lost: %q", prefs.Layout)
			}
		})
	}
}

type approvalRecorder struct {
	pb.CoreEngineClient
	blocks chan *pb.SetPeerBlockRequest
}

func (r approvalRecorder) SetPeerBlock(_ context.Context, req *pb.SetPeerBlockRequest, _ ...grpc.CallOption) (*pb.BaseResponse, error) {
	r.blocks <- req
	return &pb.BaseResponse{Success: true}, nil
}

type permissionRecorder struct {
	pb.CoreEngineClient
	updates chan *pb.SetPeerPermissionRequest
}

func (r permissionRecorder) GetPeerPermissions(_ context.Context, _ *pb.GetPeerPermissionsRequest, _ ...grpc.CallOption) (*pb.GetPeerPermissionsResponse, error) {
	return &pb.GetPeerPermissionsResponse{Grants: []*pb.PeerPermissionGrant{
		{Capability: "tun.join"},
	}}, nil
}

func (r permissionRecorder) SetPeerPermission(_ context.Context, req *pb.SetPeerPermissionRequest, _ ...grpc.CallOption) (*pb.BaseResponse, error) {
	r.updates <- req
	return &pb.BaseResponse{Success: true}, nil
}

func TestTrustedDeviceMenuCanDisallowTUN(t *testing.T) {
	_, m := simulatedTerminal(t, 100, 26)
	key := strings.Repeat("a", 64)
	m.prefs.Language = english
	m.tabs[devicesPage] = 2
	m.snapshot = &snapshot{config: &pb.AppConfigDTO{Whitelist: map[string]string{key: "Test peer"}}}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	t.Cleanup(func() { cancel(); m.workers.Wait() })
	stub := permissionRecorder{updates: make(chan *pb.SetPeerPermissionRequest, 1)}
	m.ctx, m.updates = ctx, make(chan update, 1)
	m.client = &control{CoreEngineClient: stub, ctx: ctx}
	m.deviceRows()[0].choices[0].run()
	select {
	case change := <-m.updates:
		m.receive(change)
	case <-ctx.Done():
		t.Fatal("permission menu did not load")
	}
	if m.overlay == nil || m.overlay.kind != "menu" {
		t.Fatal("permission menu is missing")
	}
	if len(m.overlay.choices) != 1 || m.overlay.choices[0].label != "Disallow TUN networking" {
		t.Fatal("the peer permission menu should only offer the TUN toggle")
	}
	press(m, tcell.KeyEnter, 0)
	if m.overlay == nil || m.overlay.kind != "confirm" {
		t.Fatal("revocation needs confirmation")
	}
	press(m, tcell.KeyEnter, 0)
	select {
	case req := <-stub.updates:
		if !req.GetRemove() || req.GetPublicKey() != key || req.GetCapability() != "tun.join" {
			t.Fatalf("unexpected revocation: %v", req)
		}
	case <-ctx.Done():
		t.Fatal("revocation did not reach the core")
	}
}

type forwardingBlocklistRecorder struct {
	pb.CoreEngineClient
	addresses []string
	updates   chan *pb.ForwardBlockedAddresses
}

func (r forwardingBlocklistRecorder) GetForwardBlockedAddresses(_ context.Context, _ *pb.NullRequest, _ ...grpc.CallOption) (*pb.ForwardBlockedAddresses, error) {
	return &pb.ForwardBlockedAddresses{Addresses: r.addresses}, nil
}

func (r forwardingBlocklistRecorder) SetForwardBlockedAddresses(_ context.Context, req *pb.ForwardBlockedAddresses, _ ...grpc.CallOption) (*pb.BaseResponse, error) {
	r.updates <- req
	return &pb.BaseResponse{Success: true}, nil
}

func TestForwardBlocklistSettingsLoadsAndSavesAddresses(t *testing.T) {
	_, m := simulatedTerminal(t, 100, 26)
	m.prefs.Language = english
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	t.Cleanup(func() { cancel(); m.workers.Wait() })
	stub := forwardingBlocklistRecorder{
		addresses: []string{"192.0.2.0/24", "2001:db8::1"},
		updates:   make(chan *pb.ForwardBlockedAddresses, 1),
	}
	m.ctx, m.updates = ctx, make(chan update, 1)
	m.client = &control{CoreEngineClient: stub, ctx: ctx}
	rows := m.settingsRows()
	index := slices.IndexFunc(rows, func(r row) bool { return r.id == "forward-blocklist" })
	if index < 0 {
		t.Fatal("the forwarding address blocklist is missing from settings")
	}
	m.choose(rows[index])
	select {
	case change := <-m.updates:
		m.receive(change)
	case <-ctx.Done():
		t.Fatal("the forwarding address blocklist did not load")
	}
	if m.overlay == nil || m.overlay.kind != "menu" {
		t.Fatal("the forwarding address blocklist menu is missing")
	}
	press(m, tcell.KeyEnter, 0)
	if m.overlay == nil || m.overlay.kind != "form" || !slices.Equal(m.overlay.values, []string{"192.0.2.0/24, 2001:db8::1"}) {
		t.Fatal("the blocklist editor did not load the existing addresses")
	}
	for _, r := range "，198.51.100.2" {
		press(m, tcell.KeyRune, r)
	}
	press(m, tcell.KeyEnter, 0)
	press(m, tcell.KeyEnter, 0)
	select {
	case req := <-stub.updates:
		if !slices.Equal(req.GetAddresses(), []string{"192.0.2.0/24", "2001:db8::1", "198.51.100.2"}) {
			t.Fatalf("unexpected blocklist update: %v", req.GetAddresses())
		}
	case <-ctx.Done():
		t.Fatal("the forwarding address blocklist update did not reach the core")
	}
}

func TestEnglishApprovalChoicesPreserveDecisions(t *testing.T) {
	for _, tc := range []struct {
		label          string
		confirm        bool
		allow, trust   bool
		block, timeout bool
	}{
		{label: "Accept once", allow: true},
		{label: "Trust and accept", confirm: true, allow: true, trust: true},
		{label: "Deny"},
		{label: "Block for five minutes", block: true, timeout: true},
		{label: "Block permanently", confirm: true, block: true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			_, m := simulatedTerminal(t, 100, 26)
			if err := m.parseCommand(":language en"); err != nil || m.prefs.Language != english {
				t.Fatalf("switch to English: %v, language %q", err, m.prefs.Language)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			t.Cleanup(func() { cancel(); m.workers.Wait() })
			stub := approvalRecorder{blocks: make(chan *pb.SetPeerBlockRequest, 1)}
			m.ctx, m.updates = ctx, make(chan update, 1)
			m.client = &control{CoreEngineClient: stub, ctx: ctx}
			m.approvalPipe = &approvalPipe{ctx: ctx, requests: make(chan approvalRequest, 1)}
			const id, name = "request-1", "Example device"
			key := strings.Repeat("a", 64)
			m.pending[id] = &pb.ConnEvent{CorrId: id, ExpiresAtUnixMs: time.Now().Add(time.Minute).UnixMilli(), Meta: map[string]string{"pub_key": key, "name": name}}
			choices := m.approvalRows()[0].choices
			pos := slices.IndexFunc(choices, func(c choice) bool { return c.label == tc.label })
			if pos < 0 {
				t.Fatalf("missing English choice %q", tc.label)
			}
			choices[pos].run()
			if (m.overlay != nil) != tc.confirm {
				t.Fatal("confirmation requirement changed")
			}
			if tc.confirm {
				press(m, tcell.KeyEnter, 0)
			}
			select {
			case req := <-m.approvalPipe.requests:
				req.sent <- nil
				if tc.block || req.decision.GetCorrId() != id || req.decision.GetAllow() != tc.allow || req.decision.GetWrite() != tc.trust {
					t.Fatalf("unexpected decision: %+v", req.decision)
				}
			case req := <-stub.blocks:
				if !tc.block || req.GetPublicKey() != key || req.GetLabel() != name || req.GetTemporary() != tc.timeout || req.GetRemove() {
					t.Fatalf("unexpected block: %+v", req)
				}
			case <-ctx.Done():
				t.Fatal("the approval produced no decision or block")
			}
			select {
			case change := <-m.updates:
				m.receive(change)
				if m.pending[id] != nil || !strings.Contains(m.notice.render(english), "Submitted") {
					t.Fatalf("approval did not complete: %s", m.notice.render(english))
				}
			case <-ctx.Done():
				t.Fatal("the approval did not complete")
			}
		})
	}
}

func TestApprovalUpdatesAreScopedToTheirStream(t *testing.T) {
	_, m := simulatedTerminal(t, 100, 26)
	c, old := &control{}, &control{}
	m.client = c
	a, b := &approvalPipe{}, &approvalPipe{}
	m.receive(update{c, approvalState{pipe: a}})
	request := &pb.ConnEvent{CorrId: "one", ExpiresAtUnixMs: time.Now().Add(time.Minute).UnixMilli(), Meta: map[string]string{"pub_key": strings.Repeat("a", 64), "name": "Test node"}}
	m.receive(update{c, approvalState{a, request}})
	if len(m.pending) != 1 {
		t.Fatal("valid request was not displayed")
	}
	rows := m.approvalRows()
	if len(rows) != 1 || len(rows[0].choices) != 5 {
		t.Fatal("expected all five choices")
	}
	m.receive(update{c, approvalState{pipe: b}})
	m.receive(update{c, approvalState{a, request}})
	m.receive(update{old, approvalState{b, request}})
	if len(m.pending) != 0 {
		t.Fatal("stale stream repopulated the approval queue")
	}
	m.receive(update{c, approvalState{b, request}})
	m.tick(time.Now().Add(2 * time.Minute))
	if len(m.pending) != 0 {
		t.Fatal("expired approval remained visible")
	}
}

func TestPreferencesAndQuotedCommands(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "config"), 0700); err != nil {
		t.Fatal(err)
	}
	p, err := loadPreferences(dir, chinese)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = applyPreference(p, "overview", []string{"core", "down"})
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = applyPreference(p, "overview", []string{"activity", "toggle"})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.save(dir); err != nil {
		t.Fatal(err)
	}
	p.Layout = "stack"
	if err = p.save(dir); err != nil {
		t.Fatal(err)
	}
	p, err = loadPreferences(dir, chinese)
	if err != nil || p.Cards[0] != "network" || !p.HiddenCards["activity"] || p.Layout != "stack" {
		t.Fatalf("reopen: %+v, %v", p, err)
	}
	args, err := splitCommand(`forward udp 127.0.0.1 "Office DNS" 53|54`)
	if err != nil || !slices.Equal(args, []string{"forward", "udp", "127.0.0.1", "Office DNS", "53|54"}) {
		t.Fatalf("parse: %q, %v", args, err)
	}
	if got := crop("网络拓扑", 5); got != "网络…" {
		t.Fatalf("unexpected grapheme clipping: %q", got)
	}
}

type legacyCore struct {
	pb.CoreEngineClient
	dialed bool
}

func (*legacyCore) GetViewInfo(context.Context, *pb.NullRequest, ...grpc.CallOption) (*pb.GetViewInfoResponse, error) {
	return &pb.GetViewInfoResponse{}, nil
}
func (c *legacyCore) Connect(context.Context, *pb.ConnectRequest, ...grpc.CallOption) (*pb.BaseResponse, error) {
	c.dialed = true
	return nil, errors.New("unexpected connection")
}

func TestPinnedAddressNeverFallsBackOnLegacyCore(t *testing.T) {
	old := &legacyCore{}
	_, err := execute(context.Background(), nil, &control{CoreEngineClient: old}, "connect", []string{"127.0.0.1:5502", strings.Repeat("a", 64)})
	if err == nil || old.dialed {
		t.Fatal("legacy core was allowed to attempt a pinned connection")
	}
}

func TestManagedCoreOwnershipAndCertificateRotation(t *testing.T) {
	binary := os.Getenv("GULLIX_TEST_BINARY")
	if binary == "" {
		t.Skip("set GULLIX_TEST_BINARY for process integration")
	}
	dir := t.TempDir()
	if _, err := desktopinit.Create(dir, "Terminal-Smoke"); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, port := listener.Addr().String(), udp.LocalAddr().(*net.UDPAddr).Port
	_ = listener.Close()
	_ = udp.Close()
	config := filepath.Join(dir, "config", "core.ini")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), "127.0.0.1:9000", address, 1)
	text = strings.Replace(text, "listenPort = 5502", "listenPort = "+strconv.Itoa(port), 1)
	if err = os.WriteFile(config, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	host := &localCore{dir: dir, binary: binary}
	other := &localCore{dir: dir, binary: binary}
	start := func() {
		t.Helper()
		if err := host.start(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	stop := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := host.stop(ctx); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(stop)
	start()
	certPath := filepath.Join(dir, "config", "control-cert.pem")
	readCert := func() string {
		t.Helper()
		data, err := os.ReadFile(certPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	before := readCert()
	if err := other.start(context.Background()); err == nil || other.owned() {
		t.Fatal("a second terminal attempted to take ownership")
	}
	if err := other.stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readCert() != before {
		t.Fatal("duplicate launch replaced the live control certificate")
	}
	stop()
	start()
	if readCert() == before {
		t.Fatal("restarted core reused the previous runtime certificate")
	}
	child := host.child.Load()
	_ = child.owner.Close()
	select {
	case <-child.done:
		if child.err != nil {
			t.Fatal(child.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("core did not exit after parent pipe closed")
	}
}
