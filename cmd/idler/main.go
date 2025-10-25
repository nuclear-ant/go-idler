package main

import (
	"github.com/nuclear-ant/go-idler/cmd/idler/commands"
)

// main is the entry point of the application
// It delegates to cobra's command system for CLI handling
func main() {
	commands.Execute()
}
