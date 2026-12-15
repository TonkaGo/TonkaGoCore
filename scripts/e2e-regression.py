#!/usr/bin/env python3
# E2E regression round against a running dev instance (stdlib only).
# Prerequisite: admin test user exists (created by the run wrapper):
#   docker exec -e TONKAGO_USER_PASSWORD=<strong-test-password> <app> /app/tonkago user create e2e-runner e2e-runner@tonkago.local "E2E Runner" --admin
# Covers: login, settings defaults, cron schedules, tab persistence,
# page language inheritance + publish render, object roundtrip,
# asset folder/upload/thumb gating, public relations regression.
# Cleans up everything it creates (API deletes + pre-clean of leftovers).
import json
import subprocess
import urllib.request
import urllib.error
import http.cookiejar

BASE = "http://127.0.0.1:8080/admin/api/v1"
PUBLIC = "http://127.0.0.1:8080"
USER = "e2e-runner"
PASSWORD = "Zebra-Wolke-77-Santos!"
TS = str(int(__import__("time").time()))[-6:]

cj = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))
failures = []


def check(label, cond, detail=""):
    status = "PASS" if cond else "FAIL"
    print(f"[{status}] {label}" + (f" :: {detail}" if detail and not cond else ""))
    if not cond:
        failures.append(label)


def req(method, path, body=None, csrf=None, raw=None, headers=None):
    url = BASE + path
    data = raw
    hdrs = dict(headers or {})
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    if csrf:
        hdrs["X-CSRF-Token"] = csrf
    r = urllib.request.Request(url, data=data, method=method, headers=hdrs)
    try:
        with opener.open(r, timeout=20) as resp:
            payload = resp.read()
            if not payload:
                return resp.status, None
            try:
                return resp.status, json.loads(payload)
            except Exception:
                return resp.status, {"_bytes": len(payload)}
    except urllib.error.HTTPError as e:
        payload = e.read()
        try:
            parsed = json.loads(payload)
        except Exception:
            parsed = payload.decode("utf-8", "replace")[:300]
        return e.code, parsed


def pub(path):
    try:
        with urllib.request.urlopen(PUBLIC + path, timeout=15) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")[:300]


# --- login ---
code, session = req("POST", "/auth/login", {"username": USER, "password": PASSWORD})
check("login e2e-runner", code == 200, f"{code} {session}")
code, me = req("GET", "/auth/me")
csrf = me.get("csrf_token") if isinstance(me, dict) else None
check("auth/me token", code == 200 and bool(csrf), f"{code}")

def psql(sql):
    subprocess.run(["docker", "exec", "tonkago-postgres-1", "psql", "-U", "tonkago", "-d", "tonkago", "-c", sql],
                   capture_output=True, text=True)


# Remove leftovers of a previously crashed run.
psql("DELETE FROM documents WHERE key LIKE 'e2e-%'; DELETE FROM objects WHERE key LIKE 'e2e-%'; "
     "DELETE FROM assets WHERE filename = 'e2e.png'; DELETE FROM assets WHERE filename LIKE 'E2E Regression%';")

created = {"documents": [], "objects": [], "assets": []}

# --- settings defaults: keep_steps = 10 ---
code, settings = req("GET", "/settings")
values = {row["key"]: row.get("value") for row in settings} if isinstance(settings, list) else {}
for kind in ("documents", "assets", "objects"):
    check(f"settings keep_steps_{kind}=10", values.get(f"versions.keep_steps_{kind}") == 10, f"got {values.get(f'versions.keep_steps_{kind}')!r}")

# --- cron schedules registered ---
code, schedules = req("GET", "/jobs/schedules")
names = [job.get("name") for job in schedules] if isinstance(schedules, list) else []
for expected in ("core:newsletter-dispatch", "core:schedule-dispatch", "core:version-cleanup",
                 "core:editlock-janitor", "core:formlimit-cleanup", "core:loginattempt-cleanup"):
    check(f"cron job {expected}", expected in names, f"names={names}")

# --- tabs persistence roundtrip ---
code, _ = req("PUT", "/auth/me/tabs", {"tabs": [{"kind": "settings", "ref": 0, "title": "Settings"}], "active": "settings:0", "persist_tabs": True}, csrf)
check("PUT tabs persist on", code == 200, f"{code}")
code, me2 = req("GET", "/auth/me")
user2 = me2.get("user") if isinstance(me2, dict) else {}
check("tabs persisted", isinstance(user2, dict) and user2.get("persist_tabs") is True and len(user2.get("open_tabs") or []) == 1,
      f"{user2.get('persist_tabs') if isinstance(user2, dict) else user2}")
code, _ = req("PUT", "/auth/me/tabs", {"tabs": [], "active": None, "persist_tabs": False}, csrf)
code, me3 = req("GET", "/auth/me")
user3 = me3.get("user") if isinstance(me3, dict) else {}
check("tabs persist off clears", isinstance(user3, dict) and user3.get("persist_tabs") is False and not user3.get("open_tabs"),
      f"{user3.get('persist_tabs') if isinstance(user3, dict) else user3}")

# --- pages: language inheritance + publish render ---
code, sites = req("GET", "/documents/sites")
site_default = sites[0].get("default_language") if isinstance(sites, list) and sites else "de"
code, child = req("POST", "/documents", {
    "site_id": 1, "parent_id": 2, "key": f"e2e-child-{TS}", "type": "page",
    "template": "site/pages/default.html", "seo_title": "E2E Child", "nav_name": "E2E Child",
}, csrf)
check("create child under /home/en", code in (200, 201) and isinstance(child, dict) and child.get("id"), f"{code} {child}")
if isinstance(child, dict) and child.get("id"):
    created["documents"].append(child["id"])
    check("child inherits en", child.get("language") == "en", f"language={child.get('language')!r}")
    code, published = req("POST", f"/documents/{child['id']}/publish", {
        "editables": [{"name": "headline", "type": "input", "data": {"text": "E2E Inherited Title"}}],
    }, csrf)
    check("publish child", code == 200, f"{code} {published}")
    code, html = pub(f"{child.get('path')}?probe=e2e1")
    check("child public render", code == 200 and "E2E Inherited Title" in html, f"http={code} title={'E2E Inherited Title' in html}")

