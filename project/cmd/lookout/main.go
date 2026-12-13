package main

import (
	"fmt"
	"os"
	"strconv"

	"lookout/internal/app"
	"lookout/internal/capture"
	"lookout/internal/cli"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "run":
			os.Exit(app.Run(args[1:], os.Stdout, os.Stderr))
		case "bench":
			os.Exit(app.Bench(args[1:], os.Stdout, os.Stderr))
		case "probe-cam":
			dev := 0
			if len(args) > 1 {
				dev, _ = strconv.Atoi(args[1])
			}
			if err := capture.ProbeCamera(dev); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		case "gen-tests":
			os.Exit(app.GenTests(args[1:], os.Stdout, os.Stderr))
		}
	}
	code := cli.Main(args, os.Stdout, os.Stderr, os.Getenv)
	if code == 2 && len(args) == 0 {
		fmt.Fprintln(os.Stderr)
	}
	os.Exit(code)
}
