package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"myaaw/internal/config"
	"myaaw/internal/provider"
)

// stoppingProvider streams a fragment and then waits until the run context is
// cancelled, which is what a stop request looks like from inside the loop.
type stoppingProvider struct {
	started chan struct{}
	text    string
}

func (p *stoppingProvider) ProviderName() string { return "test" }

func (p *stoppingProvider) DefaultModel(modelName string) string {
	if modelName == "" {
		return "test-model"
	}
	return modelName
}

func (p *stoppingProvider) Models() ([]string, error) { return []string{"test-model"}, nil }

func (p *stoppingProvider) Chat(string, []provider.Message, []map[string]interface{}) (provider.Message, error) {
	return provider.Message{}, errors.New("Chat is not used by this test")
}

func (p *stoppingProvider) ChatStream(modelName string, messages []provider.Message, callback func(provider.Message) error, tools []map[string]interface{}) error {
	return p.ChatStreamEvents(context.Background(), modelName, messages, tools, func(event provider.StreamEvent) error {
		switch event.Type {
		case provider.StreamTextDelta:
			return callback(provider.Message{Role: "assistant", Content: event.Text})
		case provider.StreamDone:
			if event.Message != nil {
				return callback(*event.Message)
			}
		}
		return nil
	})
}

func (p *stoppingProvider) ChatStreamEvents(
	ctx context.Context,
	_ string,
	_ []provider.Message,
	_ []map[string]interface{},
	onEvent func(provider.StreamEvent) error,
) error {
	if err := onEvent(provider.StreamEvent{Type: provider.StreamTextDelta, Text: p.text}); err != nil {
		return err
	}
	close(p.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestAgentLoopKeepsPartialTextOnUserStop(t *testing.T) {
	prov := &stoppingProvider{started: make(chan struct{}), text: "half an answer"}
	a := NewAgent(prov)

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go func() {
		<-prov.started
		cancel(ErrRunStopped)
	}()

	result, err := a.RunEvents(ctx, RunConfig{
		Model:         "test-model",
		MaxIterations: 3,
		ExcludedTools: []string{},
	}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if result.StopReason != provider.StopAborted {
		t.Fatalf("stop reason = %q, want aborted", result.StopReason)
	}
	if got := provider.MessageText(result.Final); got != "half an answer" {
		t.Fatalf("final text = %q, want the partial answer", got)
	}
	if result.Final.IsError || result.Final.ErrorMessage != "" {
		t.Fatalf("user stop was recorded as an error: %+v", result.Final)
	}
}

func TestAgentLoopUserStopSkipsAbortMarker(t *testing.T) {
	prov := &stoppingProvider{started: make(chan struct{}), text: "never"}
	a := NewAgent(prov)

	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(ErrRunStopped)

	result, err := a.RunEvents(ctx, RunConfig{
		Model:         "test-model",
		MaxIterations: 3,
		ExcludedTools: []string{},
	}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if len(result.Transcript) != 0 {
		t.Fatalf("transcript = %+v, want no abort marker", result.Transcript)
	}
}

// thinkingProvider streams reasoning and then waits, like a model that was
// interrupted before it produced any answer text.
type thinkingProvider struct {
	started chan struct{}
	thought string
}

func (p *thinkingProvider) ProviderName() string { return "test" }

func (p *thinkingProvider) DefaultModel(modelName string) string {
	if modelName == "" {
		return "test-model"
	}
	return modelName
}

func (p *thinkingProvider) Models() ([]string, error) { return []string{"test-model"}, nil }

func (p *thinkingProvider) Chat(string, []provider.Message, []map[string]interface{}) (provider.Message, error) {
	return provider.Message{}, errors.New("Chat is not used by this test")
}

func (p *thinkingProvider) ChatStream(modelName string, messages []provider.Message, callback func(provider.Message) error, tools []map[string]interface{}) error {
	return p.ChatStreamEvents(context.Background(), modelName, messages, tools, func(event provider.StreamEvent) error {
		switch event.Type {
		case provider.StreamThinkingDelta:
			return callback(provider.Message{Role: "assistant", Thought: event.Thought})
		case provider.StreamDone:
			if event.Message != nil {
				return callback(*event.Message)
			}
		}
		return nil
	})
}

func (p *thinkingProvider) ChatStreamEvents(
	ctx context.Context,
	_ string,
	_ []provider.Message,
	_ []map[string]interface{},
	onEvent func(provider.StreamEvent) error,
) error {
	if err := onEvent(provider.StreamEvent{Type: provider.StreamThinkingDelta, Thought: p.thought}); err != nil {
		return err
	}
	close(p.started)
	<-ctx.Done()
	return ctx.Err()
}

// A turn stopped while the model was still thinking is kept, so the dashboard
// can show what it was thinking after a reload. The provider payload promotes
// that reasoning to text (see provider.messagesToOpenAIMessages).
func TestAgentLoopUserStopDuringThinkingKeepsTheThought(t *testing.T) {
	prov := &thinkingProvider{started: make(chan struct{}), thought: "planning the answer"}
	a := NewAgent(prov)

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go func() {
		<-prov.started
		cancel(ErrRunStopped)
	}()

	result, err := a.RunEvents(ctx, RunConfig{
		Model:         "test-model",
		MaxIterations: 3,
		ExcludedTools: []string{},
	}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	var assistant int
	for _, message := range result.Transcript {
		if message.Role != "assistant" {
			continue
		}
		assistant++
		if message.Thought != "planning the answer" {
			t.Fatalf("thought = %q", message.Thought)
		}
		if provider.MessageText(message) != "" || len(message.ToolCalls) != 0 {
			t.Fatalf("thinking turn gained content: %+v", message)
		}
	}
	if assistant != 1 {
		t.Fatalf("assistant turns = %d, want the interrupted thinking turn", assistant)
	}
	if result.Final.Thought == "" {
		t.Fatal("final message lost the thought")
	}
}

func TestAgentLoopRunTimeoutDuringStreamEmitsNotice(t *testing.T) {
	prov := &stoppingProvider{started: make(chan struct{}), text: ""}
	a := NewAgent(prov)

	result, err := a.RunEvents(context.Background(), RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
		RunTimeout:       40 * time.Millisecond,
	}, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if result.Final.Notice != provider.NoticeRunTimeout {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeRunTimeout)
	}
	finalText := provider.MessageText(result.Final)
	if !strings.Contains(finalText, "Agent run timed out after") || !strings.Contains(finalText, "bot.run_timeout_seconds") {
		t.Fatalf("final text = %q", finalText)
	}
	if strings.Contains(finalText, "Agent error:") {
		t.Fatalf("run timeout leaked a generic agent error: %q", finalText)
	}
	var sawNotice bool
	for _, message := range result.Transcript {
		if message.Role == "assistant" && message.Notice == provider.NoticeRunTimeout {
			sawNotice = true
		}
	}
	if !sawNotice {
		t.Fatal("transcript did not keep the run timeout notice marker")
	}
}

func TestAgentLoopRunTimeoutDuringStreamKeepsPartialText(t *testing.T) {
	prov := &stoppingProvider{started: make(chan struct{}), text: "half"}
	a := NewAgent(prov)

	result, err := a.RunEvents(context.Background(), RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
		RunTimeout:       40 * time.Millisecond,
	}, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if result.Final.Notice != provider.NoticeRunTimeout {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeRunTimeout)
	}
	if len(result.Transcript) < 2 {
		t.Fatalf("transcript = %+v, want partial answer and notice", result.Transcript)
	}
	partial := result.Transcript[len(result.Transcript)-2]
	if partial.Role != "assistant" || provider.MessageText(partial) != "half" || partial.IsError {
		t.Fatalf("partial answer = %+v", partial)
	}
}

// streamTimeoutProvider fails the request with a wrapped deadline error while
// the outer run context is still alive, like a per-request stream timeout.
type streamTimeoutProvider struct{ scriptedProvider }

func (p *streamTimeoutProvider) ChatStreamEvents(
	_ context.Context,
	_ string,
	_ []provider.Message,
	_ []map[string]interface{},
	_ func(provider.StreamEvent) error,
) error {
	return fmt.Errorf("error reading stream: %w", context.DeadlineExceeded)
}

func TestAgentLoopStreamTimeoutEmitsNotice(t *testing.T) {
	previous := config.LLMStreamTimeoutSeconds
	config.LLMStreamTimeoutSeconds = 1
	t.Cleanup(func() { config.LLMStreamTimeoutSeconds = previous })

	a := NewAgent(&streamTimeoutProvider{})

	result, err := a.RunEvents(context.Background(), RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
	}, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if result.Final.Notice != provider.NoticeStreamTimeout {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeStreamTimeout)
	}
	finalText := provider.MessageText(result.Final)
	if !strings.Contains(finalText, "Provider stream timed out after 1s") || !strings.Contains(finalText, "bot.stream_timeout_seconds") {
		t.Fatalf("final text = %q", finalText)
	}
	if strings.Contains(finalText, "Agent error:") {
		t.Fatalf("stream timeout leaked a generic agent error: %q", finalText)
	}
	if len(result.Transcript) == 0 || result.Transcript[len(result.Transcript)-1].Notice != provider.NoticeStreamTimeout {
		t.Fatal("transcript did not keep the stream timeout notice marker")
	}
}

type failingProvider struct {
	scriptedProvider
	err error
}

func (p *failingProvider) ChatStreamEvents(
	_ context.Context,
	_ string,
	_ []provider.Message,
	_ []map[string]interface{},
	_ func(provider.StreamEvent) error,
) error {
	return p.err
}

func TestAgentLoopPlainCancelDuringStreamEmitsNotice(t *testing.T) {
	prov := &stoppingProvider{started: make(chan struct{}), text: ""}
	a := NewAgent(prov)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-prov.started
		cancel()
	}()

	result, err := a.RunEvents(ctx, RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
	}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if result.Final.Notice != provider.NoticeRunAborted {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeRunAborted)
	}
	if !strings.Contains(provider.MessageText(result.Final), "Request aborted") {
		t.Fatalf("final text = %q", provider.MessageText(result.Final))
	}
}

