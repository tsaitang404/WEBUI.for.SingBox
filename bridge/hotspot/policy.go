package hotspot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"regexp"
	"strings"
	"unicode"
)

const MaxBody = 32768
const SocketPath = "/dev/f50-hotspot-webui/policy.sock"

type Node struct {
	Tag      string `json:"tag"`
	Server   string `json:"server"`
	Port     int    `json:"port"`
	SNI      string `json:"sni"`
	Password string `json:"password,omitempty"`
}
type Rule struct {
	Domain   string `json:"domain"`
	Outbound string `json:"outbound"`
}
type Edit struct {
	Revision string `json:"revision"`
	Nodes    []Node `json:"nodes"`
	Rules    []Rule `json:"rules"`
}
type RuleSetInfo struct {
	Tag    string `json:"tag"`
	Type   string `json:"type"`
	Format string `json:"format"`
}

type TrafficInfo struct {
	Upload      uint64 `json:"upload"`
	Download    uint64 `json:"download"`
	Connections int    `json:"connections"`
}

type State struct {
	Edit
	Running  bool              `json:"running"`
	Current  string            `json:"current"`
	Fallback []string          `json:"fallback"`
	OpenAI   []string          `json:"openai"`
	China    []string          `json:"china"`
	RuleSets []RuleSetInfo     `json:"ruleSets"`
	Health   map[string]string `json:"health,omitempty"`
	Traffic  *TrafficInfo      `json:"traffic,omitempty"`
}

var ErrConflict = errors.New("configuration changed; reload and try again")
var tagRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
var labelRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var prohibited = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"),
}

func validIP(s string) bool {
	p, err := netip.ParseAddr(s)
	if err != nil || p.Zone() != "" || p.Is4In6() || !p.IsGlobalUnicast() || p.IsPrivate() {
		return false
	}
	for _, block := range prohibited {
		if block.Contains(p) {
			return false
		}
	}
	return true
}
func domain(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !labelRE.MatchString(part) {
			return false
		}
	}
	return true
}

type obj = map[string]any

func text(v any) string    { s, _ := v.(string); return s }
func sequence(v any) []any { a, _ := v.([]any); return a }
func object(v any) obj     { a, _ := v.(obj); return a }
func strs(v any) []string {
	var a []string
	for _, x := range sequence(v) {
		if s := text(x); s != "" {
			a = append(a, s)
		}
	}
	return a
}
func revision(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

func ownedRule(v any) (string, string, bool) {
	o := object(v)
	if len(o) != 5 || text(o["type"]) != "logical" || text(o["mode"]) != "and" || text(o["action"]) != "route" {
		return "", "", false
	}
	a := sequence(o["rules"])
	if len(a) != 1 {
		return "", "", false
	}
	inside := object(a[0])
	ds := strs(inside["domain_suffix"])
	if len(inside) != 1 || len(ds) != 1 || text(o["outbound"]) == "" {
		return "", "", false
	}
	return ds[0], text(o["outbound"]), true
}

func parse(data []byte) (obj, State, error) {
	var root obj
	var s State
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, s, errors.New("managed config is not valid")
	}
	s.Edit = Edit{Revision: revision(data), Nodes: []Node{}, Rules: []Rule{}}
	s.RuleSets = []RuleSetInfo{}
	for _, entry := range sequence(object(root["route"])["rule_set"]) {
		r := object(entry)
		if tag := text(r["tag"]); tag != "" {
			// Never expose local paths or remote subscription URLs.
			s.RuleSets = append(s.RuleSets, RuleSetInfo{tag, text(r["type"]), text(r["format"])})
		}
	}
	for _, x := range sequence(root["outbounds"]) {
		n := object(x)
		switch text(n["type"]) {
		case "trojan":
			port, _ := n["server_port"].(float64)
			tls := object(n["tls"])
			s.Nodes = append(s.Nodes, Node{Tag: text(n["tag"]), Server: text(n["server"]), Port: int(port), SNI: text(tls["server_name"])})
		case "selector":
			if text(n["tag"]) == "default-egress" {
				s.Fallback = strs(n["outbounds"])
			}
		}
	}
	for _, r := range sequence(object(root["route"])["rules"]) {
		rule := object(r)
		if host, target, ok := ownedRule(r); ok {
			s.Rules = append(s.Rules, Rule{host, target})
			continue
		}
		to := text(rule["outbound"])
		if to == "soul" && rule["inbound"] == nil {
			s.OpenAI = append(s.OpenAI, strs(rule["domain_suffix"])...)
			s.OpenAI = append(s.OpenAI, strs(rule["domain"])...)
		}
		if to == "direct" && rule["rule_set"] != nil {
			s.China = append(s.China, strs(rule["rule_set"])...)
		}
	}
	if strings.Join(s.Fallback, ",") != "silk,soul,direct" || len(s.OpenAI) == 0 || len(s.China) == 0 || text(object(root["route"])["final"]) != "default-egress" {
		return nil, s, errors.New("unrecognized hotspot policy; no changes made")
	}
	return root, s, nil
}
func Read(data []byte) (State, error) { _, s, e := parse(data); return s, e }

