"""Checksum manifests, portal release-manifest.json, whats-new, and Pages artifact checks."""

from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

from lib.release_constants import (
    DEFAULT_STANDARDS,
    DESKTOP_REQUIRED,
    LEGACY_REPOSITORIES,
    MANIFEST,
    RELEASE_MANIFEST,
    REPOSITORY,
    REQUIRED,
    active_release_set,
    exact_files,
    release_scope,
    release_version,
    require,
    run,
    sha256,
    version,
)


def parse_manifest(content, *, expected_names=REQUIRED):
    lines = content.splitlines()
    require(len(lines) == len(expected_names), "Checksum manifest has the wrong number of entries")
    entries = {}
    for line in lines:
        match = re.fullmatch(r"([0-9a-f]{64})  ([A-Za-z0-9._-]+)", line)
        require(match is not None, "Malformed checksum manifest line")
        digest, name = match.groups()
        require(name in expected_names and name not in entries, "Unexpected/duplicate checksum entry")
        entries[name] = digest
    require(set(entries) == expected_names, "Incomplete checksum manifest")
    return entries


def verify(directory, trusted_manifest, *, release_manifest_path=None, scope=None):
    _, active_required = active_release_set(scope)
    content = trusted_manifest.read_text(encoding="ascii")
    expected = parse_manifest(content, expected_names=active_required)
    expected_set = active_required | {MANIFEST}
    if release_manifest_path is not None:
        expected_set = expected_set | {RELEASE_MANIFEST}
    exact_files(directory, expected_set)
    require((directory / MANIFEST).read_bytes() == trusted_manifest.read_bytes(),
            "Downloaded checksum manifest differs from validated manifest")
    for name, digest in expected.items():
        require(sha256(directory / name) == digest, f"SHA256 mismatch: {name}")
    if release_manifest_path is not None:
        trusted_bytes = release_manifest_path.read_bytes()
        require((directory / RELEASE_MANIFEST).read_bytes() == trusted_bytes,
                "Downloaded release-manifest.json differs from validated manifest")
        validate_release_manifest(json.loads(trusted_bytes.decode("utf-8")))


def remote(path, *, require_release_manifest=False, scope=None):
    _, active_required = active_release_set(scope)
    assets = json.loads(path.read_text(encoding="utf-8"))["assets"]
    names = [asset["name"] for asset in assets]
    require(len(names) == len(set(names)), "Remote release has duplicate asset names")
    base_expected = active_required | {MANIFEST}
    with_portal_manifest = base_expected | {RELEASE_MANIFEST}
    if require_release_manifest:
        require(set(names) == with_portal_manifest,
                "Remote release is missing release-manifest.json or has unexpected assets")
    else:
        require(set(names) in (base_expected, with_portal_manifest),
                "Remote release has missing, duplicate or unexpected assets")


def standards_metadata(root=None):
    base = (root or Path(__file__).resolve().parents[2]) / "app/resources/standards-2026-provenance.json"
    standards = dict(DEFAULT_STANDARDS)
    if base.is_file():
        provenance = json.loads(base.read_text(encoding="utf-8"))
        for source in provenance.get("sources", ()):
            label = source.get("version", "")
            if label.startswith("BECdb_v13_2026"):
                date_suffix = label.split("(", 1)[1].rstrip(")") if "(" in label else "2026"
                standards["becVersion"] = f"BECdb v13 ({date_suffix})"
            elif label.startswith("BCPlantTaxa_v19"):
                date_suffix = label.split("(", 1)[1].rstrip(")") if "(" in label else "2026"
                standards["taxonomyVersion"] = f"BCPlantTaxonomy v19 ({date_suffix})"
    return standards


