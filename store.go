package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type meta struct {
	Descriptions map[string]string `yaml:"descriptions"`
}

type store struct {
	kubeDir string
	confDir string
	meta    meta
}

func openStore() (*store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	st := &store{
		kubeDir: filepath.Join(home, ".kube"),
		confDir: filepath.Join(home, ".kube", "configs"),
	}
	if err := os.MkdirAll(st.confDir, 0o755); err != nil {
		return nil, err
	}
	st.meta.Descriptions = map[string]string{}
	data, err := os.ReadFile(st.metaPath())
	if err == nil {
		if err := yaml.Unmarshal(data, &st.meta); err != nil {
			return nil, fmt.Errorf("parse %s: %w", st.metaPath(), err)
		}
		if st.meta.Descriptions == nil {
			st.meta.Descriptions = map[string]string{}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return st, nil
}

func (s *store) metaPath() string       { return filepath.Join(s.confDir, "meta.yaml") }
func (s *store) configPath() string     { return filepath.Join(s.kubeDir, "config") }
func (s *store) path(name string) string { return filepath.Join(s.confDir, name+".yaml") }

func (s *store) saveMeta() error {
	data, err := yaml.Marshal(&s.meta)
	if err != nil {
		return err
	}
	return os.WriteFile(s.metaPath(), data, 0o644)
}

func (s *store) names() ([]string, error) {
	entries, err := os.ReadDir(s.confDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") || e.Name() == "meta.yaml" {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
	}
	sort.Strings(names)
	return names, nil
}

func (s *store) exists(name string) bool {
	_, err := os.Stat(s.path(name))
	return err == nil
}

func (s *store) desc(name string) string {
	return s.meta.Descriptions[name]
}

// current returns the active config name, or "" if ~/.kube/config is not a
// symlink managed by kconf.
func (s *store) current() string {
	target, err := os.Readlink(s.configPath())
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(s.kubeDir, target)
	}
	dir, file := filepath.Split(target)
	if filepath.Clean(dir) != s.confDir || !strings.HasSuffix(file, ".yaml") {
		return ""
	}
	return strings.TrimSuffix(file, ".yaml")
}

// switchTo points ~/.kube/config at the named config. A pre-existing regular
// file is moved aside, never overwritten.
func (s *store) switchTo(name string) error {
	if !s.exists(name) {
		return fmt.Errorf("config %q not found (kconf ls)", name)
	}
	cfg := s.configPath()
	if fi, err := os.Lstat(cfg); err == nil {
		if fi.Mode()&os.ModeSymlink == 0 {
			backup := cfg + ".kconf-backup"
			for i := 1; ; i++ {
				if _, err := os.Lstat(backup); os.IsNotExist(err) {
					break
				}
				backup = fmt.Sprintf("%s.kconf-backup.%d", cfg, i)
			}
			if err := os.Rename(cfg, backup); err != nil {
				return err
			}
			fmt.Printf("기존 config를 %s 로 백업했습니다\n", backup)
		} else if err := os.Remove(cfg); err != nil {
			return err
		}
	}
	return os.Symlink(s.path(name), cfg)
}

// server extracts the first cluster server URL for display purposes.
func (s *store) server(name string) string {
	data, err := os.ReadFile(s.path(name))
	if err != nil {
		return ""
	}
	var kc struct {
		Clusters []struct {
			Cluster struct {
				Server string `yaml:"server"`
			} `yaml:"cluster"`
		} `yaml:"clusters"`
	}
	if yaml.Unmarshal(data, &kc) != nil || len(kc.Clusters) == 0 {
		return ""
	}
	return kc.Clusters[0].Cluster.Server
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
