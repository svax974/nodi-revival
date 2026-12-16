package main

import (
	"log"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

// startAvatarLink opens the avatar link when the configuration asks for it. It
// returns the channel of accepted updates, nil (never ready in a select) when
// the link is off or refused, and a function that stops the server. A refused
// configuration is logged and never stops the agent.
func startAvatarLink(config Config, pack *avatar.Pack, live func() bool) (<-chan avatarlink.Update, func()) {
	if config.AvatarLink == nil {
		return nil, func() {}
	}
	updates := make(chan avatarlink.Update, 16)
	info := avatarlink.Info{Avatar: pack.ID()}
	for _, expression := range pack.Expressions() {
		info.Expressions = append(info.Expressions, expression.ID)
	}
	server, err := avatarlink.Open(*config.AvatarLink, info, live, updates, log.Printf)
	if err != nil {
		log.Printf("avatar link disabled: %v", err)
		return nil, func() {}
	}
	log.Printf("avatar link listening on %s", server.Addr())
	return updates, func() { server.Close() }
}
