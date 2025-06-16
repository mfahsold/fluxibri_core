package noderegistry

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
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
	mu      sync.Mutex
	path    string
	nodes   map[string]*NodeEntry
	hwInfo  map[string][]byte
	watcher *fsnotify.Watcher
}

var (
	ipRe  = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`) // simple IPv4 check
	macRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
)

// New legt eine Registry an und lädt ggf. Einträge von Disk.
func New(path string) *NodeRegistry {
	r := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry), hwInfo: make(map[string][]byte)}
	r.load()
	r.startWatcher()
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
	data, err := os.ReadFile(r.path)
	if err != nil {
		return
	}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 {
		if err != nil {
			log.Printf("node registry load %s: %v", r.path, err)
		}
		return
	}

	temp := make(map[string]*NodeEntry)
	node := root.Content[0]
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			name := node.Content[i].Value
			var val nodeFileEntry
			if err := node.Content[i+1].Decode(&val); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateIP(val.IP); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateMAC(val.MAC); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			temp[name] = &NodeEntry{Name: name, IP: val.IP, MAC: val.MAC}
		}
	case yaml.SequenceNode:
		for i, elem := range node.Content {
			var val nodeFileEntry
			if err := elem.Decode(&val); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateIP(val.IP); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateMAC(val.MAC); err != nil {
				log.Printf("node registry load %s: %v", r.path, err)
				continue
			}
			name := val.IP
			if name == "" {
				name = fmt.Sprintf("node-%d", i)
			}
			temp[name] = &NodeEntry{Name: name, IP: val.IP, MAC: val.MAC}
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for name, n := range temp {
		if existing, ok := r.nodes[name]; ok {
			existing.IP = n.IP
			existing.MAC = n.MAC
		} else {
			r.nodes[name] = n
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

// Delete removes a node entry and persists the updated list.
func (r *NodeRegistry) Delete(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.nodes[name]; !ok {
		return errors.New("not found")
	}
	delete(r.nodes, name)
	delete(r.hwInfo, name)
	return r.saveLocked()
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

// SetHardwareInfo stores opaque hardware information for a node.
// The info is kept in memory only and is not persisted to disk.
func (r *NodeRegistry) SetHardwareInfo(name string, data []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.nodes[name]; !ok {
		return false
	}
	if r.hwInfo == nil {
		r.hwInfo = make(map[string][]byte)
	}
	buf := make([]byte, len(data))
	copy(buf, data)
	r.hwInfo[name] = buf
	return true
}

// GetHardwareInfo retrieves the stored hardware information for a node.
func (r *NodeRegistry) GetHardwareInfo(name string) ([]byte, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, ok := r.hwInfo[name]
	if !ok {
		return nil, false
	}
	buf := make([]byte, len(data))
	copy(buf, data)
	return buf, true
}

func (r *NodeRegistry) startWatcher() {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("node registry watcher error: %v", err)
		return
	}
	r.watcher = w
	dir := filepath.Dir(r.path)
	if err := w.Add(dir); err != nil {
		log.Printf("node registry watch add: %v", err)
		return
	}
	go func() {
		for {
			select {
			case evt, ok := <-w.Events:
				if !ok {
					return
				}
				if filepath.Clean(evt.Name) == filepath.Clean(r.path) &&
					(evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename)) != 0 {
					log.Printf("reloading nodes from %s", r.path)
					r.load()
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("node registry watcher error: %v", err)
			}
		}
	}()
}

// Close stops the file watcher if active.
func (r *NodeRegistry) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.watcher != nil {
		err := r.watcher.Close()
		r.watcher = nil
		return err
	}
	return nil
}