func Change(data []byte, input Edit) ([]byte, bool, error) {
	root, s, err := parse(data)
	if err != nil {
		return nil, false, err
	}
	if input.Revision != s.Revision {
		return nil, false, ErrConflict
	}
	if len(input.Nodes) < 2 || len(input.Nodes) > 10 || len(input.Rules) > 48 {
		return nil, false, errors.New("keep the primary and backup nodes; maximum 10 nodes and 48 custom rules")
	}
	prev := map[string]obj{}
	originalOutbounds := sequence(root["outbounds"])
	for _, x := range originalOutbounds {
		n := object(x)
		if text(n["type"]) == "trojan" {
			prev[text(n["tag"])] = n
		}
	}
	out := []any{}
	newNodes := map[string]obj{}
	targets := map[string]bool{"direct": true, "default-egress": true}
	for _, n := range input.Nodes {
		if !tagRE.MatchString(n.Tag) || targets[n.Tag] || !validIP(n.Server) || n.Port < 1 || n.Port > 65535 || !domain(n.SNI) {
			return nil, false, errors.New("node name, public IP address, port or TLS domain is invalid")
		}
		targets[n.Tag] = true
		password := n.Password
		if password == "" {
			password = text(prev[n.Tag]["password"])
		}
		if len(password) == 0 || len(password) > 512 || strings.IndexFunc(password, unicode.IsControl) >= 0 {
			return nil, false, errors.New("a new node needs a valid password")
		}
		// Update only supported fields; preserve other runtime options.
		candidate := obj{"type": "trojan", "tag": n.Tag}
		for k, v := range prev[n.Tag] {
			candidate[k] = v
		}
		tls := obj{"enabled": true, "alpn": []string{"h2", "http/1.1"}}
		for k, v := range object(candidate["tls"]) {
			tls[k] = v
		}
		tls["enabled"], tls["server_name"] = true, n.SNI
		candidate["server"], candidate["server_port"], candidate["password"], candidate["tls"] = n.Server, float64(n.Port), password, tls
		newNodes[n.Tag] = candidate
	}
	if !targets["silk"] || !targets["soul"] {
		return nil, false, errors.New("Silk and Soul cannot be removed from this hotspot")
	}
	for _, x := range originalOutbounds {
		n := object(x)
		if text(n["type"]) != "trojan" {
			out = append(out, n)
		} else if tag := text(n["tag"]); newNodes[tag] != nil {
			out = append(out, newNodes[tag])
			delete(newNodes, tag)
		}
	}
	for _, n := range input.Nodes {
		if candidate := newNodes[n.Tag]; candidate != nil {
			out = append(out, candidate)
		}
	}
	routes := []any{}
	custom := []any{}
	domains := map[string]bool{}
	for _, r := range input.Rules {
		if !domain(r.Domain) || domains[r.Domain] || !targets[r.Outbound] {
			return nil, false, errors.New("custom domain or outbound is invalid or duplicated")
		}
		domains[r.Domain] = true
		for _, fixed := range s.OpenAI {
			if r.Domain == fixed || strings.HasSuffix(r.Domain, "."+fixed) {
				return nil, false, errors.New("OpenAI and ChatGPT remain on Soul")
			}
		}
		custom = append(custom, obj{"type": "logical", "mode": "and", "rules": []any{obj{"domain_suffix": []string{r.Domain}}}, "action": "route", "outbound": r.Outbound})
	}
	inserted := false
	route := object(root["route"])
	for _, x := range sequence(route["rules"]) {
		if _, _, ok := ownedRule(x); ok {
			continue
		}
		r := object(x)
		if !inserted && text(r["outbound"]) == "direct" && r["rule_set"] != nil {
			routes = append(routes, custom...)
			inserted = true
		}
		routes = append(routes, x)
	}
	if !inserted {
		return nil, false, fmt.Errorf("mainland rule not found; no changes made")
	}
	if reflect.DeepEqual(originalOutbounds, out) && reflect.DeepEqual(sequence(route["rules"]), routes) {
		return data, false, nil
	}
	before, _ := json.Marshal(root)
	root["outbounds"] = out
	route["rules"] = routes
	after, err := json.Marshal(root)
	return after, string(before) != string(after), err
}
