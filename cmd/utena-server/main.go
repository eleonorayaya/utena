package main

import (
	"fmt"
	"os"

	"github.com/eleonorayaya/utena/internal/config"
)

func main() {
	if _, err := config.Load(os.Args[1:], os.LookupEnv, os.ReadFile); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
