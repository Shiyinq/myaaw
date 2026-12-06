package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"myaaw/internal/config"
)

// AntigravityUsageBucket represents a single quota window (weekly or 5h) for a
// model group reported by `agy usage --json`.
type AntigravityUsageBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description,omitempty"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	ResetTime         string  `json:"reset_time,omitempty"`
	Disabled          bool    `json:"disabled,omitempty"`
}

// AntigravityUsageGroup represents one model family quota group (e.g. Gemini
// Models or Claude and GPT models) reported by `agy usage --json`.
type AntigravityUsageGroup struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	Buckets     []AntigravityUsageBucket `json:"buckets"`
}

// AntigravityUsage is the normalized response returned by
// GET /runtimes/antigravity/usage.
type AntigravityUsage struct {
	Available   bool                    `json:"available"`
	Description string                  `json:"description,omitempty"`
	Groups      []AntigravityUsageGroup `json:"groups"`
	FetchedAt   string                  `json:"fetched_at,omitempty"`
	Cached      bool                    `json:"cached,omitempty"`
	Error       string                  `json:"error,omitempty"`
}

type agyUsageRawEnvelope struct {
	Status   string `json:"status"`
	Response string `json:"response"`
	Error    string `json:"error"`
	Command  *struct {
		Name string `json:"name"`
		Data *struct {
			Description string                  `json:"description"`
			Groups      []AntigravityUsageGroup `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

type cachedAntigravityUsage struct {
	bin       string
	fetchedAt time.Time
	value     AntigravityUsage
}

type antigravityUsageInflight struct {
	done  chan struct{}
	value AntigravityUsage
}

var (
	antigravityUsageMu      sync.Mutex
	antigravityUsageCache   *cachedAntigravityUsage
	antigravityUsageRunning *antigravityUsageInflight
	antigravityUsageTTL     = 2 * time.Minute
)

// InvalidateAntigravityUsageCache drops the cached `agy usage --json` snapshot
// so auth changes or manual updates immediately probe fresh quota data.
func InvalidateAntigravityUsageCache() {
	antigravityUsageMu.Lock()
	antigravityUsageCache = nil
	antigravityUsageMu.Unlock()
}

func cloneAntigravityUsage(in AntigravityUsage) AntigravityUsage {
	out := in
	if len(in.Groups) > 0 {
		out.Groups = make([]AntigravityUsageGroup, len(in.Groups))
		for i, g := range in.Groups {
			if len(g.Buckets) > 0 {
				g.Buckets = append([]AntigravityUsageBucket(nil), g.Buckets...)
			}
			out.Groups[i] = g
		}
	}
	return out
}

// FetchAntigravityUsageCached executes `agy usage --json` and caches successful
// quota snapshots for 2 minutes (antigravityUsageTTL) with inflight
// deduplication. Pass refresh=true to bypass the cache.
func FetchAntigravityUsageCached(parent context.Context, command string, refresh bool) AntigravityUsage {
	cmdName := strings.TrimSpace(command)
	if cmdName == "" {
		cmdName = "agy"
	}
	resolved, err := ResolveBinary(cmdName)
	if err != nil || strings.TrimSpace(resolved) == "" {
		return AntigravityUsage{
			Available: false,
			Groups:    []AntigravityUsageGroup{},
		}
	}

	antigravityUsageMu.Lock()
	if !refresh && antigravityUsageCache != nil &&
		antigravityUsageCache.bin == resolved &&
		time.Since(antigravityUsageCache.fetchedAt) < antigravityUsageTTL {
		out := cloneAntigravityUsage(antigravityUsageCache.value)
		out.Cached = true
		antigravityUsageMu.Unlock()
		return out
	}
	if running := antigravityUsageRunning; running != nil && !refresh {
		antigravityUsageMu.Unlock()
		select {
		case <-running.done:
			out := cloneAntigravityUsage(running.value)
			return out
		case <-parent.Done():
			return AntigravityUsage{
				Available: true,
				Groups:    []AntigravityUsageGroup{},
				Error:     parent.Err().Error(),
			}
		}
	}
	inflight := &antigravityUsageInflight{done: make(chan struct{})}
	antigravityUsageRunning = inflight
	antigravityUsageMu.Unlock()

	res := probeAntigravityUsage(parent, resolved)

	antigravityUsageMu.Lock()
	if res.Available && res.Error == "" && len(res.Groups) > 0 {
		antigravityUsageCache = &cachedAntigravityUsage{
			bin:       resolved,
			fetchedAt: time.Now(),
			value:     cloneAntigravityUsage(res),
		}
	}
	inflight.value = cloneAntigravityUsage(res)
	close(inflight.done)
	if antigravityUsageRunning == inflight {
		antigravityUsageRunning = nil
	}
	antigravityUsageMu.Unlock()

	return res
}

func probeAntigravityUsage(parent context.Context, resolvedBin string) AntigravityUsage {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()

	stdout, stderr, exitCode, err := runAntigravityUsageCLI(ctx, resolvedBin)
	if err != nil {
		msg := strings.TrimSpace(firstCleanLine(stderr))
		if msg == "" {
			msg = strings.TrimSpace(firstCleanLine(stdout))
		}
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "Timed out while querying Antigravity usage"
		} else if msg == "" {
			msg = fmt.Sprintf("Antigravity usage command failed (exit %d)", exitCode)
		}
		return AntigravityUsage{
			Available: true,
			Groups:    []AntigravityUsageGroup{},
			FetchedAt: time.Now().UTC().Format(time.RFC3339),
			Error:     msg,
		}
	}

	parsed, parseErr := parseAntigravityUsageJSON(stdout)
	if parseErr != nil {
		return AntigravityUsage{
			Available: true,
			Groups:    []AntigravityUsageGroup{},
			FetchedAt: time.Now().UTC().Format(time.RFC3339),
			Error:     parseErr.Error(),
		}
	}
	parsed.Available = true
	parsed.FetchedAt = time.Now().UTC().Format(time.RFC3339)
	return parsed
}

func runAntigravityUsageCLI(ctx context.Context, bin string) (string, string, int, error) {
	cmd := exec.Command(bin, "usage", "--json")
	configureProcessGroup(cmd)
	cmd.Stdin = nil
	cmd.Dir = os.TempDir()
	env := setEnvVar(append([]string(nil), os.Environ()...), "PATH", EnrichedPATH())
	applyTelemetryOptOutEnv(func(k, v string) {
		env = setEnvVar(env, k, v)
	}, config.RuntimeConfig{Preset: "antigravity", Command: bin})
	cmd.Env = env

	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Start(); err != nil {
		return "", "", -1, err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			terminateProcessGroup(cmd)
		case <-done:
		}
	}()
	waitErr := cmd.Wait()
	close(done)

	stdout := stripANSI(outBuf.String())
	stderr := stripANSI(errBuf.String())
	if ctx.Err() != nil {
		return stdout, stderr, -1, ctx.Err()
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return stdout, stderr, exitErr.ExitCode(), waitErr
		}
		return stdout, stderr, -1, waitErr
	}
	return stdout, stderr, 0, nil
}

func parseAntigravityUsageJSON(raw string) (AntigravityUsage, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return AntigravityUsage{}, errors.New("empty response from agy usage --json")
	}
	var env agyUsageRawEnvelope
	if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
		start := strings.IndexByte(trimmed, '{')
		end := strings.LastIndexByte(trimmed, '}')
		if start < 0 || end <= start {
			return AntigravityUsage{}, fmt.Errorf("invalid JSON from agy usage: %w", err)
		}
		if err2 := json.Unmarshal([]byte(trimmed[start:end+1]), &env); err2 != nil {
			return AntigravityUsage{}, fmt.Errorf("invalid JSON from agy usage: %w", err2)
		}
	}
	if env.Status != "" && !strings.EqualFold(env.Status, "SUCCESS") {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = strings.TrimSpace(env.Response)
		}
		if msg == "" {
			msg = fmt.Sprintf("agy usage returned status %s", env.Status)
		}
		return AntigravityUsage{}, errors.New(msg)
	}
	if env.Command == nil || env.Command.Data == nil {
		return AntigravityUsage{}, errors.New("agy usage payload missing command.data")
	}
	groups := env.Command.Data.Groups
	if groups == nil {
		groups = []AntigravityUsageGroup{}
	}
	for gi := range groups {
		if groups[gi].Buckets == nil {
			groups[gi].Buckets = []AntigravityUsageBucket{}
		}
		for bi := range groups[gi].Buckets {
			f := groups[gi].Buckets[bi].RemainingFraction
			if f < 0 {
				f = 0
			} else if f > 1 {
				f = 1
			}
			groups[gi].Buckets[bi].RemainingFraction = f
		}
	}
	return AntigravityUsage{
		Available:   true,
		Description: env.Command.Data.Description,
		Groups:      groups,
	}, nil
}