def normalize_legacy_manifest(doc, repository=REPOSITORY):
    if not isinstance(doc, dict):
        return doc
    raw_repo = doc.get("repository")
    if not isinstance(raw_repo, str) or raw_repo not in LEGACY_REPOSITORIES:
        return doc
    legacy_prefixes = tuple(f"https://github.com/{legacy}/releases/download/"
                            for legacy in LEGACY_REPOSITORIES)
    canonical_prefix = f"https://github.com/{repository}/releases/download/"

    def rewrite_url(value):
        if not isinstance(value, str):
            return value
        for prefix in legacy_prefixes:
            if value.startswith(prefix):
                return canonical_prefix + value[len(prefix):]
        return value

    normalized = dict(doc)
    normalized["repository"] = repository
    channels = doc.get("channels")
    if isinstance(channels, dict):
        new_channels = {}
        for ch_name, entry in channels.items():
            if isinstance(entry, dict):
                ch_copy = dict(entry)
                if "sha256sumsUrl" in ch_copy:
                    ch_copy["sha256sumsUrl"] = rewrite_url(ch_copy["sha256sumsUrl"])
                if isinstance(ch_copy.get("assets"), list):
                    new_assets = []
                    for asset in ch_copy["assets"]:
                        if isinstance(asset, dict):
                            a_copy = dict(asset)
                            if "url" in a_copy:
                                a_copy["url"] = rewrite_url(a_copy["url"])
                            new_assets.append(a_copy)
                        else:
                            new_assets.append(asset)
                    ch_copy["assets"] = new_assets
                new_channels[ch_name] = ch_copy
            else:
                new_channels[ch_name] = entry
        normalized["channels"] = new_channels
    return normalized


def validate_download_url(url, name, tag, repository=REPOSITORY):
    require(isinstance(url, str) and "?" not in url and "#" not in url,
            f"Invalid download URL for {name}")
    expected = f"https://github.com/{repository}/releases/download/{tag}/{name}"
    require(url == expected, f"Unexpected download URL for {name}: {url} != {expected}")
    return url


def validate_channel_entry(entry, channel_name, repository=REPOSITORY):
    require(isinstance(entry, dict), f"Channel {channel_name} must be an object or null")
    full_ver = entry.get("version")
    require(isinstance(full_ver, str), f"Channel {channel_name} is missing version")
    normalized, _ = version(full_ver)
    require(normalized == full_ver, f"Channel {channel_name} version must not carry leading v")
    tag = entry.get("tag")
    require(tag == f"v{full_ver}", f"Channel {channel_name} tag must match v{full_ver}")
    published_at = entry.get("publishedAt")
    require(isinstance(published_at, str) and re.fullmatch(
        r"\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)?", published_at) is not None,
        f"Channel {channel_name} has invalid ISO-8601 publishedAt")
    prerelease = entry.get("prerelease")
    expected_prerelease = channel_name == "preview"
    require(type(prerelease) is bool and prerelease is expected_prerelease,
            f"Channel {channel_name} prerelease must be {expected_prerelease}")
    require(type(entry.get("unsignedNotice")) is bool,
            f"Channel {channel_name} unsignedNotice must be boolean")
    validate_download_url(entry.get("sha256sumsUrl"), MANIFEST, tag, repository)
    standards = entry.get("standards")
    require(isinstance(standards, dict), f"Channel {channel_name} standards must be an object")
    for key in ("becVersion", "taxonomyVersion", "lmh25Edition"):
        require(isinstance(standards.get(key), str) and len(standards[key].strip()) > 0,
                f"Channel {channel_name} standards.{key} must be a non-empty string")
    assets = entry.get("assets")
    require(isinstance(assets, list) and len(assets) > 0,
            f"Channel {channel_name} assets must be a non-empty list")
    # Legacy desktop-only manifests contain DESKTOP_REQUIRED + SHA256SUMS.txt;
    # unified monorepo releases additionally attach vpro-r-sdk.tar.gz.
    allowed_names = REQUIRED | {MANIFEST}
    seen = set()
    for asset in assets:
        require(isinstance(asset, dict), f"Channel {channel_name} contains malformed asset")
        name = asset.get("name")
        require(isinstance(name, str) and name in allowed_names and name not in seen,
                f"Channel {channel_name} contains unexpected or duplicate asset: {name!r}")
        seen.add(name)
        validate_download_url(asset.get("url"), name, tag, repository)
        digest = asset.get("sha256")
        require(isinstance(digest, str) and re.fullmatch(r"[0-9a-f]{64}", digest) is not None,
                f"Channel {channel_name} asset {name} has invalid sha256")
        size_bytes = asset.get("sizeBytes")
        require(type(size_bytes) is int and size_bytes > 0,
                f"Channel {channel_name} asset {name} has invalid sizeBytes")
    require(DESKTOP_REQUIRED.issubset(seen),
            f"Channel {channel_name} is missing required desktop release assets")


