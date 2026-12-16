package JettyNat

import (
	"context"
	"core/jetty_grpc"
	"google.golang.org/grpc"
	"os"
	"strings"
	"testing"
	"time"
)

type tunConsentClient struct {
	jetty_grpc.ControlServiceClient
	consent bool
	calls   int
}

func (c *tunConsentClient) DoTunMode(context.Context, *jetty_grpc.BaseRespown, ...grpc.CallOption) (*jetty_grpc.BaseRespown, error) {
	c.calls++
	return &jetty_grpc.BaseRespown{Success: c.consent}, nil
}
func TestTunRequiresBothConsentsAndDisablesOnlyOverlay(t *testing.T) {
	t.Chdir(t.TempDir())
	old := NatInfoMgr
	defer func() { NatInfoMgr = old }()
	peerKey := strings.Repeat("a", 64)
	cfg := &AppConfig{Whitelist: map[string]string{peerKey: "test-peer"}}
	m := &NatInfoManager{Config: cfg, jetty: map[string]*Info{}}
	NatInfoMgr = m
	remote := &tunConsentClient{}
	info := &Info{Name: "我的Windows电脑#panda", PublicKey: peerKey, ctx: context.Background(), grpcClient: remote, Status: "Online"}
	if err := info.StartTunMode(); err == nil || remote.calls != 0 {
		t.Fatal("local consent bypassed")
	}
	cfg.Tun.On = true
	if err := cfg.SetTunPermission(peerKey, false); err != nil {
		t.Fatal(err)
	}
	if err := info.StartTunMode(); err == nil || remote.calls != 0 {
		t.Fatal("TUN denial reached the remote peer")
	}
	if err := cfg.SetTunPermission(peerKey, true); err != nil {
		t.Fatal(err)
	}
	if err := info.StartTunMode(); err == nil || remote.calls != 1 {
		t.Fatal("remote consent bypassed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	info.tun = &Tun{tunAddr: "10.240.1.2", ctx: ctx, cancel: cancel}
	m.jetty[info.PublicKey] = info
	m.ApplyTunEnabled(false)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("overlay not cancelled")
	}
	if info.tun != nil || info.GetStatus() != "Online" || len(m.GetAllConnections()) != 1 {
		t.Fatal("disable affected peer connection or stale TUN status")
	}
	if got := info.tunHostName(); strings.ContainsAny(got, "# ") || got != "gx-"+strings.Repeat("a", 32)+".gullix" {
		t.Fatal("unsafe network alias", got)
	}
}
func TestDesktopTunSettingsPersistAndPreserveIdentity(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	os.MkdirAll("config", 0700)
	os.WriteFile(ConfigPath, []byte(startupConfigText(t)), 0600)
	before, err := LoadConfig(ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveDesktopName("改名电脑"); err != nil {
		t.Fatal(err)
	}
	on := true
	if err := SaveDesktopSettings("", &on); err != nil {
		t.Fatal(err)
	}
	after, err := LoadConfig(ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !after.TunEnabled() || before.Key != after.Key || after.Common.Name != "改名电脑" {
		t.Fatal("TUN settings lost name or identity")
	}
	on = false
	if err := SaveDesktopSettings(before.Common.Name, &on); err != nil {
		t.Fatal(err)
	}
	after, err = LoadConfig(ConfigPath)
	if err != nil || after.TunEnabled() {
		t.Fatal("TUN switch not disabled", err)
	}
}
