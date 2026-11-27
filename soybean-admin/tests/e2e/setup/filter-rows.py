"""Populate the dedicated SQLite smoke database and remove this run's rows afterwards."""
import sqlite3
import sys
from pathlib import Path

action, filename, marker = sys.argv[1:]
with sqlite3.connect(Path(filename).resolve().as_uri() + "?mode=rw", uri=True) as db:
    if action == "seed":
        for suffix in ("match", "other"):
            label = f"{marker}-{suffix}"
            db.execute(
                "INSERT INTO device (uuid, rustdesk_id, hostname, username) VALUES (?, ?, ?, ?)",
                (label, label, label, marker),
            )
            db.execute(
                "INSERT INTO audit (uuid, rustdesk_id, conn_id, type) VALUES (?, ?, 5, 0)",
                (label, label),
            )
    else:
        labels = (marker + "-match", marker + "-other")
        db.execute("DELETE FROM audit WHERE uuid IN (?, ?)", labels)
        db.execute("DELETE FROM device WHERE uuid IN (?, ?)", labels)
