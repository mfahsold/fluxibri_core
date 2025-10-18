// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	json "github.com/goccy/go-json"

	"github.com/fsnotify/fsnotify"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"gopkg.in/yaml.v3"
)

/* ---------- Types ---------- */

// NodeEntry represents a worker node.
type NodeEntry struct {
	Name      string
	IP        string
	MAC       string // optional; can be blank if unknown
	Tier      string
	Models    []string
	Backends  []string
	WarmCache bool
	Zone      string // Availability zone (e.g., "zone-1", "us-east-1a")
	LastSeen  int64  `yaml:"-"`
}

// YAML helper structure; entries may optionally carry a name
type nodeFileEntry struct {
	Name      string   `yaml:"name,omitempty"`
	IP        string   `yaml:"ip"`
	MAC       string   `yaml:"mac"` // optional
	Tier      string   `yaml:"tier,omitempty"`
	Models    []string `yaml:"models,omitempty"`
	Backends  []string `yaml:"backends,omitempty"`
	WarmCache bool     `yaml:"warm_cache,omitempty"`
	Zone      string   `yaml:"zone,omitempty"` // Availability zone
}

func cloneModels(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func cloneBackends(src []string) []string { return cloneModels(src) }

func sanitizeList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, v := range values {
		if vv := strings.TrimSpace(v); vv != "" {
			key := strings.ToLower(vv)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, vv)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeOptions(opts NodeOptions) NodeOptions {
	out := NodeOptions{WarmCache: opts.WarmCache}
	if tier := strings.TrimSpace(opts.Tier); tier != "" {
		out.Tier = strings.ToLower(tier)
	}
	out.Models = sanitizeList(opts.Models)
	out.Backends = sanitizeList(opts.Backends)
	return out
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
	// Keep it simple: rely on net.ParseIP for validation.
	if net.ParseIP(ip) == nil {
		return errors.New("invalid IP address: " + ip)
	}
	return nil
}

func validateMAC(mac string) error {
	if mac == "" {
		// allow optional MAC addresses
		return nil
	}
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
			zone := strings.TrimSpace(val.Zone)
			if zone == "" {
				zone = "default" // Backward compatibility for nodes without zone
			}
			temp[name] = &NodeEntry{
				Name:      name,
				IP:        val.IP,
				MAC:       val.MAC,
				Tier:      val.Tier,
				Models:    cloneModels(val.Models),
				Backends:  cloneBackends(val.Backends),
				WarmCache: val.WarmCache,
				Zone:      zone,
			}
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
			zone := strings.TrimSpace(val.Zone)
			if zone == "" {
				zone = "default" // Backward compatibility
			}
			temp[name] = &NodeEntry{
				Name:      name,
				IP:        val.IP,
				MAC:       val.MAC,
				Tier:      val.Tier,
				Models:    cloneModels(val.Models),
				Backends:  cloneBackends(val.Backends),
				WarmCache: val.WarmCache,
				Zone:      zone,
			}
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
			existing.Tier = n.Tier
			existing.Models = cloneModels(n.Models)
			existing.Backends = cloneBackends(n.Backends)
			existing.WarmCache = n.WarmCache
			existing.Zone = n.Zone // Update zone on reload
		} else {
			r.nodes[name] = n
		}
	}
}

func (r *NodeRegistry) saveLocked() error {
	out := make(map[string]nodeFileEntry)
	for name, n := range r.nodes {
		out[name] = nodeFileEntry{
			IP:        n.IP,
			MAC:       n.MAC,
			Tier:      n.Tier,
			Models:    cloneModels(n.Models),
			Backends:  cloneBackends(n.Backends),
			WarmCache: n.WarmCache,
		}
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

func (r *NodeRegistry) Register(name, ip, mac string, opts NodeOptions) error {
	if err := validateIP(ip); err != nil {
		return err
	}
	if err := validateMAC(mac); err != nil {
		return err
	}
	opts = sanitizeOptions(opts)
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
	zone := strings.TrimSpace(opts.Zone)
	if zone == "" {
		zone = "default" // Backward compatibility for nodes without zone
	}
	entry := &NodeEntry{
		Name:      name,
		IP:        ip,
		MAC:       mac,
		Tier:      opts.Tier,
		Models:    cloneModels(opts.Models),
		Backends:  cloneBackends(opts.Backends),
		WarmCache: opts.WarmCache,
		Zone:      zone,
		LastSeen:  time.Now().UnixMilli(),
	}
	r.nodes[name] = entry
	return r.saveLocked()
}

func (r *NodeRegistry) List() []NodeEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make([]NodeEntry, 0, len(r.nodes))
	for _, n := range r.nodes {
		copy := *n
		copy.Models = cloneModels(n.Models)
		copy.Backends = cloneBackends(n.Backends)
		res = append(res, copy)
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

// ActiveSince returns all nodes with a heartbeat not older than d.
func (r *NodeRegistry) ActiveSince(d time.Duration) []NodeEntry {
	cutoff := time.Now().Add(-d).UnixMilli()
	r.mu.Lock()
	defer r.mu.Unlock()
	res := make([]NodeEntry, 0, len(r.nodes))
	for _, n := range r.nodes {
		if n.LastSeen >= cutoff {
			copy := *n
			copy.Models = cloneModels(n.Models)
			copy.Backends = cloneBackends(n.Backends)
			res = append(res, copy)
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
	if existing, ok := r.hwInfo[name]; ok && bytes.Equal(existing, data) {
		return false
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
		debounce := 100 * time.Millisecond
		timer := time.NewTimer(time.Hour)
		if !timer.Stop() {
			<-timer.C
		}
		var reloadNodes, reloadHW bool

		for {
			select {
			case evt, ok := <-w.Events:
				if !ok {
					if !timer.Stop() {
						<-timer.C
					}
					return
				}
				changed := false
				if filepath.Clean(evt.Name) == filepath.Clean(r.path) &&
					(evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename)) != 0 {
					reloadNodes = true
					changed = true
				}
				if filepath.Clean(evt.Name) == filepath.Clean(r.hwPath) &&
					(evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename)) != 0 {
					reloadHW = true
					changed = true
				}
				if changed {
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					timer.Reset(debounce)
				}
			case <-timer.C:
				if reloadNodes {
					logging.Logger.Sugar().Errorf("reloading nodes from %s", r.path)
					r.load()
					reloadNodes = false
				}
				if reloadHW {
					logging.Logger.Sugar().Errorf("reloading hardware info from %s", r.hwPath)
					r.loadHardware()
					reloadHW = false
				}
			case err, ok := <-w.Errors:
				if !ok {
					if !timer.Stop() {
						<-timer.C
					}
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

// HealthCheck verifies that the registry files remain accessible. Missing files
// are treated as an empty registry and therefore not an error; other filesystem
// issues bubble up so callers can surface degraded status.
func (r *NodeRegistry) HealthCheck(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.path != "" {
		if _, err := os.Stat(r.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if r.hwPath != "" {
		if _, err := os.Stat(r.hwPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
