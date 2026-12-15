package discord

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed ui
var uiFiles embed.FS

func uiFolder() fs.FS {
	folder, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(fmt.Sprintf("discord gateway: embedded ui folder: %v", err))
	}
	return folder
}
