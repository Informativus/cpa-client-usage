#!/usr/bin/env python3
"""Run the actual CPA image against loopback fixtures and a packaged Linux plugin."""
import argparse
import os
from pathlib import Path
import shlex
import subprocess
import tempfile
import zipfile

parser = argparse.ArgumentParser()
parser.add_argument("archive", type=Path)
parser.add_argument("--engine", default="docker", help="Container CLI, e.g. 'docker' or 'sudo nerdctl'")
parser.add_argument("--platform", required=True, choices=("linux/arm64", "linux/amd64"))
parser.add_argument("--image", default="eceasy/cli-proxy-api@sha256:10db1f4b32dcdbfa1b341a5b3b80260abee71be1b42b3cf10eb846984e08ba7c")
args = parser.parse_args()

engine = shlex.split(args.engine)
subprocess.run(engine + ["pull", "--platform", args.platform, args.image], check=True)
with tempfile.TemporaryDirectory(prefix="cpa-container-check-") as scratch:
    root = Path(scratch)
    library = root / "client-usage.so"
    with zipfile.ZipFile(args.archive) as bundle:
        library.write_bytes(bundle.read("client-usage.so"))
    wrapper = root / "run-cpa"
    command = shlex.join(engine + [
        "run", "--rm", "--platform", args.platform, "--network", "host",
        "--user", f"{os.getuid()}:{os.getgid()}",
        "--mount", 'type=bind,src="$CPA_TEST_ROOT",dst="$CPA_TEST_ROOT"',
        "--env", 'MANAGEMENT_STATIC_PATH="$CPA_TEST_ROOT/static"',
        "--env", "NO_PROXY=127.0.0.1,localhost",
        "--entrypoint", "/CLIProxyAPI/CLIProxyAPI", args.image,
    ])
    # These two values are shell-expanded after deriving the test directory from --config.
    command = command.replace(
        shlex.quote('type=bind,src="$CPA_TEST_ROOT",dst="$CPA_TEST_ROOT"'),
        '"type=bind,src=$CPA_TEST_ROOT,dst=$CPA_TEST_ROOT"',
    ).replace(
        shlex.quote('MANAGEMENT_STATIC_PATH="$CPA_TEST_ROOT/static"'),
        '"MANAGEMENT_STATIC_PATH=$CPA_TEST_ROOT/static"',
    )
    wrapper.write_text(
        '#!/bin/sh\nset -eu\n'
        'test "$1" = "--config"\n'
        'CPA_TEST_ROOT=$(dirname "$2")\n'
        f'exec {command} "$@"\n'
    )
    wrapper.chmod(0o700)
    subprocess.run([
        "python3", str(Path(__file__).with_name("host-smoke.py")),
        str(wrapper), str(library),
    ], check=True)
print(f"PASS: CPA container integration on {args.platform}, image={args.image}")
