package provider

import (
	"regexp"
	"strings"
)

// Context tags wrap data the agent adds in front of a user message:
//
//   - <attached> lists uploaded file paths so the model can read them with its
//     tools; clients show them as chips instead of raw paths.
//   - <userinfo> carries the per-turn channel context (platform, room, ids,
//     speaker, time); clients hide it entirely.
//   - <reverted_changes> tells the model the user restored files an earlier turn
//     changed; it is queued by the dashboard and clients hide it entirely.
//
// They are stored with the message so the transcript stays byte-stable for
// provider prefix caching.
const (
	AttachmentBlockOpen  = "<attached>"
	AttachmentBlockClose = "</attached>"
	UserInfoBlockOpen    = "<userinfo>"
	UserInfoBlockClose   = "</userinfo>"
	// RevertedChangesBlockOpen and RevertedChangesBlockClose wrap the note added
	// when the user reverts the files an earlier turn changed.
	RevertedChangesBlockOpen  = "<reverted_changes>"
	RevertedChangesBlockClose = "</reverted_changes>"
	// TeamBlockOpen and TeamBlockClose wrap the 1-hop Cockpit Team context block
	// injected per turn for agents placed in the Team graph.
	TeamBlockOpen  = "<team>"
	TeamBlockClose = "</team>"
)

var (
	attachmentBlockPattern      = regexp.MustCompile(`(?s)<attached>.*?</attached>[ \t]*\n?`)
	userInfoBlockPattern        = regexp.MustCompile(`(?s)<userinfo>.*?</userinfo>[ \t]*\n?`)
	revertedChangesBlockPattern = regexp.MustCompile(`(?s)<reverted_changes>.*?</reverted_changes>[ \t]*\n?`)
	teamBlockPattern            = regexp.MustCompile(`(?s)<team>.*?</team>[ \t]*\n?`)
	leadingContextPattern       = regexp.MustCompile(`(?s)^\s*(<userinfo>.*?</userinfo>|<team>.*?</team>|<attached>.*?</attached>|<reverted_changes>.*?</reverted_changes>)`)
)

// StripAttachmentBlock removes the attachment block from message text so
// derived text, such as a conversation title or a resumed transcript, only
// shows what the user actually typed.
func StripAttachmentBlock(text string) string {
	if !strings.Contains(text, AttachmentBlockOpen) {
		return text
	}
	return strings.TrimSpace(attachmentBlockPattern.ReplaceAllString(text, ""))
}

// StripContextBlocks removes every block the agent adds for the model. Use it
// wherever a message is shown to a person: titles, previews, turn labels, and the
// CLI.
func StripContextBlocks(text string) string {
	if !strings.Contains(text, UserInfoBlockOpen) &&
		!strings.Contains(text, TeamBlockOpen) &&
		!strings.Contains(text, AttachmentBlockOpen) &&
		!strings.Contains(text, RevertedChangesBlockOpen) &&
		!HasTriggerBlock(text) &&
		!HasInteractionBlock(text) &&
		!strings.Contains(text, SelectionsBlockOpen) {
		return text
	}
	// Selections go first: a quoted reply may itself contain a word that looks
	// like another context tag, and that text must disappear with the quote.
	if selectionItemPattern.MatchString(text) {
		text = selectionsBlockPattern.ReplaceAllString(text, "")
	}
	text = userInfoBlockPattern.ReplaceAllString(text, "")
	text = teamBlockPattern.ReplaceAllString(text, "")
	text = attachmentBlockPattern.ReplaceAllString(text, "")
	text = revertedChangesBlockPattern.ReplaceAllString(text, "")
	text = StripTriggerBlocks(text)
	text = StripInteractionBlocks(text)
	return strings.TrimSpace(text)
}

// SplitContextBlocks separates the leading <userinfo>/<attached>/<reverted_changes>
// blocks from the text the person typed. The blocks are returned in their
// original order, so an edit can put them back exactly as they were.
func SplitContextBlocks(text string) (blocks string, body string) {
	rest := text
	kept := make([]string, 0, 3)
	for {
		match := leadingContextPattern.FindStringSubmatch(rest)
		if match == nil {
			break
		}
		kept = append(kept, strings.TrimSpace(match[1]))
		rest = rest[len(match[0]):]
	}
	return strings.Join(kept, "\n\n"), strings.TrimLeft(rest, "\n")
}

// JoinContextBlocks puts the blocks back in front of the message body.
func JoinContextBlocks(blocks, body string) string {
	blocks = strings.TrimSpace(blocks)
	body = strings.TrimLeft(body, "\n")
	switch {
	case blocks == "":
		return body
	case body == "":
		return blocks
	default:
		return blocks + "\n\n" + body
	}
}
