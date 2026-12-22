package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var version = "v3.8.0"
var repoRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$`)
var versionRE = regexp.MustCompile(`^v(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})$`)
var digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func newer(a, b string) bool {
	if !versionRE.MatchString(a) || !versionRE.MatchString(b) {
		return false
	}
	for i, x := range strings.Split(a[1:], ".") {
		n, _ := strconv.Atoi(x)
		m, _ := strconv.Atoi(strings.Split(b[1:], ".")[i])
		if n != m {
			return n > m
		}
	}
	return false
}

type Release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct {
		Name, Digest string
		Size         int64
	}
}
type Asset struct {
	Tag, Digest, URL string
	Size             int64
}

func asset(r Release, repo, arch string) (Asset, error) {
	if !repoRE.MatchString(repo) || !versionRE.MatchString(r.Tag) || r.Draft || r.Prerelease {
		return Asset{}, errors.New("Format rilis tidak didukung. Gunakan vX.Y.Z stabil.")
	}
	name := map[string]string{"arm64": "lintas-arm64", "arm": "lintas-armhf", "amd64": "lintas-amd64"}[arch]
	for _, a := range r.Assets {
		if name != "" && a.Name == name && digestRE.MatchString(a.Digest) && a.Size > 0 && a.Size <= 48<<20 {
			return Asset{r.Tag, a.Digest, "https://github.com/" + repo + "/releases/download/" + r.Tag + "/" + name, a.Size}, nil
		}
	}
	return Asset{}, errors.New("Aset " + name + " atau SHA-256 belum tersedia.")
}

var gh = &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	h := r.URL.Hostname()
	if len(via) > 4 || r.URL.Scheme != "https" || r.URL.Port() != "" || (h != "github.com" && h != "api.github.com" && !strings.HasSuffix(h, ".githubusercontent.com")) {
		return errors.New("redirect ditolak")
	}
	return nil
}}

func fetch(ctx context.Context, url string) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "Lintas-Monitor/"+version)
	res, e := gh.Do(req)
	if e != nil {
		return nil, errors.New("GitHub tidak terjangkau. Cek internet, DNS dan waktu STB.")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d. Periksa repo publik, rilis stabil dan batas API.", res.StatusCode)
	}
	return res.Body, nil
}
func latest(ctx context.Context, repo string) (Asset, error) {
	if !repoRE.MatchString(repo) {
		return Asset{}, errors.New("Atur repo melalui bash set-repo.sh OWNER/REPO di STB.")
	}
	body, e := fetch(ctx, "https://api.github.com/repos/"+repo+"/releases/latest")
	if e != nil {
		return Asset{}, e
	}
	defer body.Close()
	var r Release
	if json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&r) != nil {
		return Asset{}, errors.New("Metadata GitHub tidak valid.")
	}
	return asset(r, repo, runtime.GOARCH)
}
func atomicJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".tmp", path)
}
func stage(src io.Reader, a Asset) (Slot, error) {
	f, e := os.CreateTemp(".", "build-*")
	if e != nil {
		return Slot{}, e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(f.Name())
		}
	}()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(src, a.Size+1))
	if e != nil || n != a.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != a.Digest {
		return Slot{}, errors.New("Unduhan tidak lengkap atau SHA-256 berbeda. Pembaruan dibatalkan.")
	}
	if e = f.Chmod(0700); e != nil {
		return Slot{}, e
	}
	if e = f.Sync(); e != nil {
		return Slot{}, e
	}
	if e = f.Close(); e != nil {
		return Slot{}, e
	}
	ok = true
	return Slot{f.Name(), a.Tag}, nil
}

var updating sync.Mutex
var restarting bool

func update(w http.ResponseWriter, r *http.Request, tag, digest string) {
	if !updating.TryLock() {
		http.Error(w, "Proses lain sedang berjalan", 409)
		return
	}
	defer updating.Unlock()
	if restarting {
		http.Error(w, "Menunggu restart", 409)
		return
	}
	repo := os.Getenv("GITHUB_REPO")
	s, e := readState()
	if e != nil {
		http.Error(w, "Status versi rusak", 500)
		return
	}
	status := map[string]any{"Version": version, "Repo": repo, "Previous": s.Previous.Tag, "Note": s.Note, "Arch": runtime.GOARCH, "Enabled": os.Getenv("LP_CHILD") == "1" && version == s.Current.Tag}
	ctx, cancel := context.WithTimeout(r.Context(), 43*time.Second)
	defer cancel()
	action := r.URL.Path
	if billingDB != nil && s.Previous.Tag != "" && newer("v3.8.0", s.Previous.Tag) {
		status["Previous"] = ""
		if action == "/rollback" {
			http.Error(w, "Versi lama belum mendukung billing PostgreSQL", 409)
			return
		}
	}
	if action == "/check" || action == "/apply" {
		a, e := latest(ctx, repo)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		status["Latest"] = a.Tag
		status["New"] = newer(a.Tag, version)
		status["Digest"] = a.Digest
		if action == "/apply" {
			if !newer(a.Tag, version) || a.Tag != tag || a.Digest != digest || status["Enabled"] != true {
				http.Error(w, "Rilis berubah atau layanan belum siap. Cek ulang.", 409)
				return
			}
			body, e := fetch(ctx, a.URL)
			if e != nil {
				http.Error(w, e.Error(), 502)
				return
			}
			defer body.Close()
			candidate, e := stage(body, a)
			if e != nil {
				http.Error(w, e.Error(), 502)
				return
			}
			if atomicJSON("pending.json", candidate) != nil {
				os.Remove(candidate.Path)
				http.Error(w, "Gagal menyimpan versi", 500)
				return
			}
		}
	}
	if action == "/rollback" {
		if status["Enabled"] != true || s.Previous.Path == "" || s.Previous.Tag != tag || atomicJSON("pending.json", s.Previous) != nil {
			http.Error(w, "Versi sebelumnya tidak tersedia", 409)
			return
		}
	}
	if action == "/apply" || action == "/rollback" {
		restarting = true
		time.AfterFunc(time.Second, func() { os.Exit(42) })
	}
	json.NewEncoder(w).Encode(status)
}
