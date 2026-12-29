package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"myaaw/internal/agent/approvals"
	"myaaw/internal/agent/tools"
	"myaaw/internal/capabilities"
	"myaaw/internal/channel"
	"myaaw/internal/config"
	"myaaw/internal/ports"
	"myaaw/internal/provider"
	"myaaw/internal/thinking"
)

// MaxIterationsMessage is returned when the loop hits its safety cap.
const MaxIterationsMessage = "⚠️ Maximum iterations reached — the answer may be incomplete. Config: bot.max_iterations"

var (
	userIDPattern  = regexp.MustCompile(`User ID:\s*(\d+)`)
	channelPattern = regexp.MustCompile(`Channel Platform:\s*([\w-]+)`)
)

// RunEvents runs the agent loop and emits lifecycle events.
//
// Provider failures are recorded in the returned RunResult (StopReason
// StopError) and also returned as an error. The RunResult remains valid, so
// callers should persist the partial transcript and surface the final message.
// Context cancellation behaves the same way (StopAborted).
func (a *Agent) RunEvents(
	ctx context.Context,
	cfg RunConfig,
	history []provider.Message,
	emitRaw func(AgentEvent) error,
) (RunResult, error) {
	if emitRaw == nil {
		emitRaw = func(AgentEvent) error { return nil }
	}
	cfg = a.applyDefaults(cfg)

	// Chain the approval gate in front of any existing blocked-tools policy.
	if cfg.ApprovalGate != nil {
		gate := cfg.ApprovalGate
		existing := cfg.BeforeToolCall
		cfg.BeforeToolCall = func(ctx context.Context, call ToolCallInput, args json.RawMessage) *ToolBlock {
			if existing != nil {
				if block := existing(ctx, call, args); block != nil && block.Block {
					return block
				}
			}
			outcome := gate.Check(ctx, call.Name, args)
			if !outcome.Allowed {
				return &ToolBlock{Block: true, Reason: outcome.Reason}
			}
			return nil
		}
		// Nested runs (sub-agents) read the gate from the context.
		ctx = approvals.WithGate(ctx, gate)
	}

	if cfg.RunTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.RunTimeout)
		defer cancel()
	}

	runID := cfg.RunID
	if runID == "" {
		runID = newRunID()
	}
	startedAt := time.Now()
	var stepIndex int
	// Every event carries the run identity, its timestamp, and the step it
	// belongs to, so consumers never have to reconstruct that context.
	emit := func(event AgentEvent) error {
		event.RunID = runID
		if event.Time.IsZero() {
			event.Time = time.Now()
		}
		if event.StepIndex == 0 {
			event.StepIndex = stepIndex
		}
		return emitRaw(event)
	}

	transcript := MigrateLegacyTranscript(history)
	newMessages := make([]provider.Message, 0, 4)
	var trace []provider.ReactStep
	var usage provider.Usage
	var attachments []channel.Attachment
	var extraMessages []provider.ExtraMessage

	if cfg.ToolsContext == nil {
		extracted := extractToolsContext(transcript)
		cfg.ToolsContext = &extracted
	}

	toolsList := buildTools(cfg.ExcludedTools, cfg.ToolsContext)
	registry := toolMap(toolsList)
	schemas := toolSchemas(toolsList)

	_ = emit(AgentEvent{Type: EventAgentStart})

	checkpoint := func() {
		if cfg.OnCheckpoint == nil {
			return
		}
		snapshot := CloneMessages(transcript)
		safeCheckpoint(ctx, cfg.OnCheckpoint, snapshot)
	}

	// Persist the user prompt before the first provider call.
	checkpoint()

	var (
		final      provider.Message
		stopReason = provider.StopNormal
		runErr     error
		iteration  int
		runSeq     = time.Now().UnixNano()
		repeatSeen = map[string]int{}
		nextWarn   string
	)

	for {
		if err := ctx.Err(); err != nil {
			if StoppedByClient(ctx) {
				// The client stopped the run: keep what was produced instead of
				// appending an abort marker the user never asked for.
				stopReason = provider.StopAborted
				runErr = err
				break
			}
			final = terminalAbortMessage(cfg, err)
			transcript = append(transcript, final)
			newMessages = append(newMessages, final)
			emitAssistantMessage(emit, final)
			stopReason = provider.StopAborted
			runErr = err
			break
		}

		if cfg.MaxIterations > 0 && iteration >= cfg.MaxIterations {
			final = maxIterationsAbortMessage(cfg.MaxIterations)
			transcript = append(transcript, final)
			newMessages = append(newMessages, final)
			emitAssistantMessage(emit, final)
			stopReason = provider.StopMaxIterations
			break
		}

		requestIndex := iteration
		iteration++
		stepIndex = iteration

		_ = emit(AgentEvent{Type: EventStepStart})

		// Keep the persisted transcript bounded too, so eviction stays in effect
		// for checkpoints and later steps.
		transcript = EvictTranscriptImages(transcript, cfg.MaxImageCount, cfg.MaxImageBytes)
		requestMessages := transcript
		warning := stepAwarenessWarning(requestIndex, cfg)
		if nextWarn != "" {
			if warning != "" {
				warning += "\n\n" + nextWarn
			} else {
				warning = nextWarn
			}
			nextWarn = ""
		}
		requestMessages = injectSystemWarning(requestMessages, warning)
		if cfg.TransformContext != nil {
			requestMessages = transformMessages(ctx, requestMessages, cfg.TransformContext)
		}
		requestMessages = SanitizeImageDataURLs(requestMessages)
		requestMessages = EvictTranscriptImages(requestMessages, cfg.MaxImageCount, cfg.MaxImageBytes)
		var requestCompaction *provider.ContextCompaction
		if cfg.ContextMaxTokens > 0 {
			var compactStats CompactStats
			requestMessages, compactStats = CompactTranscriptWithStats(requestMessages, cfg.ContextMaxTokens)
			if compactStats.Changed {
				requestCompaction = &provider.ContextCompaction{
					TokensBefore:    compactStats.TokensBefore,
					TokensAfter:     compactStats.TokensAfter,
					DroppedMessages: compactStats.DroppedMessages,
				}
				_ = emit(AgentEvent{Type: EventContextCompacted, Compact: compactStats})
			}
		}

		requestMessages = messagesForProvider(requestMessages, a.Provider.ProviderName())

		// Hand the exact request transcript to observers before it is sent.
		_ = emit(AgentEvent{
			Type:     EventLLMRequestStart,
			Model:    cfg.Model,
			Messages: CloneMessages(requestMessages),
			Context:  requestContextUsage(requestMessages, schemas, cfg.Model),
		})

		var (
			streamedText    strings.Builder
			streamedThought strings.Builder
			turnUsage       provider.Usage
			finalFromStream *provider.Message
			streamStop      provider.StopReason
			streamErr       error
			messageStarted  bool
			sawTextDelta    bool
			sawThoughtDelta bool
			retryAttempts   []int
		)

		startMessage := func() {
			if messageStarted {
				return
			}
			messageStarted = true
			partial := provider.Message{Role: "assistant", Version: transcriptVersion}
			_ = emit(AgentEvent{Type: EventMessageStart, Message: &partial})
		}

		providerErr := a.Provider.ChatStreamEvents(thinking.WithLevel(ctx, cfg.ThinkingLevel), cfg.Model, requestMessages, schemas, func(event provider.StreamEvent) error {
			switch event.Type {
			case provider.StreamTextDelta:
				if event.Text == "" {
					return nil
				}
				sawTextDelta = true
				startMessage()
				streamedText.WriteString(event.Text)
				return emit(AgentEvent{Type: EventMessageUpdate, Delta: event.Text})
			case provider.StreamThinkingDelta:
				if event.Thought == "" {
					return nil
				}
				sawThoughtDelta = true
				startMessage()
				streamedThought.WriteString(event.Thought)
				return emit(AgentEvent{Type: EventMessageUpdate, ThinkingDelta: event.Thought})
			case provider.StreamAttempt:
				retryAttempts = append(retryAttempts, event.Attempt)
				return emit(AgentEvent{
					Type:    EventLLMRetry,
					Attempt: event.Attempt,
					Err:     event.Err,
				})
			case provider.StreamUsage:
				turnUsage = event.Usage
				return emit(AgentEvent{Type: EventUsage, Usage: event.Usage})
			case provider.StreamDone:
				if event.Message != nil {
					message := CloneMessages([]provider.Message{*event.Message})[0]
					finalFromStream = &message
				}
				streamStop = event.StopReason
				streamErr = event.Err
			}
			return nil
		})

		if providerErr != nil {
			switch {
			case ctx.Err() != nil:
				streamStop = provider.StopAborted
				streamErr = ctx.Err()
			case streamErr == nil:
				streamStop = provider.StopError
				streamErr = providerErr
			}
		}
		if ctx.Err() != nil {
			streamStop = provider.StopAborted
			streamErr = ctx.Err()
		}

		if finalFromStream != nil {
			final = *finalFromStream
		} else {
			final = provider.Message{Role: "assistant"}
		}
		final.Role = "assistant"
		final.Version = transcriptVersion
		if provider.MessageText(final) == "" && streamedText.Len() > 0 {
			final.Content = streamedText.String()
			final.ProviderMetadata = nil
		}
		if final.Thought == "" && streamedThought.Len() > 0 {
			final.Thought = streamedThought.String()
		}
		if streamStop == "" {
			streamStop = final.StopReason
		}
		if streamStop == "" {
			streamStop = provider.StopNormal
		}
		final.StopReason = streamStop

		turnTokens := final.Usage
		if turnTokens.TotalTokens == 0 {
			turnTokens = turnUsage
		}
		addUsage(&usage, turnTokens)

		var terminalMarker *provider.Message
		if streamErr != nil {
			switch {
			case StoppedByClient(ctx):
				// A user stop keeps the partial answer as normal text, so a
				// refreshed transcript does not look like a failure.
				final.IsError = false
				final.ErrorMessage = ""
			case ctx.Err() != nil:
				// Client stops were handled above; this is a run deadline or a
				// non-client cancellation while the provider was responding.
				streamStop = provider.StopAborted
				marker := terminalAbortMessage(cfg, ctx.Err())
				applyTerminalNotice(&final, marker, &terminalMarker)
				final.StopReason = streamStop
			case errors.Is(streamErr, context.DeadlineExceeded):
				// The per-request stream deadline (bot.stream_timeout_seconds)
				// expired while the run itself still had time left.
				streamStop = provider.StopAborted
				marker := streamTimeoutAbortMessage(streamErr)
				applyTerminalNotice(&final, marker, &terminalMarker)
				final.StopReason = streamStop
			default:
				marker := providerErrorNotice(streamErr)
				applyTerminalNotice(&final, marker, &terminalMarker)
			}
		}

		if requestCompaction != nil {
			final.Compaction = requestCompaction
		}
		if len(retryAttempts) > 0 {
			final.Retries = append([]int(nil), retryAttempts...)
		}

		// Normalize tool call IDs before the message enters the transcript.
		for i := range final.ToolCalls {
			if final.ToolCalls[i].ID == "" {
				final.ToolCalls[i].ID = fmt.Sprintf("call_%d_%d_%d", runSeq, iteration, i)
				final.ProviderMetadata = nil
			}
		}

		// Some providers only expose the full thought/text on StreamDone.
		// Emit it as a delta so every consumer (including the TUI timeline)
		// sees the same content as providers that stream token deltas.
		if final.Thought != "" && !sawThoughtDelta {
			startMessage()
			_ = emit(AgentEvent{Type: EventMessageUpdate, ThinkingDelta: final.Thought})
		}
		if text := provider.MessageText(final); text != "" && !sawTextDelta && final.Notice == "" {
			startMessage()
			_ = emit(AgentEvent{Type: EventMessageUpdate, Delta: text})
		}

		startMessage()
		_ = emit(AgentEvent{Type: EventMessageEnd, Message: &final})
		transcript = append(transcript, final)
		newMessages = append(newMessages, final)

		if streamStop == provider.StopError || streamStop == provider.StopAborted {
			stopReason = streamStop
			runErr = streamErr
			if terminalMarker != nil {
				transcript = append(transcript, *terminalMarker)
				newMessages = append(newMessages, *terminalMarker)
				emitAssistantMessage(emit, *terminalMarker)
				final = *terminalMarker
			}
			_ = emit(AgentEvent{Type: EventStepEnd, Message: &final})
			break
		}

		if streamStop == provider.StopLength {
			stopReason = provider.StopLength
			if len(final.ToolCalls) == 0 {
				marker := outputTruncatedNotice()
				transcript = append(transcript, marker)
				newMessages = append(newMessages, marker)
				emitAssistantMessage(emit, marker)
				final = marker
				_ = emit(AgentEvent{Type: EventStepEnd, Message: &final})
				break
			}
			// The output was truncated, so tool arguments may be incomplete.
			// Fail every call and let the model re-issue them.
			iterationTrace, toolMessages := failTruncatedCalls(final, iteration, cfg, emit)
			trace = append(trace, iterationTrace...)
			for _, message := range toolMessages {
				transcript = append(transcript, message)
				newMessages = append(newMessages, message)
			}
			_ = emit(AgentEvent{Type: EventTraceUpdate, Trace: trace})
			_ = emit(AgentEvent{Type: EventStepEnd, Message: &final, Trace: trace})
			continue
		}

		if len(final.ToolCalls) == 0 {
			stopReason = provider.StopNormal
			_ = emit(AgentEvent{Type: EventStepEnd, Message: &final, Trace: trace})
			break
		}

		calls := make([]ToolCallInput, 0, len(final.ToolCalls))
		for _, toolCall := range final.ToolCalls {
			calls = append(calls, ToolCallInput{
				ID:        toolCall.ID,
				Name:      toolCall.Function.Name,
				Arguments: json.RawMessage(toolCallArgumentsJSON(toolCall.Function.Arguments)),
			})
		}

		log.Printf("[Agent] step %d: executing %d tool call(s)", iteration, len(calls))
		results, terminate := executeToolCalls(ctx, calls, registry, cfg, emit)

		toolMessages := make([]provider.Message, 0, len(results))
		for i, result := range results {
			toolCall := final.ToolCalls[i]
			observation := ToolResultText(result)
			trace = append(trace, provider.ReactStep{
				Thought:          final.Thought,
				Action:           toolCall.Function.Name,
				ActionInput:      argsToString(toolCall.Function.Arguments),
				Observation:      observation,
				ThoughtSignature: toolCall.Function.ThoughtSignature,
				StepGroup:        iteration,
			})
			// Text-only results keep the compact string form. Results carrying
			// images must keep their content items so the vision loop survives.
			content := any(observation)
			if hasImageContent(result.Content) {
				content = result.Content
			}
			message := provider.Message{
				Role:       "tool",
				Name:       toolCall.Function.Name,
				Content:    content,
				ToolCallID: toolCall.ID,
				IsError:    result.IsError,
				DurationMs: result.DurationMs,
				Version:    transcriptVersion,
			}
			transcript = append(transcript, message)
			newMessages = append(newMessages, message)
			toolMessages = append(toolMessages, message)

			if len(result.Attachments) > 0 {
				attachments = append(attachments, result.Attachments...)
			}
			if len(result.ExtraMessages) > 0 {
				cloned := provider.CloneExtraMessages(result.ExtraMessages)
				extraMessages = append(extraMessages, cloned...)
				_ = emit(AgentEvent{
					Type:          EventExtraMessages,
					ExtraMessages: cloned,
				})
			}

			key := toolCall.Function.Name + "\x00" + argsToString(toolCall.Function.Arguments)
			repeatSeen[key]++
			if cfg.RepeatToolCallLimit > 0 && repeatSeen[key] == cfg.RepeatToolCallLimit {
				nextWarn = fmt.Sprintf(
					"⚠️ You have called %s with identical arguments %d times. Do not repeat the same call; use the existing result or choose a different approach.",
					toolCall.Function.Name,
					repeatSeen[key],
				)
			}
		}

		_ = emit(AgentEvent{Type: EventTraceUpdate, Trace: trace})

		// Tool results belong to the step even if the run dies mid-stream.
		checkpoint()

		decision := StepContinue
		if cfg.FinishStep != nil {
			decision = cfg.FinishStep(ctx, StepContext{
				Message:     final,
				ToolResults: toolMessages,
				Transcript:  transcript,
				NewMessages: newMessages,
			})
		}
		_ = emit(AgentEvent{Type: EventStepEnd, Message: &final, ToolResult: nil, Trace: trace})
		checkpoint()

		if err := ctx.Err(); err != nil {
			stopReason = provider.StopAborted
			runErr = err
			if !StoppedByClient(ctx) {
				// Surface the reason even when the deadline landed while a tool was
				// running, and persist it so a reopened chat still explains the stop.
				final = terminalAbortMessage(cfg, err)
				transcript = append(transcript, final)
				newMessages = append(newMessages, final)
				emitAssistantMessage(emit, final)
			}
			break
		}
		if terminate || decision == StepEnd {
			stopReason = provider.StopNormal
			break
		}
	}

	// Capture terminal messages (abort, max iterations, provider error).
	checkpoint()

	if final.Role == "" {
		final = provider.Message{Role: "assistant", Version: transcriptVersion}
	}
	final.Trace = trace
	final.Usage = usage
	attachTrace(transcript, trace)
	attachTrace(newMessages, trace)
	attachUsage(transcript, usage)
	attachUsage(newMessages, usage)
	final.Version = transcriptVersion

	_ = emit(AgentEvent{
		Type:       EventAgentEnd,
		Message:    &final,
		Trace:      trace,
		Usage:      usage,
		StopReason: stopReason,
		Err:        runErr,
	})

	return RunResult{
		RunID:         runID,
		StartedAt:     startedAt,
		EndedAt:       time.Now(),
		Transcript:    transcript,
		NewMessages:   newMessages,
		Final:         final,
		Usage:         usage,
		StopReason:    stopReason,
		Err:           runErr,
		Attachments:   attachments,
		ExtraMessages: extraMessages,
	}, runErr
}

