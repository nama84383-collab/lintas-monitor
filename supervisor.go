package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"time"
)

type Slot struct{ Path, Tag string }
type State struct {
	Current, Previous Slot
	Note              string
}

func readState() (State, error) {
	b, e := os.ReadFile("versions.json")
	var s State
	if e == nil {
		e = json.Unmarshal(b, &s)
	}
	return s, e
}

var buildRE = regexp.MustCompile(`^\./build-[0-9]+$`)

func launch(v Slot, base string) (*exec.Cmd, error) {
	if (v.Path != base && !buildRE.MatchString(v.Path)) || !versionRE.MatchString(v.Tag) {
		return nil, errors.New("invalid slot")
	}
	cmd := exec.Command(v.Path)
	nonce := key()
	cmd.Env = append(os.Environ(), "LP_CHILD=1", "LP_NONCE="+nonce)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		return nil, e
	}
	client := http.Client{Timeout: 500 * time.Millisecond}
	for i := 0; i < 60; i++ {
		time.Sleep(250 * time.Millisecond)
		res, e := client.Get("http://127.0.0.1:8088/healthz")
		if e == nil {
			res.Body.Close()
			if res.Header.Get("X-Process") == nonce && res.Header.Get("X-Version") == v.Tag {
				return cmd, nil
			}
		}
	}
	cmd.Process.Kill()
	cmd.Wait()
	return nil, errors.New("startup check failed")
}
func discard(v Slot) {
	if buildRE.MatchString(v.Path) {
		os.Remove(v.Path)
	}
}
func supervise() {
	base, e := os.Executable()
	if e != nil {
		log.Fatal(e)
	}
	s, e := readState()
	if os.IsNotExist(e) {
		s = State{Current: Slot{base, version}}
		if e = atomicJSON("versions.json", s); e != nil {
			log.Fatal(e)
		}
	} else if e != nil {
		log.Fatal(e)
	}
	for {
		var child *exec.Cmd
		if b, err := os.ReadFile("pending.json"); err == nil {
			var v Slot
			if err = json.Unmarshal(b, &v); err != nil {
				log.Fatal(err)
			}
			if err = os.Remove("pending.json"); err != nil {
				log.Fatal(err)
			}
			child, e = launch(v, base)
			old := s.Previous
			if e == nil {
				s.Previous = s.Current
				s.Current = v
				s.Note = "Versi " + v.Tag + " berhasil dijalankan."
			} else {
				s.Note = "Versi " + v.Tag + " gagal dijalankan. Tetap memakai " + s.Current.Tag
				if v != old {
					discard(v)
				}
			}
			if e = atomicJSON("versions.json", s); e != nil {
				if child != nil {
					child.Process.Kill()
				}
				log.Fatal(e)
			}
			if child != nil && old != v && old != s.Previous {
				discard(old)
			}
		}
		if child == nil {
			child, e = launch(s.Current, base)
			if e != nil {
				log.Fatal(e)
			}
		}
		err := child.Wait()
		if child.ProcessState.ExitCode() != 42 {
			log.Fatal("Proses berhenti: ", err)
		}
	}
}
