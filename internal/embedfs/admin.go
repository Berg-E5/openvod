package embedfs

import (
	"embed"
	"io/fs"
)

//go:embed all:admin_dist
var adminDistFS embed.FS

func AdminFS() (fs.FS, error) {
	return fs.Sub(adminDistFS, "admin_dist")
}