func emitAssistantMessage(emit func(AgentEvent) error, message provider.Message) {
	partial := message
	_ = emit(AgentEvent{Type: EventMessageStart, Message: &partial})
	_ = emit(AgentEvent{Type: EventMessageEnd, Message: &partial})
	_ = emit(AgentEvent{Type: EventStepEnd, Message: &partial})
}

// safeCheckpoint isolates persistence hooks from the agent loop.
func safeCheckpoint(ctx context.Context, hook func(context.Context, []provider.Message), transcript []provider.Message) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Agent] checkpoint failed: %v", r)
		}
	}()
	hook(ctx, transcript)
}

// maxIterationsAbortMessage builds the visible marker appended when the loop
// hits its iteration cap.
func maxIterationsAbortMessage(limit int) provider.Message {
	text := MaxIterationsMessage
	if limit > 0 {
		text = fmt.Sprintf("⚠️ Maximum iterations reached after %d — the answer may be incomplete. Config: bot.max_iterations", limit)
	}
	message := terminalMessage(text, provider.StopMaxIterations, nil)
	message.Notice = provider.NoticeMaxIterations
	return message
}

// applyTerminalNotice replaces an empty final with the marker or queues the
// marker after a partial answer so the reason stays visible without discarding
// what the model already produced.
func applyTerminalNotice(final *provider.Message, marker provider.Message, markerOut **provider.Message) {
	if provider.MessageText(*final) == "" {
		marker.Thought = final.Thought
		*final = marker
		return
	}
	final.IsError = false
	final.ErrorMessage = ""
	*markerOut = &marker
}

