import json, logging, os
from redis import Redis

def generate(prompt: str) -> str:
    return f"[Phi-3 stub] {prompt}"

class Worker:
    """Winziger Wrapper für Tests oder spätere CLI-Aufrufe."""
    def generate(self, prompt: str) -> str:
        return generate(prompt)

def main() -> None:
    r = Redis.from_url(os.getenv("REDIS_URL", "redis://localhost:6379/0"))
    logging.basicConfig(level=logging.INFO)  
    logging.info("small-phi worker online")
    while True:
        _, raw = r.blpop("jobs.small")                    # blockierend
        job = json.loads(raw)
        out = generate(job["prompt"])
        r.set(f"result:{job['id']}", out, ex=300)

if __name__ == "__main__":
    main()
