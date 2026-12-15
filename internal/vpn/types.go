package vpn

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type Settings struct {
	CertificateFile string `json:"certificate_file,omitempty"`
	KeyFile         string `json:"key_file,omitempty"`
	RealityDest     string `json:"reality_dest,omitempty"`
	RealityNames    string `json:"reality_server_names,omitempty"`
	RealityKey      string `json:"reality_private_key,omitempty"`
	RealityShortID  string `json:"reality_short_id,omitempty"`
}

type Service struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Network  string `json:"network"`
	Security string `json:"security"`
	Port     int    `json:"port"`
	Flow     string `json:"flow,omitempty"`
	Path     string `json:"path,omitempty"`
}

type User struct {
	Name     string     `json:"name"`
	UUID     string     `json:"uuid"`
	Password string     `json:"password"`
	Expires  *time.Time `json:"expires,omitempty"`
}

type State struct {
	Version  int       `json:"version"`
	Settings Settings  `json:"settings"`
	Services []Service `json:"services"`
	Users    []User    `json:"users"`
}

func DefaultServices() []Service {
	return []Service{
		{Name: "vless-tls-443", Protocol: "vless", Network: "tcp", Security: "tls", Port: 443, Flow: "xtls-rprx-vision"},
		{Name: "vmess-clear-80", Protocol: "vmess", Network: "tcp", Security: "none", Port: 80},
		{Name: "vmess-ws-tls-8443", Protocol: "vmess", Network: "ws", Security: "tls", Port: 8443, Path: "/vpn"},
		{Name: "vless-reality-2053", Protocol: "vless", Network: "tcp", Security: "reality", Port: 2053, Flow: "xtls-rprx-vision"},
		{Name: "vless-httpupgrade-tls-2083", Protocol: "vless", Network: "httpupgrade", Security: "tls", Port: 2083, Path: "/vpn"},
	}
}

func (s Service) Validate(settings Settings) error {
	if strings.TrimSpace(s.Name) == "" || strings.ContainsAny(s.Name, " \t\r\n") {
		return fmt.Errorf("service name must be non-empty and contain no whitespace")
	}
	if s.Port < 1 || s.Port > 65535 {
		return fmt.Errorf("service %q has invalid port %d", s.Name, s.Port)
	}
	switch s.Protocol {
	case "vless", "vmess", "trojan":
	default:
		return fmt.Errorf("service %q: protocol must be vless, vmess, or trojan", s.Name)
	}
	switch s.Network {
	case "tcp", "ws", "httpupgrade":
	default:
		return fmt.Errorf("service %q: network must be tcp, ws, or httpupgrade", s.Name)
	}
	switch s.Security {
	case "none", "tls", "reality":
	default:
		return fmt.Errorf("service %q: security must be none, tls, or reality", s.Name)
	}
	if s.Security == "tls" && (settings.CertificateFile == "" || settings.KeyFile == "") {
		return fmt.Errorf("service %q uses TLS but certificate and key files are not configured", s.Name)
	}
	if s.Security == "reality" {
		if s.Protocol != "vless" || s.Network != "tcp" {
			return fmt.Errorf("service %q: Reality requires VLESS over TCP", s.Name)
		}
		if settings.RealityDest == "" || settings.RealityNames == "" || settings.RealityKey == "" || settings.RealityShortID == "" {
			return fmt.Errorf("service %q uses Reality but Reality settings are incomplete", s.Name)
		}
		if len(settings.RealityShortID)%2 != 0 {
			return fmt.Errorf("service %q: Reality short ID must contain an even number of hexadecimal characters", s.Name)
		}
		if len(settings.RealityShortID) > 16 {
			return fmt.Errorf("service %q: Reality short ID cannot exceed 8 bytes", s.Name)
		}
		if len(NormalizeRealityNames(settings.RealityNames)) == 0 {
			return fmt.Errorf("service %q: at least one Reality server name is required", s.Name)
		}
		for _, r := range settings.RealityShortID {
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return fmt.Errorf("service %q: Reality short ID must be hexadecimal", s.Name)
			}
		}
	}
	if s.Flow != "" && (s.Protocol != "vless" || s.Security == "none" || s.Network != "tcp") {
		return fmt.Errorf("service %q: flow is supported only for VLESS with TLS or Reality", s.Name)
	}
	if s.Flow != "" && s.Flow != "xtls-rprx-vision" {
		return fmt.Errorf("service %q: only the current xtls-rprx-vision flow is supported", s.Name)
	}
	if s.Network != "tcp" && !strings.HasPrefix(s.Path, "/") {
		return fmt.Errorf("service %q: %s transport path must start with /", s.Name, s.Network)
	}
	if strings.ContainsAny(s.Path, "\r\n") {
		return fmt.Errorf("service %q: path cannot contain newlines", s.Name)
	}
	if s.Security != "tls" && s.Security != "reality" && s.Flow != "" {
		return fmt.Errorf("service %q: flow requires TLS or Reality security", s.Name)
	}
	if s.Security == "reality" && s.Flow != "xtls-rprx-vision" {
		return fmt.Errorf("service %q: Reality requires xtls-rprx-vision", s.Name)
	}
	if s.Security == "reality" {
		host, port, err := net.SplitHostPort(settings.RealityDest)
		if err != nil || host == "" {
			return fmt.Errorf("service %q: Reality destination must include a host and port (for example host:443)", s.Name)
		}
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return fmt.Errorf("service %q: Reality destination has an invalid port", s.Name)
		}
	}
	return nil
}
