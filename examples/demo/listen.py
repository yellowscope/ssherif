#!/usr/bin/env python3
"""Open throwaway TCP listeners so demo servers probe as reachable.

The demo config marks servers on ports 2201-2203 as up; run this to accept
those connections. Any port without a listener (2291-2293) shows as down.
"""

import select
import socket
import sys


def main() -> int:
    ports = [int(arg) for arg in sys.argv[1:]]
    if not ports:
        print("usage: listen.py PORT [PORT ...]", file=sys.stderr)
        return 2

    sockets = []
    for port in ports:
        sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind(("0.0.0.0", port))
        sock.listen()
        sockets.append(sock)

    print("listening on " + ", ".join(str(p) for p in ports), flush=True)
    try:
        while True:
            ready, _, _ = select.select(sockets, [], [])
            for sock in ready:
                conn, _ = sock.accept()
                conn.close()
    except KeyboardInterrupt:
        return 0
    finally:
        for sock in sockets:
            sock.close()


if __name__ == "__main__":
    raise SystemExit(main())
