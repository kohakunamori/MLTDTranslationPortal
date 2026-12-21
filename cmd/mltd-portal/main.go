package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	"mltd-portal/internal/builddata"
	"mltd-portal/internal/relay"
)

func main() { os.Exit(run(os.Args[1:])) }
func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: mltd-portal build-data|relay")
		return 1
	}
	switch args[0] {
	case "build-data":
		return builddata.RunCLI(args[1:], os.Stdout, os.Stderr)
	case "relay":
		config, err := relay.ConfigFromEnv()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		service, err := relay.NewService(config)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Fprintf(os.Stdout, "写入中继已启动 http://%s:%d（分支 %s）\n", config.Host, config.Port, config.Branch)
		if err := service.HTTPServer().ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "--help", "-h", "help":
		fmt.Println("usage: mltd-portal build-data|relay")
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %s\n", args[0])
		return 1
	}
}
