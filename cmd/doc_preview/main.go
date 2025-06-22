package main

import (
	"fmt"
	"strings"
	"syscall/js"
)

func main() {
	doc := js.Global().Get("document")
	tooltip := doc.Call("getElementById", "doc-tooltip")
	if !tooltip.Truthy() {
		tooltip = doc.Call("createElement", "div")
		tooltip.Set("id", "doc-tooltip")
		tooltip.Get("classList").Call("add", "tooltip")
		doc.Get("body").Call("appendChild", tooltip)
	}

	show := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		link := this
		href := link.Get("getAttribute").Invoke("href").String()
		if !strings.HasPrefix(href, "/doc/") {
			return nil
		}
		slug := strings.TrimPrefix(href, "/doc/")
		rect := link.Call("getBoundingClientRect")
		top := rect.Get("top").Float() + js.Global().Get("pageYOffset").Float()
		left := rect.Get("right").Float() + js.Global().Get("pageXOffset").Float() + 8
		tooltip.Get("style").Set("top", fmt.Sprintf("%fpx", top))
		tooltip.Get("style").Set("left", fmt.Sprintf("%fpx", left))

		js.Global().Call("fetch", "/preview/"+slug).Call("then", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			return args[0].Call("json").Call("then", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
				data := args[0]
				html := "<strong>" + data.Get("title").String() + "</strong><br>" +
					data.Get("summary").String() + "<br><em>" + data.Get("updated").String() + "</em>"
				tooltip.Set("innerHTML", html)
				tooltip.Get("classList").Call("add", "show")
				return nil
			}))
		}))
		return nil
	})

	hide := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		tooltip.Get("classList").Call("remove", "show")
		return nil
	})

	js.Global().Call("addEventListener", "DOMContentLoaded", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		links := doc.Call("querySelectorAll", "nav a")
		length := links.Get("length").Int()
		for i := 0; i < length; i++ {
			l := links.Index(i)
			l.Call("addEventListener", "mouseenter", show)
			l.Call("addEventListener", "mouseleave", hide)
		}
		return nil
	}))
	select {}
}
