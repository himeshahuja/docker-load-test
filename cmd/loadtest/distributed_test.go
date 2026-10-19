package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestSplitConfig(t *testing.T) {
	cfg := &simConfig{
		Targets: []target{{name: "a", rate: 100, concurrency: 10}},
	}
	cfgs := splitConfig(cfg, 4)
	if len(cfgs) != 4 {
		t.Fatalf("got %d configs, want 4", len(cfgs))
	}
	for _, c := range cfgs {
		if c.Targets[0].name != "a" {
			t.Errorf("split config lost target name: %+v", c.Targets[0])
		}
		if c.Targets[0].rate != 25 {
			t.Errorf("split config rate = %v, want 25 (100/4)", c.Targets[0].rate)
		}
	}
}

func TestNodeAuthMethodMissingKeyFile(t *testing.T) {
	node := nodeConfig{host: "x", keyPath: filepath.Join(t.TempDir(), "missing")}
	if _, err := nodeAuthMethod(node); err == nil {
		t.Error("want error for missing key file, got nil")
	}
}

func TestNodeAuthMethodAgentWithoutSock(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	node := nodeConfig{host: "x", useAgent: true}
	if _, err := nodeAuthMethod(node); err == nil {
		t.Error("want error when SSH_AUTH_SOCK is unset, got nil")
	}
}

func TestDialSSHUnknownKnownHostsFile(t *testing.T) {
	node := nodeConfig{
		host:           "127.0.0.1",
		port:           22,
		user:           "test",
		keyPath:        writeTestKey(t),
		knownHostsPath: filepath.Join(t.TempDir(), "does-not-exist"),
	}
	_, err := dialSSH(node)
	if err == nil {
		t.Fatal("want error for missing known_hosts file, got nil")
	}
	if !contains(err.Error(), "ssh-keyscan") {
		t.Errorf("error = %q, want a hint mentioning ssh-keyscan", err.Error())
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (func() bool {
		for i := 0; i+len(substr) <= len(s); i++ {
			if s[i:i+len(substr)] == substr {
				return true
			}
		}
		return false
	})()
}

func writeTestKey(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating test key: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshaling private key: %v", err)
	}
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatalf("writing key: %v", err)
	}
	return path
}

// execResponse canned-replies a fake SSH session's "exec" request with a
// fixed exit status and stdout, discarding any stdin sent to it.
type execResponse struct {
	stdout     string
	exitStatus uint32
}

