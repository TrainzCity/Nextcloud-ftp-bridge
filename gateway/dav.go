// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/afero"
)

type cloudFS struct {
	*gateway
	user, password, uid string
}

var (
	errCloud       = errors.New("Nextcloud request failed")
	errConflict    = errors.New("file already exists or changed in Nextcloud")
	errQuota       = errors.New("storage quota or upload limit exceeded")
	errUnsupported = errors.New("operation not supported")
)

func (f *cloudFS) send(req *http.Request) (*http.Response, error) {
	if f.protocol == guest {
		if req.Method != "GET" && req.Method != "PROPFIND" {
			return nil, os.ErrPermission
		}
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	} else {
		req.SetBasicAuth(f.user, f.password)
	}
	req.Header.Set("User-Agent", "Nextcloud FTP Bridge/1.1")
	res, err := f.client.Do(req)
	if err != nil {
		return nil, errCloud
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, os.ErrPermission
	case 404:
		return nil, os.ErrNotExist
	case 409, 412, 423:
		return nil, errConflict
	case 413, 507:
		return nil, errQuota
	}
	return nil, errCloud
}

func (f *cloudFS) access(write bool) (string, error) {
	route := "access?format=json&tls=" + f.protocol
	if f.protocol == guest {
		if write {
			return "", os.ErrPermission
		}
		route = "anonymous?format=json"
	}
	req, err := http.NewRequest("GET", f.base+"/ocs/v2.php/apps/ftpbridge/api/v1/"+route, nil)
	if err != nil {
		return "", errCloud
	}
	req.Header.Set("OCS-APIRequest", "true")
	req.Header.Set("Cache-Control", "no-store")
	res, err := f.send(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var result struct {
		OCS struct {
			Meta struct{ Status string }
			Data struct{ UID, Mode string }
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&result) != nil || result.OCS.Meta.Status != "ok" {
		return "", errCloud
	}
	data := result.OCS.Data
	if f.protocol == guest {
		if data.Mode != "read" || data.UID != "" {
			return "", os.ErrPermission
		}
		return "", nil
	}
	if !validPart(data.UID) || (f.uid != "" && data.UID != f.uid) || (data.Mode != "write" && (write || data.Mode != "read")) {
		return "", os.ErrPermission
	}
	return data.UID, nil
}

func validPart(part string) bool {
	return part != "" && part != "." && part != ".." && utf8.ValidString(part) && !strings.ContainsAny(part, "/\\\r\n\x00")
}

// Keep anonymous requests confined to the public DAV endpoint and its fixed share.
func (f *cloudFS) endpoint(name string) (string, error) {
	root, id := "/remote.php/dav/files/", f.uid
	if f.protocol == guest {
		root, id = "/public.php/dav/files/", f.shareToken
	}
	if !validPart(id) || !strings.HasPrefix(name, "/") {
		return "", os.ErrPermission
	}
	target := f.base + root + url.PathEscape(id)
	if name == "/" {
		return target + "/", nil
	}
	for _, part := range strings.Split(name[1:], "/") {
		if !validPart(part) {
			return "", os.ErrPermission
		}
		target += "/" + url.PathEscape(part)
	}
	return target, nil
}

func (f *cloudFS) request(method, name string, body io.Reader) (*http.Request, error) {
	write := method != "GET" && method != "PROPFIND"
	if name == "/" && write {
		return nil, os.ErrPermission
	}
	target, err := f.endpoint(name)
	if err != nil {
		return nil, err
	}
	if _, err = f.access(write); err != nil {
		return nil, err
	}
	return http.NewRequest(method, target, body)
}

type entry struct {
	name, etag    string
	size          int64
	dir, readOnly bool
	modified      time.Time
}

func (e entry) Name() string       { return e.name }
func (e entry) Size() int64        { return e.size }
func (e entry) IsDir() bool        { return e.dir }
func (e entry) ModTime() time.Time { return e.modified }
func (e entry) Sys() any           { return nil }
func (e entry) Mode() os.FileMode {
	if e.readOnly {
		if e.dir {
			return os.ModeDir | 0555
		}
		return 0444
	}
	if e.dir {
		return os.ModeDir | 0700
	}
	return 0600
}

const propfind = `<propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/><getlastmodified/><getetag/></prop></propfind>`

type multiStatus struct {
	Responses []struct {
		Href  string `xml:"href"`
		Props []struct {
			Status     string    `xml:"status"`
			Collection *struct{} `xml:"prop>resourcetype>collection"`
			Size       int64     `xml:"prop>getcontentlength"`
			Modified   string    `xml:"prop>getlastmodified"`
			ETag       string    `xml:"prop>getetag"`
		} `xml:"propstat"`
	} `xml:"response"`
}

func (f *cloudFS) lookup(name, depth string) (*entry, []os.FileInfo, error) {
	req, err := f.request("PROPFIND", name, strings.NewReader(propfind))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Depth", depth)
	res, err := f.send(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	var list multiStatus
	if res.StatusCode != 207 || xml.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&list) != nil {
		return nil, nil, errCloud
	}
	var root *entry
	var children []os.FileInfo
	base := strings.TrimSuffix(req.URL.Path, "/")
	for _, item := range list.Responses {
		href, err := url.Parse(item.Href)
		if err != nil {
			return nil, nil, errCloud
		}
		p := strings.TrimSuffix(href.Path, "/")
		if p != base && (path.Dir(p) != base || !validPart(path.Base(p))) {
			return nil, nil, errCloud
		}
		found := false
		for _, prop := range item.Props {
			if !strings.Contains(prop.Status, " 200 ") {
				continue
			}
			t, _ := http.ParseTime(prop.Modified)
			info := &entry{readOnly: f.protocol == guest, name: path.Base(p), etag: prop.ETag, size: prop.Size, dir: prop.Collection != nil, modified: t}
			if p == base {
				info.name = path.Base(name)
				root = info
			} else {
				children = append(children, info)
			}
			found = true
			break
		}
		if !found {
			return nil, nil, errCloud
		}
	}
	if root == nil {
		return nil, nil, errCloud
	}
	return root, children, nil
}

func (f *cloudFS) Stat(name string) (os.FileInfo, error) {
	info, _, err := f.lookup(name, "0")
	if err != nil {
		return nil, err
	}
	return info, nil
}
func (f *cloudFS) ReadDir(name string) ([]os.FileInfo, error) {
	_, children, err := f.lookup(name, "1")
	return children, err
}

func (f *cloudFS) mutate(req *http.Request) error {
	res, err := f.send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200, 201, 204:
		return nil
	}
	return errCloud
}

func (f *cloudFS) Mkdir(name string, _ os.FileMode) error {
	req, err := f.request("MKCOL", name, nil)
	if err != nil {
		return err
	}
	return f.mutate(req)
}
func (f *cloudFS) Rename(oldName, newName string) error {
	if newName == "/" {
		return os.ErrPermission
	}
	dest, err := f.endpoint(newName)
	if err != nil {
		return err
	}
	req, err := f.request("MOVE", oldName, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Destination", dest)
	req.Header.Set("Overwrite", "F")
	return f.mutate(req)
}

func (f *cloudFS) remove(name string, dir bool) error {
	depth := "0"
	if dir {
		depth = "1"
	}
	info, children, err := f.lookup(name, depth)
	if err != nil {
		return err
	}
	// DAV DELETE is recursive. FTP RMD is restricted to empty directories.
	if info.dir != dir || len(children) > 0 || info.etag == "" {
		return os.ErrPermission
	}
	req, err := f.request("DELETE", name, nil)
	if err != nil {
		return err
	}
	if dir {
		req.Header.Set("If-Match", "*")
		req.Header.Set("X-FTPBridge-RMD", info.etag)
	} else {
		req.Header.Set("If-Match", info.etag)
	}
	return f.mutate(req)
}
func (f *cloudFS) Remove(name string) error    { return f.remove(name, false) }
func (f *cloudFS) RemoveDir(name string) error { return f.remove(name, true) }

// ftpserverlib uses GetHandle and ReadDir. No fallback to the host filesystem.
func (f *cloudFS) Name() string                                          { return "Nextcloud" }
func (f *cloudFS) Create(string) (afero.File, error)                     { return nil, errUnsupported }
func (f *cloudFS) Open(string) (afero.File, error)                       { return nil, errUnsupported }
func (f *cloudFS) OpenFile(string, int, os.FileMode) (afero.File, error) { return nil, errUnsupported }
func (f *cloudFS) MkdirAll(string, os.FileMode) error                    { return errUnsupported }
func (f *cloudFS) RemoveAll(string) error                                { return errUnsupported }
func (f *cloudFS) Chmod(string, os.FileMode) error                       { return errUnsupported }
func (f *cloudFS) Chown(string, int, int) error                          { return errUnsupported }
func (f *cloudFS) Chtimes(string, time.Time, time.Time) error            { return errUnsupported }
