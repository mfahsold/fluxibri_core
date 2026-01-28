import httpx
import httpx_sse

url = "http://mcp-memory.default.svc.cluster.local/sse"
with httpx.stream("GET", url) as response:
    with httpx_sse.connect_sse(response) as event_source:
        for event in event_source.iter_sse():
            print(f"Event: {event.event}")
            print(f"Data: {event.data}")
            break # Just need the first event (endpoint)
