package naive

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

func TestB330NaiveInboundDoesNotUpgradeH2C(t *testing.T) {
	port, _ := round26StartInbound(t, false, option.HTTP2Options{})
	address := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade, HTTP2-Settings\r\nUpgrade: h2c\r\nHTTP2-Settings: AAMAAABkAAQAAP__\r\n\r\n", address)
	require.NoError(t, err)

	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	require.NoError(t, err)
	defer response.Body.Close()
	require.NotEqual(t, http.StatusSwitchingProtocols, response.StatusCode, "the naive server must not accept the removed h2c upgrade path")
	require.Equal(t, 1, response.ProtoMajor, "the request must stay an ordinary HTTP/1.1 request")
	require.Equal(t, http.StatusNotFound, response.StatusCode, "the normal GET/HEAD 404 path must serve the request")
}
