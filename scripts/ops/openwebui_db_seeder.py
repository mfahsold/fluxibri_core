#!/usr/bin/env python3
"""
Open WebUI DB seeder - idempotently merge seed JSON into the Open WebUI sqlite config table
Usage: python3 openwebui_db_seeder.py /tmp/seed.json /data/webui.db
"""
import argparse
import json
import sqlite3
import sys
import os


def deep_merge(a: dict, b: dict):
    for k, v in b.items():
        if isinstance(v, dict) and isinstance(a.get(k), dict):
            deep_merge(a[k], v)
        else:
            a[k] = v


def seed_models(cur, models):
    import uuid
    for m in models:
        name = m.get('name')
        if not name:
            print('Skipping model without name')
            continue
        meta = json.dumps(m.get('meta', {}))
        params = json.dumps(m.get('params', {}))
        # Check if exists
        cur.execute('SELECT id FROM model WHERE name=?', (name,))
        row = cur.fetchone()
        if row:
            model_id = row[0]
            print(f'Updating model: {name} (id={model_id})')
            cur.execute('UPDATE model SET meta=?, params=?, updated_at=CURRENT_TIMESTAMP, is_active=1 WHERE id=?', (meta, params, model_id))
        else:
            model_id = str(uuid.uuid4())
            print(f'Inserting model: {name} (id={model_id})')
            cur.execute('INSERT INTO model (id, user_id, base_model_id, name, meta, params, created_at, updated_at, is_active) VALUES (?, ?, ?, ?, ?, ?, strftime("%s", "now"), strftime("%s", "now"), 1)', (model_id, None, None, name, meta, params))
    return


def main():
    parser = argparse.ArgumentParser(description='Seed Open WebUI configuration')
    parser.add_argument('seed_file', help='Path to seed JSON file')
    parser.add_argument('db_file', help='Path to webui.db')
    args = parser.parse_args()

    if not os.path.exists(args.seed_file):
        print(f'Seed file not found: {args.seed_file}', file=sys.stderr)
        sys.exit(1)

    seed = json.loads(open(args.seed_file, 'r').read())

    if not os.path.exists(args.db_file):
        print(f'DB file not found: {args.db_file} - creating database')

    conn = sqlite3.connect(args.db_file)
    cur = conn.cursor()
    cur.execute("CREATE TABLE IF NOT EXISTS config (id INTEGER PRIMARY KEY, data JSON, version INTEGER DEFAULT 0, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)")
    conn.commit()

    cur.execute('SELECT data FROM config WHERE id=1')
    row = cur.fetchone()
    if row and row[0]:
        try:
            current = json.loads(row[0])
        except Exception:
            current = {}
    else:
        current = {}

    deep_merge(current, seed)
    new_json = json.dumps(current)

    if row and row[0] == new_json:
        print('No changes required')
    else:
        if row:
            cur.execute('UPDATE config SET data=?, version=version+1, updated_at=CURRENT_TIMESTAMP WHERE id=1', (new_json,))
        else:
            cur.execute('INSERT INTO config (id, data, version) VALUES (1, ?, 1)', (new_json,))
        conn.commit()
        print('Config written to database')

        # handle model seeds
        if 'models' in seed and isinstance(seed['models'], list):
            cur.execute('CREATE TABLE IF NOT EXISTS model (id TEXT PRIMARY KEY, user_id TEXT, base_model_id TEXT, name TEXT, meta TEXT, params TEXT, created_at INTEGER, updated_at INTEGER, access_control JSON, is_active BOOLEAN DEFAULT 1)')
            seed_models(cur, seed['models'])
            conn.commit()
    conn.close()


if __name__ == '__main__':
    main()