def validate_release_manifest(doc, *, repository=REPOSITORY):
    require(isinstance(doc, dict), "Release manifest must be a JSON object")
    require(set(doc) == {"schemaVersion", "repository", "defaultChannel", "channels"},
            "Unexpected top-level keys in release-manifest.json")
    require(type(doc.get("schemaVersion")) is int and doc["schemaVersion"] == 1,
            "Unsupported release-manifest.json schemaVersion")
    require(doc.get("repository") == repository,
            f"Unexpected release-manifest.json repository: {doc.get('repository')!r}")
    require(doc.get("defaultChannel") in ("stable", "preview"),
            "defaultChannel must be 'stable' or 'preview'")
    channels = doc.get("channels")
    require(isinstance(channels, dict) and "stable" in channels and
            set(channels).issubset({"stable", "preview"}),
            "channels must contain 'stable' and optional 'preview' only")
    for channel_name in ("stable", "preview"):
        entry = channels.get(channel_name)
        if entry is not None:
            validate_channel_entry(entry, channel_name, doc["repository"])
    return doc


def release_manifest(directory, output, *, channel=None, published_at=None,
                     base_manifest=None, default_channel=None, root=None,
                     repository=REPOSITORY):
    full, _ = release_version("full")
    tag = f"v{full}"
    manifest_file = directory / MANIFEST
    require(manifest_file.is_file() and not manifest_file.is_symlink() and
            manifest_file.stat().st_size > 0, f"Missing validated {MANIFEST} in {directory}")
    expected_hashes = parse_manifest(manifest_file.read_text(encoding="ascii"),
                                     expected_names=REQUIRED)
    for name in REQUIRED:
        asset_path = directory / name
        require(asset_path.is_file() and not asset_path.is_symlink() and
                asset_path.stat().st_size > 0, f"Missing or empty release asset: {name}")
        require(sha256(asset_path) == expected_hashes[name],
                f"Asset {name} does not match {MANIFEST}")
    env_prerelease = os.environ.get("RELEASE_PRERELEASE", "").strip().lower()
    inferred_prerelease = env_prerelease == "true" or "-" in full.split("+", 1)[0]
    if channel is None:
        target_channel = "preview" if inferred_prerelease else "stable"
    else:
        require(channel in ("stable", "preview"), f"Unsupported release channel: {channel}")
        if channel == "stable":
            require(not inferred_prerelease,
                    "Prerelease version or RELEASE_PRERELEASE=true cannot publish to stable channel")
        target_channel = channel
    timestamp = published_at or os.environ.get("RELEASE_PUBLISHED_AT") or (
        datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    )
    doc = {
        "schemaVersion": 1,
        "repository": repository,
        "defaultChannel": "stable",
        "channels": {"stable": None, "preview": None},
    }
    if base_manifest is not None and base_manifest.is_file():
        raw_existing = json.loads(base_manifest.read_text(encoding="utf-8"))
        existing = validate_release_manifest(
            normalize_legacy_manifest(raw_existing, repository=repository),
            repository=repository,
        )
        doc["defaultChannel"] = existing["defaultChannel"]
        doc["channels"]["stable"] = existing["channels"].get("stable")
        doc["channels"]["preview"] = existing["channels"].get("preview")
    if default_channel is not None:
        require(default_channel in ("stable", "preview"), "Invalid default_channel")
        doc["defaultChannel"] = default_channel
    asset_names = sorted(REQUIRED | {MANIFEST})
    doc["channels"][target_channel] = {
        "tag": tag,
        "version": full,
        "publishedAt": timestamp,
        "prerelease": target_channel == "preview",
        "unsignedNotice": True,
        "sha256sumsUrl": f"https://github.com/{repository}/releases/download/{tag}/{MANIFEST}",
        "standards": standards_metadata(root),
        "assets": [
            {
                "name": name,
                "url": f"https://github.com/{repository}/releases/download/{tag}/{name}",
                "sha256": sha256(directory / name),
                "sizeBytes": (directory / name).stat().st_size,
            }
            for name in asset_names
        ],
    }
    validate_release_manifest(doc, repository=repository)
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8", newline="\n")
    return doc


