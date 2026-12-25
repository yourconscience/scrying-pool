//go:build js && !engine

// Browser build: exposes the formatter to the static site.
package main

import (
	"encoding/json"
	"syscall/js"
)

func main() {
	js.Global().Set("scryFormat", js.FuncOf(func(_ js.Value, args []js.Value) any {
		res, err := process(args[0].String(), args[1].String())
		if err != nil {
			return toJSON(map[string]string{"error": err.Error()})
		}
		return toJSON(res)
	}))
	js.Global().Set("scrySample", js.FuncOf(func(js.Value, []js.Value) any {
		return toJSON(map[string]string{"chat": sampleChat, "dombot": sampleDomBot})
	}))
	select {}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
