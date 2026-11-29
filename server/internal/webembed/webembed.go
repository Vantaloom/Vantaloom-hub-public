package webembed

import (
	"embed"
	"io/fs"
)

//go:embed dist
var rawFS embed.FS

// FS 返回内嵌的静态前端文件系统（若构建时已将 web/out 注入 dist/，则包含 index.html）。
func FS() fs.FS {
	sub, err := fs.Sub(rawFS, "dist")
	if err != nil {
		return nil
	}
	if f, err := sub.Open("index.html"); err == nil {
		_ = f.Close()
		return sub
	}
	return nil
}
