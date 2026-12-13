package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/management"
	"io"
)

func decodeConnection(r io.Reader, s *management.ConnectionStatus) error {
	b, e := io.ReadAll(io.LimitReader(r, 8193))
	if e != nil || len(b) > 8192 || json.Unmarshal(b, s) != nil {
		return fmt.Errorf("invalid approval response")
	}
	return nil
}
