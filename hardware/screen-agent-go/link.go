package main

import (
	"log"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

// startAvatarLink opens the avatar link when the configuration asks for it. It
// returns the channel of accepted updates, nil (never ready in a select) when
// the link is off or refused, a function that stops the server, and one that
// tells it which pack is now shown. A refused configuration is logged and never
// stops the agent.
func startAvatarLink(config Config, pack *avatar.Pack, live func() bool) (<-chan avatarlink.Update, func(), func(*avatar.Pack)) {
	if config.AvatarLink == nil {
		return nil, func() {}, func(*avatar.Pack) {}
	}
	updates := make(chan avatarlink.Update, 16)
	server, err := avatarlink.Open(*config.AvatarLink, linkInfo(pack), live, updates, log.Printf)
	if err != nil {
		log.Printf("avatar link disabled: %v", err)
		return nil, func() {}, func(*avatar.Pack) {}
	}
	log.Printf("avatar link listening on %s", server.Addr())
	return updates, func() { server.Close() }, func(p *avatar.Pack) { server.SetInfo(linkInfo(p)) }
}

// linkInfo describes pack as GET /avatar/info reports it.
func linkInfo(pack *avatar.Pack) avatarlink.Info {
	info := avatarlink.Info{Avatar: pack.ID()}
	for _, expression := range pack.Expressions() {
		info.Expressions = append(info.Expressions, expression.ID)
	}
	return info
}
