package url

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/github"
	seabird "github.com/seabird-chat/seabird-go"
	"github.com/seabird-chat/seabird-go/pb"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type gistReplies struct {
	pb.SeabirdClient
	text string
}

func (r *gistReplies) SendMessage(_ context.Context, msg *pb.SendMessageRequest, _ ...grpc.CallOption) (*pb.SendMessageResponse, error) {
	r.text = msg.Text
	return &pb.SendMessageResponse{}, nil
}

func TestGistCallback(t *testing.T) {
	const id = "aa5a315d61ae9438b18d"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gists/" + id:
			fmt.Fprint(w, `{"created_at":"2015-01-03T00:00:00Z","owner":{"login":"alice"},"comments":1}`)
		case "/gists/12345":
			fmt.Fprint(w, `{"created_at":"2015-01-03T00:00:00Z","description":"Example"}`)
		default:
			t.Errorf("unexpected lookup %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	api := github.NewClient(server.Client())
	base, err := url.Parse(server.URL + "/")
	require.NoError(t, err)
	api.BaseURL = base
	provider := &GithubProvider{api: api}
	const preview = "[Github] Created 3 Jan 2015 by alice, 1 comment"
	for _, tt := range []struct{ path, want string }{
		{"/alice/" + id, preview},
		{"/" + id, preview},
		{"/" + id + "#file-example-go", preview},
		{"/12345", "[Github] Created 3 Jan 2015 - Example"},
		{"/anonymous/12345", "[Github] Created 3 Jan 2015 - Example"},
		{"/alice", ""},
		{"/alice/starred", ""},
		{"/alice/" + id + "/raw", ""},
	} {
		t.Run(tt.path, func(t *testing.T) {
			u, err := url.ParseRequestURI("https://gist.github.com" + tt.path)
			require.NoError(t, err)
			replies := &gistReplies{}
			c := &Client{Client: &seabird.Client{Inner: replies}}
			handled := provider.gistCallback(c, &pb.ChannelSource{}, u)
			require.Equal(t, tt.want != "", handled)
			require.Equal(t, tt.want, replies.text)
		})
	}
}
