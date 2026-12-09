package main

import (
	"context"
	"log"
	"os"

	"github.com/egoist/mygo"
	"mygo-music/internal/app"
	"mygo-music/internal/desktopmcp"
)

func main() {
	config, configErr := desktopmcp.New(mygo.App.Name())
	if len(os.Args) == 2 && os.Args[1] == "--mcp" {
		if configErr != nil {
			log.Fatal(configErr)
		}
		if !desktopmcp.Available {
			log.Fatal("this build does not include desktop MCP")
		}
		if err := config.Serve(context.Background(), mygo.App.Version()); err != nil {
			log.Fatal(err)
		}
		return
	}
	if configErr != nil {
		log.Printf("MCP settings: %v", configErr)
	}
	if restarted, err := config.Start(); err != nil {
		if restarted {
			log.Fatal(err)
		}
		log.Printf("MCP startup: %v", err)
	} else if restarted {
		return
	}
	if err := app.Run(config, config.Consume()); err != nil {
		log.Fatal(err)
	}
}
