package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/docker/go-plugins-helpers/volume"
)

// sopsVolume describes a single managed volume. It is persisted to state.json
// so that volume definitions survive plugin restarts. The connections counter
// is runtime-only (mounts do not survive a host reboot anyway).
type sopsVolume struct {
	Name       string            `json:"name"`
	Source     string            `json:"source"`       // host path to the SOPS-encrypted file
	Format     string            `json:"format"`       // json | yaml | dotenv | binary
	Filename   string            `json:"filename"`     // decrypted file name inside the mountpoint
	Tmpfs      bool              `json:"tmpfs"`        // mount the target as tmpfs (RAM) before decrypting
	AgeKeyFile string            `json:"age_key_file"` // per-volume age identity file (empty = plugin default)
	Options    map[string]string `json:"options"`      // raw create options, for introspection
	CreatedAt  string            `json:"created_at"`

	connections int `json:"-"` // active mount refcount (not persisted)
}

type sopsDriver struct {
	sync.Mutex
	root      string
	statePath string
	volumes   map[string]*sopsVolume
}

func newDriver(root, statePath string) (*sopsDriver, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, fmt.Errorf("create root %q: %w", root, err)
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	d := &sopsDriver{
		root:      root,
		statePath: statePath,
		volumes:   make(map[string]*sopsVolume),
	}
	if err := d.loadState(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *sopsDriver) mountpoint(name string) string {
	return filepath.Join(d.root, name)
}

// --- state persistence -----------------------------------------------------

func (d *sopsDriver) loadState() error {
	data, err := os.ReadFile(d.statePath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read state: %w", err)
	}
	var vols map[string]*sopsVolume
	if err := json.Unmarshal(data, &vols); err != nil {
		return fmt.Errorf("parse state: %w", err)
	}
	if vols != nil {
		d.volumes = vols
	}
	return nil
}

// saveState must be called with the lock held.
func (d *sopsDriver) saveState() error {
	data, err := json.MarshalIndent(d.volumes, "", "  ")
	if err != nil {
		return err
	}
	tmp := d.statePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, d.statePath)
}

// --- helpers ---------------------------------------------------------------

// defaultFilename derives a sensible decrypted file name from the source,
// stripping common ".sops"/".enc" markers (e.g. secrets.enc.yaml -> secrets.yaml).
func defaultFilename(source string) string {
	base := filepath.Base(source)
	for _, marker := range []string{".encrypted", ".sops", ".enc"} {
		base = strings.ReplaceAll(base, marker, "")
	}
	if base == "" {
		return "secret"
	}
	return base
}

