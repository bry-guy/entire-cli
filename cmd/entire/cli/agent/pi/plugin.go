package pi

import _ "embed"

//go:embed entire_extension.ts
var extensionTemplate string

const entireCmdPlaceholder = "__ENTIRE_CMD__"
