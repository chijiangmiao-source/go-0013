package api

import (
	"io/fs"
	"net/http"
)

type Options struct {
	StaticFS fs.FS
}

func NewServer(app *App, opts Options) http.Handler {
	mux := http.NewServeMux()
	registerAPI(mux, app)
	if opts.StaticFS != nil {
		mux.Handle("/", http.FileServer(http.FS(opts.StaticFS)))
	}
	return mux
}
