package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"myaaw/internal/config"
)

// CodexUsageWindow represents one rate-limit window reported by
// `codex app-server` (`account/rateLimits/read`), e.g. a 5-hour or weekly window.
type CodexUsageWindow struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	Window             string  `json:"window"`
	WindowDurationMins int     `json:"window_duration_mins,omitempty"`
	UsedPercent        float64 `json:"used_percent"`
	RemainingFraction  float64 `json:"remaining_fraction"`
	ResetTime          string  `json:"reset_time,omitempty"`
}

// CodexUsageCredits holds optional ChatGPT/Codex credit balance metadata.
type CodexUsageCredits struct {
	HasCredits bool   `json:"has_credits"`
	Unlimited  bool   `json:"unlimited"`
	Balance    string `json:"balance,omitempty"`
}

// CodexUsage is the normalized response returned by GET /runtimes/codex/usage.
type CodexUsage struct {
	Available bool               `json:"available"`
	PlanType  string             `json:"plan_type,omitempty"`
	Windows   []CodexUsageWindow `json:"windows"`
	Credits   *CodexUsageCredits `json:"credits,omitempty"`
	FetchedAt string             `json:"fetched_at,omitempty"`
	Cached    bool               `json:"cached,omitempty"`
	Error     string             `json:"error,omitempty"`
}

type codexRawWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	WindowDurationMins int     `json:"windowDurationMins"`
	ResetsAt           any     `json:"resetsAt"`
}

type codexRawCredits struct {
	HasCredits bool `json:"hasCredits"`
	Unlimited  bool `json:"unlimited"`
	Balance    any  `json:"balance"`
}

type codexRawSnapshot struct {
	LimitID   string           `json:"limitId"`
	LimitName string           `json:"limitName"`
	PlanType  string           `json:"planType"`
	Primary   *codexRawWindow  `json:"primary"`
	Secondary *codexRawWindow  `json:"secondary"`
	Credits   *codexRawCredits `json:"credits"`
}

type codexRateLimitsReadResult struct {
	PlanType            string                      `json:"planType"`
	Credits             *codexRawCredits            `json:"credits"`
	RateLimits          *codexRawSnapshot           `json:"rateLimits"`
	RateLimitsByLimitID map[string]codexRawSnapshot `json:"rateLimitsByLimitId"`
}

type cachedCodexUsage struct {
	bin       string
	fetchedAt time.Time
	value     CodexUsage
}

type codexUsageInflight struct {
	done  chan struct{}
	value CodexUsage
}

var (
	codexUsageMu      sync.Mutex
	codexUsageCache   *cachedCodexUsage
	codexUsageRunning *codexUsageInflight
	codexUsageTTL     = 2 * time.Minute
)

// InvalidateCodexUsageCache drops the cached `codex app-server` rate-limit
// snapshot so auth changes or updates immediately fetch fresh quota data.
func InvalidateCodexUsageCache() {
	codexUsageMu.Lock()
	codexUsageCache = nil
	codexUsageMu.Unlock()
}

func cloneCodexUsage(in CodexUsage) CodexUsage {
	out := in
	if len(in.Windows) > 0 {
		out.Windows = append([]CodexUsageWindow(nil), in.Windows...)
	}
	if in.Credits != nil {
		c := *in.Credits
		out.Credits = &c
	}
	return out
}

// FetchCodexUsageCached queries `codex app-server` using the official JSON-RPC
// `account/rateLimits/read` method (without creating any thread/session) and
// caches successful responses for 2 minutes with inflight deduplication.
func FetchCodexUsageCached(parent context.Context, command string, refresh bool) CodexUsage {
	cmdName := strings.TrimSpace(command)
	if cmdName == "" {
		cmdName = "codex"
	}
	resolved, err := ResolveBinary(cmdName)
	if err != nil || strings.TrimSpace(resolved) == "" {
		return CodexUsage{
			Available: false,
			Windows:   []CodexUsageWindow{},
		}
	}

	codexUsageMu.Lock()
	if !refresh && codexUsageCache != nil &&
		codexUsageCache.bin == resolved &&
		time.Since(codexUsageCache.fetchedAt) < codexUsageTTL {
		out := cloneCodexUsage(codexUsageCache.value)
		out.Cached = true
		codexUsageMu.Unlock()
		return out
	}
	if running := codexUsageRunning; running != nil && !refresh {
		codexUsageMu.Unlock()
		select {
		case <-running.done:
			return cloneCodexUsage(running.value)
		case <-parent.Done():
			return CodexUsage{
				Available: true,
				Windows:   []CodexUsageWindow{},
				Error:     parent.Err().Error(),
			}
		}
	}
	inflight := &codexUsageInflight{done: make(chan struct{})}
	codexUsageRunning = inflight
	codexUsageMu.Unlock()

	res := probeCodexUsage(parent, resolved)

	codexUsageMu.Lock()
	if res.Available && res.Error == "" && (len(res.Windows) > 0 || res.PlanType != "" || res.Credits != nil) {
		codexUsageCache = &cachedCodexUsage{
			bin:       resolved,
			fetchedAt: time.Now(),
			value:     cloneCodexUsage(res),
		}
	}
	inflight.value = cloneCodexUsage(res)
	close(inflight.done)
	if codexUsageRunning == inflight {
		codexUsageRunning = nil
	}
	codexUsageMu.Unlock()

	return res
}