func providerErrorNotice(err error) provider.Message {
	message := terminalMessage("⚠️ Agent error: "+err.Error(), provider.StopError, err)
	message.Notice = provider.NoticeProviderError
	return message
}

func outputTruncatedNotice() provider.Message {
	message := terminalMessage("⚠️ Response hit the model's output token limit — the answer may be incomplete.", provider.StopLength, nil)
	message.Notice = provider.NoticeOutputTruncated
	return message
}

// streamTimeoutAbortMessage builds the visible marker for a per-request
// provider stream timeout, which is separate from the whole-run deadline.
func streamTimeoutAbortMessage(err error) provider.Message {
	seconds := config.LLMStreamTimeoutSeconds
	if seconds <= 0 {
		seconds = 180
	}
	text := fmt.Sprintf(
		"⚠️ Provider stream timed out after %s — the answer may be incomplete. Config: bot.stream_timeout_seconds",
		time.Duration(seconds)*time.Second,
	)
	message := terminalMessage(text, provider.StopAborted, err)
	message.Notice = provider.NoticeStreamTimeout
	return message
}

// terminalAbortMessage builds the visible marker appended when a run ends
// because of cancellation or its deadline. Client stops skip this marker.
func terminalAbortMessage(cfg RunConfig, err error) provider.Message {
	text := "⚠️ Request aborted."
	notice := provider.NoticeRunAborted
	if errors.Is(err, context.DeadlineExceeded) {
		text = fmt.Sprintf("⚠️ Agent run timed out after %s — the answer may be incomplete. Config: bot.run_timeout_seconds", cfg.RunTimeout)
		notice = provider.NoticeRunTimeout
	}
	message := terminalMessage(text, provider.StopAborted, err)
	message.Notice = notice
	return message
}

