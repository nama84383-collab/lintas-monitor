package main

import (
	"bytes"
	_ "embed"
)

//go:embed customers.html
var customerHTML []byte

//go:embed customers.js
var customerJS []byte

//go:embed radius.html
var radiusHTML []byte

//go:embed radius.js
var radiusJS []byte

//go:embed finance.html
var financeHTML []byte

//go:embed finance.js
var financeJS []byte

func init() {
	customerHTML = append(customerHTML, consoleHTML...)
	customerJS = append(customerJS, consoleJS...)
	customerHTML = append(customerHTML, financeHTML...)
	customerJS = append(customerJS, financeJS...)
	customerHTML = append(customerHTML, radiusHTML...)
	customerJS = append(customerJS, radiusJS...)
	page = bytes.Replace(page, []byte("<!--customers-->"), customerHTML, 1)
	page = bytes.Replace(page, []byte("/*customers*/"), customerJS, 1)
}
