package tutil

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestFindMessage(t *testing.T) {
	messages := []tg.MessageClass{
		&tg.Message{ID: 10, Date: 100},
		&tg.MessageService{ID: 11, Date: 101},
		&tg.MessageEmpty{ID: 12},
	}

	msg, ok := findMessage(messages, 10)
	if !ok || msg.GetID() != 10 || msg.GetDate() != 100 {
		t.Fatalf("expected message 10, got ok=%v msg=%v", ok, msg)
	}

	msg, ok = findMessage(messages, 11)
	if !ok || msg.GetID() != 11 || msg.GetDate() != 101 {
		t.Fatalf("expected service message 11, got ok=%v msg=%v", ok, msg)
	}

	if _, ok = findMessage(messages, 12); ok {
		t.Fatal("MessageEmpty should not match as NotEmptyMessage lookup by design of switch")
	}

	if _, ok = findMessage(messages, 99); ok {
		t.Fatal("expected miss for unknown id")
	}
}

func TestAsInputPeer(t *testing.T) {
	users := []tg.UserClass{
		&tg.User{ID: 1, AccessHash: 11},
	}
	chats := []tg.ChatClass{
		&tg.Channel{ID: 2, AccessHash: 22},
		&tg.Chat{ID: 3},
	}

	p, err := asInputPeer(&tg.PeerUser{UserID: 1}, chats, users)
	if err != nil {
		t.Fatal(err)
	}
	u, ok := p.(*tg.InputPeerUser)
	if !ok || u.UserID != 1 || u.AccessHash != 11 {
		t.Fatalf("unexpected user peer: %#v", p)
	}

	p, err = asInputPeer(&tg.PeerChannel{ChannelID: 2}, chats, users)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := p.(*tg.InputPeerChannel)
	if !ok || c.ChannelID != 2 || c.AccessHash != 22 {
		t.Fatalf("unexpected channel peer: %#v", p)
	}

	p, err = asInputPeer(&tg.PeerChat{ChatID: 3}, chats, users)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*tg.InputPeerChat); !ok {
		t.Fatalf("unexpected chat peer: %#v", p)
	}

	if _, err = asInputPeer(&tg.PeerChannel{ChannelID: 999}, chats, users); err == nil {
		t.Fatal("expected error for missing channel entity")
	}
}