code, root = req("POST", "/documents", {
    "site_id": 1, "parent_id": None, "key": f"e2e-root-{TS}", "type": "page",
    "template": "site/pages/default.html", "seo_title": "E2E Root", "nav_name": "E2E Root",
}, csrf)
check("create root page", code in (200, 201) and isinstance(root, dict) and root.get("id"), f"{code} {root}")
if isinstance(root, dict) and root.get("id"):
    created["documents"].append(root["id"])
    check("root uses site default language", root.get("language") == site_default,
          f"language={root.get('language')!r} site_default={site_default!r}")

# --- objects: newsletter_campaign roundtrip ---
code, classes = req("GET", "/classes")
campaign_class = None
if isinstance(classes, list):
    for entry in classes:
        if entry.get("key") == "newsletter_campaign":
            campaign_class = entry
            break
check("newsletter_campaign class exists", campaign_class is not None, f"{code}")
obj = None
if campaign_class:
    code, obj = req("POST", "/objects", {
        "kind": "object", "key": f"e2e-campaign-{TS}", "class": "newsletter_campaign", "parent_id": None,
        "data": {"campaign_id": 999001, "status": "paused", "subject": "E2E"},
    }, csrf)
    check("create newsletter_campaign object", code in (200, 201) and isinstance(obj, dict) and obj.get("id"), f"{code} {obj}")
    if isinstance(obj, dict) and obj.get("id"):
        created["objects"].append(obj["id"])
        code, fetched = req("GET", f"/objects/{obj['id']}")
        data = ((fetched or {}).get("object") or {}).get("data") or {}
        check("object roundtrip data", code == 200 and int(data.get("campaign_id", 0)) == 999001 and data.get("status") == "paused",
              f"{code} {data}")

# --- assets: folder + upload + content + public thumb ---
code, folder = req("POST", "/assets", {"kind": "folder", "filename": f"E2E Regression {TS}", "parent_id": None}, csrf)
check("create asset folder", code in (200, 201) and isinstance(folder, dict) and folder.get("id"), f"{code} {folder}")
folder_id = folder.get("id") if isinstance(folder, dict) else None
if folder_id:
    created["assets"].append(folder_id)
    import struct, zlib

    def _chunk(typ, data):
        return struct.pack(">I", len(data)) + typ + data + struct.pack(">I", zlib.crc32(typ + data) & 0xFFFFFFFF)

    _raw = b"".join(b"\x00" + b"\x80\x80\x80" * 16 for _ in range(16))
    png = (b"\x89PNG\r\n\x1a\n" + _chunk(b"IHDR", struct.pack(">IIBBBBB", 16, 16, 8, 2, 0, 0, 0))
           + _chunk(b"IDAT", zlib.compress(_raw)) + _chunk(b"IEND", b""))
    boundary = "----e2eBoundary7MA4YWxkTrZu0gW"
    body = b""
    body += f"--{boundary}\r\nContent-Disposition: form-data; name=\"parent_id\"\r\n\r\n{folder_id}\r\n".encode()
    body += f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"e2e.png\"\r\nContent-Type: image/png\r\n\r\n".encode() + png + b"\r\n"
    body += f"--{boundary}--\r\n".encode()
    code, asset = req("POST", "/assets/upload", raw=body, csrf=csrf,
                      headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})
    check("upload png", code in (200, 201) and isinstance(asset, dict) and asset.get("id"), f"{code} {asset}")
    if isinstance(asset, dict) and asset.get("id"):
        created["assets"].append(asset["id"])
        code, content = req("GET", f"/assets/{asset['id']}/content")
        check("asset content via api json/text", code == 200, f"{code}")
        try:
            with urllib.request.urlopen(PUBLIC + f"/thumb/thumb/{asset['id']}", timeout=15) as r:
                pub_code = r.status
        except Exception as e:
            pub_code = getattr(e, "code", str(e))
        # Public thumbs require a published reference (security gate);
        # the admin thumb route serves the fresh upload immediately.
        check("public thumb gated without reference", pub_code == 404, f"{pub_code}")
        code, thumb = req("GET", f"/assets/{asset['id']}/thumb/thumb")
        check("admin thumb", code == 200, f"{code}")

# --- public relations regression (no backend list) ---
code, html = pub("/ssr-test?probe=e2e9")
rel_idx = html.find("<h3>Relationen</h3>")
rel_slice = html[rel_idx:rel_idx + 300] if rel_idx >= 0 else ""
check("relations section has no backend list", rel_idx >= 0 and "<li><a href=" not in rel_slice, rel_slice[:160])
check("slider still renders", "tonkago-slider" in html)

# --- cleanup ---
for doc_id in created["documents"]:
    req("DELETE", f"/documents/{doc_id}", csrf=csrf)
for obj_id in created["objects"]:
    req("DELETE", f"/objects/{obj_id}", csrf=csrf)
for asset_id in reversed(created["assets"]):
    req("DELETE", f"/assets/{asset_id}", csrf=csrf)
print("cleanup done:", created)

print("\nFAILURES:", failures if failures else "none")
raise SystemExit(1 if failures else 0)
