//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Außerhalb von Windows gibt es keinen Start per Doppelklick in ein eigenes Fenster.
func ownConsole() bool { return false }

func enableColors() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	st, err := os.Stdout.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func setTitle(t string) {
	if enableColors() {
		fmt.Printf("\x1b]0;%s\x07", t)
	}
}
