// A single process and VM per approved local service. Only the parent opens
// files. The protocol accepts source at startup and scalar RPC records later.
package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/Leoj030/go-luau/luau"
)

//go:embed service.luau
var prelude string

//go:embed ui.luau
var uiPrelude string

type request struct {
	ID, Source, Name string
	Check            bool
	UI               bool
	Args             map[string]any
}
type reply struct {
	Value any    `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	out := json.NewEncoder(os.Stdout)
	if !in.Scan() {
		return
	}
	var first request
	if err := json.Unmarshal(in.Bytes(), &first); err != nil {
		return
	}
	bc, err := luau.Compile(first.Source)
	if err != nil {
		out.Encode(reply{Error: err.Error()})
		return
	}
	if first.Check {
		out.Encode(reply{})
		return
	}
	vm, err := luau.NewStateWith(luau.Options{MemoryLimit: 16 << 20, Libs: luau.LibBase | luau.LibString | luau.LibTable | luau.LibMath | luau.LibUTF8 | luau.LibBit32})
	if err != nil {
		out.Encode(reply{Error: err.Error()})
		return
	}
	defer vm.Close()
	bootstrap, filename := prelude, "@service.luau"
	if first.UI {
		bootstrap, filename = uiPrelude, "@init.luau"
	}
	if err = vm.SetGlobal("pluginID", first.ID); err == nil {
		err = vm.DoString(bootstrap)
	}
	if err == nil {
		vm.Sandbox()
		err = vm.Load(bc, filename)
	}
	if err != nil {
		out.Encode(reply{Error: err.Error()})
		return
	}
	call := func(args ...any) error {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		stop := vm.WatchContext(ctx)
		defer stop()
		results, err := vm.Call(args...)
		if err != nil {
			return err
		}
		var response reply
		if len(results) > 0 {
			response.Value = results[0]
		}
		b, err := json.Marshal(response)
		if err != nil {
			return err
		}
		if len(b) > 64<<10 {
			return fmt.Errorf("service result exceeds 64 KiB")
		}
		_, err = os.Stdout.Write(append(b, '\n'))
		return err
	}
	if err = call(); err != nil {
		out.Encode(reply{Error: err.Error()})
		return
	}
	for in.Scan() {
		var req request
		if err = json.Unmarshal(in.Bytes(), &req); err != nil {
			return
		}
		if err = vm.PushGlobal("dispatch"); err == nil {
			err = call(req.Name, req.Args)
		}
		if err != nil {
			out.Encode(reply{Error: err.Error()})
			if vm.MemoryUsed() > 15<<20 {
				return
			}
		}
	}
}
