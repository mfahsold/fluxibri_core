//go:build js && wasm

package main

import (
	"strconv"
	"strings"
	"syscall/js"
)

func main() {
	doc := js.Global().Get("document")
	preview := doc.Call("getElementById", "preview")
	pt := doc.Call("getElementById", "preview-title")
	ps := doc.Call("getElementById", "preview-summary")
	pu := doc.Call("getElementById", "preview-updated")
	links := doc.Call("querySelectorAll", "nav a")
	loc := js.Global().Get("location").Get("href").String()

	for i := 0; i < links.Length(); i++ {
		link := links.Index(i)
		if link.Get("href").String() == loc {
			link.Get("classList").Call("add", "active")
		}

		enter := js.FuncOf(func(this js.Value, args []js.Value) any {
			slug := strings.TrimPrefix(link.Call("getAttribute", "href").String(), "/doc/")
			js.Global().Call("fetch", "/preview/"+slug).
				Call("then", js.FuncOf(func(this js.Value, args []js.Value) any {
					args[0].Call("json").
						Call("then", js.FuncOf(func(this js.Value, args []js.Value) any {
							data := args[0]
							pt.Set("textContent", data.Get("title"))
							ps.Set("textContent", data.Get("summary"))
							pu.Set("textContent", data.Get("updated"))
							rect := link.Call("getBoundingClientRect")
							top := rect.Get("top").Float() + js.Global().Get("scrollY").Float() + 20
							left := rect.Get("left").Float() + 20
							preview.Get("style").Set("top", strconv.FormatFloat(top, 'f', 0, 64)+"px")
							preview.Get("style").Set("left", strconv.FormatFloat(left, 'f', 0, 64)+"px")
							preview.Get("classList").Call("add", "show")
							return nil
						}))
					return nil
				}))
			return nil
		})
		link.Call("addEventListener", "mouseenter", enter)

		leave := js.FuncOf(func(this js.Value, args []js.Value) any {
			preview.Get("classList").Call("remove", "show")
			return nil
		})
		link.Call("addEventListener", "mouseleave", leave)
	}
	select {}
}