func terminalMessage(text string, reason provider.StopReason, err error) provider.Message {
	message := provider.Message{
		Role:       "assistant",
		Content:    text,
		StopReason: reason,
		Version:    transcriptVersion,
	}
	if err != nil {
		message.IsError = reason == provider.StopError
		message.ErrorMessage = err.Error()
	}
	return message
}

func failTruncatedCalls(
	final provider.Message,
	stepGroup int,
	cfg RunConfig,
	emit func(AgentEvent) error,
) ([]provider.ReactStep, []provider.Message) {
	trace := make([]provider.ReactStep, 0, len(final.ToolCalls))
	messages := make([]provider.Message, 0, len(final.ToolCalls))
	for _, toolCall := range final.ToolCalls {
		reason := fmt.Sprintf("Tool call %q was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the call with complete arguments.", toolCall.Function.Name)
		result := errorToolResult(reason)
		_ = emit(AgentEvent{
			Type:          EventToolExecutionStart,
			ToolCallID:    toolCall.ID,
			ToolName:      toolCall.Function.Name,
			ToolArguments: argsToString(toolCall.Function.Arguments),
		})
		_ = emit(AgentEvent{Type: EventToolExecutionEnd, ToolCallID: toolCall.ID, ToolName: toolCall.Function.Name, ToolResult: &result})
		trace = append(trace, provider.ReactStep{
			Thought:     final.Thought,
			Action:      toolCall.Function.Name,
			ActionInput: argsToString(toolCall.Function.Arguments),
			Observation: reason,
			StepGroup:   stepGroup,
		})
		messages = append(messages, provider.Message{
			Role:       "tool",
			Name:       toolCall.Function.Name,
			Content:    reason,
			ToolCallID: toolCall.ID,
			IsError:    true,
			Version:    transcriptVersion,
		})
	}
	return trace, messages
}

