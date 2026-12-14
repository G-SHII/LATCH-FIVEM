package engine

import (
	"strconv"

	"latch/rules"
)

// config bündelt die aus den Regeln abgeleiteten Einstellungen aller Detektoren.
type config struct {
	set *rules.Set
	lua *luaConfig
	js  *jsConfig
	// jsNoLoader: wie js, aber ohne Nachlader-Regel (die läuft dann auf dem Syntaxbaum)
	jsNoLoader *jsConfig
	text       *textConfig
}

func newConfig(set *rules.Set) *config {
	js := newJSConfig(set)
	noLoader := *js
	noLoader.loader = nil
	return &config{set: set, lua: newLuaConfig(set), js: js, jsNoLoader: &noLoader, text: newTextConfig(set)}
}

func itoa(i int) string { return strconv.Itoa(i) }
