#!/usr/bin/env python3
"""
Link check script for repo documentation (excludes docs/7_archive), returns non-zero when missing links exceed threshold.
"""
import os,re,sys
from collections import defaultdict

THRESHOLD=300

links=[]
for root,dirs,files in os.walk('.'):
    if root.startswith('./docs/7_archive') or root.startswith('./.git'):
        continue
    for f in files:
        if f.endswith('.md'):
            path=os.path.join(root,f)
            try:
                with open(path,'r',encoding='utf-8') as fh:
                    txt=fh.read()
            except Exception:
                continue
            for m in re.findall(r"\[[^\]]+\]\(([^)]+)\)", txt):
                if m.startswith('http') or m.startswith('mailto:') or m.startswith('#'):
                    continue
                links.append((path,m))
missing = defaultdict(list)
for src,link in links:
    target=link.split('#',1)[0]
    if target=='' or target.startswith('/'):
        continue
    tgt=os.path.normpath(os.path.join(os.path.dirname(src), target))
    if not os.path.exists(tgt):
        missing[target].append(src)

count = sum(len(v) for v in missing.values())
print(f"Missing links (active docs): {count}")
if count > THRESHOLD:
    print(f"Missing links {count} exceeds threshold {THRESHOLD}")
    # print top targets
    from collections import Counter
    cnt=Counter({k:len(v) for k,v in missing.items()})
    for t,n in cnt.most_common(20):
        print(f"{t}: {n}")
    sys.exit(1)
else:
    print('OK: missing links within threshold')
    sys.exit(0)
