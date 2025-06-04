import subprocess
import sys

def test_prompt_composer_cli():
    result = subprocess.run(
        [sys.executable, "-m", "llm_local.prompt_composer.cli", "Hallo", "Welt"],
        capture_output=True,
        text=True,
    )
    assert result.returncode == 0
    assert result.stdout.strip().startswith("HALLO WELT")
