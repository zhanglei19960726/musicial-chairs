package main

import (
	"flag"
	"fmt"
	"net/http"
	"path/filepath"

	"musical-chairs/app/gateway-api/internal/config"
	"musical-chairs/app/gateway-api/internal/handler"
	"musical-chairs/app/gateway-api/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "app/gateway-api/etc/gateway.yaml", "config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	server := rest.MustNewServer(c.RestConf, rest.WithCors("*"))
	defer server.Stop()

	ctx := svc.NewServiceContext(c)
	handler.RegisterHandlers(server, ctx)

	webDir := c.WebDir
	if webDir == "" {
		webDir = "web"
	}
	abs, _ := filepath.Abs(webDir)
	fileServer := http.FileServer(http.Dir(abs))
	server.AddRoutes([]rest.Route{
		{
			Method: http.MethodGet,
			Path:   "/",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					http.ServeFile(w, r, filepath.Join(abs, "index.html"))
					return
				}
				fileServer.ServeHTTP(w, r)
			},
		},
		{
			Method: http.MethodGet,
			Path:   "/css/:file",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, filepath.Join(abs, "css", filepath.Base(r.URL.Path)))
			},
		},
		{
			Method: http.MethodGet,
			Path:   "/js/:file",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, filepath.Join(abs, "js", filepath.Base(r.URL.Path)))
			},
		},
	})

	fmt.Printf("Starting gateway at %s:%d gw=%s...\n", c.Host, c.Port, ctx.GWId)
	server.Start()
}
