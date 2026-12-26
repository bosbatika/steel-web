package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/dgraph-io/badger"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
)

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("размер данных превышает %d байт", limit)
	}
	return data, nil
}

func randomID() string {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(data)
}

func shortPeer(id string) string {
	if len(id) <= 14 {
		return id
	}
	return id[:7] + "…" + id[len(id)-5:]
}

func (a *App) putJSON(key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return a.db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte(key), data)
	})
}

func (a *App) getJSON(key string, target any) error {
	return a.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte(key))
		if err != nil {
			return err
		}
		data, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, target)
	})
}

func (a *App) keyExists(key string) bool {
	err := a.db.View(func(txn *badger.Txn) error {
		_, err := txn.Get([]byte(key))
		return err
	})
	return err == nil
}

func (a *App) initializeSettings(bootstrap string) error {
	var profile Profile
	if err := a.getJSON("profile", &profile); err == badger.ErrKeyNotFound {
		profile = Profile{PeerID: a.host.ID().String(), Name: "Новый пользователь"}
		if err := a.putJSON("profile", profile); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	profile.PeerID = a.host.ID().String()
	if profile.Name == "" {
		profile.Name = "Новый пользователь"
	}
	if err := a.putJSON("profile", profile); err != nil {
		return err
	}

	var settings Settings
	if err := a.getJSON("settings", &settings); err == badger.ErrKeyNotFound {
		settings = Settings{Bootstrap: bootstrap}
	} else if err != nil {
		return err
	}
	if bootstrap != "" {
		settings.Bootstrap = bootstrap
	}
	settings.P2PListen = a.p2pListen
	settings.HTTPListen = a.httpListen
	return a.putJSON("settings", settings)
}

func (a *App) profile() Profile {
	var profile Profile
	_ = a.getJSON("profile", &profile)
	profile.PeerID = a.host.ID().String()
	return profile
}

func (a *App) settings() Settings {
	var settings Settings
	_ = a.getJSON("settings", &settings)
	settings.P2PListen = a.p2pListen
	settings.HTTPListen = a.httpListen
	return settings
}

func (a *App) saveContact(contact Contact) error {
	return a.putJSON("contact:"+contact.PeerID, contact)
}

func (a *App) contact(peerID string) (Contact, error) {
	var contact Contact
	err := a.getJSON("contact:"+peerID, &contact)
	return contact, err
}

func (a *App) contacts() ([]Contact, error) {
	contacts := make([]Contact, 0)
	err := a.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		prefix := []byte("contact:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			data, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			var contact Contact
			if err := json.Unmarshal(data, &contact); err != nil {
				return err
			}
			contact.Online = a.host.Network().Connectedness(peer.ID(contact.PeerID)) == network.Connected
			contact.Blocked = a.isBlocked(contact.PeerID)
			contact.KeyReady = a.keyExists("encryption:" + contact.PeerID)
			contacts = append(contacts, contact)
		}
		return nil
	})
	sort.Slice(contacts, func(i, j int) bool {
		return strings.ToLower(contacts[i].Name) < strings.ToLower(contacts[j].Name)
	})
	return contacts, err
}

func (a *App) ensureRemoteContact(remote peer.ID, multiaddr string) error {
	peerID := remote.String()
	contact, err := a.contact(peerID)
	if err == badger.ErrKeyNotFound {
		contact = Contact{PeerID: peerID, Name: shortPeer(peerID), Multiaddr: multiaddr, CreatedAt: time.Now().UTC()}
	} else if err != nil {
		return err
	}
	if contact.Multiaddr == "" {
		contact.Multiaddr = multiaddr
	}
	return a.saveContact(contact)
}

func (a *App) isBlocked(peerID string) bool {
	return a.keyExists("blocked:" + peerID)
}

