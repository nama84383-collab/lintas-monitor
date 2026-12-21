package main

import (
	"bufio"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"os"
)

func salesHash() {
	s := bufio.NewScanner(os.Stdin)
	if !s.Scan() || len(s.Bytes()) < 12 || len(s.Bytes()) > 72 {
		fmt.Fprintln(os.Stderr, "Password 12–72 byte")
		os.Exit(1)
	}
	h, e := bcrypt.GenerateFromPassword(s.Bytes(), 10)
	if e != nil {
		os.Exit(1)
	}
	fmt.Println(string(h))
}