func TestAgentLoopProviderErrorEmitsNotice(t *testing.T) {
	a := NewAgent(&failingProvider{err: errors.New("upstream 500")})

	result, err := a.RunEvents(context.Background(), RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
	}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "upstream 500") {
		t.Fatalf("error = %v, want upstream failure", err)
	}
	if result.Final.Notice != provider.NoticeProviderError {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeProviderError)
	}
	if !strings.Contains(provider.MessageText(result.Final), "Agent error: upstream 500") {
		t.Fatalf("final text = %q", provider.MessageText(result.Final))
	}
	if len(result.Transcript) == 0 || result.Transcript[len(result.Transcript)-1].Notice != provider.NoticeProviderError {
		t.Fatal("transcript did not keep the provider error notice marker")
	}
}

func TestAgentLoopOutputTruncationEmitsNotice(t *testing.T) {
	prov := &scriptedProvider{turns: []provider.Message{{
		Role:       "assistant",
		Content:    "partial answer",
		StopReason: provider.StopLength,
	}}}

	result, err := NewAgent(prov).RunEvents(context.Background(), RunConfig{
		Model:            "test-model",
		MaxIterations:    3,
		WarningThreshold: 2,
		ExcludedTools:    []string{},
	}, nil, nil)
	if err != nil {
		t.Fatalf("RunEvents returned error: %v", err)
	}
	if result.StopReason != provider.StopLength {
		t.Fatalf("stop reason = %q, want length", result.StopReason)
	}
	if result.Final.Notice != provider.NoticeOutputTruncated {
		t.Fatalf("final notice = %q, want %q", result.Final.Notice, provider.NoticeOutputTruncated)
	}
	if !strings.Contains(provider.MessageText(result.Final), "output token limit") {
		t.Fatalf("final text = %q", provider.MessageText(result.Final))
	}
	var sawPartial bool
	for _, message := range result.Transcript {
		if message.Role == "assistant" && provider.MessageText(message) == "partial answer" {
			sawPartial = true
		}
	}
	if !sawPartial {
		t.Fatal("partial answer was lost when the output limit hit")
	}
}

func TestStoppedByClientOnlyMatchesItsCause(t *testing.T) {
	stopped, cancelStopped := context.WithCancelCause(context.Background())
	cancelStopped(ErrRunStopped)
	if !StoppedByClient(stopped) {
		t.Fatal("ErrRunStopped cause was not detected")
	}

	plain, cancelPlain := context.WithCancel(context.Background())
	cancelPlain()
	if StoppedByClient(plain) {
		t.Fatal("a plain cancel is not a client stop")
	}
}