func probeCodexUsage(parent context.Context, resolvedBin string) CodexUsage {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()

	rawResult, err := runCodexRateLimitsRPC(ctx, resolvedBin)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "Timed out while querying Codex usage"
		}
		return CodexUsage{
			Available: true,
			Windows:   []CodexUsageWindow{},
			FetchedAt: time.Now().UTC().Format(time.RFC3339),
			Error:     msg,
		}
	}

	parsed, parseErr := parseCodexRateLimitsResult(rawResult)
	if parseErr != nil {
		return CodexUsage{
			Available: true,
			Windows:   []CodexUsageWindow{},
			FetchedAt: time.Now().UTC().Format(time.RFC3339),
			Error:     parseErr.Error(),
		}
	}
	parsed.Available = true
	parsed.FetchedAt = time.Now().UTC().Format(time.RFC3339)
	return parsed
}

func runCodexRateLimitsRPC(ctx context.Context, bin string) (json.RawMessage, error) {
	cmd := exec.Command(bin, "app-server")
	configureProcessGroup(cmd)
	cmd.Dir = os.TempDir()
	env := setEnvVar(append([]string(nil), os.Environ()...), "PATH", EnrichedPATH())
	applyTelemetryOptOutEnv(func(k, v string) {
		env = setEnvVar(env, k, v)
	}, config.RuntimeConfig{Preset: "codex", Command: bin})
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = nil

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = stdin.Close()
		terminateProcessGroup(cmd)
		_ = cmd.Wait()
	}()

	writeMsg := func(payload map[string]any) error {
		data, mErr := json.Marshal(payload)
		if mErr != nil {
			return mErr
		}
		_, wErr := stdin.Write(append(data, '\n'))
		return wErr
	}

	if err := writeMsg(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"clientInfo": map[string]any{"name": "myaaw", "version": "1.0.0"},
		},
	}); err != nil {
		return nil, err
	}

	type lineRes struct {
		line string
		eof  bool
	}
	lines := make(chan lineRes, 16)
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			lines <- lineRes{line: strings.TrimSpace(sc.Text())}
		}
		lines <- lineRes{eof: true}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case res := <-lines:
			if res.eof {
				return nil, errors.New("codex app-server closed before returning rate limits")
			}
			if !strings.HasPrefix(res.line, "{") {
				continue
			}
			var msg jsonRPCMessage
			if json.Unmarshal([]byte(res.line), &msg) != nil || len(msg.ID) == 0 {
				continue
			}
			var id int
			if json.Unmarshal(msg.ID, &id) != nil {
				continue
			}
			if msg.Error != nil {
				return nil, errors.New(strings.TrimSpace(msg.Error.Message))
			}
			switch id {
			case 1:
				if err := writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"method":  "initialized",
					"params":  map[string]any{},
				}); err != nil {
					return nil, err
				}
				if err := writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"id":      2,
					"method":  "account/rateLimits/read",
					"params":  map[string]any{},
				}); err != nil {
					return nil, err
				}
			case 2:
				return msg.Result, nil
			}
		}
	}
}

