package main

import (
	"bytes"
	_ "embed"
)

//go:embed customers.html
var customerHTML []byte

//go:embed customers.js
var customerJS []byte

func init() {
	page = bytes.Replace(page, []byte("<!--customers-->"), customerHTML, 1)
	page = bytes.Replace(page, []byte("/*customers*/"), customerJS, 1)
}
