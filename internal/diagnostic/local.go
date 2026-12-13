package diagnostic

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var localMu sync.Mutex

const maxLocalLog = 2 * 1024 * 1024

func LocalPath() string {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var err error
		root, err = os.UserConfigDir()
		if err != nil {
			return ""
		}
	}
	return filepath.Join(root, "YakRelayClient", "logs", "operations.log")
}

// Local only accepts preclassified operational events, never request data.
func Local(line string) {
	localMu.Lock()
	defer localMu.Unlock()
	path := LocalPath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		fmt.Fprintln(os.Stderr, "YakRelay: diagnostic directory unavailable")
		return
	}
	if st, err := os.Stat(path); err == nil && st.Size() >= maxLocalLog {
		_ = os.Remove(path + ".1")
		if err = os.Rename(path, path+".1"); err != nil {
			fmt.Fprintln(os.Stderr, "YakRelay: diagnostic rotation failed")
			return
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "YakRelay: diagnostic file unavailable")
		return
	}
	defer f.Close()
	if _, err = fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), line); err != nil {
		fmt.Fprintln(os.Stderr, "YakRelay: diagnostic write failed")
	}
}