func parseBool(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

// --- volume.Driver implementation ------------------------------------------

func (d *sopsDriver) Create(r *volume.CreateRequest) error {
	d.Lock()
	defer d.Unlock()

	if _, ok := d.volumes[r.Name]; ok {
		return fmt.Errorf("volume %q already exists", r.Name)
	}

	source := r.Options["source"]
	if source == "" {
		return fmt.Errorf("option 'source' is required (path to the SOPS-encrypted file)")
	}
	if !filepath.IsAbs(source) {
		return fmt.Errorf("option 'source' must be an absolute path, got %q", source)
	}
	if fi, err := os.Stat(source); err != nil {
		return fmt.Errorf("source %q not accessible: %w", source, err)
	} else if fi.IsDir() {
		return fmt.Errorf("source %q is a directory, expected a file", source)
	}

	format := r.Options["format"]
	if format == "" {
		format = inferFormat(source)
	}
	if err := validateFormat(format); err != nil {
		return fmt.Errorf("option 'format': %w", err)
	}

	filename := r.Options["filename"]
	if filename == "" {
		filename = defaultFilename(source)
	}
	if strings.ContainsAny(filename, "/\\") {
		return fmt.Errorf("'filename' must not contain a path separator: %q", filename)
	}

	ageKeyFile := r.Options["age_key_file"]
	if ageKeyFile != "" {
		if !filepath.IsAbs(ageKeyFile) {
			return fmt.Errorf("option 'age_key_file' must be an absolute path, got %q", ageKeyFile)
		}
		if _, err := os.Stat(ageKeyFile); err != nil {
			return fmt.Errorf("age_key_file %q not accessible: %w", ageKeyFile, err)
		}
	}

	v := &sopsVolume{
		Name:       r.Name,
		Source:     source,
		Format:     format,
		Filename:   filename,
		Tmpfs:      parseBool(r.Options["tmpfs"], defaultTmpfs),
		AgeKeyFile: ageKeyFile,
		Options:    r.Options,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	d.volumes[r.Name] = v
	return d.saveState()
}

func (d *sopsDriver) Remove(r *volume.RemoveRequest) error {
	d.Lock()
	defer d.Unlock()

	v, ok := d.volumes[r.Name]
	if !ok {
		return fmt.Errorf("volume %q not found", r.Name)
	}
	if v.connections > 0 {
		return fmt.Errorf("volume %q is still mounted (%d refs)", r.Name, v.connections)
	}
	_ = os.RemoveAll(d.mountpoint(r.Name))
	delete(d.volumes, r.Name)
	return d.saveState()
}

func (d *sopsDriver) Path(r *volume.PathRequest) (*volume.PathResponse, error) {
	d.Lock()
	defer d.Unlock()

	if _, ok := d.volumes[r.Name]; !ok {
		return nil, fmt.Errorf("volume %q not found", r.Name)
	}
	return &volume.PathResponse{Mountpoint: d.mountpoint(r.Name)}, nil
}

func (d *sopsDriver) Mount(r *volume.MountRequest) (*volume.MountResponse, error) {
	d.Lock()
	defer d.Unlock()

	v, ok := d.volumes[r.Name]
	if !ok {
		return nil, fmt.Errorf("volume %q not found", r.Name)
	}
	mp := d.mountpoint(r.Name)

	if v.connections == 0 {
		if err := d.materialise(v, mp); err != nil {
			return nil, err
		}
	}
	v.connections++
	return &volume.MountResponse{Mountpoint: mp}, nil
}

// materialise prepares the mountpoint and writes the decrypted secret. Called
// on the first mount only. On any error it best-effort cleans up.
func (d *sopsDriver) materialise(v *sopsVolume, mp string) error {
	if err := os.MkdirAll(mp, 0700); err != nil {
		return fmt.Errorf("create mountpoint: %w", err)
	}

	if v.Tmpfs {
		if err := mountTmpfs(mp); err != nil {
			return fmt.Errorf("mount tmpfs at %q: %w", mp, err)
		}
	}

	plaintext, err := decryptSource(v.Source, v.Format, v.AgeKeyFile)
	if err != nil {
		if v.Tmpfs {
			_ = unmountTmpfs(mp)
		}
		return fmt.Errorf("decrypt %q: %w", v.Source, err)
	}

	target := filepath.Join(mp, v.Filename)
	if err := os.WriteFile(target, plaintext, 0400); err != nil {
		if v.Tmpfs {
			_ = unmountTmpfs(mp)
		}
		return fmt.Errorf("write secret: %w", err)
	}
	return nil
}

func (d *sopsDriver) Unmount(r *volume.UnmountRequest) error {
	d.Lock()
	defer d.Unlock()

	v, ok := d.volumes[r.Name]
	if !ok {
		return fmt.Errorf("volume %q not found", r.Name)
	}
	if v.connections > 0 {
		v.connections--
	}
	if v.connections <= 0 {
		v.connections = 0
		mp := d.mountpoint(r.Name)
		_ = os.Remove(filepath.Join(mp, v.Filename))
		if v.Tmpfs {
			if err := unmountTmpfs(mp); err != nil {
				return fmt.Errorf("unmount tmpfs at %q: %w", mp, err)
			}
		}
	}
	return nil
}

func (d *sopsDriver) Get(r *volume.GetRequest) (*volume.GetResponse, error) {
	d.Lock()
	defer d.Unlock()

	v, ok := d.volumes[r.Name]
	if !ok {
		return nil, fmt.Errorf("volume %q not found", r.Name)
	}
	return &volume.GetResponse{Volume: d.toAPI(v)}, nil
}

func (d *sopsDriver) List() (*volume.ListResponse, error) {
	d.Lock()
	defer d.Unlock()

	out := make([]*volume.Volume, 0, len(d.volumes))
	for _, v := range d.volumes {
		out = append(out, d.toAPI(v))
	}
	return &volume.ListResponse{Volumes: out}, nil
}

func (d *sopsDriver) Capabilities() *volume.CapabilitiesResponse {
	return &volume.CapabilitiesResponse{Capabilities: volume.Capability{Scope: "local"}}
}

// toAPI must be called with the lock held.
func (d *sopsDriver) toAPI(v *sopsVolume) *volume.Volume {
	return &volume.Volume{
		Name:       v.Name,
		Mountpoint: d.mountpoint(v.Name),
		CreatedAt:  v.CreatedAt,
		Status: map[string]interface{}{
			"source":       v.Source,
			"format":       v.Format,
			"filename":     v.Filename,
			"tmpfs":        v.Tmpfs,
			"age_key_file": v.AgeKeyFile,
			"connections":  v.connections,
		},
	}
}
