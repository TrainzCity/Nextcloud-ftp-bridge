// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

func TestBaseURL(t *testing.T) {
	for _, base := range []string{"http://cloud.example.com", "ftp://example.org", "https://user:pass@cloud.example", "https://cloud.example/?x=1", ""} {
		c := config{base: base, explicit: ":2121", first: 50000, last: 50100, maxUpload: 1, maxClients: 1}
		if c.validate() == nil {
			t.Errorf("accepted %q", base)
		}
	}
}

func TestDAVPath(t *testing.T) {
	f := &cloudFS{gateway: &gateway{config: &config{base: "https://cloud.example/nc"}}, uid: "user@example.org"}
	for _, name := range []string{"../a", "/a/..", "//other", "/a\\b", "/a\r\n", "/\x00", "/a/./b"} {
		if _, err := f.endpoint(name); err == nil {
			t.Errorf("unsafe path %q", name)
		}
	}
	got, err := f.endpoint("/# и %2F")
	if err != nil || got != "https://cloud.example/nc/remote.php/dav/files/user@example.org/%23%20%D0%B8%20%252F" {
		t.Fatalf("path encoding: %s %v", got, err)
	}
}

func TestUpload(t *testing.T) {
	var writable atomic.Bool
	var puts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ocs/v2.php/apps/ftpbridge/api/v1/access" {
			if !writable.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			io.WriteString(w, `{"ocs":{"meta":{"status":"ok"},"data":{"mode":"write","uid":"alice"}}}`)
			return
		}
		if r.URL.Path != "/remote.php/dav/files/alice/file" {
			t.Error(r.URL.Path)
			w.WriteHeader(500)
			return
		}
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(404)
		case "PUT":
			puts.Add(1)
			b, _ := io.ReadAll(r.Body)
			if string(b) != "abc" || r.Header.Get("If-None-Match") != "*" || r.ContentLength != 3 {
				t.Error("invalid conditional PUT")
			}
			w.WriteHeader(201)
		default:
			t.Error(r.Method)
		}
	}))
	defer server.Close()
	f := &cloudFS{gateway: &gateway{client: server.Client(), config: &config{base: server.URL, spool: t.TempDir(), maxUpload: 3}, protocol: "explicit"}, uid: "alice"}
	for _, scenario := range []string{"aborted", "size", "revoked", "complete"} {
		writable.Store(true)
		handle, err := f.GetHandle("/file", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = handle.Write([]byte("abc")); err != nil {
			t.Fatal(err)
		}
		switch scenario {
		case "aborted":
			handle.(*upload).TransferError(io.ErrUnexpectedEOF)
		case "size":
			if _, err := handle.Write([]byte("x")); !errors.Is(err, errQuota) {
				t.Fatal("upload exceeded limit")
			}
		case "revoked":
			writable.Store(false)
		}
		err = handle.Close()
		if (scenario == "revoked") != errors.Is(err, os.ErrPermission) || (err != nil && scenario != "revoked") {
			t.Fatalf("%s: %v", scenario, err)
		}
		if scenario != "complete" && puts.Load() != 0 {
			t.Fatal("partial upload committed")
		}
	}
	if puts.Load() != 1 {
		t.Fatal("successful upload missing")
	}
}
