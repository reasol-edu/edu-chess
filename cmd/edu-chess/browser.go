package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// desktop: hay una pantalla en la que abrir el navegador.
func desktop() bool {
	switch runtime.GOOS {
	case "windows", "darwin":
		return os.Getenv("SSH_CONNECTION") == ""
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func open(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}

// ours: en esa dirección contesta otro edu-chess.
func ours(url string) bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(url + "/api/v1/me")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var d struct{ API int }
	return r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&d) == nil && d.API > 0
}
