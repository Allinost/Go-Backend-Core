"""容器入口：直接用官方 pytorch 镜像运行，不派生镜像。

依赖安装到挂载目录 <项目>/deps/venv（venv 继承镜像内的 torch），
模型和缓存也都在挂载目录里，所以容器重建后无需重新安装，也不需要 docker build。

注意：不要用 pip --target。--target 会忽略镜像里已安装的 torch，
把另一份 torch 装进来，导致 "torch can only be initialized once per process"。
"""

from __future__ import annotations

import hashlib
import os
import pathlib
import shutil
import subprocess
import sys

APP = pathlib.Path(__file__).resolve().parent.parent
DEPS = pathlib.Path(os.environ.get("GOODSER_VISION_DEPS_DIR", str(APP / "deps")))
VENV = DEPS / "venv"
MARKER = DEPS / ".installed.sha256"
MODE = "venv-v2"


def resolve_requirements(value: str) -> pathlib.Path:
    path = pathlib.Path(value)
    return path if path.is_absolute() else APP / path


def venv_python() -> pathlib.Path:
    if os.name == "nt":
        return VENV / "Scripts" / "python.exe"
    return VENV / "bin" / "python"


def ensure_venv() -> pathlib.Path:
    python = venv_python()
    if python.is_file():
        return python
    print(f"[entrypoint] 创建 venv: {VENV}（继承镜像内的 torch）", flush=True)
    try:
        subprocess.check_call(
            [sys.executable, "-m", "venv", "--system-site-packages", str(VENV)]
        )
        return venv_python()
    except subprocess.CalledProcessError:
        print("[entrypoint] python -m venv 不可用，改用 virtualenv 引导", flush=True)

    bootstrap = DEPS / ".bootstrap"
    subprocess.check_call(
        [
            sys.executable,
            "-m",
            "pip",
            "install",
            "--no-cache-dir",
            "--break-system-packages",
            "--target",
            str(bootstrap),
            "virtualenv",
        ]
    )
    env = dict(os.environ)
    env["PYTHONPATH"] = str(bootstrap)
    subprocess.check_call(
        [sys.executable, "-m", "virtualenv", "--system-site-packages", str(VENV)],
        env=env,
    )
    return venv_python()


def pip_install(python: pathlib.Path, requirements: pathlib.Path) -> None:
    subprocess.check_call(
        [
            str(python),
            "-m",
            "pip",
            "install",
            "--no-cache-dir",
            "--root-user-action=ignore",
            "--upgrade",
            "-r",
            str(requirements),
        ]
    )


def ensure_system_libs() -> None:
    """官方镜像可能缺 libGL/libglib，运行时补装（不写镜像层，容器重建后重装一次）。"""
    import ctypes.util

    if ctypes.util.find_library("GL") and ctypes.util.find_library("glib-2.0"):
        return
    apt = shutil.which("apt-get")
    if not apt:
        print("[entrypoint] 缺少 libGL 且没有 apt-get，OpenCV/PaddleOCR 可能不可用", flush=True)
        return
    try:
        print("[entrypoint] 补装系统库 libgl1/libglib2.0-0/libgomp1", flush=True)
        subprocess.check_call([apt, "update", "-qq"])
        subprocess.check_call(
            [apt, "install", "-y", "--no-install-recommends", "libgl1", "libglib2.0-0", "libgomp1"]
        )
    except subprocess.CalledProcessError as exc:
        print(f"[entrypoint] 系统库安装失败（可忽略，OCR 可能不可用）: {exc}", flush=True)


def main() -> None:
    if not (APP / "app" / "main.py").is_file():
        raise SystemExit(
            f"[entrypoint] 找不到 {APP / 'app' / 'main.py'}；"
            "请在仓库的 external/goodser-vision 目录执行 docker compose"
        )
    main_req = resolve_requirements("requirements-real.txt")
    paddle_req = resolve_requirements(
        os.environ.get("PADDLE_REQUIREMENTS", "requirements-real-cpu.txt")
    )
    for path in (main_req, paddle_req):
        if not path.is_file():
            raise SystemExit(f"[entrypoint] 缺少依赖清单: {path}")

    DEPS.mkdir(parents=True, exist_ok=True)
    # 旧版 --target 目录里可能有一份会冲突的 torch，直接清掉回收空间
    legacy = DEPS / "site-packages"
    if legacy.is_dir():
        print(f"[entrypoint] 清理旧的 --target 依赖目录: {legacy}", flush=True)
        shutil.rmtree(legacy, ignore_errors=True)

    ensure_system_libs()
    python = ensure_venv()

    digest = hashlib.sha256()
    digest.update(MODE.encode("ascii"))
    for path in (main_req, paddle_req):
        digest.update(path.read_bytes())
    wanted = digest.hexdigest()
    installed = MARKER.read_text(encoding="utf-8").strip() if MARKER.is_file() else ""

    if installed != wanted:
        print("[entrypoint] 首次启动或依赖清单变更，开始安装依赖（只需一次）", flush=True)
        pip_install(python, main_req)
        try:
            pip_install(python, paddle_req)
        except subprocess.CalledProcessError as exc:
            # OCR 是可选能力：Paddle 装不上时仍启动服务，CLIP/检测不受影响。
            print(f"[entrypoint] PaddleOCR 依赖安装失败，OCR 暂不可用: {exc}", flush=True)
        MARKER.write_text(wanted + "\n", encoding="utf-8")
        print("[entrypoint] 依赖安装完成", flush=True)
    else:
        print("[entrypoint] 依赖已是最新，跳过安装", flush=True)

    os.chdir(APP)
    os.execv(
        str(python),
        [str(python), "-m", "uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000"],
    )


if __name__ == "__main__":
    main()
