package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/dgraph-io/badger"
	"github.com/ipfs/go-cid"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
	"github.com/multiformats/go-multihash"
)

const (
	chatProtocol        = "/steelweb/chat/1.0.0"
	publicFileProtocol  = "/steelweb/public-file/1.0.0"
	privateFileProtocol = "/steelweb/private-file/1.0.0"
)

func (a *App) registerProtocols() {
	a.host.SetStreamHandler(handshakeProtocol, a.handleHandshake)
	a.host.SetStreamHandler(chatProtocol, a.handleChat)
	a.host.SetStreamHandler(publicFileProtocol, a.handlePublicFile)
	a.host.SetStreamHandler(privateFileProtocol, a.handlePrivateFile)
}

func (a *App) connectConfiguredPeers(ctx context.Context) {
	for _, raw := range strings.Split(a.settings().Bootstrap, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		ma, err := multiaddr.NewMultiaddr(raw)
		if err != nil {
			log.Println("bootstrap-адрес: ", err)
			continue
		}
		info, err := peer.AddrInfoFromP2pAddr(ma)
		if err != nil {
			log.Println("bootstrap Peer ID: ", err)
			continue
		}
		a.host.Peerstore().AddAddrs(info.ID, info.Addrs, 2*time.Hour)
		if err := a.host.Connect(ctx, *info); err != nil {
			log.Println("подключение bootstrap: ", err)
		}
	}
}

func (a *App) connectToPeer(ctx context.Context, raw, name string) (Contact, error) {
	ma, err := multiaddr.NewMultiaddr(strings.TrimSpace(raw))
	if err != nil {
		return Contact{}, err
	}
	info, err := peer.AddrInfoFromP2pAddr(ma)
	if err != nil {
		return Contact{}, err
	}
	if info.ID == a.host.ID() {
		return Contact{}, fmt.Errorf("нельзя добавить собственный узел")
	}
	a.host.Peerstore().AddAddrs(info.ID, info.Addrs, 2*time.Hour)
	contact, err := a.contact(info.ID.String())
	if err == badger.ErrKeyNotFound {
		if strings.TrimSpace(name) == "" {
			name = shortPeer(info.ID.String())
		}
		contact = Contact{PeerID: info.ID.String(), Name: name, Multiaddr: ma.String(), CreatedAt: time.Now().UTC()}
	} else if err != nil {
		return Contact{}, err
	}
	contact.Multiaddr = ma.String()
	if name != "" {
		contact.Name = name
	}
	if err := a.saveContact(contact); err != nil {
		return Contact{}, err
	}
	// Записная книжка работает и офлайн: адрес сохраняется до попытки соединения.
	if err := a.host.Connect(ctx, *info); err != nil {
		contact.Online = false
		return contact, nil
	}
	if err := a.ensureEncryptionKey(ctx, contact); err != nil {
		return contact, fmt.Errorf("узел найден, но обмен ключами не завершён: %w", err)
	}
	contact.KeyReady = true
	contact.Online = true
	return contact, nil
}

func (a *App) sendEvent(ctx context.Context, peerID string, event Event) error {
	contact, err := a.contact(peerID)
	if err != nil {
		return fmt.Errorf("контакт не найден: %w", err)
	}
	remote, err := peer.Decode(peerID)
	if err != nil {
		return err
	}
	if err := a.ensureEncryptionKey(ctx, contact); err != nil {
		return err
	}
	plain, err := json.Marshal(event)
	if err != nil {
		return err
	}
	packet, err := a.seal(remote, plain)
	if err != nil {
		return err
	}
	stream, err := a.host.NewStream(ctx, remote, chatProtocol)
	if err != nil {
		return err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(45 * time.Second))
	if _, err := stream.Write(packet); err != nil {
		return err
	}
	if err := stream.CloseWrite(); err != nil {
		return err
	}
	ack := make([]byte, 4)
	if _, err := io.ReadFull(stream, ack); err != nil {
		return err
	}
	if string(ack) != "true" {
		return fmt.Errorf("получатель отклонил событие")
	}
	return nil
}

func (a *App) broadcast(event Event) {
	contacts, err := a.contacts()
	if err != nil {
		return
	}
	for _, contact := range contacts {
		if contact.Blocked {
			continue
		}
		go func(peerID string) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if err := a.sendEvent(ctx, peerID, event); err != nil {
				log.Printf("доставка %s: %v", shortPeer(peerID), err)
			}
		}(contact.PeerID)
	}
}

