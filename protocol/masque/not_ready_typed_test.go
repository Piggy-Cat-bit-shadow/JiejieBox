package masque

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	transportmasque "github.com/sagernet/sing-box/transport/masque"
	"github.com/stretchr/testify/require"
)

func TestOrdinaryWaitReadyReturnsTypedBringUpRefusal(t *testing.T) {
	client, err := transportmasque.NewClient(transportmasque.ClientOptions{
		Context: context.Background(),
		Path:    transportmasque.DefaultPath,
	})
	require.NoError(t, err)
	endpoint := &ClientEndpoint{client: client}
	err = endpoint.waitReady(context.Background())
	require.ErrorIs(t, err, adapter.ErrEndpointNotReady,
		"an ordinary dial during tunnel bring-up must carry the typed refusal")
	require.False(t, client.Ready())
}
