package main

import (
	"crypto/ecdh"
	"time"

	"github.com/dgraph-io/badger"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
)

type App struct {
	host          host.Host
	db            *badger.DB
	dht           *dht.IpfsDHT
	identity      crypto.PrivKey
	encryptionKey *ecdh.PrivateKey
	dataDir       string
	p2pListen     string
	httpListen    string
}

type Profile struct {
	PeerID string `json:"peerId"`
	Name   string `json:"name"`
	Bio    string `json:"bio"`
}

type Settings struct {
	Bootstrap  string `json:"bootstrap"`
	AutoShare  bool   `json:"autoShare"`
	P2PListen  string `json:"p2pListen"`
	HTTPListen string `json:"httpListen"`
}

type Contact struct {
	PeerID    string    `json:"peerId"`
	Name      string    `json:"name"`
	Multiaddr string    `json:"multiaddr"`
	CreatedAt time.Time `json:"createdAt"`
	Blocked   bool      `json:"blocked"`
	Online    bool      `json:"online"`
	KeyReady  bool      `json:"keyReady"`
}

type FileMeta struct {
	CID       string    `json:"cid"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	MIME      string    `json:"mime"`
	Public    bool      `json:"public"`
	Shared    bool      `json:"shared"`
	OwnerID   string    `json:"ownerId"`
	CreatedAt time.Time `json:"createdAt"`
}

type Message struct {
	ID        string    `json:"id"`
	PeerID    string    `json:"peerId"`
	FromID    string    `json:"fromId"`
	Text      string    `json:"text"`
	Kind      string    `json:"kind"`
	File      *FileMeta `json:"file,omitempty"`
	Outgoing  bool      `json:"outgoing"`
	CreatedAt time.Time `json:"createdAt"`
}

type Comment struct {
	ID        string    `json:"id"`
	FromID    string    `json:"fromId"`
	FromName  string    `json:"fromName"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

type Post struct {
	ID         string    `json:"id"`
	AuthorID   string    `json:"authorId"`
	AuthorName string    `json:"authorName"`
	AuthorAddr string    `json:"authorAddr"`
	Text       string    `json:"text"`
	File       *FileMeta `json:"file,omitempty"`
	Likes      []string  `json:"likes"`
	Comments   []Comment `json:"comments"`
	CreatedAt  time.Time `json:"createdAt"`
}

type Reaction struct {
	PostID   string `json:"postId"`
	Action   string `json:"action"`
	FromID   string `json:"fromId"`
	FromName string `json:"fromName"`
	Text     string `json:"text"`
}

type Event struct {
	Type     string    `json:"type"`
	Message  *Message  `json:"message,omitempty"`
	Post     *Post     `json:"post,omitempty"`
	Reaction *Reaction `json:"reaction,omitempty"`
}

type wireMessage struct {
	Version int    `json:"version"`
	Nonce   string `json:"nonce"`
	Data    string `json:"data"`
}

type keyExchange struct {
	PeerID        string `json:"peerId"`
	EncryptionKey string `json:"encryptionKey"`
	IdentityKey   string `json:"identityKey"`
	Signature     string `json:"signature"`
}

type State struct {
	Profile       Profile              `json:"profile"`
	Address       string               `json:"address"`
	Settings      Settings             `json:"settings"`
	Contacts      []Contact            `json:"contacts"`
	Posts         []Post               `json:"posts"`
	Files         []FileMeta           `json:"files"`
	Conversations map[string][]Message `json:"conversations"`
	Connected     int                  `json:"connected"`
	Encrypted     bool                 `json:"encrypted"`
}
