package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sshGracePeriod is how long a node's worker gets to finish and send its
// result after a SIGTERM request before the coordinator hard-closes the
// session. SSH-protocol signal delivery isn't reliably honored by every
// sshd, so this is best-effort-graceful, unlike single-node mode's fully
// cooperative ctx-based shutdown.
const sshGracePeriod = 5 * time.Second

// splitConfig divides cfg's rate/concurrency evenly across n nodes by
// reusing scaleConfig (montecarlo.go) with factor = 1/n. Every returned
// config keeps the same target/flow names as cfg, so results from every
// node share the same result keys and can be merged with mergeInto.
func splitConfig(cfg *simConfig, n int) []*simConfig {
	factor := 1.0 / float64(n)
	cfgs := make([]*simConfig, n)
	for i := range cfgs {
		cfgs[i] = scaleConfig(cfg, factor)
	}
	return cfgs
}

// runCoordinator dials every node over SSH, makes sure each has a matching
// loadtest binary, dispatches its slice of cfg as a worker job, and merges
// all nodes' results into one map keyed the same way a single-machine
// runSimulation would key it.
func runCoordinator(ctx context.Context, cfg *simConfig, nodes []nodeConfig, m *metrics) (map[string]*stats, error) {
	localPath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locating local binary: %w", err)
	}
	localHash, err := localSHA256(localPath)
	if err != nil {
		return nil, fmt.Errorf("hashing local binary: %w", err)
	}

	perNode := splitConfig(cfg, len(nodes))

	merged := make(map[string]*stats)
	var mu sync.Mutex
	var wg sync.WaitGroup
	errCh := make(chan error, len(nodes))

	for i, node := range nodes {
		i, node := i, node
		wg.Add(1)
		go func() {
			defer wg.Done()

			client, err := dialSSH(node)
			if err != nil {
				errCh <- err
				return
			}
			defer client.Close()

			if err := ensureBinary(client, node, localPath, localHash); err != nil {
				errCh <- err
				return
			}

			results, err := runWorker(ctx, client, node, toWire(perNode[i]))
			if err != nil {
				errCh <- fmt.Errorf("node %s: %w", node.host, err)
				return
			}

			mu.Lock()
			mergeInto(merged, results)
			mu.Unlock()
		}()
	}

	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return merged, fmt.Errorf("%d of %d node(s) failed: %w", len(errs), len(nodes), errors.Join(errs...))
	}
	return merged, nil
}

// dialSSH connects to a node, verifying its host key against known_hosts
// (never skipped) and authenticating via ssh-agent or an on-disk key.
func dialSSH(node nodeConfig) (*ssh.Client, error) {
	hostKeyCallback, err := knownhosts.New(node.knownHostsPath)
	if err != nil {
		return nil, fmt.Errorf("node %s: loading known_hosts %s: %w (run `ssh-keyscan -H %s >> %s` to trust it first)",
			node.host, node.knownHostsPath, err, node.host, node.knownHostsPath)
	}

	auth, err := nodeAuthMethod(node)
	if err != nil {
		return nil, fmt.Errorf("node %s: %w", node.host, err)
	}

	cfg := &ssh.ClientConfig{
		User:            node.user,
		Auth:            []ssh.AuthMethod{auth},
		HostKeyCallback: hostKeyCallback,
		Timeout:         10 * time.Second,
	}
	addr := fmt.Sprintf("%s:%d", node.host, node.port)
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, fmt.Errorf("node %s: dialing %s: %w", node.host, addr, err)
	}
	return client, nil
}

