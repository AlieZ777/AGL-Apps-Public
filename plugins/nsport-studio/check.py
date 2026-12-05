#!/usr/bin/env python3
"""Run the supplied source tests with portable paths and explicit fixture exclusions."""
import argparse
import os
from pathlib import Path
import platform
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "source"
LEGACY_TESTS = ("TestEngine", "TestFreshPCM", "TestTimedStream", "TestShortWrite", "TestDualAudio", "TestRC3Gain")


def go_tests(work):
    if platform.system() != "Linux":
        raise RuntimeError("Author's audio and manager tests require Linux (/proc and ALSA syscalls); use --java-only on macOS")
    env = dict(os.environ, GO111MODULE="off")
    audio = SOURCE / "audio/src"
    args = []
    if not (SOURCE / "audio/sounds").is_dir():
        print("EXCLUDED: six historical V8 sample tests; author's sounds/ assets are absent: "
              + ", ".join(LEGACY_TESTS), flush=True)
        args = ["-skip", "^(" + "|".join(LEGACY_TESTS) + ")$"]
    for directory, extra in ((audio, args), (SOURCE / "manager", [])):
        subprocess.run(["go", "test", "-race", "-count=1", "-v", *extra, "."], cwd=directory, env=env, check=True)
        subprocess.run(["go", "vet", "."], cwd=directory, env=env, check=True)
    manager = work / "manager-host"
    subprocess.run(["go", "build", "-o", str(manager), "."], cwd=SOURCE / "manager", env=env, check=True)
    integration = (SOURCE / "tests/manager-integration.py").read_text()
    integration = integration.replace("/tmp/ns100/manager-host", str(manager))
    subprocess.run([sys.executable, "-c", integration], check=True)


def java_tests(work, jdk):
    javac = str(jdk / "bin/javac") if jdk else "javac"
    java = str(jdk / "bin/java") if jdk else "java"
    classes = work / "java-classes"
    classes.mkdir()
    inputs = [SOURCE / "native/src/StudioClient.java", SOURCE / "native/src/PanelState.java",
              SOURCE / "native/src/Launcher.java", ROOT / "tests/LauncherProfileTest.java",
              SOURCE / "tests/StudioClientTest.java", SOURCE / "tests/PreviewGuardTest.java"]
    # Tests use the host's jdk.httpserver; production agent remains Java 8.
    subprocess.run([javac, "-encoding", "UTF-8", "-d", str(classes), *map(str, inputs)], check=True)
    for name in ("StudioClientTest", "PreviewGuardTest", "LauncherProfileTest"):
        subprocess.run([java, "-cp", str(classes), "bench.hmidemo." + name], check=True)


def panel_test(browser):
    if browser is None:
        from playwright.sync_api import sync_playwright
        with sync_playwright() as pw:
            browser = pw.chromium.executable_path
    test = (SOURCE / "tests/panel-test.py").read_text()
    test = test.replace("/tmp/ns103/pkg", str(SOURCE / "release-1.0.4"))
    test = test.replace("'/usr/bin/chromium'", repr(str(browser)))
    subprocess.run([sys.executable, "-c", test], check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--java-only", action="store_true")
    mode.add_argument("--go-only", action="store_true")
    parser.add_argument("--jdk", type=Path)
    parser.add_argument("--panel", action="store_true", help="Also run the author's Playwright mock-host panel tests")
    parser.add_argument("--browser", type=Path)
    args = parser.parse_args()
    subprocess.run(["sh", "-n", *map(str, (SOURCE / "release-1.0.4" / name for name in
                    ("run.sh", "cleanup.sh", "native-control.sh", "managed-preview.sh")))], check=True)
    subprocess.run(["sh", "-n", str(ROOT / "scripts/native-control.sh")], check=True)
    with tempfile.TemporaryDirectory(prefix="nsport-source-tests-") as temporary:
        work = Path(temporary)
        if not args.java_only:
            go_tests(work)
        if not args.go_only:
            java_tests(work, args.jdk)
        if args.panel:
            panel_test(args.browser)
    print("PASS: requested source tests")
