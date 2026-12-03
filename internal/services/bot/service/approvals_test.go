package service

import (
	"testing"

	"myaaw/internal/channel"
)

func TestIsUnattendedRunIncludesKanban(t *testing.T) {
	cases := []struct {
		name string
		msg  *channel.IncomingMessage
		want bool
	}{
		{name: "kanban trigger", msg: &channel.IncomingMessage{Channel: "telegram", TriggerType: "kanban"}, want: true},
		{name: "cron trigger", msg: &channel.IncomingMessage{Channel: "telegram", TriggerType: "cron"}, want: true},
		{name: "heartbeat trigger", msg: &channel.IncomingMessage{Channel: "api", TriggerType: "heartbeat"}, want: true},
		{name: "subagent trigger", msg: &channel.IncomingMessage{Channel: "api", TriggerType: "subagent"}, want: true},
		{name: "a2a channel", msg: &channel.IncomingMessage{Channel: "a2a"}, want: true},
		{name: "interactive api chat", msg: &channel.IncomingMessage{Channel: "api"}, want: false},
		{name: "interactive telegram chat", msg: &channel.IncomingMessage{Channel: "telegram"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isUnattendedRun(tc.msg); got != tc.want {
				t.Fatalf("isUnattendedRun(%+v) = %v, want %v", tc.msg, got, tc.want)
			}
		})
	}
}