func (a *App) setBlocked(peerID string, blocked bool) error {
	return a.db.Update(func(txn *badger.Txn) error {
		key := []byte("blocked:" + peerID)
		if blocked {
			return txn.Set(key, []byte{1})
		}
		err := txn.Delete(key)
		if err == badger.ErrKeyNotFound {
			return nil
		}
		return err
	})
}

func (a *App) saveMessage(message Message) error {
	key := "conversation:" + message.PeerID
	var messages []Message
	if err := a.getJSON(key, &messages); err != nil && err != badger.ErrKeyNotFound {
		return err
	}
	for _, existing := range messages {
		if existing.ID == message.ID && message.ID != "" {
			return nil
		}
	}
	messages = append(messages, message)
	return a.putJSON(key, messages)
}

func (a *App) conversation(peerID string) ([]Message, error) {
	messages := make([]Message, 0)
	err := a.getJSON("conversation:"+peerID, &messages)
	if err == badger.ErrKeyNotFound {
		return messages, nil
	}
	return messages, err
}

func (a *App) allConversations() (map[string][]Message, error) {
	result := make(map[string][]Message)
	err := a.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		prefix := []byte("conversation:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			data, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			var messages []Message
			if err := json.Unmarshal(data, &messages); err != nil {
				return err
			}
			peerID := strings.TrimPrefix(string(it.Item().Key()), "conversation:")
			result[peerID] = messages
		}
		return nil
	})
	return result, err
}

func (a *App) deleteConversation(peerID string) error {
	return a.db.Update(func(txn *badger.Txn) error {
		err := txn.Delete([]byte("conversation:" + peerID))
		if err == badger.ErrKeyNotFound {
			return nil
		}
		return err
	})
}

func (a *App) savePost(post Post) error {
	if post.Likes == nil {
		post.Likes = []string{}
	}
	if post.Comments == nil {
		post.Comments = []Comment{}
	}
	return a.putJSON("post:"+post.ID, post)
}

func (a *App) post(id string) (Post, error) {
	var post Post
	err := a.getJSON("post:"+id, &post)
	return post, err
}

func (a *App) posts() ([]Post, error) {
	posts := make([]Post, 0)
	err := a.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		prefix := []byte("post:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			data, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			var post Post
			if err := json.Unmarshal(data, &post); err != nil {
				return err
			}
			posts = append(posts, post)
		}
		return nil
	})
	sort.Slice(posts, func(i, j int) bool { return posts[i].CreatedAt.After(posts[j].CreatedAt) })
	return posts, err
}

func (a *App) saveFileMeta(meta FileMeta) error {
	return a.putJSON("file:"+meta.CID, meta)
}

func (a *App) fileMeta(id string) (FileMeta, error) {
	var meta FileMeta
	err := a.getJSON("file:"+id, &meta)
	return meta, err
}

func (a *App) files() ([]FileMeta, error) {
	files := make([]FileMeta, 0)
	err := a.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		prefix := []byte("file:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			data, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			var meta FileMeta
			if err := json.Unmarshal(data, &meta); err != nil {
				return err
			}
			files = append(files, meta)
		}
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].CreatedAt.After(files[j].CreatedAt) })
	return files, err
}

func (a *App) putFileData(id string, data []byte) error {
	return a.db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte("filedata:"+id), data)
	})
}

func (a *App) fileData(id string) ([]byte, error) {
	var result []byte
	err := a.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte("filedata:" + id))
		if err != nil {
			return err
		}
		result, err = item.ValueCopy(nil)
		return err
	})
	return result, err
}

func loadOrCreateEncryptionKey(db *badger.DB) (*ecdh.PrivateKey, error) {
	var raw []byte
	err := db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte("encryption:local-private"))
		if err != nil {
			return err
		}
		raw, err = item.ValueCopy(nil)
		return err
	})
	if err == nil {
		return ecdh.X25519().NewPrivateKey(raw)
	}
	if err != badger.ErrKeyNotFound {
		return nil, err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte("encryption:local-private"), key.Bytes())
	}); err != nil {
		return nil, err
	}
	return key, nil
}
