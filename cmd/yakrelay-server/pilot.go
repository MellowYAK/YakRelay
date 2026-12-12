package main

import (
	"bufio"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/pilot"
	"io"
	"os"
	"strconv"
	"strings"
)

// Registry operations are explicit local administrator commands. They do not
// enroll a device, create an OAuth identity, or expose a public endpoint.
func pilotCommand(args []string, in io.Reader, out, errOut io.Writer) int {
	fail := func(err error) int { fmt.Fprintln(errOut, err); return 2 }
	if len(args) < 2 {
		return fail(fmt.Errorf("usage: pilot init <config> <user> | list <config> | add <config> <user> <project> <device> <local-url> <relay-port> (token and adapter certificate digests on stdin)"))
	}
	switch args[0] {
	case "managed-frp-config":
		if len(args) != 5 {
			return fail(fmt.Errorf("pilot managed-frp-config requires registry, token file, bind port and loopback hook address"))
		}
		r, e := pilot.Load(args[1])
		if e != nil {
			return fail(e)
		}
		p, e := strconv.Atoi(args[3])
		if e != nil {
			return fail(fmt.Errorf("invalid bind port"))
		}
		if e = pilot.WriteManagedServerFRP(out, r, args[2], p, args[4]); e != nil {
			return fail(e)
		}
	case "frp-config":
		if len(args) != 4 {
			return fail(fmt.Errorf("pilot frp-config requires registry, token file and bind port"))
		}
		r, e := pilot.Load(args[1])
		if e != nil {
			return fail(e)
		}
		p, e := strconv.Atoi(args[3])
		if e != nil {
			return fail(fmt.Errorf("invalid bind port"))
		}
		if e = pilot.WriteServerFRP(out, r, args[2], p); e != nil {
			return fail(e)
		}
	case "init":
		if len(args) != 3 {
			return fail(fmt.Errorf("pilot init requires config and user"))
		}
		if e := pilot.Init(args[1], args[2]); e != nil {
			return fail(e)
		}
		fmt.Fprintln(out, "pilot registry created; no endpoint published")
	case "list":
		if len(args) != 2 {
			return fail(fmt.Errorf("pilot list requires config"))
		}
		r, e := pilot.Load(args[1])
		if e != nil {
			return fail(e)
		}
		if e = pilot.Print(r, out); e != nil {
			return fail(e)
		}
	case "add":
		if len(args) != 7 {
			return fail(fmt.Errorf("pilot add requires config, user, project, device, local-url and relay-port; two digests on stdin"))
		}
		p, e := strconv.Atoi(args[6])
		if e != nil {
			return fail(fmt.Errorf("invalid relay port"))
		}
		reader := bufio.NewReader(io.LimitReader(in, 256))
		b, e := reader.ReadString('\n')
		if e != nil && e != io.EOF {
			return fail(fmt.Errorf("cannot read digest"))
		}
		pin, pe := reader.ReadString('\n')
		if pe != nil && pe != io.EOF {
			return fail(fmt.Errorf("cannot read certificate pin"))
		}
		v := pilot.Route{User: args[2], Project: args[3], Device: args[4], Origin: args[5], RelayPort: p, TokenSHA256: strings.TrimSpace(b), AdapterCertSHA256: strings.TrimSpace(pin)}
		if e = pilot.Add(args[1], v); e != nil {
			return fail(e)
		}
		fmt.Fprintln(out, "configured route", v.Path(), "(loopback pilot only; restart explicitly)")
	default:
		return fail(fmt.Errorf("unknown pilot command"))
	}
	return 0
}

func pilotStart(args []string) ([]string, string, error) {
	var cleaned []string
	var path string
	for i := 0; i < len(args); i++ {
		if args[i] != "--pilot-config" {
			cleaned = append(cleaned, args[i])
			continue
		}
		if len(args) == 0 || args[0] != "start" || path != "" || i+1 >= len(args) || args[i+1] == "" {
			return nil, "", fmt.Errorf("invalid --pilot-config")
		}
		i++
		path = args[i]
	}
	return cleaned, path, nil
}

func pilotDispatch(args []string, out, errOut io.Writer) (bool, int) {
	if len(args) > 0 && args[0] == "pilot" {
		return true, pilotCommand(args[1:], os.Stdin, out, errOut)
	}
	return false, 0
}
