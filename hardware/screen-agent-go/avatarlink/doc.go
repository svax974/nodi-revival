// Package avatarlink is the signed LAN endpoint through which a companion app
// drives the avatar shown on the NOD-I face page. The wire protocol, the
// signature and the live semantics are owned by docs/AVATAR_LINK.md.
//
// The package never touches the display: valid messages are handed to the
// agent's single event loop through a channel, and the only value read back
// from the loop is the "live" flag, supplied as a function.
package avatarlink
