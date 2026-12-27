package masque

// A network change orders three things around the old connections: the opening of the old
// generation is ended, httpClient.ResetConnections closes and forgets those connections, and only
// then may the loop open the next generation. RestartSession has always notified the loop before
// calling ResetConnections outside Client.access, so the woken loop could clear restarting and
// start a new attempt while the reset was still to come. The reset then closed that new
// connection and the tunnel had to be opened again.
//
// The bracket below keeps the loop from opening anything until ResetConnections has returned. It
// is a channel waited on OUTSIDE Client.access, never a held mutex: closing an old QUIC connection
// can wait for its last write for as long as a stuck path, and every packet takes Client.access.

// holdReconnect brackets one network-change reset and returns the function that ends it. The
// opening registered by connect() is cancelled before the reset, so the close of its connections
// is not its own outcome (a success to publish or a failure of HTTP/3 to remember).
func (c *Client) holdReconnect() func() {
	c.resetAccess.Lock()
	done := make(chan struct{})
	c.access.Lock()
	c.resetDone = done
	c.restarting = true
	if c.openingCancel != nil {
		c.openingCancel()
	}
	c.access.Unlock()
	return func() {
		c.access.Lock()
		c.resetDone = nil
		c.access.Unlock()
		close(done)
		c.resetAccess.Unlock()
	}
}

// lockAfterReset takes Client.access once no network-change reset is in flight, and returns with
// the lock held. Before the bracket it returns true immediately. It returns false, with the lock
// not held, when the client is closed while waiting.
func (c *Client) lockAfterReset() bool {
	for {
		c.access.Lock()
		done := c.resetDone
		if done == nil {
			return true
		}
		c.access.Unlock()
		select {
		case <-done:
		case <-c.ctx.Done():
			return false
		}
	}
}
