#!/usr/bin/env python3
"""Package the native macOS runtime and public notices into a fresh directory."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import plistlib
import re
import shutil
import struct
import stat
import subprocess
import sys
import zipfile


PUBLIC_FILES = (
    "README.md", "README.ru.md", "LICENSE", "THIRD_PARTY_NOTICES.md",
    "LICENSES/Apache-2.0.txt", "LICENSES/BSD-3-Clause.txt",
    "LICENSES/LGPL-2.1.txt", "LICENSES/lz4-BSD-3-Clause.txt",
    "LICENSES/starlark-BSD-3-Clause.txt", "LICENSES/ebiten-NOTICE.md",
)
BUNDLE = "AgainROM.app/Contents"
# The ready mod of the package, beside the bundle, never inside it.
SHIPPED_MOD = ("main.star", "mod.toml", "settings.toml")
# The bundle carries its own notices: the player may move it away from the rest,
# and the starter's About page reads them there.
BUNDLE_NOTICES = tuple(name for name in PUBLIC_FILES if not name.startswith("README"))
# A signing identity turns on the Developer ID signature; the three notary
# values beside it turn on notarization. Without them the bundle is signed ad hoc.
IDENTITY = "MACOS_SIGNING_IDENTITY"
NOTARY = ("APPLE_ID", "APPLE_TEAM_ID", "APPLE_APP_PASSWORD")
INSTALL_ARCHIVES = {"main.res", "graphics.res", "scenario.res", "world.res", "movies.res"}


def run(arguments, cwd):
    result = subprocess.run(arguments, cwd=cwd, text=True, capture_output=True, check=False)
    if result.returncode:
        raise ValueError(f"Command failed: {arguments[0]}: {result.stderr.strip()}")
    return result.stdout.strip()


def fresh_output(value):
    output = Path(os.path.abspath(value))
    if os.path.lexists(output):
        raise ValueError("Output directory already exists; preserve it and choose a fresh path.")
    if not output.parent.is_dir():
        raise ValueError("Output parent must be an existing directory.")
    for directory in (output.parent, *output.parent.parents):
        if directory.is_symlink():
            raise ValueError("Output cannot traverse a symbolic link.")
        names = {entry.name.casefold() for entry in directory.iterdir() if entry.is_file()}
        if INSTALL_ARCHIVES <= names:
            raise ValueError("Output cannot be inside a game install.")
    return output


def icns(png):
    """An Apple icon file holding one 256 by 256 PNG, the project's own icon."""
    if png[:8] != b"\x89PNG\r\n\x1a\n" or png[16:24] != struct.pack(">II", 256, 256):
        raise ValueError("The application icon must be a 256 by 256 PNG.")
    element = b"ic08" + struct.pack(">I", len(png) + 8) + png
    return b"icns" + struct.pack(">I", len(element) + 8) + element


def info_plist(version):
    return plistlib.dumps({
        "CFBundleDevelopmentRegion": "en",
        "CFBundleExecutable": "starter",
        "CFBundleIconFile": "AgainROM",
        "CFBundleIdentifier": "com.github.againrom.engine",
        "CFBundleInfoDictionaryVersion": "6.0",
        "CFBundleName": "AgainROM",
        "CFBundlePackageType": "APPL",
        "CFBundleShortVersionString": version,
        "CFBundleVersion": version,
        "NSHighResolutionCapable": True,
    })


def sign(app, programs, environment):
    """Sign the nested programs, then the bundle; notarize when the notary values are there."""
    identity = environment.get(IDENTITY, "")
    options = ["--force", "--sign", identity or "-"]
    if identity:
        options += ["--options", "runtime", "--timestamp"]
    for name in programs:
        if name != "starter":
            run(["/usr/bin/codesign", *options, str(app / "Contents/MacOS" / name)], app.parent)
    run(["/usr/bin/codesign", *options, str(app)], app.parent)
    if not identity or not all(environment.get(name) for name in NOTARY):
        return "developer-id" if identity else "ad-hoc"
    upload = app.parent.parent / "notarize.zip"
    run(["/usr/bin/ditto", "-c", "-k", "--keepParent", str(app), str(upload)], app.parent)
    answer = run(["xcrun", "notarytool", "submit", str(upload), "--wait", "--apple-id", environment["APPLE_ID"],
                  "--team-id", environment["APPLE_TEAM_ID"], "--password", environment["APPLE_APP_PASSWORD"]], app.parent)
    upload.unlink()
    if "status: Accepted" not in answer:
        raise ValueError("Apple did not accept the application for notarization.")
    run(["xcrun", "stapler", "staple", str(app)], app.parent)
    return "notarized"


def binary_identity(binary, name, version, revision, arch):
    if binary.is_symlink() or not binary.is_file():
        raise ValueError(f"Missing regular executable: {binary}")
    # A tool without its own version names only the revision.
    expected = " ".join(filter(None, (name, version, revision[:12])))
    if run([str(binary), "-version"], binary.parent) != expected:
        raise ValueError(f"Unexpected source stamp or VERSION: {binary}")
    metadata = run(["go", "version", "-m", str(binary)], binary.parent).splitlines()
    header = re.search(r": (go\S+)$", metadata[0]) if metadata else None
    if header is None:
        raise ValueError(f"Cannot read Go build identity: {binary}")
    settings = {}
    for line in metadata[1:]:
        kind, _, value = line.strip().partition("\t")
        if kind == "build":
            key, separator, setting = value.partition("=")
            if separator:
                settings[key] = setting
    for key, value in {"GOOS": "darwin", "GOARCH": arch, "CGO_ENABLED": "1", "-trimpath": "true"}.items():
        if settings.get(key) != value:
            raise ValueError(f"Missing build setting {key}={value} in {binary}")
    return header.group(1)