func (a *App) handleChat(s network.Stream) {
	defer s.Close()
	remote := s.Conn().RemotePeer()
	if a.isBlocked(remote.String()) {
		return
	}
	_ = s.SetReadDeadline(time.Now().Add(45 * time.Second))
	packet, err := readLimited(s, maxMessageSize+maxFileSize+64*1024)
	if err != nil {
		return
	}
	plain, err := a.open(remote, packet)
	if err != nil {
		log.Println("дешифрование события: ", err)
		return
	}
	var event Event
	if err := json.Unmarshal(plain, &event); err != nil {
		return
	}
	multiaddress := ""
	if s.Conn().RemoteMultiaddr() != nil {
		multiaddress = s.Conn().RemoteMultiaddr().String() + "/p2p/" + remote.String()
	}
	_ = a.ensureRemoteContact(remote, multiaddress)

	switch event.Type {
	case "chat", "file_offer":
		if event.Message == nil {
			return
		}
		message := *event.Message
		message.PeerID = remote.String()
		message.FromID = remote.String()
		message.Outgoing = false
		if message.ID == "" {
			message.ID = randomID()
		}
		if message.CreatedAt.IsZero() {
			message.CreatedAt = time.Now().UTC()
		}
		if err := a.saveMessage(message); err != nil {
			return
		}
	case "post":
		if event.Post == nil || event.Post.ID == "" {
			return
		}
		post := *event.Post
		if post.AuthorID == "" {
			post.AuthorID = remote.String()
		}
		if err := a.savePost(post); err != nil {
			return
		}
		if a.settings().AutoShare && post.File != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				if _, err := a.fetchPublic(ctx, post.File.CID, post.AuthorAddr); err == nil {
					_ = a.provideCID(ctx, post.File.CID, true)
				}
			}()
		}
	case "reaction":
		if event.Reaction == nil {
			return
		}
		reaction := *event.Reaction
		reaction.FromID = remote.String()
		contact, err := a.contact(remote.String())
		if err == nil {
			reaction.FromName = contact.Name
		}
		if err := a.applyReaction(reaction); err != nil {
			return
		}
	default:
		return
	}
	_ = s.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, _ = s.Write([]byte("true"))
}

func (a *App) applyReaction(reaction Reaction) error {
	post, err := a.post(reaction.PostID)
	if err != nil {
		return err
	}
	switch reaction.Action {
	case "like":
		found := false
		for _, id := range post.Likes {
			if id == reaction.FromID {
				found = true
				break
			}
		}
		if !found {
			post.Likes = append(post.Likes, reaction.FromID)
		}
	case "unlike":
		likes := post.Likes[:0]
		for _, id := range post.Likes {
			if id != reaction.FromID {
				likes = append(likes, id)
			}
		}
		post.Likes = likes
	case "comment":
		if strings.TrimSpace(reaction.Text) == "" {
			return fmt.Errorf("пустой комментарий")
		}
		post.Comments = append(post.Comments, Comment{
			ID: randomID(), FromID: reaction.FromID, FromName: reaction.FromName,
			Text: strings.TrimSpace(reaction.Text), CreatedAt: time.Now().UTC(),
		})
	default:
		return fmt.Errorf("неизвестная реакция")
	}
	return a.savePost(post)
}

func publicCID(data []byte) (cid.Cid, error) {
	hash, err := multihash.Sum(data, multihash.SHA2_256, -1)
	if err != nil {
		return cid.Undef, err
	}
	return cid.NewCidV1(cid.Raw, hash), nil
}

func (a *App) handlePublicFile(s network.Stream) {
	defer s.Close()
	if a.isBlocked(s.Conn().RemotePeer().String()) {
		return
	}
	_ = s.SetDeadline(time.Now().Add(2 * time.Minute))
	request, err := readLimited(s, maxCIDSize)
	if err != nil {
		return
	}
	contentID, err := cid.Cast(request)
	if err != nil {
		return
	}
	data, err := a.fileData(contentID.String())
	if err != nil {
		return
	}
	meta, err := a.fileMeta(contentID.String())
	if err != nil || !meta.Public || !meta.Shared {
		return
	}
	_, _ = s.Write(data)
}

func (a *App) handlePrivateFile(s network.Stream) {
	defer s.Close()
	remote := s.Conn().RemotePeer()
	if a.isBlocked(remote.String()) {
		return
	}
	_ = s.SetDeadline(time.Now().Add(2 * time.Minute))
	request, err := readLimited(s, maxCIDSize)
	if err != nil {
		return
	}
	contentID, err := cid.Cast(request)
	if err != nil {
		return
	}
	meta, err := a.fileMeta(contentID.String())
	if err != nil || meta.Public || meta.OwnerID != a.host.ID().String() {
		return
	}
	data, err := a.fileData(contentID.String())
	if err != nil {
		return
	}
	packet, err := a.seal(remote, data)
	if err != nil {
		return
	}
	_, _ = s.Write(packet)
}

