package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUpdates(t *testing.T) {
	t.Chdir(t.TempDir())
	if !newer("v3.10.0", "v3.9.0") || newer("v2.9.1", "v3.0.0") || newer("v3.0.1-dev", "v3.0.0") || repoRE.MatchString("../test") {
		t.Fatal("version or repo")
	}
	const b = "sample"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(b)))
	var release Release
	if e := json.Unmarshal([]byte(fmt.Sprintf(`{"tag_name":"v3.2.0","assets":[{"name":"lintas-armhf","digest":"%s","size":6}]}`, digest)), &release); e != nil {
		t.Fatal(e)
	}
	a, e := asset(release, "org/lintas", "arm")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = asset(release, "org/lintas", "arm64"); e == nil {
		t.Fatal("wrong architecture")
	}
	if _, e = stage(strings.NewReader("tamper"), a); e == nil {
		t.Fatal("digest bypass")
	}
	if _, e = stage(strings.NewReader("sample!"), a); e == nil {
		t.Fatal("oversize")
	}
	v, e := stage(strings.NewReader(b), a)
	if e != nil || !buildRE.MatchString(v.Path) {
		t.Fatal(v.Path, e)
	}
	discard(v)
	if _, e = os.Stat(v.Path); !os.IsNotExist(e) {
		t.Fatal("file remained")
	}
	release.Prerelease = true
	if _, e = asset(release, "org/lintas", "arm"); e == nil {
		t.Fatal("prerelease")
	}
}

type mockTransport struct{}

func (mockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"tag_name":"v3.2.0","assets":[{"name":"lintas-amd64","digest":"sha256:%064d","size":64}]}`, 1))), Header: http.Header{}}, nil
}
func TestUpdateAccess(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GITHUB_REPO", "owner/repo")
	t.Setenv("LP_CHILD", "1")
	old := gh.Transport
	gh.Transport = mockTransport{}
	defer func() { gh.Transport = old; session = ""; cfg.Hash = "" }()
	atomicJSON("versions.json", State{Current: Slot{"/tmp/none", version}})
	session = "x"
	until = time.Now().Add(time.Hour)
	idle = until
	for i, code := range []int{401, 403, 200, 409} {
		url := "/check"
		if i == 3 {
			url = "/apply"
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", url, strings.NewReader("{}"))
		r.Header.Set("X-Lintas", "1")
		if i > 0 {
			r.AddCookie(&http.Cookie{Name: "lp2", Value: session})
		}
		if i > 1 {
			cfg.Hash = "configured"
		}
		handler(w, r)
		if w.Code != code {
			t.Fatalf("%d: %v", w.Code, w.Body.String())
		}
	}
}
