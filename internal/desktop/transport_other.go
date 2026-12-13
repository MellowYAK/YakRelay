//go:build !windows || !amd64

package desktop

import (
	"context"
	"fmt"
	"os/exec"
)

func verifyTransportFiles(context.Context, transportConfig) error {
	return fmt.Errorf("Managed desktop transport requires Windows amd64")
}
func startSSH(context.Context, transportConfig) (*exec.Cmd, func(), error) {
	return nil, nil, fmt.Errorf("Managed desktop transport requires Windows amd64")
}
