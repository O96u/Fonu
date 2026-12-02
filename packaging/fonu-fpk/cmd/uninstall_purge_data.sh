# shellcheck shell=bash
# Only called by uninstall_init, before fnOS removes the package files.

should_purge_fonu_data() {
  case "${wizard_delete_data:-no}" in
    yes|true|1|on|Yes|YES) return 0 ;;
    *) return 1 ;;
  esac
}

purge_fonu_user_data() {
  python3 - <<'PYPURGE'
import errno
import fcntl
import os
from pathlib import Path
import re
import shutil
import stat
import sys

APP_ROOT = Path("/var/apps/fonu")
LEGACY_ROOT = Path("/var/apps/com.muxui.fonu")
MOUNTINFO = Path("/proc/self/mountinfo")
opened = []

def fail(message):
    raise RuntimeError(message)

def root_for(kind, variable, storage):
    raw = os.environ.get(variable, "")
    expected = APP_ROOT / kind
    if not raw or not os.path.isabs(raw):
        fail(f"{variable} 缺失或不是绝对路径，未执行删除")
    path = Path(raw).resolve(strict=True)
    canonical = expected.resolve(strict=True)
    if path != canonical or not path.is_dir():
        fail(f"{variable} 与应用目录不匹配，未执行删除")
    # Accept only the actual fnOS private storage layout or an in-place root.
    if path != expected and not re.fullmatch(rf"/vol[0-9]+/{storage}/fonu", str(path)):
        fail(f"{variable} 指向非应用私有目录，未执行删除")
    if path == (LEGACY_ROOT / kind).resolve():
        fail("拒绝清理其他包名的数据")
    return path

def validate_mounts(roots):
    lines = MOUNTINFO.read_text().splitlines()
    if not lines:
        fail("无法读取挂载信息")
    for line in lines:
        fields = line.split()
        if len(fields) < 6:
            fail("无法读取挂载信息")
        path = Path(re.sub(r"\\([0-7]{3})", lambda m: chr(int(m.group(1), 8)), fields[4]))
        if any(root in path.parents for root in roots):
            fail("应用目录内存在独立挂载，拒绝递归删除")

def lock_fd(fd):
    opened.append(fd)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError as exc:
        if exc.errno in (errno.EAGAIN, errno.EACCES):
            fail("应用正在执行其他生命周期操作，请停止后重试")
        raise

def ensure_stopped(var):
    target = (APP_ROOT / "target").resolve()
    actual_target = os.environ.get("TRIM_APPDEST")
    if actual_target and Path(actual_target).resolve() != target:
        fail("应用程序目录不匹配，未执行删除")
    expected = {(target / name).resolve() for name in ("fonu", "frpc", "nginx", "Nginx")}
    # PID files are evidence only: never signal an arbitrary or recycled PID.
    for rel in ("fonu.pid", "frp/frpc.pid", "nginx/nginx.pid"):
        p = var / rel
        if p.is_symlink() or any(parent.is_symlink() for parent in p.parents if parent != var and var in parent.parents):
            fail("运行进程记录路径异常，请检查后重试")
        if not p.exists():
            continue
        if not p.is_file():
            fail("运行进程记录不是普通文件")
        raw = p.read_text().strip()
        if not raw.isdigit() or int(raw) <= 1:
            continue
        try:
            os.kill(int(raw), 0)
        except ProcessLookupError:
            continue
        except PermissionError:
            pass
        fail("仍有活动或无法确认的进程记录，请先停止 Fonu/FRP 后重试")
    # Also detect orphaned package processes and custom frpc using the private
    # config directory, even if their PID files have already disappeared.
    for proc in Path("/proc").iterdir():
        if not proc.name.isdigit() or proc.name == str(os.getpid()):
            continue
        try:
            raw_exe = os.readlink(proc / "exe")
            exe = Path(raw_exe[:-10] if raw_exe.endswith(" (deleted)") else raw_exe)
            if exe in expected:
                fail("Fonu 或 FRP 进程仍在运行，请停止后重试")
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            pass
        try:
            args = (proc / "cmdline").read_bytes().split(b"\0")
            for idx, arg in enumerate(args[:-1]):
                if arg not in (b"-c", b"--config"):
                    continue
                config = Path(os.fsdecode(args[idx + 1]))
                if config.is_absolute() and (var / "frp") in config.resolve().parents:
                    fail("FRP 进程仍在使用应用配置，请停止后重试")
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            pass

def run():
    if os.environ.get("TRIM_APPNAME") != "fonu":
        fail("应用包名不匹配，未执行删除")
    var = root_for("var", "TRIM_PKGVAR", "@appdata")
    etc = root_for("etc", "TRIM_PKGETC", "@appconf")
    roots = (var, etc)
    if var == etc or var in etc.parents or etc in var.parents:
        fail("应用数据目录重叠，未执行删除")
    validate_mounts(roots)
    if not shutil.rmtree.avoids_symlink_attacks:
        fail("当前 Python 不支持安全目录删除")
    # Lock the persistent directory inode, then the historical file lock.
    # main and the offline migration helper acquire the same locks.
    lock_fd(os.open(var, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW))
    lock = var / ".lifecycle.lock"
    fd = os.open(lock, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW | os.O_NONBLOCK, 0o600)
    if not stat.S_ISREG(os.fstat(fd).st_mode) or os.fstat(fd).st_nlink != 1:
        os.close(fd)
        fail("生命周期锁文件异常")
    lock_fd(fd)
    ensure_stopped(var)
    # Recheck both roots and mounts under lock before touching user data.
    if (root_for("var", "TRIM_PKGVAR", "@appdata"), root_for("etc", "TRIM_PKGETC", "@appconf")) != roots:
        fail("应用路径在清理前发生变化")
    validate_mounts(roots)
    # Preflight permissions on both complete trees. Do not follow symlinks.
    # This avoids predictable partial deletion when one tree is unwritable.
    def walk_error(exc):
        raise exc
    for root in roots:
        for directory, subdirs, files in os.walk(root, topdown=True, onerror=walk_error, followlinks=False):
            if not os.access(directory, os.R_OK | os.W_OK | os.X_OK):
                fail("应用数据目录权限不足，未执行删除")
            # os.walk lists directory symlinks but does not descend into them.
            subdirs[:] = [name for name in subdirs if not (Path(directory) / name).is_symlink()]
    for root in roots:
        for child in root.iterdir():
            if child == lock:
                continue
            mode = child.lstat().st_mode
            if stat.S_ISDIR(mode):
                shutil.rmtree(child)
            else:
                child.unlink()
    lock.unlink()
    if any(any(root.iterdir()) for root in roots):
        fail("删除后仍有应用数据残留，请检查权限并重试")
    print("Fonu 私有应用数据已清空")

try:
    run()
except Exception as exc:
    message = f"Fonu 卸载清理失败：{exc}"
    print(message, file=sys.stderr)
    log = os.environ.get("TRIM_TEMP_LOGFILE")
    if log:
        try:
            with open(log, "a", encoding="utf-8") as f:
                f.write(message + "\n")
        except OSError:
            pass
    sys.exit(1)
finally:
    for fd in reversed(opened):
        os.close(fd)
PYPURGE
}