func stepAwarenessWarning(iteration int, cfg RunConfig) string {
	if cfg.MaxIterations <= 0 || iteration < cfg.WarningThreshold {
		return ""
	}
	remaining := cfg.MaxIterations - iteration
	if remaining < 0 {
		remaining = 0
	}
	log.Printf("[Agent] Warning: only %d steps remaining", remaining)
	return fmt.Sprintf("\n\n⚠️ URGENT: You have only %d steps remaining! Provide a final answer now. Do not use more tools unless absolutely critical.", remaining)
}

func injectSystemWarning(messages []provider.Message, warning string) []provider.Message {
	if warning == "" {
		return messages
	}
	result := make([]provider.Message, len(messages))
	copy(result, messages)
	if len(result) > 0 && result[0].Role == "system" {
		if text, ok := result[0].Content.(string); ok {
			result[0].Content = text + warning
			return result
		}
	}
	// No usable system message: prepend one.
	system := provider.Message{Role: "system", Content: strings.TrimSpace(warning), Version: transcriptVersion}
	return append([]provider.Message{system}, result...)
}

func attachUsage(messages []provider.Message, usage provider.Usage) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "assistant" {
			messages[i].Usage = usage
			return
		}
	}
}

func attachTrace(messages []provider.Message, trace []provider.ReactStep) {
	if len(trace) == 0 {
		return
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "assistant" {
			messages[i].Trace = trace
			messages[i].Version = transcriptVersion
			return
		}
	}
}

