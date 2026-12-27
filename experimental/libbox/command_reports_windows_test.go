package libbox

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const testReportChunkSize = 1024 * 1024

type recordingReadReportServer struct {
	grpc.ServerStream
	files   []*rpc.ReportFile
	sends   int
	failOn  int
	sendErr error
}

func (s *recordingReadReportServer) Send(file *rpc.ReportFile) error {
	s.sends++
	if s.sendErr != nil && s.sends == s.failOn {
		return s.sendErr
	}
	s.files = append(s.files, file)
	return nil
}

func testReportContent(size int) []byte {
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i*31 + i/251)
	}
	return content
}

func openReportTestRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func requireReportFieldSix(t *testing.T, encoded []byte, want bool) {
	t.Helper()
	var sawField bool
	for rest := encoded; len(rest) > 0; {
		number, wireType, n := protowire.ConsumeTag(rest)
		require.Greater(t, n, 0, "invalid protobuf tag in %x", rest)
		rest = rest[n:]
		if number == 6 {
			sawField = true
			require.Equal(t, protowire.VarintType, wireType)
			value, m := protowire.ConsumeVarint(rest)
			require.Greater(t, m, 0)
			if want {
				require.EqualValues(t, 1, value)
			} else {
				require.EqualValues(t, 0, value)
			}
		}
		m := protowire.ConsumeFieldValue(number, wireType, rest)
		require.Greater(t, m, 0, "invalid protobuf field %d in %x", number, rest)
		rest = rest[m:]
	}
	require.Equal(t, want, sawField, "presence of protobuf field 6")
}

func TestReportRequestFullContentProtoRoundTrip(t *testing.T) {
	request := &rpc.ReportRequest{
		Kind:              ReportCrash,
		Name:              "incident",
		WithConfiguration: true,
		WithLog:           true,
		Encrypt:           true,
		FullContent:       true,
	}
	encoded, err := proto.Marshal(request)
	require.NoError(t, err)
	requireReportFieldSix(t, encoded, true)

	var decoded rpc.ReportRequest
	require.NoError(t, proto.Unmarshal(encoded, &decoded))
	require.Equal(t, request.Kind, decoded.Kind)
	require.Equal(t, request.Name, decoded.Name)
	require.Equal(t, request.WithConfiguration, decoded.WithConfiguration)
	require.Equal(t, request.WithLog, decoded.WithLog)
	require.Equal(t, request.Encrypt, decoded.Encrypt)
	require.True(t, decoded.FullContent)
	require.True(t, decoded.GetFullContent())

	field := decoded.ProtoReflect().Descriptor().Fields().ByNumber(6)
	require.NotNil(t, field, "the generated descriptor must carry field 6")
	require.Equal(t, protoreflect.Name("full_content"), field.Name())
	require.Equal(t, protoreflect.BoolKind, field.Kind())
	require.Equal(t, "fullContent", field.JSONName())

	encoded, err = proto.Marshal(&rpc.ReportRequest{Kind: ReportCrash, Name: "incident"})
	require.NoError(t, err)
	requireReportFieldSix(t, encoded, false)
	decoded = rpc.ReportRequest{}
	require.NoError(t, proto.Unmarshal(encoded, &decoded))
	require.False(t, decoded.FullContent)
	require.False(t, decoded.GetFullContent())
}

func TestSendReportFileFullContentSplitsIntoChunks(t *testing.T) {
	root := openReportTestRoot(t)
	content := testReportContent(2*testReportChunkSize + 333)
	require.NoError(t, root.WriteFile("go.log", content, 0o600))

	stream := &recordingReadReportServer{}
	require.NoError(t, sendReportFile(root, "go.log", true, stream))
	require.Len(t, stream.files, 3)
	var combined []byte
	for _, file := range stream.files {
		require.Equal(t, "go.log", file.Name)
		require.LessOrEqual(t, len(file.Content), testReportChunkSize)
		require.NotEmpty(t, file.Content)
		combined = append(combined, file.Content...)
	}
	require.Equal(t, []int{testReportChunkSize, testReportChunkSize, 333}, []int{
		len(stream.files[0].Content),
		len(stream.files[1].Content),
		len(stream.files[2].Content),
	})
	require.True(t, bytes.Equal(content, combined), "same-name chunks must reassemble the complete file")
}

