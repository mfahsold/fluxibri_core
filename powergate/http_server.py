"""Bind local HTTP listeners without reverse DNS on the startup path."""

from http.server import ThreadingHTTPServer
from socketserver import TCPServer


class BoundHTTPServer(ThreadingHTTPServer):
    def server_bind(self):
        # HTTPServer performs getfqdn() after bind. Our handlers only need
        # the bound address and port, even when DNS is temporarily unavailable.
        TCPServer.server_bind(self)
        self.server_name, self.server_port = self.server_address[:2]
