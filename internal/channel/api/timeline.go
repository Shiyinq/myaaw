package api

import (
	"myaaw/internal/channel"
)

// SSEEvent is one Server-Sent Event emitted while the agent runs.
type SSEEvent struct {
	Name string
	Data any
}

// TimelineItem is one entry of the agent timeline. Tool results are attached to
// their tool item so clients can render the same thought/tool/answer sequence as
// the TUI and Telegram timelines.
type TimelineItem struct {
	Kind      string `json:"kind"`
	Text      string `json:"text,omitempty"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	Result    string `json:"result,omitempty"`
	IsError   bool   `json:"is_error,omitempty"`
	// Retry and compaction details, set on their own kinds.
	Attempt         int `json:"attempt,omitempty"`
	TokensBefore    int `json:"tokens_before,omitempty"`
	TokensAfter     int `json:"tokens_after,omitempty"`
	DroppedMessages int `json:"dropped_messages,omitempty"`
	// SubAgent names the sub-agent that raised an approval item, if any.
	SubAgent string `json:"subagent,omitempty"`
	// Args carries the full argument JSON of an approval item.
	Args string `json:"args,omitempty"`
	// Notice is set on a terminal warning row, such as run_timeout.
	Notice string `json:"notice,omitempty"`
}

// Timeline converts agent stream chunks into timeline items and, when emit is
// set, into Server-Sent Events. Pass nil emit for non-streaming responses.
type Timeline struct {
	items []TimelineItem
	emit  func(SSEEvent)
}

func NewTimeline(emit func(SSEEvent)) *Timeline {
	return &Timeline{emit: emit}
}

// Items returns the accumulated timeline.
func (t *Timeline) Items() []TimelineItem {
	return t.items
}

// HandleChunk is the onChunk callback for BotStreamContext.
func (t *Timeline) HandleChunk(chunk channel.StreamChunk) {
	switch chunk.Kind {
	case "thought", "thinking":
		t.appendText("thought", chunk.Thought)
	case "text":
		t.appendText("text", chunk.Text)
	case "tool":
		t.startTool(chunk)
	case "tool_result":
		t.finishTool(chunk)
	case "approval_required":
		t.items = append(t.items, TimelineItem{
			Kind:      "approval",
			ID:        chunk.ApprovalID,
			Name:      chunk.ToolName,
			Arguments: chunk.ArgsSummary,
			SubAgent:  chunk.SubAgent,
			Args:      chunk.Args,
		})
		payload := map[string]any{
			"approval_id":  chunk.ApprovalID,
			"tool_name":    chunk.ToolName,
			"action":       chunk.ToolAction,
			"args_summary": chunk.ArgsSummary,
		}
		if chunk.SubAgent != "" {
			payload["subagent"] = chunk.SubAgent
		}
		if chunk.Args != "" {
			payload["args"] = chunk.Args
		}
		t.emitEvent("approval_required", payload)
	case "approval_resolved":
		t.emitEvent("approval_resolved", map[string]any{
			"approval_id": chunk.ApprovalID,
			"decision":    chunk.Decision,
			"reason":      chunk.Reason,
		})
	case "final", "usage":
		// Delivered by Done.
	case "step", "trace":
		// Step markers and traces are represented by their own items.
	case "retry":
		t.items = append(t.items, TimelineItem{Kind: "retry", Attempt: chunk.Attempt})
		t.emitEvent("retry", map[string]any{"attempt": chunk.Attempt})
	case "notice":
		t.items = append(t.items, TimelineItem{Kind: "notice", Text: chunk.Text, Notice: chunk.Notice})
		t.emitEvent("notice", map[string]any{
			"text":   chunk.Text,
			"notice": chunk.Notice,
		})
	case "conversation":
		// Sent as soon as the conversation exists, so a client can address the
		// transcript even if the run is stopped before "done".
		t.emitEvent("conversation", map[string]any{"conversation_id": chunk.ConversationID})
	case "compaction":
		t.items = append(t.items, TimelineItem{
			Kind:            "compaction",
			TokensBefore:    chunk.TokensBefore,
			TokensAfter:     chunk.TokensAfter,
			DroppedMessages: chunk.DroppedMessages,
		})
		t.emitEvent("compaction", map[string]any{
			"tokens_before":    chunk.TokensBefore,
			"tokens_after":     chunk.TokensAfter,
			"dropped_messages": chunk.DroppedMessages,
		})
	case "context":
		if chunk.Context != nil {
			t.emitEvent("context", map[string]any{
				"tokens":         chunk.Context.Tokens,
				"window":         chunk.Context.WindowTokens,
				"system_tokens":  chunk.Context.SystemTokens,
				"tool_tokens":    chunk.Context.ToolTokens,
				"message_tokens": chunk.Context.MessageTokens,
			})
		}
	case "extra_messages":
		if len(chunk.ExtraMessages) > 0 {
			t.emitEvent("extra_messages", map[string]any{
				"extra_messages": chunk.ExtraMessages,
			})
		}
	default:
		// Backwards compatible with providers that only populate fields.
		if chunk.Thought != "" {
			t.appendText("thought", chunk.Thought)
		} else if chunk.Text != "" {
			t.appendText("text", chunk.Text)
		} else {
			t.startTool(chunk)
		}
	}
}

// Done finalizes the timeline with the authoritative answer and emits the
// closing event. Matching the TUI and Telegram timelines, the final answer is
// the last text item rather than a separate element.
func (t *Timeline) Done(out *channel.OutgoingMessage) {
	if out == nil {
		return
	}

	t.setFinalText(out.Text)

	if t.emit == nil {
		return
	}

	data := map[string]any{
		"ok":   true,
		"text": out.Text,
	}
	if out.ConversationID != "" {
		data["conversation_id"] = out.ConversationID
	}
	if out.RunID != "" {
		data["run_id"] = out.RunID
	}
	if out.Stopped {
		data["stopped"] = true
	}
	if out.Usage.TotalTokens > 0 {
		data["usage"] = map[string]int{
			"prompt_tokens":     out.Usage.PromptTokens,
			"completion_tokens": out.Usage.CompletionTokens,
			"total_tokens":      out.Usage.TotalTokens,
		}
	}
	if len(out.Attachments) > 0 {
		list := make([]map[string]any, 0, len(out.Attachments))
		for _, att := range out.Attachments {
			if att.Path == "" {
				// Byte-only attachments belong to messaging surfaces, which upload
				// them natively; the API timeline only carries fetchable paths.
				continue
			}
			entry := map[string]any{
				"file_name": att.FileName,
				"mime_type": att.MimeType,
				"path":      att.Path,
				"kind":      att.Kind,
			}
			if att.ProjectType != "" {
				entry["project_type"] = att.ProjectType
			}
			if att.Size > 0 {
				entry["size"] = att.Size
			}
			list = append(list, entry)
		}
		if len(list) > 0 {
			data["attachments"] = list
		}
	}
	if len(out.ExtraMessages) > 0 {
		data["extra_messages"] = out.ExtraMessages
	}
	if len(out.FileChanges) > 0 {
		data["file_changes"] = out.FileChanges
		if out.FileChangesBeforeTree != "" {
			data["file_changes_before_tree"] = out.FileChangesBeforeTree
		}
		if out.FileChangesAfterTree != "" {
			data["file_changes_after_tree"] = out.FileChangesAfterTree
		}
	}
	t.emit(SSEEvent{Name: "done", Data: data})
}

func (t *Timeline) appendText(kind, delta string) {
	if delta == "" {
		return
	}

	event := "chunk"
	if kind == "thought" {
		event = "thought"
	}

	if n := len(t.items); n > 0 && t.items[n-1].Kind == kind {
		t.items[n-1].Text += delta
		t.emitEvent(event, map[string]string{"text": delta})
		return
	}

	t.items = append(t.items, TimelineItem{Kind: kind, Text: delta})
	t.emitEvent(event, map[string]string{"text": delta})
}

func (t *Timeline) startTool(chunk channel.StreamChunk) {
	name, id := chunk.ToolName, chunk.ToolCallID
	if len(chunk.ToolCalls) > 0 {
		if name == "" {
			name = chunk.ToolCalls[0].Function.Name
		}
		if id == "" {
			id = chunk.ToolCalls[0].ID
		}
	}
	if name == "" && id == "" {
		return
	}

	t.items = append(t.items, TimelineItem{
		Kind:      "tool",
		ID:        id,
		Name:      name,
		Arguments: chunk.ToolArguments,
	})
	t.emitEvent("tool", map[string]string{
		"id":        id,
		"name":      name,
		"arguments": chunk.ToolArguments,
	})
}

func (t *Timeline) finishTool(chunk channel.StreamChunk) {
	attached := false
	for i := len(t.items) - 1; i >= 0; i-- {
		item := &t.items[i]
		if item.Kind != "tool" || item.ID != chunk.ToolCallID {
			continue
		}
		item.Result = chunk.ToolResultText
		item.IsError = chunk.IsError
		attached = true
		break
	}

	if !attached {
		t.items = append(t.items, TimelineItem{
			Kind:    "tool_result",
			ID:      chunk.ToolCallID,
			Name:    chunk.ToolName,
			Result:  chunk.ToolResultText,
			IsError: chunk.IsError,
		})
	}

	t.emitEvent("tool_result", map[string]any{
		"id":       chunk.ToolCallID,
		"name":     chunk.ToolName,
		"result":   chunk.ToolResultText,
		"is_error": chunk.IsError,
	})
}

func (t *Timeline) emitEvent(name string, data any) {
	if t.emit == nil {
		return
	}
	t.emit(SSEEvent{Name: name, Data: data})
}

// setFinalText replaces the most recent text item with the authoritative final
// answer, or appends one if the answer was not streamed as text deltas. Text
// before the last tool call is intermediate and is kept.
func (t *Timeline) setFinalText(finalText string) {
	if finalText == "" {
		return
	}

	lastText, lastTool, lastNotice := -1, -1, -1
	for i := len(t.items) - 1; i >= 0; i-- {
		switch t.items[i].Kind {
		case "text":
			if lastText == -1 {
				lastText = i
			}
		case "tool":
			if lastTool == -1 {
				lastTool = i
			}
		case "notice":
			if lastNotice == -1 {
				lastNotice = i
			}
		}
		if lastText != -1 && lastTool != -1 && lastNotice != -1 {
			break
		}
	}

	// A terminal warning marker already carries the final message; do not append
	// a duplicate answer row next to it.
	if lastNotice != -1 && lastNotice > lastText && lastNotice > lastTool {
		t.items[lastNotice].Text = finalText
		return
	}
	if lastText != -1 && lastText > lastTool {
		t.items[lastText].Text = finalText
		return
	}
	t.items = append(t.items, TimelineItem{Kind: "text", Text: finalText})
}
