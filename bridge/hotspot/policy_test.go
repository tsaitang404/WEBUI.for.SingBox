package hotspot

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

const sample = `{
 "outbounds":[{"type":"selector","tag":"default-egress","outbounds":["silk","soul","direct"],"default":"silk"},{"type":"direct","tag":"direct"},{"type":"trojan","tag":"silk","server":"1.1.1.1","server_port":443,"password":"silk-test-only","tls":{"enabled":true,"server_name":"silk.example.net","alpn":["h2","http/1.1"]}},{"type":"trojan","tag":"soul","server":"9.9.9.9","server_port":8443,"password":"soul-test-only","tls":{"enabled":true,"server_name":"soul.example.net","alpn":["h2","http/1.1"]}}],
 "route":{"final":"default-egress","rules":[{"domain_suffix":["openai.com","chatgpt.com"],"action":"route","outbound":"soul"},{"ip_is_private":true,"action":"route","outbound":"direct"},{"rule_set":["geoip-cn"],"action":"route","outbound":"direct"}]},
 "dns":{"final":"dns-tunnel"},"experimental":{"clash_api":{"secret":"controller-test-only"}}}`

func TestViewNeverLeaksSecretsAndUnchangedSaveDoesNotRestart(t *testing.T) {
	data := []byte(sample)
	s, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	if bytes.Contains(b, []byte("test-only")) || bytes.Contains(b, []byte("password")) {
		t.Fatal("read exposed a secret")
	}
	if _, changed, err := Change(data, s.Edit); err != nil || changed {
		t.Fatalf("unchanged save: changed=%v err=%v", changed, err)
	}
}

func TestCustomRulePreservesFixedRulesAndWritesActualConfig(t *testing.T) {
	data := []byte(sample)
	s, _ := Read(data)
	s.Rules = []Rule{{"example.net", "silk"}}
	newData, changed, err := Change(data, s.Edit)
	if err != nil || !changed {
		t.Fatalf("change: changed=%v err=%v", changed, err)
	}
	got, err := Read(newData)
	if err != nil || len(got.Rules) != 1 || got.Rules[0] != s.Rules[0] || got.Revision == s.Revision {
		t.Fatal("cannot read the applied policy")
	}
	for _, v := range [][]byte{[]byte("silk-test-only"), []byte("controller-test-only"), []byte("dns-tunnel")} {
		if !bytes.Contains(newData, v) {
			t.Fatal("unowned configuration changed")
		}
	}
	var root obj
	_ = json.Unmarshal(newData, &root)
	r := sequence(object(root["route"])["rules"])
	if len(r) != 4 || text(object(r[0])["outbound"]) != "soul" || text(object(r[2])["type"]) != "logical" || object(r[3])["rule_set"] == nil {
		t.Fatal("managed rule order is wrong")
	}
}

func TestRejectStaleProtectedAndUnsafeEdits(t *testing.T) {
	data := []byte(sample)
	s, _ := Read(data)
	stale := s.Edit
	stale.Revision = "stale"
	if _, _, err := Change(data, stale); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted stale edit")
	}
	s.Rules = []Rule{{"api.openai.com", "direct"}}
	if _, _, err := Change(data, s.Edit); err == nil {
		t.Fatal("accepted an override for fixed OpenAI routing")
	}
	s.Rules = nil
	s.Nodes[0].Server = "127.0.0.1"
	if _, _, err := Change(data, s.Edit); err == nil {
		t.Fatal("accepted local socket as a managed proxy endpoint")
	}
}

func TestNodeChangeRetainsUnownedOptionsAndOutboundPositions(t *testing.T) {
	data := bytes.ReplaceAll([]byte(sample), []byte(`"server":"1.1.1.1"`), []byte(`"server":"1.1.1.1","connect_timeout":"12s"`))
	data = bytes.ReplaceAll(data, []byte(`"server_name":"silk.example.net"`), []byte(`"server_name":"silk.example.net","min_version":"1.2"`))
	s, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err := Change(data, s.Edit); err != nil || changed {
		t.Fatalf("untouched: %v %v", changed, err)
	}
	s.Nodes[0].Port = 9443
	next, changed, err := Change(data, s.Edit)
	if err != nil || !changed {
		t.Fatalf("edit: %v %v", changed, err)
	}
	var root obj
	if err = json.Unmarshal(next, &root); err != nil {
		t.Fatal(err)
	}
	out := sequence(root["outbounds"])
	n := object(out[2])
	if text(object(out[0])["tag"]) != "default-egress" ||
		text(n["tag"]) != "silk" || n["server_port"] != float64(9443) ||
		text(n["password"]) != "silk-test-only" || text(n["connect_timeout"]) != "12s" ||
		text(object(n["tls"])["min_version"]) != "1.2" {
		t.Fatal("active edit rewrote other settings or exposed a different apply model")
	}
}

func TestRuleSetMetadataDoesNotExposePathsOrURLs(t *testing.T) {
	var root obj
	if err := json.Unmarshal([]byte(sample), &root); err != nil {
		t.Fatal(err)
	}
	object(root["route"])["rule_set"] = []any{
		obj{"tag": "geoip-cn", "type": "local", "format": "binary", "path": "/private/secret-source.srs"},
		obj{"tag": "remote", "type": "remote", "format": "source", "url": "https://example.org/private-token"},
	}
	b, _ := json.Marshal(root)
	state, err := Read(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.RuleSets) != 2 || state.RuleSets[0].Tag != "geoip-cn" {
		t.Fatal("missing active metadata")
	}
	encoded, _ := json.Marshal(state)
	if bytes.Contains(encoded, []byte("secret-source")) || bytes.Contains(encoded, []byte("private-token")) {
		t.Fatal("rule source leaked")
	}
}
