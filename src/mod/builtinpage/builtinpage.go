package builtinpage

import (
	"bytes"
	_ "embed"
)

/*
	Built-in Pages

	The look that the pages of Connector for visitors have in common: error pages, CAPTCHA
	challenges and the pages of Connector Auth. Each page is sent as a single file, as it can
	be shown on any host, where no other file of Connector can be reached.
*/

//go:embed style.css
var style []byte

const mark = `<svg viewBox="0 0 100 100" aria-hidden="true"><path stroke-width="15" d="M70.7 74.7A35 35 0 1 1 70.7 25.3"/><path class="wire" stroke-width="11" d="M46 50h40"/><circle class="dot" cx="85" cy="50" r="11"/></svg>`

// Build completes a page: <!--style--> becomes the shared style and <!--mark--> the logo
func Build(page []byte) []byte {
	page = bytes.ReplaceAll(page, []byte("<!--style-->"), append(append([]byte("<style>\n"), style...), "</style>"...))
	return bytes.ReplaceAll(page, []byte("<!--mark-->"), []byte(mark))
}
