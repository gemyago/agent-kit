package main

import (
	"fmt"
	"os"

	"github.com/gemyago/agent-kit/experimental/agent-goal/internal/agentgoal"
)

func main() {
	if err := agentgoal.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
