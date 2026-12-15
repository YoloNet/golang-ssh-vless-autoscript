package vpn

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testSettings() Settings {
	return Settings{
		CertificateFile: "/etc/yolonet-vpn/tls.crt",
		KeyFile:         "/etc/yolonet-vpn/tls.key",
		RealityDest:     "example.org:443",
		RealityNames:    "example.org, www.example.org",
		RealityKey:      "reality-private-key",
		RealityShortID:  "a1b2c3d4",
	}
}

func TestInitAndUserLifecycle(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, testSettings()); err != nil {
		t.Fatal(err)
	}
	user, err := AddUser(dir, "alice", "2030-05-04")
	if err != nil {
		t.Fatal(err)
	}
	if user.UUID == "" || user.Password == "" || user.Expires == nil {
		t.Fatalf("AddUser returned incomplete user: %+v", user)
	}
	updated, err := EditUser(dir, "alice", "alice2", true)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "alice2" || updated.UUID == user.UUID || updated.Password == user.Password {
		t.Fatalf("EditUser did not rename/reset credentials: %+v", updated)
	}
	if err := SetExpiry(dir, "alice2", "never"); err != nil {
		t.Fatal(err)
	}
	state, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Users) != 1 || state.Users[0].Expires != nil {
		t.Fatalf("unexpected state after set-expiry: %+v", state.Users)
	}
	if err := DeleteUser(dir, "alice2"); err != nil {
		t.Fatal(err)
	}
	state, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Users) != 0 {
		t.Fatalf("user was not deleted: %+v", state.Users)
	}

	info, err := os.Stat(filepath.Join(dir, stateFileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("state file permissions = %04o, want 0600", got)
	}
}

func TestRenderXrayConfigIncludesProfilesAndExpiresUsers(t *testing.T) {
	state := State{
		Version:  1,
		Settings: testSettings(),
		Services: DefaultServices(),
		Users: []User{
			{Name: "active", UUID: "uuid-active", Password: "pw-active"},
			{Name: "expires-today", UUID: "uuid-today", Password: "pw-today", Expires: mustParseDate(t, "2030-05-04")},
			{Name: "expired", UUID: "uuid-expired", Password: "pw-expired", Expires: mustParseDate(t, "2030-05-03")},
		},
	}
	now := time.Date(2030, 5, 4, 15, 0, 0, 0, time.UTC)
	data, err := RenderXray(state, now)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Inbounds []struct {
			Port           int            `json:"port"`
			Protocol       string         `json:"protocol"`
			StreamSettings map[string]any `json:"streamSettings"`
			Settings       struct {
				Users []map[string]any `json:"users"`
			} `json:"settings"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("generated invalid JSON: %v", err)
	}
	if len(config.Inbounds) != len(DefaultServices()) {
		t.Fatalf("got %d inbounds, want %d", len(config.Inbounds), len(DefaultServices()))
	}
	methods := map[int]string{}
	for _, inbound := range config.Inbounds {
		method, _ := inbound.StreamSettings["method"].(string)
		methods[inbound.Port] = method
		if inbound.Port == 443 && inbound.Protocol != "vless" {
			t.Errorf("443 inbound protocol = %q, want vless", inbound.Protocol)
		}
		for _, client := range inbound.Settings.Users {
			if client["email"] == "expired@"+defaultServiceName(inbound.Port) {
				t.Errorf("expired user present on port %d", inbound.Port)
			}
		}
		if len(inbound.Settings.Users) != 2 {
			t.Errorf("port %d has %d users, want today and active only", inbound.Port, len(inbound.Settings.Users))
		}
	}
	if methods[443] != "raw" || methods[80] != "raw" || methods[8443] != "websocket" || methods[2083] != "httpupgrade" {
		t.Errorf("unexpected current Xray transport methods: %#v", methods)
	}
	if !bytes.Contains(data, []byte(`"method": "httpupgrade"`)) || !bytes.Contains(data, []byte(`"security": "reality"`)) {
		t.Fatal("generated config is missing HTTPUpgrade or Reality transport")
	}
	if !bytes.Contains(data, []byte(`"target": "example.org:443"`)) {
		t.Fatal("generated Reality config is missing its target")
	}
}

func TestServiceValidationRejectsPortlessRealityAndInvalidFlow(t *testing.T) {
	settings := testSettings()
	settings.RealityDest = "example.org"
	if err := (Service{Name: "reality", Protocol: "vless", Network: "tcp", Security: "reality", Port: 443, Flow: "xtls-rprx-vision"}).Validate(settings); err == nil {
		t.Fatal("expected portless Reality destination to fail validation")
	}
	settings = testSettings()
	if err := (Service{Name: "flow-ws", Protocol: "vless", Network: "ws", Security: "tls", Port: 443, Flow: "xtls-rprx-vision", Path: "/vpn"}).Validate(settings); err == nil {
		t.Fatal("expected Vision flow on WebSocket transport to fail validation")
	}
}

func TestAddServiceRejectsDuplicatePort(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, testSettings()); err != nil {
		t.Fatal(err)
	}
	service := Service{Name: "new-vmess", Protocol: "vmess", Network: "tcp", Security: "tls", Port: 9443}
	if err := AddService(dir, service); err != nil {
		t.Fatal(err)
	}
	service.Name = "conflicting-service"
	if err := AddService(dir, service); err == nil {
		t.Fatal("expected duplicate port to fail")
	}
	state, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Services) != len(DefaultServices())+1 {
		t.Fatalf("conflicting service was persisted: %d services", len(state.Services))
	}
}

func TestExpireUsersOnlyChangesConfigWhenAUserExpires(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, testSettings()); err != nil {
		t.Fatal(err)
	}
	if _, err := AddUser(dir, "alice", "2030-05-03"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 5, 4, 0, 5, 0, 0, time.UTC)
	changed, err := ExpireUsers(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected expired account removal to change Xray config")
	}
	changed, err = ExpireUsers(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("expected repeated expiry run to leave Xray config unchanged")
	}
}

func TestGenerateRealityKeyPair(t *testing.T) {
	privateValue, publicValue, err := GenerateRealityKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	privateBytes, err := base64.RawURLEncoding.DecodeString(privateValue)
	if err != nil {
		t.Fatalf("private key is not URL-safe base64: %v", err)
	}
	publicBytes, err := base64.RawURLEncoding.DecodeString(publicValue)
	if err != nil {
		t.Fatalf("public key is not URL-safe base64: %v", err)
	}
	privateKey, err := ecdh.X25519().NewPrivateKey(privateBytes)
	if err != nil {
		t.Fatalf("invalid X25519 private key: %v", err)
	}
	if !bytes.Equal(privateKey.PublicKey().Bytes(), publicBytes) {
		t.Fatal("public key does not correspond to private key")
	}
}

func mustParseDate(t *testing.T, value string) *time.Time {
	t.Helper()
	date, err := parseExpiry(value)
	if err != nil {
		t.Fatal(err)
	}
	return &date
}

func defaultServiceName(port int) string {
	for _, service := range DefaultServices() {
		if service.Port == port {
			return service.Name
		}
	}
	return ""
}