func (a *App) provideCID(ctx context.Context, id string, announce bool) error {
	contentID, err := cid.Decode(id)
	if err != nil {
		return err
	}
	return a.dht.Provide(ctx, contentID, announce)
}

func (a *App) fetchPublic(ctx context.Context, id, preferredAddress string) ([]byte, error) {
	if data, err := a.fileData(id); err == nil {
		return data, nil
	}
	contentID, err := cid.Decode(id)
	if err != nil {
		return nil, err
	}
	targets := make([]peer.AddrInfo, 0)
	if preferredAddress != "" {
		if ma, err := multiaddr.NewMultiaddr(preferredAddress); err == nil {
			if info, err := peer.AddrInfoFromP2pAddr(ma); err == nil && info.ID != a.host.ID() {
				targets = append(targets, *info)
			}
		}
	}
	providers, err := a.dht.FindProviders(ctx, contentID)
	if err == nil {
		for _, provider := range providers {
			if provider.ID != a.host.ID() {
				targets = append(targets, provider)
			}
		}
	}
	var lastErr error = fmt.Errorf("провайдеры файла не найдены")
	for _, target := range targets {
		data, err := a.fetchPublicFromPeer(ctx, target, contentID)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (a *App) fetchPublicFromPeer(ctx context.Context, target peer.AddrInfo, contentID cid.Cid) ([]byte, error) {
	a.host.Peerstore().AddAddrs(target.ID, target.Addrs, 2*time.Hour)
	stream, err := a.host.NewStream(ctx, target.ID, publicFileProtocol)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(2 * time.Minute))
	if _, err := stream.Write(contentID.Bytes()); err != nil {
		return nil, err
	}
	if err := stream.CloseWrite(); err != nil {
		return nil, err
	}
	data, err := readLimited(stream, maxFileSize)
	if err != nil {
		return nil, err
	}
	actual, err := publicCID(data)
	if err != nil || !actual.Equals(contentID) {
		return nil, fmt.Errorf("хеш полученного файла не совпадает с CID")
	}
	if err := a.putFileData(contentID.String(), data); err != nil {
		return nil, err
	}
	return data, nil
}

func (a *App) requestPrivateFile(ctx context.Context, id, ownerID string) error {
	remote, err := peer.Decode(ownerID)
	if err != nil {
		return err
	}
	contact, err := a.contact(ownerID)
	if err != nil {
		return err
	}
	if err := a.ensureEncryptionKey(ctx, contact); err != nil {
		return err
	}
	contentID, err := cid.Decode(id)
	if err != nil {
		return err
	}
	stream, err := a.host.NewStream(ctx, remote, privateFileProtocol)
	if err != nil {
		return err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(2 * time.Minute))
	if _, err := stream.Write(contentID.Bytes()); err != nil {
		return err
	}
	if err := stream.CloseWrite(); err != nil {
		return err
	}
	packet, err := readLimited(stream, maxFileSize+64*1024)
	if err != nil {
		return err
	}
	data, err := a.open(remote, packet)
	if err != nil {
		return err
	}
	actual, err := publicCID(data)
	if err != nil || !actual.Equals(contentID) {
		return fmt.Errorf("хеш приватного файла не совпадает")
	}
	meta, err := a.fileMeta(id)
	if err == badger.ErrKeyNotFound {
		meta = FileMeta{CID: id, Name: id, OwnerID: ownerID, CreatedAt: time.Now().UTC()}
	}
	meta.Public = false
	meta.Shared = false
	if err := a.putFileData(id, data); err != nil {
		return err
	}
	return a.saveFileMeta(meta)
}

func (a *App) deleteFile(ctx context.Context, id string) error {
	meta, err := a.fileMeta(id)
	if err == nil && meta.Public && meta.Shared {
		_ = a.provideCID(ctx, id, false)
	}
	return a.db.Update(func(txn *badger.Txn) error {
		if err := txn.Delete([]byte("file:" + id)); err != nil && err != badger.ErrKeyNotFound {
			return err
		}
		if err := txn.Delete([]byte("filedata:" + id)); err != nil && err != badger.ErrKeyNotFound {
			return err
		}
		return nil
	})
}
