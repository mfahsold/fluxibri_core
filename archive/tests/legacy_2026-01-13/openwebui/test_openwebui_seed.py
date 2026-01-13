import json
import os


def load_json(path):
    with open(path, 'r') as f:
        return json.load(f)


def test_seed_json_contains_raptor_mini():
    repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
    seed_path = os.path.join(repo_root, 'deploy', 'k3s', 'bases', 'openwebui', 'openwebui-config-seed.json')
    assert os.path.exists(seed_path), f"Seed file not found: {seed_path}"
    seed = load_json(seed_path)
    models = seed.get('models', [])
    assert any(m.get('name') == 'raptor-mini' for m in models), "raptor-mini not found in seed models"


def test_default_config_includes_raptor_mini():
    repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
    cfg_path = os.path.join(repo_root, 'deploy', 'configs', 'open-webui-config.json')
    assert os.path.exists(cfg_path), f"Open WebUI config not found: {cfg_path}"
    cfg = load_json(cfg_path)
    default_models = cfg.get('ui', {}).get('default_models', [])
    assert 'raptor-mini' in default_models, "raptor-mini not in open-webui default models"