def package(arguments):
    repository = Path(__file__).resolve().parent.parent
    version = (repository / "cmd/againrom/VERSION").read_text(encoding="utf-8").strip()
    starter_version = (repository / "cmd/starter/VERSION").read_text(encoding="utf-8").strip()
    if not re.fullmatch(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", arguments.tag) or arguments.tag != f"v{version}":
        raise ValueError("Tag must be vMAJOR.MINOR.PATCH and match cmd/againrom/VERSION.")
    head = run(["git", "rev-parse", "HEAD"], repository)
    if not re.fullmatch(r"[0-9a-f]{40}", arguments.revision) or arguments.revision != head:
        raise ValueError("Revision must be the exact checkout HEAD.")
    if run(["git", "status", "--porcelain", "--untracked-files=no"], repository):
        raise ValueError("Package source must have no tracked changes.")
    output = fresh_output(arguments.output_directory)
    native_arch = {"x86_64": "amd64", "arm64": "arm64"}.get(platform.machine())
    if sys.platform != "darwin" or native_arch != arguments.arch:
        raise ValueError("Packaging requires a native macOS host of the selected architecture.")
    binaries = Path(os.path.abspath(arguments.binaries_directory))
    versions = {"againrom": version, "starter": starter_version, "almtool": ""}
    go_versions = {
        binary_identity(binaries / name, name, program_version, arguments.revision, arguments.arch)
        for name, program_version in versions.items()
    }
    if len(go_versions) != 1:
        raise ValueError("The executables use different Go toolchains.")
    for name in PUBLIC_FILES:
        source = repository / name
        if source.is_symlink() or not source.is_file():
            raise ValueError(f"Missing regular public file: {name}")
    manifest = {
        "version": version, "starter_version": starter_version,
        "revision": arguments.revision, "tag": arguments.tag,
        "target": f"darwin/{arguments.arch}", "go": next(iter(go_versions)),
        "repository": "https://github.com/againrom/againrom-engine",
    }
    output.mkdir()
    stage = output / "againrom"
    (stage / "LICENSES").mkdir(parents=True)
    for name in PUBLIC_FILES:
        shutil.copyfile(repository / name, stage / name)
        (stage / name).chmod(0o644)
    (stage / "mods/killxp").mkdir(parents=True)
    for name in SHIPPED_MOD:
        shutil.copyfile(repository / "docs/mods/examples/killxp" / name, stage / "mods/killxp" / name)
        (stage / "mods/killxp" / name).chmod(0o644)
    app = stage / "AgainROM.app"
    (stage / BUNDLE / "MacOS").mkdir(parents=True)
    (stage / BUNDLE / "Resources/LICENSES").mkdir(parents=True)
    for name in BUNDLE_NOTICES:
        shutil.copyfile(repository / name, stage / BUNDLE / "Resources" / name)
    for name in versions:
        shutil.copyfile(binaries / name, stage / BUNDLE / "MacOS" / name)
        (stage / BUNDLE / "MacOS" / name).chmod(0o755)
        # The command-line names stay where they were, without a second copy.
        (stage / name).symlink_to(f"{BUNDLE}/MacOS/{name}")
    (stage / BUNDLE / "Info.plist").write_bytes(info_plist(version))
    icon = (repository / "internal/appicon/againrom.png").read_bytes()
    (stage / BUNDLE / "Resources/AgainROM.icns").write_bytes(icns(icon))
    signature = sign(app, versions, os.environ)
    for path in app.rglob("*"):
        if path.is_file():
            path.chmod(0o755 if path.parent.name == "MacOS" else 0o644)
    manifest_path = stage / "BUILD-INFO.json"
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    manifest_path.chmod(0o644)
    archive_name = f"againrom-{version}-macos-{arguments.arch}.zip"
    archive_path = output / archive_name
    entries = sorted(path.relative_to(stage).as_posix() for path in stage.rglob("*")
                     if path.is_symlink() or path.is_file())
    with zipfile.ZipFile(archive_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for name in entries:
            entry = zipfile.ZipInfo(f"againrom/{name}", (1980, 1, 1, 0, 0, 0))
            entry.create_system = 3
            source = stage / name
            if source.is_symlink():
                entry.external_attr = (stat.S_IFLNK | 0o755) << 16
                data = os.readlink(source).encode("utf-8")
            else:
                entry.external_attr = (stat.S_IFREG | stat.S_IMODE(source.stat().st_mode)) << 16
                data = source.read_bytes()
            entry.compress_type = zipfile.ZIP_DEFLATED
            archive.writestr(entry, data, compresslevel=9)
    digest = hashlib.sha256(archive_path.read_bytes()).hexdigest()
    return {"zip": str(archive_path), "manifest": str(manifest_path), "sha256": digest, "signature": signature}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binaries-directory", required=True)
    parser.add_argument("--output-directory", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--arch", required=True, choices=("amd64", "arm64"))
    try:
        print(json.dumps(package(parser.parse_args()), sort_keys=True))
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        print(f"macos-package: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
