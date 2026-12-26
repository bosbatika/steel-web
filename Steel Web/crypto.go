package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/dgraph-io/badger"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

const handshakeProtocol = "/steelweb/handshake/1.0.0"

func exchangeSignatureText(peerID, encryptionKey string) []byte {
	return []byte("steelweb-encryption-v1:" + peerID + ":" + encryptionKey)
}

func (a *App) localKeyExchange() (keyExchange, error) {
	identityKey, err := crypto.MarshalPublicKey(a.identity.GetPublic())
	if err != nil {
		return keyExchange{}, err
	}
	packet := keyExchange{
		PeerID:        a.host.ID().String(),
		EncryptionKey: base64.StdEncoding.EncodeToString(a.encryptionKey.PublicKey().Bytes()),
		IdentityKey:   base64.StdEncoding.EncodeToString(identityKey),
	}
	signature, err := a.identity.Sign(exchangeSignatureText(packet.PeerID, packet.EncryptionKey))
	if err != nil {
		return keyExchange{}, err
	}
	packet.Signature = base64.StdEncoding.EncodeToString(signature)
	return packet, nil
}

func verifyKeyExchange(packet keyExchange, expected peer.ID) error {
	identityRaw, err := base64.StdEncoding.DecodeString(packet.IdentityKey)
	if err != nil {
		return err
	}
	identityKey, err := crypto.UnmarshalPublicKey(identityRaw)
	if err != nil {
		return err
	}
	actualPeer, err := peer.IDFromPublicKey(identityKey)
	if err != nil {
		return err
	}
	if actualPeer != expected || packet.PeerID != expected.String() {
		return fmt.Errorf("ключ подтверждения принадлежит другому Peer ID")
	}
	signature, err := base64.StdEncoding.DecodeString(packet.Signature)
	if err != nil {
		return err
	}
	valid, err := identityKey.Verify(exchangeSignatureText(packet.PeerID, packet.EncryptionKey), signature)
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("некорректная подпись ключа шифрования")
	}
	keyRaw, err := base64.StdEncoding.DecodeString(packet.EncryptionKey)
	if err != nil {
		return err
	}
	_, err = ecdh.X25519().NewPublicKey(keyRaw)
	return err
}

func (a *App) saveRemoteEncryptionKey(peerID, encodedKey string) error {
	keyRaw, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil {
		return err
	}
	if _, err := ecdh.X25519().NewPublicKey(keyRaw); err != nil {
		return err
	}
	return a.db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte("encryption:"+peerID), keyRaw)
	})
}

func (a *App) sharedSecret(remote peer.ID) ([]byte, error) {
	var raw []byte
	err := a.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte("encryption:" + remote.String()))
		if err != nil {
			return err
		}
		raw, err = item.ValueCopy(nil)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("сначала выполните обмен ключами с %s", shortPeer(remote.String()))
	}
	publicKey, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, err
	}
	return a.encryptionKey.ECDH(publicKey)
}

func (a *App) seal(remote peer.ID, plaintext []byte) ([]byte, error) {
	secret, err := a.sharedSecret(remote)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	aad := []byte(a.host.ID().String() + ":" + remote.String())
	sealed := gcm.Seal(nil, nonce, plaintext, aad)
	return json.Marshal(wireMessage{
		Version: 1,
		Nonce:   base64.StdEncoding.EncodeToString(nonce),
		Data:    base64.StdEncoding.EncodeToString(sealed),
	})
}

func (a *App) open(remote peer.ID, packet []byte) ([]byte, error) {
	var wire wireMessage
	if err := json.Unmarshal(packet, &wire); err != nil {
		return nil, err
	}
	if wire.Version != 1 {
		return nil, fmt.Errorf("неподдерживаемая версия шифрования")
	}
	nonce, err := base64.StdEncoding.DecodeString(wire.Nonce)
	if err != nil {
		return nil, err
	}
	sealed, err := base64.StdEncoding.DecodeString(wire.Data)
	if err != nil {
		return nil, err
	}
	secret, err := a.sharedSecret(remote)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("некорректный nonce")
	}
	aad := []byte(remote.String() + ":" + a.host.ID().String())
	return gcm.Open(nil, nonce, sealed, aad)
}

func (a *App) ensureEncryptionKey(ctx context.Context, contact Contact) error {
	if a.keyExists("encryption:" + contact.PeerID) {
		return nil
	}
	ma, err := multiaddr.NewMultiaddr(contact.Multiaddr)
	if err != nil {
		return err
	}
	info, err := peer.AddrInfoFromP2pAddr(ma)
	if err != nil {
		return err
	}
	a.host.Peerstore().AddAddrs(info.ID, info.Addrs, 2*time.Hour)
	stream, err := a.host.NewStream(ctx, info.ID, handshakeProtocol)
	if err != nil {
		return err
	}
	defer stream.Close()
	local, err := a.localKeyExchange()
	if err != nil {
		return err
	}
	if err := json.NewEncoder(stream).Encode(local); err != nil {
		return err
	}
	if err := stream.CloseWrite(); err != nil {
		return err
	}
	response, err := readLimited(stream, 64*1024)
	if err != nil {
		return err
	}
	var remotePacket keyExchange
	if err := json.Unmarshal(response, &remotePacket); err != nil {
		return err
	}
	if err := verifyKeyExchange(remotePacket, info.ID); err != nil {
		return err
	}
	return a.saveRemoteEncryptionKey(info.ID.String(), remotePacket.EncryptionKey)
}

func (a *App) handleHandshake(s network.Stream) {
	defer s.Close()
	remote := s.Conn().RemotePeer()
	if a.isBlocked(remote.String()) {
		return
	}
	_ = s.SetReadDeadline(time.Now().Add(30 * time.Second))
	request, err := readLimited(s, 64*1024)
	if err != nil {
		return
	}
	var packet keyExchange
	if err := json.Unmarshal(request, &packet); err != nil || verifyKeyExchange(packet, remote) != nil {
		return
	}
	if err := a.saveRemoteEncryptionKey(remote.String(), packet.EncryptionKey); err != nil {
		return
	}
	multiaddress := ""
	if s.Conn().RemoteMultiaddr() != nil {
		multiaddress = s.Conn().RemoteMultiaddr().String() + "/p2p/" + remote.String()
	}
	_ = a.ensureRemoteContact(remote, multiaddress)
	local, err := a.localKeyExchange()
	if err != nil {
		return
	}
	_ = s.SetWriteDeadline(time.Now().Add(30 * time.Second))
	_, _ = s.Write([]byte(fmt.Sprintf("%s\n", mustJSON(local))))
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		return []byte{}
	}
	return data
}
