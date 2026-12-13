package winutil

import (
	"testing"
)

func TestIPCRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)

	srv, err := StartIPCServer(func(args []string) IPCResponse {
		return IPCResponse{OK: true, Output: "echo:" + args[0]}
	})
	if err != nil {
		t.Fatalf("StartIPCServer: %v", err)
	}
	defer srv.Close()

	resp, handled := TrySendIPC([]string{"list"})
	if !handled || !resp.OK || resp.Output != "echo:list" {
		t.Fatalf("TrySendIPC got resp=%+v handled=%v", resp, handled)
	}
}
