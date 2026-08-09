package tutil

import (
	"context"

	"github.com/go-faster/errors"
	"github.com/gotd/td/telegram/peers"
	"github.com/gotd/td/tg"
)

// resolveChannelViaDialogs resolves a private channel/supergroup ID that is missing
// from local peers storage by scanning dialogs:
//  1. Apply entities from dialog pages (may include the target directly).
//  2. For broadcast channels with a discussion link, fetch full info so the linked
//     discussion group (and its access_hash) is stored, then retry resolve.
//
// This makes private comment links like t.me/c/{discussion}/{msg}?thread=... work
// when the user is only a member of the parent channel (not of the discussion group
// as a standalone dialog).
func resolveChannelViaDialogs(ctx context.Context, manager *peers.Manager, id int64) (peers.Peer, error) {
	api := manager.API()
	if api == nil {
		return nil, errors.New("nil api")
	}

	const batchSize = 100
	var (
		offsetID   int
		offsetDate int
		offsetPeer tg.InputPeerClass = &tg.InputPeerEmpty{}
		// Collect broadcast channels that may link to a discussion group.
		// Defer FullRaw until after the first dialog pass so we can return early
		// if the target already appeared in dialog entities.
		candidates []tg.InputChannelClass
		seenCh     = make(map[int64]struct{})
	)

	for {
		result, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetDate: offsetDate,
			OffsetID:   offsetID,
			OffsetPeer: offsetPeer,
			Limit:      batchSize,
		})
		if err != nil {
			return nil, errors.Wrap(err, "get dialogs")
		}

		var (
			dialogsSlice []tg.DialogClass
			messages     []tg.MessageClass
			users        []tg.UserClass
			chats        []tg.ChatClass
		)

		switch d := result.(type) {
		case *tg.MessagesDialogs:
			dialogsSlice, messages, users, chats = d.Dialogs, d.Messages, d.Users, d.Chats
		case *tg.MessagesDialogsSlice:
			dialogsSlice, messages, users, chats = d.Dialogs, d.Messages, d.Users, d.Chats
		case *tg.MessagesDialogsNotModified:
			break
		default:
			return nil, errors.Errorf("unexpected dialogs type %T", result)
		}

		if len(dialogsSlice) == 0 {
			break
		}

		// Persist access hashes from this page.
		if err := manager.Apply(ctx, users, chats); err != nil {
			return nil, errors.Wrap(err, "apply dialog entities")
		}

		// Direct hit: target channel/supergroup is already in dialogs.
		if p, err := manager.ResolveChannelID(ctx, id); err == nil {
			return p, nil
		}

		for _, c := range chats {
			ch, ok := c.(*tg.Channel)
			if !ok {
				continue
			}
			if _, seen := seenCh[ch.ID]; seen {
				continue
			}
			seenCh[ch.ID] = struct{}{}
			// Only broadcasts with a linked discussion group can unlock a missing
			// discussion peer via channels.getFullChannel.
			if ch.Broadcast && ch.HasLink {
				candidates = append(candidates, ch.AsInput())
			}
		}

		// Pagination offset from the last dialog in this page.
		last, ok := dialogsSlice[len(dialogsSlice)-1].(*tg.Dialog)
		if !ok {
			break
		}
		offsetID = last.TopMessage
		offsetDate = 0
		if msg, found := findMessage(messages, last.TopMessage); found {
			offsetDate = msg.GetDate()
			offsetID = msg.GetID()
		}
		offsetPeer, err = asInputPeer(last.Peer, chats, users)
		if err != nil {
			// Cannot continue pagination without a valid offset peer.
			break
		}

		if len(dialogsSlice) < batchSize {
			break
		}
	}

	// Second pass: fetch full channel info so linked discussion groups (and their
	// access_hash) are applied into peers storage.
	for _, input := range candidates {
		ch, err := manager.GetChannel(ctx, input)
		if err != nil {
			continue
		}
		bc, ok := ch.ToBroadcast()
		if !ok {
			continue
		}
		full, err := bc.FullRaw(ctx)
		if err != nil {
			continue
		}
		linked, ok := full.GetLinkedChatID()
		if !ok || linked != id {
			continue
		}
		// FullRaw applies chats[] (including the discussion group).
		if p, err := manager.ResolveChannelID(ctx, id); err == nil {
			return p, nil
		}
	}

	return nil, errors.Errorf("channel %d not found in dialogs or linked discussion groups", id)
}

func findMessage(messages []tg.MessageClass, id int) (tg.NotEmptyMessage, bool) {
	for _, m := range messages {
		switch msg := m.(type) {
		case *tg.Message:
			if msg.ID == id {
				return msg, true
			}
		case *tg.MessageService:
			if msg.ID == id {
				return msg, true
			}
		}
	}
	return nil, false
}

func asInputPeer(peer tg.PeerClass, chats []tg.ChatClass, users []tg.UserClass) (tg.InputPeerClass, error) {
	switch p := peer.(type) {
	case *tg.PeerUser:
		for _, u := range users {
			if user, ok := u.(*tg.User); ok && user.ID == p.UserID {
				return &tg.InputPeerUser{
					UserID:     user.ID,
					AccessHash: user.AccessHash,
				}, nil
			}
		}
		return nil, errors.Errorf("user %d not in entities", p.UserID)
	case *tg.PeerChat:
		return &tg.InputPeerChat{ChatID: p.ChatID}, nil
	case *tg.PeerChannel:
		for _, c := range chats {
			if ch, ok := c.(*tg.Channel); ok && ch.ID == p.ChannelID {
				return &tg.InputPeerChannel{
					ChannelID:  ch.ID,
					AccessHash: ch.AccessHash,
				}, nil
			}
		}
		return nil, errors.Errorf("channel %d not in entities", p.ChannelID)
	default:
		return &tg.InputPeerEmpty{}, nil
	}
}
