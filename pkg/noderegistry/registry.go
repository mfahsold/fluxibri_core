package noderegistry

import (
        "errors"
        "fmt"
        "os"
        "path/filepath"
        "regexp"
        "strconv"
        "strings"
        "sync"
        "time"

        orchestratorpb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
        "gopkg.in/yaml.v3"
)

/* ---------- Typen ---------- */

// NodeEntry repräsentiert einen Worker-Knoten.
type NodeEntry struct {
        Name     string
        IP       string
        MAC      string
        LastSeen int64                  `yaml:"-"`
        Hardware *orchestratorpb.HardwareInfo `yaml:"-"`
}

// YAML-Hilfs­struktur (ein Eintrag kann optional einen Namen tragen)
type nodeFileEntry struct {
	Name string `yaml:"name,omitempty"`
	IP   string `yaml:"ip"`
	MAC  string `yaml:"mac"`
}

/* ---------- Registry ---------- */

type NodeRegistry struct {
	mu    sync.Mutex
	path  string
	nodes map[string]*NodeEntry
}

var (
	ipRe  = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`) // simple IPv4 check
	macRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
)

// New legt eine Registry an und lädt ggf. Einträge von Disk.
func New(path string) *NodeRegistry {
	r := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	r.load()
	return r
}

/* ---------- Validation ---------- */

func validateIP(ip string) error {
	if !ipRe.MatchString(ip) {
		return errors.New("invalid IP address: " + ip)
	}
	for _, p := range strings.Split(ip, ".") {
		if n, _ := strconv.Atoi(p); n < 0 || n > 255 {
			return errors.New("invalid IP address: " + ip)
		}
	}
	return nil
}

func validateMAC(mac string) error {
	if !macRe.MatchString(mac) {
		return errors.New("invalid MAC address: " + mac)
	}
	return nil
}

/* ---------- Laden & Speichern ---------- */

func (r *NodeRegistry) load() {

	r.mu.Lock()
	defer r.mu.Unlock()

	r.nodes = make(map[string]*NodeEntry)
	data, err := os.ReadFile(r.path)
	if err != nil {
		return
	}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 {
		return
	}

	node := root.Content[0]
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			name := node.Content[i].Value
			var val nodeFileEntry
			if err := node.Content[i+1].Decode(&val); err != nil {
				continue
			}
			if validateIP(val.IP) != nil || validateMAC(val.MAC) != nil {
				continue
			}
			r.nodes[name] = &NodeEntry{Name: name, IP: val.IP, MAC: val.MAC}
		}
	case yaml.SequenceNode:
		for i, elem := range node.Content {
			var val nodeFileEntry
			if err := elem.Decode(&val); err != nil {
				continue
			}
			if validateIP(val.IP) != nil || validateMAC(val.MAC) != nil {
				continue
			}
			name := val.IP
			if name == "" {
				name = fmt.Sprintf("node-%d", i)
			}
			r.nodes[name] = &NodeEntry{Name: name, IP: val.IP, MAC: val.MAC}
		}
	}

}

func (r *NodeRegistry) saveLocked() error {
	out := make(map[string]nodeFileEntry)
	for name, n := range r.nodes {
		out[name] = nodeFileEntry{IP: n.IP, MAC: n.MAC}
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	bytes, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, bytes, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

/* ---------- Öffentliche API ---------- */

func (r *NodeRegistry) Register(name, ip, mac string) error {
	if err := validateIP(ip); err != nil {
		return err
	}
	if err := validateMAC(mac); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nodes[name] = &NodeEntry{Name: name, IP: ip, MAC: mac, LastSeen: time.Now().UnixMilli()}
	return r.saveLocked()
}

func (r *NodeRegistry) List() []NodeEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make([]NodeEntry, 0, len(r.nodes))
	for _, n := range r.nodes {
		res = append(res, *n)
	}
	return res
}

func (r *NodeRegistry) UpdateHeartbeat(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.nodes[name]
	if !ok {
		return false
	}
	n.LastSeen = time.Now().UnixMilli() // record the timestamp in milliseconds for better accuracy
	return true
}

// ActiveSince returns all nodes with a heartbeat not older than d.
func (r *NodeRegistry) ActiveSince(d time.Duration) []NodeEntry {
	cutoff := time.Now().Add(-d).UnixMilli()
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make([]NodeEntry, 0, len(r.nodes))
	for _, n := range r.nodes {
		if n.LastSeen >= cutoff {
			res = append(res, *n)
		}
	}
        return res
}

func (r *NodeRegistry) SetHardwareInfo(name string, info *orchestratorpb.HardwareInfo) bool {
        r.mu.Lock()
        defer r.mu.Unlock()
        n, ok := r.nodes[name]
        if !ok {
                return false
        }
        n.Hardware = info
        return true
}

func (r *NodeRegistry) GetHardwareInfo(name string) (*orchestratorpb.HardwareInfo, bool) {
        r.mu.Lock()
        defer r.mu.Unlock()
        n, ok := r.nodes[name]
        if !ok {
                return nil, false
        }
        return n.Hardware, true
}
