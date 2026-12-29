// Package rexlua holds box.lua, the file a Rex user loads from init.lua to
// have box blocks and palette actions that open them.
package rexlua

import _ "embed"

// FileName is the name the file needs in the Rex config folder, where
// require("box") finds it.
const FileName = "box.lua"

// Marker starts the file. An installer may replace a file that has it, and no
// other.
const Marker = "-- box.lua, written by `box rex install`."

// Source is the file's text.
//
//go:embed box.lua
var Source string
