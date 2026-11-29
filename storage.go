package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func (a *App) save() error {
	b, e := json.Marshal(a.state)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(a.path), ".state-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(b); e == nil {
		e = tmp.Sync()
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), a.path)
}