func parseCodexRateLimitsResult(raw json.RawMessage) (CodexUsage, error) {
	if len(raw) == 0 {
		return CodexUsage{}, errors.New("empty response from codex account/rateLimits/read")
	}
	var payload codexRateLimitsReadResult
	if err := json.Unmarshal(raw, &payload); err != nil {
		return CodexUsage{}, fmt.Errorf("invalid JSON from codex account/rateLimits/read: %w", err)
	}

	snap := payload.RateLimits
	if snap == nil && len(payload.RateLimitsByLimitID) > 0 {
		if def, ok := payload.RateLimitsByLimitID["codex"]; ok {
			snap = &def
		} else {
			keys := make([]string, 0, len(payload.RateLimitsByLimitID))
			for k := range payload.RateLimitsByLimitID {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			first := payload.RateLimitsByLimitID[keys[0]]
			snap = &first
		}
	}

	planType := strings.TrimSpace(payload.PlanType)
	if planType == "" && snap != nil {
		planType = strings.TrimSpace(snap.PlanType)
	}

	rawCredits := payload.Credits
	if rawCredits == nil && snap != nil {
		rawCredits = snap.Credits
	}
	var credits *CodexUsageCredits
	if rawCredits != nil {
		credits = &CodexUsageCredits{
			HasCredits: rawCredits.HasCredits,
			Unlimited:  rawCredits.Unlimited,
			Balance:    formatCodexCreditBalance(rawCredits.Balance),
		}
	}

	windows := make([]CodexUsageWindow, 0, 2)
	if snap != nil {
		if snap.Primary != nil {
			windows = append(windows, buildCodexWindow("primary", snap.Primary))
		}
		if snap.Secondary != nil {
			windows = append(windows, buildCodexWindow("secondary", snap.Secondary))
		}
	}

	// Sort shorter duration first (e.g. 5h before weekly) so concentric rings
	// deterministically map outer=short window and inner=long window.
	sort.SliceStable(windows, func(i, j int) bool {
		di, dj := windows[i].WindowDurationMins, windows[j].WindowDurationMins
		if di == 0 {
			return false
		}
		if dj == 0 {
			return true
		}
		return di < dj
	})

	return CodexUsage{
		Available: true,
		PlanType:  planType,
		Windows:   windows,
		Credits:   credits,
	}, nil
}

func buildCodexWindow(slot string, w *codexRawWindow) CodexUsageWindow {
	used := w.UsedPercent
	if used < 0 {
		used = 0
	} else if used > 100 {
		used = 100
	}
	rem := 1.0 - used/100.0
	if rem < 0 {
		rem = 0
	} else if rem > 1 {
		rem = 1
	}

	kind, name := classifyCodexWindow(w.WindowDurationMins, slot)
	return CodexUsageWindow{
		ID:                 fmt.Sprintf("codex-%s", kind),
		Name:               name,
		Window:             kind,
		WindowDurationMins: w.WindowDurationMins,
		UsedPercent:        used,
		RemainingFraction:  rem,
		ResetTime:          parseCodexResetTime(w.ResetsAt),
	}
}

func classifyCodexWindow(mins int, slot string) (string, string) {
	switch {
	case mins == 300:
		return "5h", "5h limit"
	case mins == 10080:
		return "weekly", "Weekly limit"
	case mins >= 1440 && mins%1440 == 0:
		days := mins / 1440
		if days == 7 {
			return "weekly", "Weekly limit"
		}
		return fmt.Sprintf("%dd", days), fmt.Sprintf("%dd limit", days)
	case mins >= 60 && mins%60 == 0:
		hours := mins / 60
		return fmt.Sprintf("%dh", hours), fmt.Sprintf("%dh limit", hours)
	case mins > 0:
		return fmt.Sprintf("%dm", mins), fmt.Sprintf("%dm limit", mins)
	case slot == "secondary":
		return "weekly", "Weekly limit"
	default:
		return "5h", "5h limit"
	}
}

func parseCodexResetTime(raw any) string {
	switch v := raw.(type) {
	case float64:
		if v <= 0 {
			return ""
		}
		sec := int64(v)
		if sec > 1_000_000_000_000 {
			return time.UnixMilli(sec).UTC().Format(time.RFC3339)
		}
		return time.Unix(sec, 0).UTC().Format(time.RFC3339)
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return ""
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			if n > 1_000_000_000_000 {
				return time.UnixMilli(n).UTC().Format(time.RFC3339)
			}
			return time.Unix(n, 0).UTC().Format(time.RFC3339)
		}
		return s
	default:
		return ""
	}
}

func formatCodexCreditBalance(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', 2, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}
