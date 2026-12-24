//go:build linux || android

package main

import (
	"encoding/json"
	"testing"
)

func TestControllerAddressFollowsKnownLiveBind(t *testing.T) {
	for _, address := range []string{"127.0.0.1:17986", "192.168.0.1:17986"} {
		data, _ := json.Marshal(map[string]any{"experimental": map[string]any{"clash_api": map[string]any{"external_controller": address}}})
		got, err := controllerAddress(data)
		if err != nil || got != address {
			t.Fatalf("bind %s: %s %v", address, got, err)
		}
	}
	for _, address := range []string{"8.8.8.8:17986", "192.168.0.2:17986", "192.168.0.1:80", "127.0.0.1:17986@evil.example", ""} {
		data, _ := json.Marshal(map[string]any{"experimental": map[string]any{"clash_api": map[string]any{"external_controller": address}}})
		if _, err := controllerAddress(data); err == nil {
			t.Fatalf("untrusted controller accepted: %q", address)
		}
	}
}
