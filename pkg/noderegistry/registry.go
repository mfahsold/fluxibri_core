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

/* ---------- Typen ---------- */

// NodeEntry repräsentiert einen Worker-Knoten.
type NodeEntry struct {
	Name     string
	IP       string
	MAC      string
	LastSeen int64 `yaml:"-"`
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
	ipRe  = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`) // sehr einfache IPv4-Prüfung  :contentReference[oaicite:1]{index=1}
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

	data, err := os.ReadFile(r.path) // ioutil-Äquivalent ab Go 1.16 :contentReference[oaicite:2]{index=2}
	if err != nil {
		return // Datei fehlt → leere Registry ist OK
	}

	// --- Variante 1: YAML-Map ------------------------------------------------
	var rawMap map[string]nodeFileEntry
	if err := yaml.Unmarshal(data, &rawMap); err == nil && len(rawMap) > 0 {
		for name, v := range rawMap {
			if validateIP(v.IP) != nil || validateMAC(v.MAC) != nil {
				continue
			}
			if v.Name != "" {
				name = v.Name // Namensüberschreibung zulassen
			}
			r.nodes[name] = &NodeEntry{Name: name, IP: v.IP, MAC: v.MAC}
		}
		return
	}

	// --- Variante 2: YAML-Liste ----------------------------------------------
	var rawList []nodeFileEntry
	if err := yaml.Unmarshal(data, &rawList); err == nil {
		for i, v := range rawList {
			if validateIP(v.IP) != nil || validateMAC(v.MAC) != nil {
				continue
			}
			name := v.Name
			if name == "" {
				name = fmt.Sprintf("node-%d", i)
			}
			r.nodes[name] = &NodeEntry{Name: name, IP: v.IP, MAC: v.MAC}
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
	n.LastSeen = time.Now().UnixMilli() // präziser als Sekunden  :contentReference[oaicite:3]{index=3}
	return true
}
