package myaaw

import "embed"

//go:embed all:.myaaw
var DefaultMyaawDir embed.FS

//go:embed .env.example
var DefaultEnvExample string

//go:embed README.md webui/README.md docs/README.md docs/agents docs/api docs/channels docs/cli docs/mascot/*.md docs/provider docs/ui
var DocsFS embed.FS