// nodeAuthMethod prefers ssh-agent (so encrypted/passphrase-protected keys
// work) and falls back to an on-disk key, which must be unencrypted.
func nodeAuthMethod(node nodeConfig) (ssh.AuthMethod, error) {
	if node.useAgent {
		sock := os.Getenv("SSH_AUTH_SOCK")
		if sock == "" {
			return nil, fmt.Errorf("agent: true but SSH_AUTH_SOCK is not set")
		}
		conn, err := net.Dial("unix", sock)
		if err != nil {
			return nil, fmt.Errorf("connecting to ssh-agent: %w", err)
		}
		agentClient := agent.NewClient(conn)
		return ssh.PublicKeysCallback(agentClient.Signers), nil
	}

	keyBytes, err := os.ReadFile(node.keyPath)
	if err != nil {
		return nil, fmt.Errorf("reading key %s: %w", node.keyPath, err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("parsing key %s (encrypted keys aren't supported here — use agent: true instead): %w", node.keyPath, err)
	}
	return ssh.PublicKeys(signer), nil
}

// ensureBinary confirms node can run this same binary: its OS/arch must
// match (no cross-compilation is attempted), and its remotePath must hash
// identically to the local binary, uploading a fresh copy if not.
func ensureBinary(client *ssh.Client, node nodeConfig, localPath, localHash string) error {
	goos, arch, err := remoteArch(client)
	if err != nil {
		return fmt.Errorf("node %s: checking remote arch: %w", node.host, err)
	}
	if goos != runtime.GOOS || arch != runtime.GOARCH {
		return fmt.Errorf("node %s is %s/%s, this binary is %s/%s — pre-place a matching binary at %s or build on a matching host",
			node.host, goos, arch, runtime.GOOS, runtime.GOARCH, node.remotePath)
	}

	remoteHash, err := remoteSHA256(client, node.remotePath)
	if err != nil {
		return fmt.Errorf("node %s: checking remote binary: %w", node.host, err)
	}
	if remoteHash == localHash {
		return nil
	}

	if err := uploadBinary(client, node, localPath); err != nil {
		return fmt.Errorf("node %s: uploading binary: %w", node.host, err)
	}

	remoteHash, err = remoteSHA256(client, node.remotePath)
	if err != nil {
		return fmt.Errorf("node %s: verifying uploaded binary: %w", node.host, err)
	}
	if remoteHash != localHash {
		return fmt.Errorf("node %s: uploaded binary hash mismatch after upload", node.host)
	}
	return nil
}

// uploadBinary streams the local binary to a temp path over an exec
// session's stdin and only moves it into place as the last step, so a
// crash mid-upload never leaves a corrupt-but-executable binary behind.
func uploadBinary(client *ssh.Client, node nodeConfig, localPath string) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}

	tmp := node.remotePath + ".tmp"
	cmd := fmt.Sprintf("cat > %s && chmod +x %s && mv %s %s", tmp, tmp, tmp, node.remotePath)
	if err := session.Start(cmd); err != nil {
		return err
	}

	if _, err := io.Copy(stdin, f); err != nil {
		return err
	}
	if err := stdin.Close(); err != nil {
		return err
	}
	return session.Wait()
}

func remoteArch(client *ssh.Client) (goos, arch string, err error) {
	session, err := client.NewSession()
	if err != nil {
		return "", "", err
	}
	defer session.Close()

	out, err := session.Output("uname -sm")
	if err != nil {
		return "", "", err
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return "", "", fmt.Errorf("unexpected uname output: %q", out)
	}
	return mapUnameOS(fields[0]), mapUnameArch(fields[1]), nil
}

func mapUnameOS(s string) string {
	switch s {
	case "Linux":
		return "linux"
	case "Darwin":
		return "darwin"
	default:
		return strings.ToLower(s)
	}
}

func mapUnameArch(s string) string {
	switch s {
	case "x86_64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return s
	}
}

// remoteSHA256 returns the sha256 hex digest of path on the node, or "" if
// the file doesn't exist.
func remoteSHA256(client *ssh.Client, path string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	cmd := fmt.Sprintf("sha256sum %s 2>/dev/null || shasum -a 256 %s 2>/dev/null || true", path, path)
	out, err := session.Output(cmd)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", nil
	}
	return fields[0], nil
}

func localSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// runWorker starts "<remotePath> -mode=worker" on node, writes wireCfg as
// its stdin job, and decodes its final JSON result from stdout. On
// ctx cancellation it asks the worker to stop and gives it sshGracePeriod
// to send a result before hard-closing the session.
func runWorker(ctx context.Context, client *ssh.Client, node nodeConfig, wireCfg wireConfig) (map[string]statsSnapshot, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("opening session: %w", err)
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("opening stdin: %w", err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("opening stdout: %w", err)
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("opening stderr: %w", err)
	}

	cmd := fmt.Sprintf("%s -mode=worker", node.remotePath)
	if err := session.Start(cmd); err != nil {
		return nil, fmt.Errorf("starting worker: %w", err)
	}

	go streamPrefixed(os.Stderr, stderr, node.host)

	payload, err := json.Marshal(wireCfg)
	if err != nil {
		return nil, fmt.Errorf("encoding job: %w", err)
	}
	go func() {
		stdin.Write(payload)
		stdin.Close()
	}()

	outCh := make(chan []byte, 1)
	readErrCh := make(chan error, 1)
	go func() {
		data, err := io.ReadAll(stdout)
		if err != nil {
			readErrCh <- err
			return
		}
		outCh <- data
	}()

	waitCh := make(chan error, 1)
	go func() { waitCh <- session.Wait() }()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		select {
		case <-waitCh:
		case <-time.After(sshGracePeriod):
			session.Close()
		}
		return nil, ctx.Err()
	case werr := <-waitCh:
		if werr != nil {
			return nil, fmt.Errorf("worker exited with error: %w", werr)
		}
	}

	var data []byte
	select {
	case data = <-outCh:
	case err := <-readErrCh:
		return nil, fmt.Errorf("reading worker output: %w", err)
	}

	var results map[string]statsSnapshot
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, fmt.Errorf("decoding worker results: %w", err)
	}
	return results, nil
}

func streamPrefixed(w io.Writer, r io.Reader, prefix string) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fmt.Fprintf(w, "[%s] %s\n", prefix, scanner.Text())
	}
}
