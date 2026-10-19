package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeNodesFile(t *testing.T, contents string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("writing nodes file: %v", err)
	}
	return path
}

func TestLoadNodesDefaults(t *testing.T) {
	path := writeNodesFile(t, `
nodes:
  - host: 10.0.0.5
    user: deploy
    key: /home/deploy/.ssh/id_ed25519
`)
	nodes, err := loadNodes(path)
	if err != nil {
		t.Fatalf("loadNodes: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(nodes))
	}
	n := nodes[0]
	if n.host != "10.0.0.5" || n.user != "deploy" || n.keyPath != "/home/deploy/.ssh/id_ed25519" {
		t.Errorf("node = %+v, want host/user/key as given", n)
	}
	if n.port != 22 {
		t.Errorf("port = %d, want default 22", n.port)
	}
	if n.remotePath != "loadtest" {
		t.Errorf("remotePath = %q, want default %q", n.remotePath, "loadtest")
	}
}

func TestLoadNodesOverrides(t *testing.T) {
	path := writeNodesFile(t, `
nodes:
  - host: worker1
    port: 2222
    user: ci
    agent: true
    remote_path: /usr/local/bin/loadtest
    known_hosts: /tmp/known_hosts
`)
	nodes, err := loadNodes(path)
	if err != nil {
		t.Fatalf("loadNodes: %v", err)
	}
	n := nodes[0]
	if n.port != 2222 || !n.useAgent || n.remotePath != "/usr/local/bin/loadtest" || n.knownHostsPath != "/tmp/known_hosts" {
		t.Errorf("node = %+v, want overrides applied", n)
	}
}

func TestLoadNodesRequiresHostAndUser(t *testing.T) {
	cases := []string{
		`nodes: [{user: deploy, key: k}]`,
		`nodes: [{host: 10.0.0.5, key: k}]`,
		`nodes: [{host: 10.0.0.5, user: deploy}]`,
	}
	for _, c := range cases {
		path := writeNodesFile(t, c)
		if _, err := loadNodes(path); err == nil {
			t.Errorf("loadNodes(%q): want error, got nil", c)
		}
	}
}

func TestLoadNodesRequiresAtLeastOneNode(t *testing.T) {
	path := writeNodesFile(t, `nodes: []`)
	if _, err := loadNodes(path); err == nil {
		t.Error("loadNodes with no nodes: want error, got nil")
	}
}
