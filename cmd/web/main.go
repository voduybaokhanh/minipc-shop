// Command web is the public demo front: embedded UI, demo JWT minting and a sanitized
// live stream of saga events read straight from RabbitMQ.
package main

import (
	"context"
	"fmt"
	"net/http"

	"minipc-shop/internal/svcrun"
	"minipc-shop/internal/web"
)

func main() { svcrun.Exec("web", run) }

func run(ctx context.Context) error {
	env, err := svcrun.Require("AMQP_URL", "JWT_SECRET")
	if err != nil {
		return err
	}
	if len(env["JWT_SECRET"]) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}
	ui, err := web.UI()
	if err != nil {
		return err
	}
	hub := web.NewHub()
	go web.Observe(ctx, env["AMQP_URL"], hub)

	mux := http.NewServeMux()
	web.NewServer(web.Config{
		JWTSecret: []byte(env["JWT_SECRET"]),
		JWTIss:    svcrun.Getenv("JWT_ISS", "demo"),
		JaegerURL: svcrun.Getenv("JAEGER_UI_URL", ""),
		Static:    ui,
	}, hub).Register(mux)
	return svcrun.Serve(ctx, svcrun.Getenv("HTTP_ADDR", ":8080"), mux)
}
