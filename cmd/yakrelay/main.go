package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"github.com/MellowYAK/YakRelay/internal/desktop"
	"github.com/MellowYAK/YakRelay/internal/origin"
 "github.com/MellowYAK/YakRelay/internal/limits"
)

const version = buildinfo.Version

type dialFunc func(string, string, time.Duration) (net.Conn, error)

func run(args []string, out, errOut io.Writer, dial dialFunc) int {
	if len(args)==1&&args[0]=="settings-mcp"{if e:=limits.ServeMCP(os.Stdin,out);e!=nil{fmt.Fprintln(errOut,e);return 1};return 0}
 if len(args)==2&&args[0]=="settings"{
  var c limits.Config;var e error
  switch args[1]{case "get":c,e=limits.Load();case "set":var b []byte;b,e=io.ReadAll(io.LimitReader(os.Stdin,65537));if e==nil&&len(b)>65536{e=fmt.Errorf("settings object too large")};if e==nil{c,e=limits.Decode(b)};if e==nil{e=limits.Save(c)};default:fmt.Fprintln(errOut,"Usage: yakrelay settings get | settings set (JSON stdin)");return 2}
  if e!=nil{fmt.Fprintln(errOut,e);return 1};fmt.Fprintln(out,limits.JSON(c));return 0
 }
 if len(args) == 1 && args[0] == "desktop" {
		if e := desktop.Serve(os.Stdin, out); e != nil {
			fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "pilot" {
		return runPilot(args[1:], out, errOut)
	}
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, version)
		return 0
	}
	if len(args) != 2 || (args[0] != "validate-url" && args[0] != "doctor") {
		fmt.Fprintln(errOut, "Usage: yakrelay settings get | settings set | settings-mcp | version | validate-url <local-http-url> | doctor <local-http-url>")
		return 2
	}
	target, err := origin.Parse(args[1])
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if args[0] == "validate-url" {
		if json.NewEncoder(out).Encode(target) != nil {
			return 1
		}
		return 0
	}
	// Explicit user-selected local TCP probe only. No HTTP request or tool call.
	conn, err := dial("tcp", target.Address, 2*time.Second)
	if err != nil {
		fmt.Fprintln(errOut, "local TCP unreachable")
		return 1
	}
	_ = conn.Close()
	fmt.Fprintln(out, "local TCP reachable; MCP/auth/tunnel/public status not checked")
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, net.DialTimeout)) }
