import yaml

with open('kubeai-config.yaml', 'r') as f:
    cm = yaml.safe_load(f)

system_yaml_str = cm['data']['system.yaml']
system_config = yaml.safe_load(system_yaml_str)

# Add hostPID to axera-npu profiles
if 'resourceProfiles' in system_config:
    if 'axera-npu' in system_config['resourceProfiles']:
        system_config['resourceProfiles']['axera-npu']['hostPID'] = True
    if 'axera-npu-4b' in system_config['resourceProfiles']:
        system_config['resourceProfiles']['axera-npu-4b']['hostPID'] = True

# Update image tag
if 'modelServers' in system_config and 'OLlama' in system_config['modelServers']:
     system_config['modelServers']['OLlama']['images']['axera-npu'] = 'localhost:5000/fluxibri-axera-worker:3b532c836-axera-tokenizer'

cm['data']['system.yaml'] = yaml.dump(system_config)

with open('kubeai-config-updated.yaml', 'w') as f:
    yaml.dump(cm, f)
