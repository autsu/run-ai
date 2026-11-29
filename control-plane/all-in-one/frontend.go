/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

func frontendHandler(assets fs.FS) (http.Handler, error) {
	if assets == nil {
		return nil, nil
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	files := http.FileServerFS(assets)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		for _, prefix := range []string{"/api", "/internal", "/management", "/v1", "/auth", "/oauth2"} {
			if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, prefix+"/") {
				http.NotFound(w, r)
				return
			}
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && name != "index.html" && fs.ValidPath(name) {
			if entry, err := fs.Stat(assets, name); err == nil && !entry.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		if name == "" || name == "index.html" || (path.Ext(name) == "" && acceptsHTML(r)) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
			return
		}
		http.NotFound(w, r)
	}), nil
}

func acceptsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}
