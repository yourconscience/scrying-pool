package main

import "strings"

var mdEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;",
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`,
	"#", `\#`, "|", `\|`, "~", `\~`,
)

// md escapes text so a name like "***x***" or "<b>" shows literally.
func md(s string) string { return mdEscaper.Replace(s) }
