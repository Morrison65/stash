package remotefs_test

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/stashapp/stash/pkg/remotefs"
	pb "github.com/stashapp/stash/pkg/remotefs/stashfsv1"
	"github.com/stashapp/stash/pkg/txn"
)

// priorityRecorder is a media service that records the priority of each run
// and ends it at once with exit code 0.
type priorityRecorder struct {
	pb.UnimplementedMediaServer
	got chan pb.Priority
}

func (s *priorityRecorder) Run(req *pb.RunRequest, stream grpc.ServerStreamingServer[pb.RunOutput]) error {
	s.got <- req.Priority
	return stream.Send(&pb.RunOutput{Payload: &pb.RunOutput_Status{Status: &pb.RunStatus{}}})
}

func newRecordingRunner(t *testing.T) (*remotefs.FFmpegRunner, *priorityRecorder) {
	t.Helper()
	rec := &priorityRecorder{got: make(chan pb.Priority, 1)}
	lis := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	pb.RegisterMediaServer(g, rec)
	go func() { _ = g.Serve(lis) }()
	t.Cleanup(g.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &remotefs.FFmpegRunner{C: remotefs.NewClient(conn, 0)}, rec
}

// Stash's own jobs (generate, scan, phash) run their ffmpeg in the background
// class, so stash-fsd can start it at idle CPU priority; a run for a page
// request keeps the normal class.
func TestFFmpegRunnerPriorityFollowsTheCaller(t *testing.T) {
	cases := []struct {
		name string
		ctx  context.Context
		want pb.Priority
	}{
		{"job", txn.WithBackground(context.Background()), pb.Priority_PRIORITY_BACKGROUND},
		{"page request", context.Background(), pb.Priority_PRIORITY_NORMAL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner, rec := newRecordingRunner(t)
			if _, err := runner.Run(tc.ctx, false, []string{"-version"}, nil, nil, "", nil); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := <-rec.got; got != tc.want {
				t.Errorf("priority sent = %v, want %v", got, tc.want)
			}
		})
	}
}
