package libbox

import (
	"os"
	"sync/atomic"

	"github.com/sagernet/sing-box/daemon"
)

const TaildropChunkSize = daemon.TaildropChunkSize

type TaildropInbox struct {
	EndpointTag string
	Files       []TaildropFile
	Receiving   []TaildropReceivingFile
}

type TaildropFile struct {
	Name       string
	Size       int64
	SenderName string
	ModifiedAt int64
}

type TaildropReceivingFile struct {
	Name          string
	Size          int64
	ReceivedBytes int64
	SenderID      string
	SenderName    string
}

type TaildropInboxHandler interface {
	OnInboxUpdate(inbox TaildropInbox)
	OnError(message string)
}

type TaildropInboxSubscription struct {
	streamSession
}

func taildropInboxFromGRPC(inbox *daemon.TaildropInbox) TaildropInbox {
	result := TaildropInbox{
		EndpointTag: inbox.EndpointTag,
		Files:       make([]TaildropFile, 0, len(inbox.Files)),
		Receiving:   make([]TaildropReceivingFile, 0, len(inbox.Receiving)),
	}
	for _, file := range inbox.Files {
		result.Files = append(result.Files, TaildropFile{
			Name:       file.Name,
			Size:       file.Size,
			SenderName: file.SenderName,
			ModifiedAt: file.ModifiedAt,
		})
	}
	for _, file := range inbox.Receiving {
		result.Receiving = append(result.Receiving, TaildropReceivingFile{
			Name:          file.Name,
			Size:          file.Size,
			ReceivedBytes: file.ReceivedBytes,
			SenderID:      file.SenderID,
			SenderName:    file.SenderName,
		})
	}
	return result
}

type TaildropOutgoingFile struct {
	Name string
	Size int64
}

type TaildropSendOptions struct {
	EndpointTag  string
	PeerStableID string
	Files        []TaildropOutgoingFile
}

type TaildropDownloadHandler interface {
	OnProgress(downloaded int64, total int64)
	OnFinish(errorMessage string)
}

type TaildropDownloadSession struct {
	streamSession
}

type TaildropSendHandler interface {
	OnProgress(fileIndex int32, sentBytes int64)
	OnFileCompleted(fileIndex int32, sentBytes int64)
	OnFinish(errorMessage string)
}

type TaildropSendSession struct {
	streamSession
	stream daemon.StartedService_SendTaildropFilesClient
	// callbackActive marks the synchronous progress/completion callback running on the receive
	// goroutine. A send failure from this callback must not wait for closeDone: only this callback
	// returning lets that same receive loop close it. Other goroutines keep the join semantics.
	callbackActive atomic.Bool
}

func (s *TaildropSendSession) deliver(fn func()) bool {
	return s.streamSession.deliver(func() {
		s.callbackActive.Store(true)
		defer s.callbackActive.Store(false)
		fn()
	})
}

func (s *TaildropSendSession) WriteChunk(data []byte) error {
	if s.ctx.Err() != nil {
		return os.ErrClosed
	}
	err := s.stream.Send(&daemon.TaildropSendClientMessage{
		Message: &daemon.TaildropSendClientMessage_Chunk{Chunk: &daemon.TaildropFileChunk{Data: data}},
	})
	if err != nil {
		return s.finishSend()
	}
	return nil
}

func (s *TaildropSendSession) FinishFile() error {
	if s.ctx.Err() != nil {
		return os.ErrClosed
	}
	err := s.stream.Send(&daemon.TaildropSendClientMessage{
		Message: &daemon.TaildropSendClientMessage_FileDone{FileDone: &daemon.TaildropFileDone{}},
	})
	if err != nil {
		return s.finishSend()
	}
	return nil
}

// grpc-go reports the RPC status only through RecvMsg; a Send on a stream
// terminated by the server returns bare io.EOF.
func (s *TaildropSendSession) finishSend() error {
	if s.callbackActive.Load() {
		// The receive goroutine is inside our OnProgress/OnFileCompleted callback. Waiting for it
		// to close closeDone would wait for our own return: the EOF/cancel verdict remains owned by
		// the receive loop, which still settles closeDone, terminal callback and lease exactly once.
		return os.ErrClosed
	}
	<-s.closeDone
	return os.ErrClosed
}
