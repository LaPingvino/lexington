// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// PicturesBeside saves a document's pictures as read from the file at
// path (ReadFile's save): in a folder named after it beside it
// (Name.assets/, as Typora keeps them), linked by that folder's name —
// the Markdown, saved beside that folder, finds them. write writes a
// file (os.WriteFile's arguments).
func PicturesBeside(path string,
	write func(name string, data []byte) error) func(name string, data []byte) (string, error) {
	folder := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".assets"
	dir := filepath.Join(filepath.Dir(path), folder)
	return func(name string, data []byte) (string, error) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		name = UniqueName(dir, name, data)
		if err := write(filepath.Join(dir, name), data); err != nil {
			return "", err
		}
		return (&url.URL{Path: folder + "/" + name}).String(), nil
	}
}

// UniqueName is name in dir, numbered if a different file has it (the
// same file there already: its name).
func UniqueName(dir, name string, data []byte) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		old, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || bytes.Equal(old, data) {
			return name
		}
		name = fmt.Sprintf("%s-%d%s", base, i+1, ext)
	}
}
