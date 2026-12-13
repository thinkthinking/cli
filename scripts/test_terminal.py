"""POSIX PTY smoke test. Pass the binary path; the real home is never used."""
import fcntl
import json
import os
from pathlib import Path
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time


def session(binary, env, args, steps):
    master, slave = os.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 28, 90, 0, 0))
    p = subprocess.Popen([binary, *args], stdin=slave, stdout=slave, stderr=slave, env=env)
    os.close(slave)
    output = bytearray()
    try:
        for key, text in steps:
            if key:
                os.write(master, key)
            start = len(output)
            deadline = time.monotonic() + 12
            while text not in output[start:]:
                left = deadline - time.monotonic()
                if left <= 0 or not select.select([master], [], [], left)[0]:
                    raise AssertionError((args, text, bytes(output[-1800:])))
                chunk = os.read(master, 8192)
                if not chunk:
                    raise AssertionError((args, text, 'unexpected EOF'))
                output.extend(chunk)
        p.wait(timeout=5)
        assert p.returncode == 0, (args, p.returncode, output)
        return bytes(output)
    finally:
        if p.poll() is None:
            p.send_signal(signal.SIGKILL)
            p.wait()
        os.close(master)


def main():
    binary = str(Path(sys.argv[1]).resolve())
    with tempfile.TemporaryDirectory() as home:
        env = dict(os.environ, HOME=home, CODEX_HOME=home, NO_COLOR='1', TERM='xterm-256color')
        env.pop('CI', None)
        plain = session(binary, env, ['--version'], [(None, b'commit:')])
        assert b'"ok"' not in plain and b'\x1b' not in plain
        data = session(binary, env, ['--json', '--version'], [(None, b'\n')])
        assert json.loads(data)['ok']
        # Check both arrows, Enter, result navigation, and alternate-screen cleanup.
        session(binary, env, [], [(None, b'Start here'), (b'\x1b[B', b'Switch provider'),
            (b'\x1b[A', b'Convert articles'), (b'\x1b[A', b'version and commit'),
            (b'\r', b'commit:'), (b'\r', b'Choose a tool'), (b'q', b'\x1b[?1049l')])
        # Check legacy entry, actual provider preview and absence of secret material.
        Path(home, 'auth.json.bck').write_text('{"token":"fixture-secret"}')
        trace = session(binary, env, ['codex', 'auth', '--dry-run'], [(None, b'Switch provider'),
            (b'\r', b'Preview changes'), (b'\r', b'no live files changed'), (b'q', b'\x1b[?1049l')])
        assert b'fixture-secret' not in trace and not Path(home, 'auth.json').exists()
        # Enter the DSH preview without network access or a live profile.
        trace = session(binary, env, ['dsh', '--dry-run'], [(None, b'Configure ZenMux'),
            (b'\r', b'Preview changes'), (b'q', b'\x1b[?1049l')])
        assert b'Apply changes' not in trace and not Path(home, '.dsh').exists()
    print('Terminal smoke tests passed.')


if __name__ == '__main__':
    main()
