#!/usr/bin/env python3
"""The R12 device half-close witness: a peer that answers ONLY after it has seen the client's FIN.

If the device's socket layer and its network path deliver a half-close, this replies and the device prints
SAW-FIN. If the half-close were turned into a full teardown, the read would fail or the reply would never be read,
and the device prints nothing.
"""
import socket
import sys

port = int(sys.argv[1]) if len(sys.argv) > 1 else 18081
server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
server.bind(("0.0.0.0", port))
server.listen(4)
print("listening on %d" % port, flush=True)

while True:
    client, peer = server.accept()
    with client:
        received = b""
        # Read until the peer's FIN: this is the half-close arriving as EOF on our side.
        while True:
            chunk = client.recv(4096)
            if not chunk:
                break
            received += chunk
        print("peer=%s:%d saw FIN after %d bytes: %r" % (peer[0], peer[1], len(received), received[:64]),
              flush=True)
        # Answer AFTER the FIN. A peer that could not half-close would never read this.
        client.sendall(b"SAW-FIN\n")
        print("replied after FIN", flush=True)
