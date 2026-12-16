package discord

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func declared(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(fmt.Errorf("discord command declaration: %w", err))
	}
	return cmd
}
