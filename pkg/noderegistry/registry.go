package noderegistry

import (
	"errors"
	"fmt"
	"github.com/mfahsold/llm_local/pkg/logging"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	json "github.com/goccy/go-json"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

/* ---------- Types ---------- */

// NodeEntry represents a worker node.
type NodeEntry struct {
	Name     string
	IP       string
	MAC      string
	LastSeen int64 `yaml:"-"`
	Active   int   `yaml:"-"`
}

// YAML helper structure; entries may optionally carry a name
type nodeFileEntry struct {
	Name string `yaml:"name,omitempty"`
	IP   string `yaml:"ip"`
	MAC  string `yaml:"mac"`
}

/* ---------- Registry ---------- */

type NodeRegistry struct {
	mu     sync.Mutex
	path   string
	hwPath string
	// nodes and hwInfo use Go's built-in maps. Since Go 1.24 these maps are
	// implemented with the Swiss Table design which keeps lookups quick even
	// as the registry grows on disk or in memory.
	nodes   map[string]*NodeEntry
	hwInfo  map[string][]byte
	watcher *fsnotify.Watcher
}

var (
	ipRe  = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`) // simple IPv4 check
	macRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
)

// New creates a registry and optionally loads entries from disk.
func New(path string) *NodeRegistry {
	hwPath := filepath.Join(filepath.Dir(path), "hardware.yaml")
	return NewWithHardware(path, hwPath)
}

// NewWithHardware creates a registry with explicit node and hardware file paths.
func NewWithHardware(nodesPath, hardwarePath string) *NodeRegistry {
	r := &NodeRegistry{path: nodesPath, hwPath: hardwarePath, nodes: make(map[string]*NodeEntry), hwInfo: make(map[string][]byte)}
	r.load()
	r.loadHardware()
	r.startWatcher()
	return r
}

/* ---------- Validation ---------- */

func validateIP(ip string) error {
	// IPv4 addresses retain the quick regex check for common typos.
	if ipRe.MatchString(ip) {
		for _, p := range strings.Split(ip, ".") {
			if n, _ := strconv.Atoi(p); n < 0 || n > 255 {
				return errors.New("invalid IP address: " + ip)
			}
		}
		return nil
	}
	// Fall back to the standard parser for IPv6 or unusual representations.
	if net.ParseIP(ip) == nil {
		return errors.New("invalid IP address: " + ip)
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
			logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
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
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateIP(val.IP); err != nil {
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateMAC(val.MAC); err != nil {
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
				continue
			}
			temp[name] = &NodeEntry{Name: name, IP: val.IP, MAC: val.MAC}
		}
	case yaml.SequenceNode:
		for i, elem := range node.Content {
			var val nodeFileEntry
			if err := elem.Decode(&val); err != nil {
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateIP(val.IP); err != nil {
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
				continue
			}
			if err := validateMAC(val.MAC); err != nil {
				logging.Logger.Sugar().Errorf("node registry load %s: %v", r.path, err)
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
	for name := range r.nodes {
		if _, ok := temp[name]; !ok {
			delete(r.nodes, name)
			delete(r.hwInfo, name)
		}
	}
	for name, n := range temp {
		if existing, ok := r.nodes[name]; ok {
			existing.IP, existing.MAC = n.IP, n.MAC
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

func (r *NodeRegistry) loadHardware() {
	data, err := os.ReadFile(r.hwPath)
	if err != nil {
		return
	}
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		logging.Logger.Sugar().Errorf("node registry load %s: %v", r.hwPath, err)
		return
	}
	temp := make(map[string][]byte)
	for name, val := range root {
		b, err := json.Marshal(val)
		if err != nil {
			logging.Logger.Sugar().Errorf("node registry load %s: %v", r.hwPath, err)
			continue
		}
		temp[name] = b
	}
	r.mu.Lock()
	r.hwInfo = temp
	r.mu.Unlock()
}

func (r *NodeRegistry) saveHardwareLocked() error {
	out := make(map[string]any)
	for name, data := range r.hwInfo {
		var obj any
		if err := json.Unmarshal(data, &obj); err != nil {
			continue
		}
		out[name] = obj
	}
	if err := os.MkdirAll(filepath.Dir(r.hwPath), 0o755); err != nil {
		return err
	}
	tmp := r.hwPath + ".tmp"
	bytes, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, bytes, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.hwPath)
}

/* ---------- Public API ---------- */

func (r *NodeRegistry) Register(name, ip, mac string) error {
	if err := validateIP(ip); err != nil {
		return err
	}
	if err := validateMAC(mac); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for n, e := range r.nodes {
		if n != name && e.IP == ip {
			return errors.New("duplicate IP")
		}
		if n != name && strings.EqualFold(e.MAC, mac) {
			return errors.New("duplicate MAC")
		}
	}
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
	if err := r.saveLocked(); err != nil {
		return err
	}
	return r.saveHardwareLocked()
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

// IncActive increases the active job counter for a node and returns the new value.
func (r *NodeRegistry) IncActive(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.nodes[name]
	if !ok {
		return 0
	}
	n.Active++
	return n.Active
}

// DecActive decreases the active job counter for a node and returns the new value.
func (r *NodeRegistry) DecActive(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.nodes[name]
	if !ok {
		return 0
	}
	if n.Active > 0 {
		n.Active--
	}
	return n.Active
}

// ActiveCount returns the current number of jobs for a node.
func (r *NodeRegistry) ActiveCount(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n, ok := r.nodes[name]; ok {
		return n.Active
	}
	return 0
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

// SetHardwareInfo stores opaque hardware information for a node and
// persists it to the hardware file.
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
	if err := r.saveHardwareLocked(); err != nil {
		logging.Logger.Sugar().Errorf("node registry save %s: %v", r.hwPath, err)
	}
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

// ListHardwareInfo returns a copy of all stored hardware entries.
func (r *NodeRegistry) ListHardwareInfo() map[string][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make(map[string][]byte, len(r.hwInfo))
	for name, data := range r.hwInfo {
		buf := make([]byte, len(data))
		copy(buf, data)
		res[name] = buf
	}
	return res
}

func (r *NodeRegistry) startWatcher() {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		logging.Logger.Sugar().Errorf("node registry watcher error: %v", err)
		return
	}
	r.watcher = w
	dirs := map[string]struct{}{
		filepath.Dir(r.path):   {},
		filepath.Dir(r.hwPath): {},
	}
	for d := range dirs {
		if err := w.Add(d); err != nil {
			logging.Logger.Sugar().Errorf("node registry watch add: %v", err)
		}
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
					logging.Logger.Sugar().Errorf("reloading nodes from %s", r.path)
					r.load()
				}
				if filepath.Clean(evt.Name) == filepath.Clean(r.hwPath) &&
					(evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename)) != 0 {
					logging.Logger.Sugar().Errorf("reloading hardware info from %s", r.hwPath)
					r.loadHardware()
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				logging.Logger.Sugar().Errorf("node registry watcher error: %v", err)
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