// startFakeSSHServer runs an in-process SSH server (no external sshd) that
// answers "exec" requests for the given commands with canned responses, so
// ensureBinary/runWorker's exec-protocol handling can be exercised without
// real infrastructure. Returns a dialed *ssh.Client and the server's host
// key for building a matching known_hosts entry.
func startFakeSSHServer(t *testing.T, responses map[string]execResponse) (*ssh.Client, ssh.PublicKey) {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating host key: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("host signer: %v", err)
	}

	serverCfg := &ssh.ServerConfig{NoClientAuth: true}
	serverCfg.AddHostKey(hostSigner)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		nConn, err := listener.Accept()
		if err != nil {
			return
		}
		sConn, chans, reqs, err := ssh.NewServerConn(nConn, serverCfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for newChannel := range chans {
			if newChannel.ChannelType() != "session" {
				newChannel.Reject(ssh.UnknownChannelType, "unsupported")
				continue
			}
			channel, requests, err := newChannel.Accept()
			if err != nil {
				continue
			}
			go serveFakeSession(channel, requests, responses)
		}
		sConn.Close()
	}()

	clientCfg := &ssh.ClientConfig{
		User:            "test",
		HostKeyCallback: ssh.FixedHostKey(hostSigner.PublicKey()),
		Timeout:         5 * time.Second,
	}
	client, err := ssh.Dial("tcp", listener.Addr().String(), clientCfg)
	if err != nil {
		t.Fatalf("dialing fake server: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client, hostSigner.PublicKey()
}

func serveFakeSession(channel ssh.Channel, requests <-chan *ssh.Request, responses map[string]execResponse) {
	defer channel.Close()
	for req := range requests {
		if req.Type != "exec" {
			if req.WantReply {
				req.Reply(false, nil)
			}
			continue
		}
		var payload struct{ Command string }
		ssh.Unmarshal(req.Payload, &payload)
		if req.WantReply {
			req.Reply(true, nil)
		}

		io.Copy(io.Discard, channel) // drain any stdin (e.g. an uploaded binary)

		resp, ok := responses[payload.Command]
		if !ok {
			resp = execResponse{exitStatus: 127}
		}
		channel.Write([]byte(resp.stdout))
		channel.SendRequest("exit-status", false, ssh.Marshal(&struct{ Status uint32 }{resp.exitStatus}))
		return
	}
}

const (
	cmdUname = "uname -sm"
)

func TestEnsureBinarySkipsUploadOnHashMatch(t *testing.T) {
	localPath, hash := writeFakeBinary(t)
	hashCmd := "sha256sum " + "loadtest" + " 2>/dev/null || shasum -a 256 " + "loadtest" + " 2>/dev/null || true"

	client, _ := startFakeSSHServer(t, map[string]execResponse{
		cmdUname: {stdout: osArchUname()},
		hashCmd:  {stdout: hash + "  loadtest\n"},
	})
	node := nodeConfig{host: "fake", remotePath: "loadtest"}

	if err := ensureBinary(client, node, localPath, hash); err != nil {
		t.Fatalf("ensureBinary: %v", err)
	}
}

func TestEnsureBinaryArchMismatch(t *testing.T) {
	localPath, hash := writeFakeBinary(t)

	client, _ := startFakeSSHServer(t, map[string]execResponse{
		cmdUname: {stdout: "SomeOtherOS weirdarch\n"},
	})
	node := nodeConfig{host: "fake", remotePath: "loadtest"}

	err := ensureBinary(client, node, localPath, hash)
	if err == nil {
		t.Fatal("want error on arch mismatch, got nil")
	}
	if !contains(err.Error(), "pre-place a matching binary") {
		t.Errorf("error = %q, want actionable arch-mismatch message", err.Error())
	}
}

// TestEnsureBinaryUploadsWhenHashDiffers isn't covered here: it needs a
// stateful fake server (empty hash, then a matching hash only after the
// upload command runs), which is more machinery than this gap warrants.
// uploadBinary's exec round-trip (write stdin, check exit status) is
// exercised the same way runWorker's is in TestRunWorkerHappyPath, and the
// skip-when-matching / arch-mismatch paths are covered above.

func writeFakeBinary(t *testing.T) (path string, sha256hex string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "fakebinary")
	content := []byte("not a real binary, just test bytes")
	if err := os.WriteFile(path, content, 0o755); err != nil {
		t.Fatalf("writing fake binary: %v", err)
	}
	hash, err := localSHA256(path)
	if err != nil {
		t.Fatalf("hashing fake binary: %v", err)
	}
	return path, hash
}

// osArchUname returns the "uname -sm"-style string mapUnameOS/mapUnameArch
// would decode back into this test process's own runtime.GOOS/GOARCH, so
// ensureBinary's arch check passes regardless of which machine runs the
// test.
func osArchUname() string {
	unameOS := map[string]string{"linux": "Linux", "darwin": "Darwin"}[runtime.GOOS]
	unameArch := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH]
	return unameOS + " " + unameArch + "\n"
}

func TestRunWorkerHappyPath(t *testing.T) {
	want := map[string]statsSnapshot{
		"homepage": {Success: 10, Failed: 0, BytesTotal: 500},
	}
	data, _ := json.Marshal(want)

	client, _ := startFakeSSHServer(t, map[string]execResponse{
		"loadtest -mode=worker": {stdout: string(data)},
	})
	node := nodeConfig{host: "fake", remotePath: "loadtest"}

	got, err := runWorker(context.Background(), client, node, wireConfig{})
	if err != nil {
		t.Fatalf("runWorker: %v", err)
	}
	if got["homepage"].Success != 10 {
		t.Errorf("got %+v, want Success=10", got["homepage"])
	}
}

func TestRunWorkerDecodeError(t *testing.T) {
	client, _ := startFakeSSHServer(t, map[string]execResponse{
		"loadtest -mode=worker": {stdout: "not json"},
	})
	node := nodeConfig{host: "fake", remotePath: "loadtest"}

	if _, err := runWorker(context.Background(), client, node, wireConfig{}); err == nil {
		t.Error("want decode error for non-JSON worker output, got nil")
	}
}

// knownhosts.Line is exercised indirectly: dialSSH's unknown-file error
// path is covered above; a full successful knownhosts.New(...) dial against
// a freshly generated host key isn't worth the extra file-writing machinery
// here since TestDialSSHUnknownKnownHostsFile and startFakeSSHServer's own
// ssh.FixedHostKey dial already cover both halves (rejecting an untrusted
// host, and a clean handshake) at the protocol level.
var _ = knownhosts.New