func TestSendReportFilePreviewUsesTailEllipsisOnlyWhenTruncated(t *testing.T) {
	root := openReportTestRoot(t)
	large := testReportContent(2*testReportChunkSize + 17)
	small := []byte("small report")
	exact := testReportContent(testReportChunkSize)
	require.NoError(t, root.WriteFile("large.log", large, 0o600))
	require.NoError(t, root.WriteFile("small.log", small, 0o600))
	require.NoError(t, root.WriteFile("exact.log", exact, 0o600))

	stream := &recordingReadReportServer{}
	require.NoError(t, sendReportFile(root, "large.log", false, stream))
	require.Len(t, stream.files, 1)
	require.Equal(t, "large.log", stream.files[0].Name)
	require.Equal(t, append([]byte("…\n"), large[len(large)-testReportChunkSize:]...), stream.files[0].Content)

	stream = &recordingReadReportServer{}
	require.NoError(t, sendReportFile(root, "small.log", false, stream))
	require.Len(t, stream.files, 1)
	require.Equal(t, small, stream.files[0].Content)

	stream = &recordingReadReportServer{}
	require.NoError(t, sendReportFile(root, "exact.log", false, stream))
	require.Len(t, stream.files, 1)
	require.Equal(t, exact, stream.files[0].Content)
}

func TestSendReportFilePreservesMissingInvalidAndSendErrors(t *testing.T) {
	root := openReportTestRoot(t)
	stream := &recordingReadReportServer{}

	err := sendReportFile(root, "missing.log", true, stream)
	require.Error(t, err)
	require.True(t, os.IsNotExist(err), "ReadReport skips a missing member only through os.IsNotExist")
	require.Empty(t, stream.files)

	require.NoError(t, root.Mkdir("folder", 0o700))
	err = sendReportFile(root, "folder", true, stream)
	require.ErrorIs(t, err, os.ErrInvalid)

	content := testReportContent(testReportChunkSize + 10)
	require.NoError(t, root.WriteFile("go.log", content, 0o600))
	sendErr := errors.New("send failed")
	failing := &recordingReadReportServer{failOn: 2, sendErr: sendErr}
	err = sendReportFile(root, "go.log", true, failing)
	require.ErrorIs(t, err, sendErr)
	require.Equal(t, 2, failing.sends)
	require.Len(t, failing.files, 1)
}

func TestWindowsReadReportSkipsMissingFiles(t *testing.T) {
	previousWorkingPath := sWorkingPath
	sWorkingPath = t.TempDir()
	t.Cleanup(func() { sWorkingPath = previousWorkingPath })

	reportDirectory := filepath.Join(sWorkingPath, "crash_reports", "incident")
	require.NoError(t, os.MkdirAll(reportDirectory, 0o700))
	metadata := []byte(`{"crashedAt":"2026-12-20T00:00:00Z"}`)
	logContent := []byte("first line\nsecond line\n")
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "metadata.json"), metadata, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "go.log"), logContent, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "crash.dmp"), []byte("dump"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "notes.txt"), []byte("not a dump"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, ".hidden"), []byte("hidden"), 0o600))

	stream := &recordingReadReportServer{}
	require.NoError(t, (&windowsCommandHandler{}).ReadReport(&rpc.ReportRequest{
		Kind:        ReportCrash,
		Name:        "incident",
		FullContent: true,
	}, stream))
	require.Len(t, stream.files, 3)
	require.Equal(t, "metadata.json", stream.files[0].Name)
	require.Equal(t, metadata, stream.files[0].Content)
	require.Equal(t, "go.log", stream.files[1].Name)
	require.Equal(t, logContent, stream.files[1].Content)
	require.Equal(t, "crash.dmp", stream.files[2].Name)
	require.True(t, stream.files[2].IsProfile)
	require.Empty(t, stream.files[2].Content)
}

func TestWindowsReadReportFullContentReachesCommandClient(t *testing.T) {
	previousWorkingPath := sWorkingPath
	sWorkingPath = t.TempDir()
	t.Cleanup(func() { sWorkingPath = previousWorkingPath })

	reportDirectory := filepath.Join(sWorkingPath, "crash_reports", "incident")
	require.NoError(t, os.MkdirAll(reportDirectory, 0o700))
	content := testReportContent(2*testReportChunkSize + 99)
	metadata := []byte(`{"crashedAt":"2026-12-20T00:00:00Z"}`)
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "go.log"), content, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportDirectory, "metadata.json"), metadata, 0o600))

	client := startDesktopReportClient(t, &windowsCommandHandler{})
	files, err := client.ReadReport(ReportCrash, "incident")
	require.NoError(t, err)
	require.Len(t, files, 2)
	require.Equal(t, "metadata.json", files[0].Name)
	require.Equal(t, metadata, files[0].Content)
	require.Equal(t, "go.log", files[1].Name)
	require.False(t, files[1].IsProfile)
	require.Equal(t, content, files[1].Content,
		"the client must receive the complete >1MiB log as one reassembled file, not a tail preview")
}
