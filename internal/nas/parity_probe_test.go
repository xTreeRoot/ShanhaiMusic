package nas

import (
	"fmt"
	"testing"
)

// This fixed probe deliberately uses only pre-parity exported host contracts.
// The transaction runner changes product backing files, not these inputs.
func TestParityTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	fmt.Printf("NETWORK=%d NODE=%d BACKUP=%d VENDOR=%d\n",
		request(t, s, "alice", "GET", "api/network", nil).Code,
		request(t, s, "alice", "GET", "api/node", nil).Code,
		request(t, s, "alice", "GET", "api/backup/export", nil).Code,
		request(t, s, "alice", "GET", "vendor/dash.all.min.mjs", nil).Code)
}
