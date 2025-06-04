import subprocess
import sys

def test_prompt_composer_cli():
    result = subprocess.run(
        [sys.executable, "-m", "llm_local.prompt_composer.cli", "Hallo", "Welt"],
        capture_output=True,
        text=True,
    )
    assert result.returncode == 0
    filtered = "\n".join(
        line for line in result.stdout.splitlines()
        if not line.startswith("[prom_exporter]")
    )
    assert filtered.strip().startswith("HALLO WELT")