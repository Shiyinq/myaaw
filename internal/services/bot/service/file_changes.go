package service

import "myaaw/internal/provider"

// attachFileChangesToFinalAssistant copies the turn's change summary onto the
// final assistant message so a reopened conversation renders the same card.
// The snapshot trees travel with it so the client can revert the turn.
func attachFileChangesToFinalAssistant(
	transcript []provider.Message,
	changes []provider.FileChange,
	beforeTree, afterTree string,
) {
	if len(changes) == 0 {
		return
	}
	for i := len(transcript) - 1; i >= 0; i-- {
		if transcript[i].Role != "assistant" {
			continue
		}
		transcript[i].FileChanges = append([]provider.FileChange(nil), changes...)
		transcript[i].FileChangesBeforeTree = beforeTree
		transcript[i].FileChangesAfterTree = afterTree
		return
	}
}
