package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	log "github.com/sirupsen/logrus"

	"idasen-desk/cmd/cli/commands"
)

func main() {
	log.SetFormatter(&log.TextFormatter{DisableTimestamp: true})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := commands.NewApp().Run(ctx, os.Args)
	stop()
	if err != nil {
		log.Error(err)
		os.Exit(1)
	}
}
