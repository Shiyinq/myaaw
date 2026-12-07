package ports

import "strconv"

// Myaaw's default port family uses the T9 telephone keypad spelling of
// "MEOW" (6=M, 3=E, 6=O, 9=W -> 6369) as a consistent suffix:
//   - 6369:   WebUI dashboard (MEOW)
//   - 16369:  Control Plane API (1-MEOW)
//   - 26369+: Per-agent HTTP servers (A-MEOW, 2=A on T9)
//   - 36369:  Desktop app loopback origin (D-MEOW, 3=D on T9)
const (
	WebUI        = 6369
	ControlPlane = 16369
	AgentBase    = 26369
	DesktopBase  = 36369
	DesktopMax   = 36379
)

var (
	WebUIStr        = strconv.Itoa(WebUI)
	ControlPlaneStr = strconv.Itoa(ControlPlane)
	AgentBaseStr    = strconv.Itoa(AgentBase)

	WebUIURL        = "http://localhost:" + WebUIStr
	ControlPlaneURL = "http://localhost:" + ControlPlaneStr
)