func addUsage(dst *provider.Usage, src provider.Usage) {
	dst.PromptTokens += src.PromptTokens
	dst.CompletionTokens += src.CompletionTokens
	dst.TotalTokens += src.TotalTokens
	dst.ThoughtsTokens += src.ThoughtsTokens
	dst.CachedInputTokens += src.CachedInputTokens
	if len(src.Details) > 0 {
		dst.Details = append(dst.Details, src.Details...)
	}
}

func extractToolsContext(messages []provider.Message) tools.ToolsContext {
	ctx := tools.ToolsContext{BaseURL: toolsBaseURL()}
	for _, message := range messages {
		if message.Role != "system" {
			continue
		}
		content, ok := message.Content.(string)
		if !ok {
			continue
		}
		if match := userIDPattern.FindStringSubmatch(content); len(match) > 1 {
			ctx.UserID = match[1]
		}
		if match := channelPattern.FindStringSubmatch(content); len(match) > 1 {
			ctx.Channel = match[1]
		}
		break
	}
	return ctx
}

// ToolsContextFor builds the tool context from the message the run is handling.
// Unlike extractToolsContext it does not parse the prompt, so it still works now
// that the system prompt is static.
func ToolsContextFor(msg *channel.IncomingMessage) tools.ToolsContext {
	ctx := tools.ToolsContext{BaseURL: toolsBaseURL()}
	if msg == nil {
		return ctx
	}
	ctx.UserID = strconv.Itoa(msg.UserID)
	ctx.Channel = msg.Channel
	ctx.ConversationID = msg.ConversationID
	ctx.ChatID = msg.ChatID
	ctx.TopicID = msg.TopicID
	ctx.ChatType = msg.ChatType
	ctx.Scope = msg.Scope
	ctx.WorkingDir = msg.WorkingDir
	return ctx
}

