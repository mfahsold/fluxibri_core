cat << 'EOF' > cleanup_and_rebase.sh
#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"
require_sudo
sudo chown -R $(whoami):$(whoami) .
git rm -r --cached registry-data      # 2)
rm -rf registry-data
grep -qxF "registry-data/" .gitignore || echo "registry-data/" >> .gitignore
git add .gitignore
git commit -m "chore: remove registry-data and ignore it"
git fetch --all --prune               # 3)
git clean -xfd -e third_party/llama.cpp/
git reset --hard
if git show-ref --verify --quiet refs/heads/main; then git checkout main; else git checkout -b main origin/main; fi  # 4)
git fetch origin
git rebase origin/main
# 5)
for b in $(git branch --merged main | egrep -v '(^\*| main$)'); do git branch -d "$b"; done
for b in $(git branch | egrep -v '(^\*| main$)'); do git branch -D "$b"; done
git fetch origin --prune
for rb in $(git branch -r | grep origin/ | grep -vE 'origin/(HEAD|main)'); do
  remote="${rb#origin/}"
  git push origin --delete "$remote" || echo "→ $remote bereits weg"
done
git gc --prune=now                    # 6)
git push -u origin main
EOF

chmod +x cleanup_and_rebase.sh
