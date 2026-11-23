package core

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Audit struct {
	mu sync.Mutex
	f  *os.File
}

func OpenAudit(path string) (*Audit, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	f.Chmod(0o600)
	return &Audit{f: f}, nil
}

func (a *Audit) Log(method, tool string, args any, resultSize int, status string) {
	if a == nil {
		return
	}
	line, _ := json.Marshal(map[string]any{
		"time": time.Now().UTC().Format(time.RFC3339Nano), "method": method, "tool": tool,
		"arguments": Redact(args), "result_size": resultSize, "status": Redact(status),
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	a.f.Write(append(line, '\n'))
}

var (
	secretKey = regexp.MustCompile(`(?i)(token|secret|password|passwd|authorization|api[-_]?key|cookie|bearer)`)
	secretVal = regexp.MustCompile(`eyJ[\w-]{8,}\.[\w-]{8,}\.[\w-]*|(?i)bearer\s+\S+|\b(sk|pk|ghp|gho|xox[abps]|oat|rt)[-_][\w-]{16,}|\b[A-Za-z0-9+/_-]{40,}={0,2}`)
)

// Redact masks values under secret-looking keys and token-looking substrings.
// ponytail: heuristic; a 40+ char id gets masked too, which is fine for a log.
func Redact(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if secretKey.MatchString(k) {
				out[k] = "[REDACTED]"
			} else {
				out[k] = Redact(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = Redact(x[i])
		}
		return out
	case string:
		return secretVal.ReplaceAllString(x, "[REDACTED]")
	case nil, bool, float64, json.Number:
		return x
	default: // structs etc: round-trip through JSON
		b, err := json.Marshal(x)
		if err != nil {
			return "[unloggable]"
		}
		var g any
		json.Unmarshal(b, &g)
		return Redact(g)
	}
}

func isNotif(method string) bool { return strings.HasPrefix(method, "notifications/") }
