import subprocess, re, sys, pathlib, time, logging

def test_version_banner():
    t0 = time.time()
    cmd = [sys.executable, "-m", "llm_local.orchestrator.core", "--version"]
    out = subprocess.check_output(cmd, text=True).strip()
    runtime = time.time() - t0
    logging.debug("Banner: %s  (%.2fs)", out, runtime)
    pattern = r"^llm_local orchestrator 0\.1\.0 \([0-9a-f]{7}|dev\)$"
    assert re.match(pattern, out) and runtime < 1.0

def test_version_file_consistency():
    init_file = pathlib.Path("llm_local/__init__.py").read_text()
    py_ver = re.search(r'version\s*=\s*"([^"]+)"',
                       pathlib.Path("pyproject.toml").read_text()).group(1)
    pkg_ver = re.search(r'__version__\s*=\s*"([^"]+)"', init_file).group(1)
    assert pkg_ver == py_ver
