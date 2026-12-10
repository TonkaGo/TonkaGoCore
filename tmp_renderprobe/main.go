// tmp_renderprobe renders the demo page through the real engine and
// reports which content markers appear (development helper).
package main

import (
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/render"
)

func main() {
	engine, err := render.LoadTemplateEngine(nil, "/var/www/skeleton/templates")
	if err != nil {
		panic(err)
	}
	html, err := engine.RenderLayout("site/layout.html", "site/pages/demo.html", map[string]any{})
	if err != nil {
		fmt.Println("ERR:", err)
		return
	}
	fmt.Println("rendered len:", len(html))
	fmt.Println("contains page-headline:", strings.Contains(html, "page-headline"))
	fmt.Println("contains roast-hero section:", strings.Count(html, `<section class="roast-hero`))
}
