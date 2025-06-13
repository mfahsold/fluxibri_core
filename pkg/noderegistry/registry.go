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

	"gopkg.in/yaml.v3"
)

// NodeEntry holds information about a worker node.
type NodeEntry struct {
	Name     string
	IP       string
	MAC      string
	LastSeen int64 `yaml:"-"`
}

type nodeFileEntry struct {
	IP  string `yaml:"ip"`
	MAC string `yaml:"mac"`
}

// NodeRegistry keeps track of worker nodes in memory and on disk.
type NodeRegistry struct {
	mu    sync.Mutex
	path  string
	nodes map[string]*NodeEntry
}

var (
	ipRe  = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`)
	macRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
)

// New creates a registry and loads entries from path if present.
func New(path string) *NodeRegistry {
	r := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	r.load()
	return r
}

func validateIP(ip string) error {
	if !ipRe.MatchString(ip) {
		return errors.New("invalid IP address: " + ip)
	}
	parts := strings.Split(ip, ".")
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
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
	data, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, r.path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Register adds or updates a node entry in the registry.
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

// List returns all registered nodes.
func (r *NodeRegistry) List() []NodeEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make([]NodeEntry, 0, len(r.nodes))
	for _, n := range r.nodes {
		res = append(res, *n)
	}
	return res
}

// UpdateHeartbeat refreshes the last seen timestamp for a node.
func (r *NodeRegistry) UpdateHeartbeat(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.nodes[name]
	if !ok {
		return false
	}
	n.LastSeen = time.Now().UnixMilli()
	return true
}