def sync_release_manifest(output, *, base_manifest=None, releases_json=None,
                          asset_loader=None, repository=REPOSITORY, run_fn=run):
    default_channel = "stable"
    if base_manifest is not None and base_manifest.is_file():
        raw_existing = json.loads(base_manifest.read_text(encoding="utf-8"))
        existing = validate_release_manifest(
            normalize_legacy_manifest(raw_existing, repository=repository),
            repository=repository,
        )
        default_channel = existing["defaultChannel"]
    if releases_json is not None:
        releases = json.loads(releases_json.read_text(encoding="utf-8"))
    else:
        result = subprocess.run(
            ["gh", "api", f"repos/{repository}/releases?per_page=50"],
            check=True, capture_output=True, text=True,
        )
        releases = json.loads(result.stdout)
    require(isinstance(releases, list), "Expected GitHub releases JSON array")

    # Legacy desktop-only releases carry DESKTOP_REQUIRED; unified releases also carry R_SDK_ASSET.
    required_remote = DESKTOP_REQUIRED | {MANIFEST, RELEASE_MANIFEST}
    matched = {}
    for rel in releases:
        if not isinstance(rel, dict) or rel.get("draft") is not False:
            continue
        is_prerelease = rel.get("prerelease")
        if type(is_prerelease) is not bool:
            continue
        channel_name = "preview" if is_prerelease else "stable"
        if channel_name in matched:
            continue
        tag = rel.get("tag_name")
        assets = rel.get("assets")
        if not isinstance(tag, str) or not tag.startswith("v") or not isinstance(assets, list):
            continue
        asset_names = {a.get("name") for a in assets if isinstance(a, dict)}
        if not required_remote.issubset(asset_names):
            continue
        matched[channel_name] = tag
        if "stable" in matched and "preview" in matched:
            break

    doc = {
        "schemaVersion": 1,
        "repository": repository,
        "defaultChannel": default_channel,
        "channels": {"stable": None, "preview": None},
    }
    for channel_name, tag in matched.items():
        if asset_loader is not None:
            raw = asset_loader(tag, RELEASE_MANIFEST)
        else:
            with tempfile.TemporaryDirectory() as tmp:
                run_fn("gh", "release", "download", tag, "--repo", repository,
                       "--pattern", RELEASE_MANIFEST, "--dir", tmp)
                raw = (Path(tmp) / RELEASE_MANIFEST).read_text(encoding="utf-8")
        normalized_remote = normalize_legacy_manifest(json.loads(raw), repository=repository)
        remote_doc = validate_release_manifest(normalized_remote, repository=repository)
        entry = remote_doc["channels"].get(channel_name)
        require(entry is not None and entry.get("tag") == tag,
                f"Downloaded {RELEASE_MANIFEST} for {tag} is missing matching {channel_name} channel")
        doc["channels"][channel_name] = entry

    validate_release_manifest(doc, repository=repository)
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8", newline="\n")
    return doc


