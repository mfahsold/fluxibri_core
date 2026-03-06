import sqlite3
import json
import os
import sys

# Get CSS and JS
dir_path = os.path.dirname(os.path.realpath(__file__))
with open(os.path.join(dir_path, "open-webui-custom.js"), "r") as f:
    custom_js = f.read()
with open(os.path.join(dir_path, "open-webui-custom.css"), "r") as f:
    custom_css = f.read()

# WebUI db path: override with WEBUI_DB_PATH env var if needed
# Default: works when run via 'docker exec' inside the container
db_path = os.environ.get(
    "WEBUI_DB_PATH",
    "/app/backend/data/webui.db"
)

if not os.path.exists(db_path):
    print(f"Error: {db_path} does not exist.")
    sys.exit(1)

# Connect to db
try:
    conn = sqlite3.connect(db_path)
    cur = conn.cursor()
    
    # Read existing config
    cur.execute("SELECT data FROM config WHERE id = 1")
    row = cur.fetchone()
    if row:
        data = json.loads(row[0])
        print("Existing config:", data.keys())
        if "ui" not in data:
            data["ui"] = {}
        
        # Inject CSS and JS
        data["ui"]["custom_css"] = custom_css
        data["ui"]["custom_js"] = custom_js
        data["ui"]["app_name"] = "Fluxibri AI"
        
        # Save back
        updated_data = json.dumps(data)
        cur.execute("UPDATE config SET data = ? WHERE id = 1", (updated_data,))
        conn.commit()
        print("Database updated successfully.")
    else:
        print("No existing config row found.")
except Exception as e:
    print(f"Error accessing DB: {e}")
finally:
    if 'conn' in locals():
        conn.close()
