from fastmcp import FastMCP
mcp = FastMCP("test")
app = mcp.http_app()
for route in app.routes:
    print(f"Route: {route.path}")
    if hasattr(route, "routes"):
        for subroute in route.routes:
            print(f"  Subroute: {subroute.path}")
