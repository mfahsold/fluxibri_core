#!/usr/bin/env python3
"""
Basic front-matter validator: ensures each .md (excluding docs/7_archive) has 'title' and 'updated' fields.
Exits non-zero if any files are missing fields.
"""
import os,sys,re
missing_title=[]
missing_updated=[]
for root,dirs,files in os.walk('.'):
    if root.startswith('./docs/7_archive') or root.startswith('./.git'):
        continue
    for f in files:
        if not f.endswith('.md'):
            continue
        path=os.path.join(root,f)
        try:
            with open(path,'r',encoding='utf-8') as fh:
                txt=fh.read()
        except Exception:
            continue
        if txt.startswith('---'):
            block = txt.split('---',2)[1]
            if 'title:' not in block:
                missing_title.append(path)
            if 'updated:' not in block:
                missing_updated.append(path)
        else:
            missing_title.append(path)
            missing_updated.append(path)

for m in missing_title[:20]:
    print('Missing title in', m)
for u in missing_updated[:20]:
    print('Missing updated in', u)

if missing_title or missing_updated:
    print(f"Summary: {len(missing_title)} files missing title, {len(missing_updated)} missing updated")
    sys.exit(1)
else:
    print('OK: front-matter checks passed')
    sys.exit(0)
