package main

import (
	_ "embed"
	"strings"
)

//go:embed ui/index.html
var page string

//go:embed ui/style.css
var styles string

//go:embed ui/app.js
var script string

func document() string {
	return strings.NewReplacer("/*STYLE*/", styles, "/*SCRIPT*/", script).Replace(page)
}
