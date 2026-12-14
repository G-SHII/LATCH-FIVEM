//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleProcList  = kernel32.NewProc("GetConsoleProcessList")
	procSetConsoleMode      = kernel32.NewProc("SetConsoleMode")
	procSetConsoleOutputCP  = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleTitleW    = kernel32.NewProc("SetConsoleTitleW")
	enableVirtualTerminalIO = uint32(0x0004)
)

// ownConsole meldet, ob das Programm ein eigenes Konsolenfenster hat, also per
// Doppelklick oder durch Ziehen eines Ordners im Explorer gestartet wurde. Dann hängt
// nur dieser eine Prozess an der Konsole.
func ownConsole() bool {
	var ids [4]uint32
	n, _, _ := procGetConsoleProcList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

// enableColors schaltet ANSI-Farben und UTF-8 in der Konsole ein. false, wenn die
// Ausgabe umgeleitet ist oder die Konsole keine Farben kann.
func enableColors() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	h := syscall.Handle(os.Stdout.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	procSetConsoleOutputCP.Call(65001)
	r, _, _ := procSetConsoleMode.Call(uintptr(h), uintptr(mode|enableVirtualTerminalIO))
	return r != 0
}

func setTitle(t string) {
	if p, err := syscall.UTF16PtrFromString(t); err == nil {
		procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(p)))
	}
}