func toolsBaseURL() string {
	baseURL := config.MYAAWBaseURL
	if baseURL == "" {
		port := strings.TrimPrefix(config.PORT, ":")
		if port == "" {
			port = ports.AgentBaseStr
		}
		baseURL = "http://localhost:" + port
	}
	return baseURL
}

func argsToString(value interface{}) string {
	if text, ok := value.(string); ok {
		return text
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(data)
}

// requestContextUsage estimates the request's size against the model's context
// window. The total is a pre-request estimate; the provider's usage block later
// supplies the exact input count, and the breakdown splits that total into the
// system prefix, the tool definitions, and the conversation messages.
func requestContextUsage(messages []provider.Message, schemas []map[string]any, model string) ContextUsage {
	systemTokens := 0
	for _, message := range messages {
		if message.Role != "system" {
			break
		}
		systemTokens += EstimateTokens([]provider.Message{message})
	}
	messageTokens := EstimateTokens(messages) - systemTokens
	if messageTokens < 0 {
		messageTokens = 0
	}
	toolTokens := EstimateToolSchemas(schemas)

	usage := ContextUsage{
		SystemTokens:  systemTokens,
		ToolTokens:    toolTokens,
		MessageTokens: messageTokens,
		Tokens:        systemTokens + messageTokens + toolTokens,
	}
	if entry, ok := capabilities.Lookup(model); ok && entry.ContextWindow != nil {
		usage.WindowTokens = *entry.ContextWindow
	}
	return usage
}
