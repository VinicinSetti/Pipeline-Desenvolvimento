package prompts

import _ "embed"

//go:embed worker.md
var Worker string

//go:embed worker-report.schema.json
var ReportSchema []byte
