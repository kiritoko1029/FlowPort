"""Native build for Windows x64 or macOS arm64. Run inside the build venv."""
import importlib.util
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parent
windows = sys.platform == "win32"
if (platform.system(), platform.machine().lower()) not in {("Windows", "amd64"), ("Darwin", "arm64")}:
    raise SystemExit("Build on Windows x64 or Apple Silicon.")
output = root / "build" / ("FlowPort-Windows-x64" if windows else "FlowPort.app")
if output.exists():
    raise SystemExit(f"Move the previous build first: {output}")
output.parent.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(dir=output.parent) as temp:
    stage = Path(temp)
    bundle = stage / output.name
    bin_dir = bundle if windows else bundle / "Contents" / "MacOS"
    bin_dir.mkdir(parents=True)
    subprocess.run(["go", "build", "-trimpath", "-ldflags",
                    "-s -w -H=windowsgui" if windows else "-s -w",
                    "-o", str(bin_dir / ("FlowPort.exe" if windows else "FlowPort")), "."],
                   cwd=root, check=True)
    args = [sys.executable, "-m", "PyInstaller", "--noconfirm", "--noupx", "--onedir",
            "--name", "flowport-engine", "--distpath", str(stage / "dist"),
            "--workpath", str(stage / "freeze"), "--specpath", str(stage)]
    if windows:
        src = Path(importlib.util.find_spec("mitmproxy_windows").origin).parent
        for name in ("windows-redirector.exe", "WinDivert.dll", "WinDivert64.sys"):
            args += ["--add-data", f"{src / name}{os.pathsep}mitmproxy_windows"]
    subprocess.run(args + [str(root / "engine.py")], cwd=root, check=True)
    engine_dir = bin_dir if windows else bundle / "Contents/Resources"
    engine_dir.mkdir(exist_ok=True)
    shutil.move(stage / "dist" / "flowport-engine", engine_dir / "engine")
    shutil.copytree(root / "licenses", bundle / ("licenses" if windows else "Contents/Resources/licenses"))
    if not windows:
        (bundle / "Contents/Info.plist").write_bytes((root / "Info.plist").read_bytes())
        shutil.copy2(root / "assets/flowport.icns", bundle / "Contents/Resources/flowport.icns")
        subprocess.run(["codesign", "--force", "--sign", "-", str(bundle)], check=True)
    bundle.rename(output)
print(output)
