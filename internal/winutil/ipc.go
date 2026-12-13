package winutil

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// IPCRequest is sent from CLI invocations to the running GoTrumpet tray daemon.
type IPCRequest struct {
	Token string   `json:"token"`
	Args  []string `json:"args"`
}

// IPCResponse is returned by the running GoTrumpet tray daemon.
type IPCResponse struct {
	OK     bool   `json:"ok"`
	Output string `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

type ipcInfo struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

// IPCServer handles local loopback CLI requests in the tray daemon.
type IPCServer struct {
	ln       net.Listener
	token    string
	infoPath string
}

func ipcFilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "GoTrumpet", "ipc.json")
}

// StartIPCServer binds a loopback TCP listener and writes its address & token for CLI clients.
func StartIPCServer(handler func(args []string) IPCResponse) (*IPCServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	token := hex.EncodeToString(raw[:])

	infoPath := ipcFilePath()
	_ = os.MkdirAll(filepath.Dir(infoPath), 0o755)
	data, _ := json.Marshal(ipcInfo{Addr: ln.Addr().String(), Token: token})
	_ = os.WriteFile(infoPath, data, 0o600)

	srv := &IPCServer{ln: ln, token: token, infoPath: infoPath}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.handleConn(conn, handler)
		}
	}()
	return srv, nil
}

func (s *IPCServer) handleConn(conn net.Conn, handler func(args []string) IPCResponse) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req IPCRequest
	if err := json.Unmarshal(line, &req); err != nil || req.Token != s.token {
		_ = json.NewEncoder(conn).Encode(IPCResponse{OK: false, Error: "unauthorized or invalid request"})
		return
	}
	resp := handler(req.Args)
	_ = json.NewEncoder(conn).Encode(resp)
}

// Close shuts down the IPC server and removes its discovery file.
func (s *IPCServer) Close() {
	if s == nil {
		return
	}
	_ = s.ln.Close()
	_ = os.Remove(s.infoPath)
}

// TrySendIPC attempts to forward CLI args to an already-running tray daemon.
// Returns (response, true) if a daemon handled it, or (_, false) if no daemon is reachable.
func TrySendIPC(args []string) (IPCResponse, bool) {
	raw, err := os.ReadFile(ipcFilePath())
	if err != nil {
		return IPCResponse{}, false
	}
	var info ipcInfo
	if err := json.Unmarshal(raw, &info); err != nil || info.Addr == "" || info.Token == "" {
		return IPCResponse{}, false
	}
	conn, err := net.DialTimeout("tcp", info.Addr, 400*time.Millisecond)
	if err != nil {
		return IPCResponse{}, false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	payload, _ := json.Marshal(IPCRequest{Token: info.Token, Args: args})
	if _, err := conn.Write(append(payload, '\n')); err != nil {
		return IPCResponse{}, false
	}
	var resp IPCResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return IPCResponse{}, false
	}
	return resp, true
}

// FormatError helper for consistent CLI error formatting.
func FormatIPCError(err error) IPCResponse {
	return IPCResponse{OK: false, Error: fmt.Sprint(err)}
}
