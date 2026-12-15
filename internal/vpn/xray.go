package vpn

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func RenderXray(state State, now time.Time) ([]byte, error) {
	inbounds := make([]map[string]any, 0, len(state.Services))
	for _, service := range state.Services {
		if err := service.Validate(state.Settings); err != nil {
			return nil, err
		}
		clients := make([]map[string]any, 0, len(state.Users))
		for _, user := range state.Users {
			if expired(user, now) {
				continue
			}
			client := map[string]any{"email": user.Name + "@" + service.Name}
			switch service.Protocol {
			case "vless":
				client["id"] = user.UUID
				if service.Flow != "" {
					client["flow"] = service.Flow
				}
			case "vmess":
				client["id"] = user.UUID
			case "trojan":
				client["password"] = user.Password
			}
			clients = append(clients, client)
		}

		settings := map[string]any{"users": clients}
		switch service.Protocol {
		case "vless":
			settings["decryption"] = "none"
		}
		stream := map[string]any{"method": transportMethod(service.Network), "security": service.Security}
		switch service.Network {
		case "ws":
			stream["wsSettings"] = map[string]any{"path": service.Path}
		case "httpupgrade":
			stream["httpupgradeSettings"] = map[string]any{"path": service.Path}
		}
		switch service.Security {
		case "tls":
			alpn := []string{"h2", "http/1.1"}
			if service.Network != "tcp" {
				alpn = []string{"http/1.1"}
			}
			stream["tlsSettings"] = map[string]any{
				"alpn": alpn,
				"certificates": []map[string]string{{
					"certificateFile": state.Settings.CertificateFile,
					"keyFile":         state.Settings.KeyFile,
				}},
			}
		case "reality":
			stream["realitySettings"] = map[string]any{
				"show":        false,
				"target":      state.Settings.RealityDest,
				"serverNames": NormalizeRealityNames(state.Settings.RealityNames),
				"privateKey":  state.Settings.RealityKey,
				"shortIds":    []string{state.Settings.RealityShortID},
			}
		}
		inbounds = append(inbounds, map[string]any{
			"tag":            service.Name,
			"listen":         "0.0.0.0",
			"port":           service.Port,
			"protocol":       service.Protocol,
			"settings":       settings,
			"streamSettings": stream,
		})
	}
	config := map[string]any{
		"log":      map[string]string{"loglevel": "warning"},
		"inbounds": inbounds,
		"outbounds": []map[string]string{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "blocked"},
		},
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode Xray config: %w", err)
	}
	return append(data, '\n'), nil
}

func transportMethod(network string) string {
	switch network {
	case "tcp":
		return "raw"
	case "ws":
		return "websocket"
	default:
		return network
	}
}

func WriteXrayConfig(dir string, state State) error {
	return WriteXrayConfigAt(dir, state, time.Now())
}

func WriteXrayConfigAt(dir string, state State, now time.Time) error {
	data, err := RenderXray(state, now)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, configName)
	if err := atomicWrite(path, data, 0640); err != nil {
		return fmt.Errorf("write Xray config: %w", err)
	}
	return nil
}

func PrintUsers(users []User, now time.Time) string {
	var b strings.Builder
	fmt.Fprintln(&b, "NAME\tSTATUS\tEXPIRES")
	for _, user := range users {
		status, expiry := "active", "never"
		if expired(user, now) {
			status = "expired"
		}
		if user.Expires != nil {
			expiry = user.Expires.Format("2006-01-02")
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", user.Name, status, expiry)
	}
	return b.String()
}

func ConfigPath(dir string) string {
	return filepath.Join(dir, configName)
}
