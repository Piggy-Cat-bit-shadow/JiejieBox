package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/stretchr/testify/require"
)

func newCookiePromptResponder(t *testing.T, answers ...string) *authPrompter {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	input := make(chan interactiveReadRequest)
	prompter := &authPrompter{ctx: ctx, input: input}
	go func() {
		defer cancel()
		for _, answer := range answers {
			select {
			case request := <-input:
				request.result <- interactiveReadResult{line: answer}
			case <-ctx.Done():
				return
			}
		}
		for {
			select {
			case request := <-input:
				request.result <- interactiveReadResult{err: errors.New("unexpected cookie prompt")}
			case <-ctx.Done():
				return
			}
		}
	}()
	t.Cleanup(cancel)
	return prompter
}

func captureAuthStderr(t *testing.T, run func()) string {
	t.Helper()
	oldStderr := os.Stderr
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = writer
	defer func() {
		os.Stderr = oldStderr
		_ = reader.Close()
	}()
	run()
	require.NoError(t, writer.Close())
	output, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(output)
}

func TestPromptVPNBrowserCookiesInstructionsAndResult(t *testing.T) {
	const loginURL = "https://vpn.example.test/login"

	t.Run("nonempty final URL keeps target instruction", func(t *testing.T) {
		const finalURL = "https://vpn.example.test/saml/complete"
		prompter := newCookiePromptResponder(t, "cookie-value")
		request := &daemon.VPNBrowserCookies{
			FinalURL: finalURL,
			Names:    []string{"session"},
		}
		var (
			result *daemon.VPNBrowserResult
			early  bool
			err    error
		)
		output := captureAuthStderr(t, func() {
			result, early, err = promptVPNBrowserCookies(prompter, loginURL, request)
		})
		require.NoError(t, err)
		require.False(t, early)
		require.Equal(t, finalURL, result.FinalURL)
		require.Len(t, result.Cookies, 1)
		require.Equal(t, "session", result.Cookies[0].Name)
		require.Equal(t, "cookie-value", result.Cookies[0].Value)

		require.Contains(t, output, " 1. Open this URL in any browser:\n      "+loginURL+"\n")
		require.Contains(t, output, " 2. Sign in and wait for the browser to reach:\n      "+finalURL+"\n")
		require.Contains(t, output, " 3. Open Developer Tools (F12) > Application > Cookies and enter\n    each requested cookie value for that site.\n")
		require.NotContains(t, output, " 2. Sign in to the VPN gateway.")
		require.NotContains(t, output, "Sign in until the browser lands on:")
		require.NotContains(t, output, "Open the developer tools (F12)")
		require.Contains(t, output, "submitting 1 cookie")
	})

	t.Run("empty final URL uses gateway instruction and keeps cookies", func(t *testing.T) {
		prompter := newCookiePromptResponder(t, "first-value", "second-value")
		request := &daemon.VPNBrowserCookies{
			Names: []string{"session", "token"},
		}
		var (
			result *daemon.VPNBrowserResult
			early  bool
			err    error
		)
		output := captureAuthStderr(t, func() {
			result, early, err = promptVPNBrowserCookies(prompter, loginURL, request)
		})
		require.NoError(t, err)
		require.False(t, early)
		require.Empty(t, result.FinalURL)
		require.Len(t, result.Cookies, 2)
		require.Equal(t, "session", result.Cookies[0].Name)
		require.Equal(t, "first-value", result.Cookies[0].Value)
		require.Equal(t, "token", result.Cookies[1].Name)
		require.Equal(t, "second-value", result.Cookies[1].Value)

		require.Contains(t, output, " 1. Open this URL in any browser:\n      "+loginURL+"\n")
		require.Contains(t, output, " 2. Sign in to the VPN gateway.\n")
		require.NotContains(t, output, "Sign in until the browser lands on:")
		require.NotContains(t, output, "Sign in and wait for the browser to reach:")
		require.Contains(t, output, " 3. Open Developer Tools (F12) > Application > Cookies and enter\n    each requested cookie value for that site.\n")
		require.NotContains(t, output, "Open the developer tools (F12)")
		require.NotContains(t, output, "value of the cookie listed below for that page.")
		require.Contains(t, output, "submitting 2 cookies")
		require.True(t, strings.HasPrefix(output, "This single sign-on must be completed manually.\n"))
	})
}
