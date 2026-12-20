// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	ftp "github.com/fclairamb/ftpserverlib"
)

type download struct {
	io.ReadCloser
	offset int64
}

func (d *download) Write([]byte) (int, error) { return 0, errUnsupported }
func (d *download) Seek(offset int64, whence int) (int64, error) {
	// The library repeats the REST position in Seek after GetHandle.
	if whence != io.SeekStart || offset != d.offset {
		return 0, errUnsupported
	}
	return offset, nil
}

type upload struct {
	fs         *cloudFS
	file       *os.File
	name, etag string
	size       int64
	failed     bool
}

func (u *upload) Read([]byte) (int, error)       { return 0, errUnsupported }
func (u *upload) Seek(int64, int) (int64, error) { return 0, errUnsupported }
func (u *upload) TransferError(error)            { u.failed = true }

func (u *upload) Write(b []byte) (int, error) {
	if int64(len(b)) > u.fs.maxUpload-u.size {
		u.failed = true
		return 0, errQuota
	}
	n, err := u.file.Write(b)
	u.size += int64(n)
	if err != nil {
		u.failed = true
		return n, errQuota
	}
	return n, nil
}

func (u *upload) Close() error {
	defer u.file.Close()
	if u.failed {
		return nil
	}
	// Recheck policy after receiving the bytes, then commit one conditional PUT.
	var body io.Reader = http.NoBody
	if u.size > 0 {
		body = io.NewSectionReader(u.file, 0, u.size)
	}
	req, err := u.fs.request("PUT", u.name, body)
	if err != nil {
		return err
	}
	req.ContentLength = u.size
	req.Header.Set("Content-Type", "application/octet-stream")
	if u.etag == "" {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", u.etag)
	}
	return u.fs.mutate(req)
}

func (f *cloudFS) GetHandle(name string, flags int, offset int64) (ftp.FileTransfer, error) {
	if name == "/" || offset < 0 {
		return nil, os.ErrPermission
	}
	if flags == os.O_RDONLY {
		req, err := f.request("GET", name, nil)
		if err != nil {
			return nil, err
		}
		if offset != 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		res, err := f.send(req)
		if err != nil {
			return nil, err
		}
		if offset == 0 && res.StatusCode != 200 || offset != 0 && (res.StatusCode != 206 ||
			!strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset))) {
			res.Body.Close()
			return nil, errCloud
		}
		return &download{res.Body, offset}, nil
	}
	if offset != 0 || flags&os.O_APPEND != 0 || flags&os.O_TRUNC == 0 {
		return nil, errUnsupported
	}
	if _, err := f.access(true); err != nil {
		return nil, err
	}
	var etag string
	info, _, err := f.lookup(name, "0")
	if err == nil {
		if info.dir || info.etag == "" {
			return nil, os.ErrPermission
		}
		etag = info.etag
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	file, err := os.CreateTemp(f.spool, "ftpbridge-")
	if err != nil {
		return nil, errQuota
	}
	// On Linux an unlinked file remains accessible only through this descriptor.
	// It is released even on an abrupt gateway restart.
	if err = os.Remove(file.Name()); err != nil {
		file.Close()
		return nil, errQuota
	}
	return &upload{fs: f, file: file, name: name, etag: etag}, nil
}