def validate_whats_new(root, *, scope=None):
    resolved_scope = release_scope(scope)
    if resolved_scope == "r-only":
        return
    full, numeric = release_version(resolved_scope)
    whats_new_path = root / "docs-src/whats_new.json"
    help_bundle_path = root / "app/resources/help_bundle.json"
    require(whats_new_path.is_file(), f"Missing {whats_new_path}")
    require(help_bundle_path.is_file(), f"Missing {help_bundle_path}")
    whats_new = json.loads(whats_new_path.read_text(encoding="utf-8"))
    require(isinstance(whats_new, list) and len(whats_new) >= 1 and isinstance(whats_new[0], dict),
            "docs-src/whats_new.json must contain at least one release entry object")
    latest = whats_new[0]
    latest_version = latest.get("version")
    require(latest_version in (full, numeric),
            f"docs-src/whats_new.json[0].version is {latest_version!r}, "
            f"expected {full!r} or {numeric!r} before tagging a desktop release")
    highlights = latest.get("highlights")
    require(isinstance(highlights, list) and len(highlights) >= 1 and
            all(isinstance(item, str) and item.strip() for item in highlights),
            "docs-src/whats_new.json[0].highlights must be a non-empty list of strings")
    bundle = json.loads(help_bundle_path.read_text(encoding="utf-8"))
    require(isinstance(bundle, dict) and bundle.get("whatsNew") == whats_new,
            "app/resources/help_bundle.json whatsNew is out of sync with docs-src/whats_new.json")


def wait_pages_artifact(
    *,
    artifact_id,
    artifact_name="github-pages",
    run_id=None,
    repository=None,
    attempts=20,
    interval_seconds=2.0,
    settle_seconds=3.0,
    fetcher=None,
    sleeper=time.sleep,
):
    raw_id = str(artifact_id or "").strip()
    require(raw_id.isdigit() and int(raw_id) > 0,
            f"Expected positive integer Pages artifact ID, got {artifact_id!r}")
    expected_id = int(raw_id)
    require(isinstance(artifact_name, str) and artifact_name.strip() == artifact_name and len(artifact_name) > 0,
            f"Invalid Pages artifact name: {artifact_name!r}")
    resolved_run_id = str(run_id if run_id is not None else os.environ.get("GITHUB_RUN_ID", "")).strip()
    require(resolved_run_id.isdigit() and int(resolved_run_id) > 0,
            f"Expected positive integer GITHUB_RUN_ID, got {resolved_run_id!r}")
    resolved_repo = repository or os.environ.get("GITHUB_REPOSITORY") or REPOSITORY
    require(type(attempts) is int and 1 <= attempts <= 60, "attempts must be between 1 and 60")
    require(interval_seconds >= 0 and settle_seconds >= 0, "sleep durations must be non-negative")

    endpoint = f"repos/{resolved_repo}/actions/runs/{resolved_run_id}/artifacts?name={artifact_name}&per_page=10"
    for attempt in range(1, attempts + 1):
        if fetcher is not None:
            payload = fetcher(endpoint)
        else:
            result = subprocess.run(
                ["gh", "api", endpoint],
                check=True, capture_output=True, text=True,
            )
            payload = json.loads(result.stdout)
        require(isinstance(payload, dict), "Malformed GitHub Actions artifacts payload")
        artifacts = payload.get("artifacts")
        require(isinstance(artifacts, list), "Malformed artifacts list in GitHub API response")
        for item in artifacts:
            if (
                isinstance(item, dict)
                and item.get("id") == expected_id
                and item.get("name") == artifact_name
                and item.get("expired") is False
            ):
                if settle_seconds > 0:
                    sleeper(settle_seconds)
                return item
        if attempt < attempts and interval_seconds > 0:
            sleeper(interval_seconds)
    raise ValueError(
        f"Timed out waiting for {artifact_name!r} artifact {expected_id} "
        f"in workflow run {resolved_run_id} after {attempts} attempt(s)"
    )
