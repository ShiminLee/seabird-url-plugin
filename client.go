package url

import (
	"context"
	"errors"
	"fmt"
	"time"

	seabird "github.com/seabird-chat/seabird-go"
	"github.com/seabird-chat/seabird-go/pb"
)

type Client struct {
	*seabird.Client

	callbacks        map[string][]URLCallback
	messageCallbacks []MessageCallback
}

// linkPreviewTag marks replies as link previews, which backends whose chat
// service shows its own may drop.
const linkPreviewTag = "seabird/link-preview"

func NewClient(seabirdCoreUrl, seabirdCoreToken string) (*Client, error) {
	client, err := seabird.NewClient(seabirdCoreUrl, seabirdCoreToken)
	if err != nil {
		return nil, err
	}

	return &Client{
		Client:    client,
		callbacks: make(map[string][]URLCallback),
	}, nil
}

func (c *Client) Register(p Provider) {
	for k, v := range p.GetCallbacks() {
		c.callbacks[k] = append(c.callbacks[k], v)
	}

	if cb := p.GetMessageCallback(); cb != nil {
		c.messageCallbacks = append(c.messageCallbacks, cb)
	}
}

// TODO: currently Reply in seabird-go doesn't expose tags, so we copy all the
// Reply variants here and make sure to set the proper tags.
func (c *Client) Reply(source *pb.ChannelSource, msg string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := c.Inner.SendMessage(ctx, &pb.SendMessageRequest{
		ChannelId: source.GetChannelId(),
		Text:      msg,
		Tags: map[string]string{
			linkPreviewTag: "1",
		},
	})

	return err
}

func (c *Client) Replyf(source *pb.ChannelSource, format string, args ...interface{}) error {
	return c.Reply(source, fmt.Sprintf(format, args...))
}

func (c *Client) MentionReply(source *pb.ChannelSource, msg string) error {
	return c.Reply(source, fmt.Sprintf("%s: %s", source.GetUser().GetDisplayName(), msg))
}

func (c *Client) MentionReplyf(source *pb.ChannelSource, format string, args ...interface{}) error {
	return c.MentionReply(source, fmt.Sprintf(format, args...))
}

func (c *Client) Run() error {
	events, err := c.StreamEvents(map[string]*pb.CommandMetadata{
		"isitdown": {
			Name:      "isitdown",
			ShortHelp: "<website>",
			FullHelp:  "Checks if given website is down",
		},
	})
	if err != nil {
		return err
	}
	defer events.Close()

	// Only chat is previewed. Messages from plugins, this one included, are
	// left alone.
	for event := range events.C {
		switch v := event.GetInner().(type) {
		case *pb.Event_Command:
			if v.Command.Command == "isitdown" {
				c.isItDownCallback(v.Command)
			}
		case *pb.Event_Message:
			fmt.Printf("%+v\n", v)
			c.messageCallback(v.Message.Source, v.Message.Text, v.Message.RootBlock)
		}
	}

	return errors.New("event stream closed")
}
