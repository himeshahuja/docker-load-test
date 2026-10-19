package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// rawNodeConfig mirrors a nodes.yaml file's shape exactly, so it parses with
// plain yaml.Unmarshal. loadNodes resolves defaults into nodeConfig.
type rawNodesFile struct {
	Nodes []rawNodeConfig `yaml:"nodes"`
}

type rawNodeConfig struct {
	Host           string `yaml:"host"`
	Port           int    `yaml:"port"`
	User           string `yaml:"user"`
	Key            string `yaml:"key"`
	Agent          bool   `yaml:"agent"`
	RemotePath     string `yaml:"remote_path"`
	KnownHostsPath string `yaml:"known_hosts"`
}

// nodeConfig is one resolved worker node a coordinator SSHes into to run a
// slice of the simulation.
type nodeConfig struct {
	host           string
	port           int
	user           string
	keyPath        string
	useAgent       bool
	remotePath     string
	knownHostsPath string
}

const defaultRemotePath = "loadtest"

// loadNodes reads a standalone nodes.yaml listing the worker nodes a
// coordinator run (-nodes=...) should dispatch to. Kept separate from the
// simulation config so existing single-node YAML files need no changes.
func loadNodes(path string) ([]nodeConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading nodes file: %w", err)
	}
	var raw rawNodesFile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing nodes file: %w", err)
	}
	if len(raw.Nodes) == 0 {
		return nil, fmt.Errorf("nodes file must list at least one node")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	defaultKnownHosts := ""
	if home != "" {
		defaultKnownHosts = home + "/.ssh/known_hosts"
	}

	nodes := make([]nodeConfig, 0, len(raw.Nodes))
	for i, n := range raw.Nodes {
		if n.Host == "" {
			return nil, fmt.Errorf("node %d: host is required", i)
		}
		if n.User == "" {
			return nil, fmt.Errorf("node %d (%s): user is required", i, n.Host)
		}
		if !n.Agent && n.Key == "" {
			return nil, fmt.Errorf("node %d (%s): must set either agent: true or a key path", i, n.Host)
		}
		port := n.Port
		if port == 0 {
			port = 22
		}
		remotePath := n.RemotePath
		if remotePath == "" {
			remotePath = defaultRemotePath
		}
		knownHosts := n.KnownHostsPath
		if knownHosts == "" {
			knownHosts = defaultKnownHosts
		}
		nodes = append(nodes, nodeConfig{
			host:           n.Host,
			port:           port,
			user:           n.User,
			keyPath:        n.Key,
			useAgent:       n.Agent,
			remotePath:     remotePath,
			knownHostsPath: knownHosts,
		})
	}
	return nodes, nil
}
