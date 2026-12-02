package games

import (
	"os"
	"path/filepath"
)

// Server art (decision #58): pictures the owner drops into
// data/games/art/, shown on the server cards. Nothing is configured and
// nothing is downloaded: a file with the right name is picked up on the
// next look. A server's own picture wins over its game's:
//
//	art/<server id>.jpg       this server's cover (e.g. a screenshot of its world)
//	art/<game>.jpg            every server of that game ("minecraft", "valheim", "terraria", "zomboid", "7dtd", "enshrouded")
//	art/<server id>-icon.png  a square icon, same order
//	art/<game>-icon.png
//	art/<game>-banner.jpg     the New server catalog's wide picture (else the cover, cropped)
//	art/<game>-app.png        the ZimaOS app icon for new servers of that game (DOMAIN set)
//
// Any of .webp, .jpg, .jpeg, .png. Lookups are a few os.Stat calls on a
// handful of servers; the snapshot (see snapshot.go) caches the result
// for the list, so it's not worth an index.

// ArtKind is which picture: the tall cover or the square icon.
type ArtKind string

const (
	ArtCover ArtKind = "cover"
	ArtIcon  ArtKind = "icon"
	// ArtApp is the icon of the ZimaOS app a new server becomes
	// (art/<game>-app.png). It's per game only: ZimaOS loads it from
	// https://games.<DOMAIN>, so it's used only when DOMAIN is set.
	ArtApp ArtKind = "app"
	// ArtBanner is the wide (3:2) picture on the New server catalog
	// (art/<game>-banner.*); without one the catalog crops the cover.
	ArtBanner ArtKind = "banner"
)

var allArtKinds = []ArtKind{ArtCover, ArtIcon}

// gameArtKinds are the pictures a game (not a server) can have.
var gameArtKinds = []ArtKind{ArtCover, ArtBanner, ArtIcon, ArtApp}

// artTypes maps the extensions we look for to what we answer with, in
// the order they're tried.
var artTypes = []struct{ ext, mime string }{
	{".webp", "image/webp"},
	{".jpg", "image/jpeg"},
	{".jpeg", "image/jpeg"},
	{".png", "image/png"},
}

// ArtPath finds srv's picture of kind and its content type, or "" if
// there's none. Errors other than "not there" (permissions, a folder
// named like a picture) count as none too: art is decoration.
func (s *Store) ArtPath(srv Server, kind ArtKind) (path, mime string) {
	return s.artFor([]string{srv.ID, string(srv.Game)}, kind)
}

// GameArtPath finds game's own picture of kind (no server's).
func (s *Store) GameArtPath(game Game, kind ArtKind) (path, mime string) {
	return s.artFor([]string{string(game)}, kind)
}

// artFor tries each base name in order. Bases are validated server IDs
// and game names (no slashes or dots), so they're safe as file names.
func (s *Store) artFor(bases []string, kind ArtKind) (path, mime string) {
	suffix := ""
	if kind != ArtCover {
		suffix = "-" + string(kind)
	}
	dir := filepath.Join(s.dir, "art")
	for _, base := range bases {
		for _, t := range artTypes {
			p := filepath.Join(dir, base+suffix+t.ext)
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				return p, t.mime
			}
		}
	}
	return "", ""
}

// gameArtOf lists which pictures game has, for the catalog.
func (s *Store) gameArtOf(game Game) []ArtKind {
	var out []ArtKind
	for _, k := range gameArtKinds {
		if p, _ := s.GameArtPath(game, k); p != "" {
			out = append(out, k)
		}
	}
	return out
}

// artOf lists which pictures srv has, for serverView.
func (s *Store) artOf(srv Server) []ArtKind {
	var out []ArtKind
	for _, k := range allArtKinds {
		if p, _ := s.ArtPath(srv, k); p != "" {
			out = append(out, k)
		}
	}
	return out
}
