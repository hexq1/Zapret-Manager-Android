"""Exercise editor failures with real Linux UCI/nfqws2 in a private payload copy."""
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import sys
import tempfile


def exercise(source, control):
    with tempfile.TemporaryDirectory() as work:
        root = Path(work)
        package = root / "package"
        data = root / "data"
        data.mkdir()
        shutil.copytree(source, package)
        shutil.copyfile(control, package / "bin/control")
        (package / "bin/control").chmod(0o700)

        def rpc(method, *args):
            command = sp.run(["bin/control", "rpc", method], cwd=package,
                             env=dict(os.environ, ZM_DATA=str(data)),
                             input=json.dumps({"args": args}).encode(),
                             capture_output=True, timeout=12, check=True)
            return json.loads(command.stdout)

        assert rpc("select", "flowseal")["ok"]
        state = data / "strategy.json"
        original = state.read_bytes()
        nfq = package / "bin/nfqws2"
        nfq.chmod(0)
        try:
            result = rpc("select", "flowseal")
            assert result["error"] == "Нет доступа к файлам Zapret2. Проверьте диагностику пакета", result
        finally:
            nfq.chmod(0o700)
        assert state.read_bytes() == original
        parked = nfq.with_suffix(".parked")
        nfq.rename(parked)
        try:
            result = rpc("select", "flowseal")
            assert result["error"] == "Файлы Zapret2 недоступны. Проверьте диагностику пакета", result
        finally:
            parked.rename(nfq)
        assert state.read_bytes() == original
        text = rpc("z2_conf_get")["content"]
        changed = text.replace("udp=443,", "udp=65536,", 1)
        assert changed != text
        result = rpc("z2_conf_set", changed, text)
        assert result["error"] == "nfqws2 отклонил параметры. Правки не сохранены", result
        assert state.read_bytes() == original
        assert rpc("z2_conf_get")["content"] == text
        assert sorted(p.name for p in data.iterdir()) == ["strategy.json"]
        print("PASS actual UCI and nfqws2 errors, unchanged settings and temporary-file cleanup")


if __name__ == "__main__":
    exercise(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
