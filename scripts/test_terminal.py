"""POSIX PTY smoke test. Run the supplied binary with a private HOME, cwd and PATH."""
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
    p = subprocess.Popen([binary, *args], stdin=slave, stdout=slave, stderr=slave,
                         cwd=env['PWD'], env=env)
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


def test_skills(binary, env):
    home, project = Path(env['HOME']), Path(env['PWD'])
    catalog = home / 'catalog.json'
    catalog.write_text(json.dumps({'groups': [{'name': 'PTY fixtures', 'skills': [
        {'name': 'alpha', 'source': 'fixtures/alpha'},
        {'name': 'beta', 'source': 'fixtures/beta'},
    ]}]}))
    env = dict(env, THINKTHINKING_SKILLS_CATALOG=str(catalog))
    (project / 'package.json').write_text(json.dumps({
        'devEngines': {'packageManager': {'name': 'pnpm', 'onFail': 'download'}},
    }))
    npx = Path(env['PATH']) / 'npx'
    npx.write_text('''#!/bin/sh
set -eu
# npm checks devEngines at its prefix, but skills installs relative to cwd.
test "$1" = --prefix && test -d "$2" && test ! -e "$2/package.json" || exit 1
test -f "$PWD/package.json"
echo "$2" >> "$HOME/npx.log"
shift 2
base=$PWD
while [ "$1" != --skill ]; do
    if [ "$1" = --global ]; then base=$HOME; fi
    shift
done
shift
for name do
    case "$name" in alpha|beta) ;; *) exit 1 ;; esac
    dest="$base/.agents/skills/$name"
    /bin/mkdir -p "$dest"
    echo "$name" > "$dest/SKILL.md"
    links="$base/.claude/skills"
    /bin/mkdir -p "$links"
    case "${LINK_MODE:-symlink}" in
        missing) ;;
        copy) /bin/cp -R "$dest" "$links/$name" ;;
        symlink) /bin/ln -s "../../.agents/skills/$name" "$links/$name" ;;
    esac
done
''')
    npx.chmod(0o700)

    # Bubble Tea may redraw just a digit on a toggle. Send synchronous keys
    # together, waiting only for validation or the next screen, never a glyph.
    picker = [(None, b'2/2 selected'), (b'a\r', b'at least one skill')]
    current = picker + [(b'a\r', b'Choose installation scope'), (b'\r', b'enter install')]
    globally = picker + [(b' \r', b'Choose installation scope'), (b'j\r', b'enter install')]
    quit_menu = (b'q', b'\x1b[?1049l')
    for review in (current, globally):
        session(binary, env, ['skills'], [*review, quit_menu])
        assert not (home / 'npx.log').exists(), 'ran npx before confirmation'
        for base in (home, project):
            assert not (base / '.agents').exists() and not (base / '.claude').exists()

    session(binary, env, ['skills'], [*current, (b'\r', b'Installed 2 of 2'), quit_menu])
    for name in ('alpha', 'beta'):
        dest = project / '.agents/skills' / name
        assert (dest / 'SKILL.md').read_text().strip() == name
        link = project / '.claude/skills' / name
        assert link.is_symlink() and link.samefile(dest)
    assert not (home / '.agents').exists()
    session(binary, env, ['skills'], [*globally, (b'\r', b'Installed 1 of 1'), quit_menu])
    assert (home / '.agents/skills/alpha/SKILL.md').read_text().strip() == 'alpha'
    assert (home / '.claude/skills/alpha').samefile(home / '.agents/skills/alpha')
    assert not (home / '.agents/skills/beta').exists()
    assert not (home / '.claude/skills/beta').is_symlink()
    prefixes = (home / 'npx.log').read_text().splitlines()
    assert len(prefixes) == 3
    assert all(not Path(prefix).exists() for prefix in prefixes)

    # A zero exit from skills is insufficient if it skipped or copied the link.
    cmd = [binary, '--json', 'skills', 'install', '--scope', 'global', 'beta']
    for mode in ('missing', 'copy'):
        result = subprocess.run(cmd, cwd=project, env=dict(env, LINK_MODE=mode), capture_output=True)
        details = json.loads(result.stdout)['error']['details']
        assert result.returncode != 0 and not details['installed']
        assert 'Claude Code symlink' in details['failed'][0]
        assert details['claude_path'] == str(home / '.claude/skills')
    # An existing standalone Claude skill must not be passed to skills --yes.
    before = (home / 'npx.log').read_text()
    result = subprocess.run(cmd, cwd=project, env=env, capture_output=True)
    assert result.returncode != 0 and b'refusing to replace' in result.stdout
    assert (home / 'npx.log').read_text() == before
    assert (home / '.claude/skills/beta/SKILL.md').read_text().strip() == 'beta'


def main():
    binary = str(Path(sys.argv[1]).resolve())
    with tempfile.TemporaryDirectory(dir='/tmp') as tmp:
        root = Path(tmp).resolve()
        home, project, tools = root / 'home', root / ('project with spaces ' + 'x' * 75), root / 'bin'
        for directory in (home, project, tools):
            directory.mkdir()
        env = dict(HOME=str(home), CODEX_HOME=str(home), PWD=str(project), PATH=str(tools),
                   TMPDIR=tmp, NO_COLOR='1', TERM='xterm-256color')
        plain = session(binary, env, ['--version'], [(None, b'commit:')])
        assert b'"ok"' not in plain and b'\x1b' not in plain
        data = session(binary, env, ['--json', '--version'], [(None, b'\n')])
        assert json.loads(data)['ok']
        # Check both arrows, Enter, result navigation, and alternate-screen cleanup.
        session(binary, env, [], [(None, b'Start here'), (b'\x1b[B', b'Switch provider'),
            (b'\x1b[A', b'Convert articles'), (b'\x1b[A', b'version and commit'),
            (b'\r', b'commit:'), (b'\r', b'Choose a tool'), (b'q', b'\x1b[?1049l')])
        session(binary, env, ['wechat'], [(None, b'Set default theme'),
            (b'\x1b[A', b'Create a user config'), (b'q', b'\x1b[?1049l')])
        session(binary, env, ['codex', 'switch'], [(None, b'Switch provider'),
            (b'\r', b'Codex Desktop'), (b'q', b'\x1b[?1049l')])
        assert not Path(home, 'config.toml').exists()
        # Selecting a provider applies it immediately in the isolated profile.
        Path(home, 'config.toml').write_text('')
        Path(home, 'auth.json.bck').write_text('{"token":"fixture-secret"}')
        trace = session(binary, env, ['codex', 'switch'], [(None, b'Switch provider'),
            (b'\r', b'Codex operation complete'), (b'q', b'\x1b[?1049l')])
        assert b'fixture-secret' not in trace and Path(home, 'auth.json').exists()
        # A missing ZenMux provider fails before any network request.
        session(binary, env, ['dsh'], [(None, b'Configure ZenMux'),
            (b'\x1b[B', b'Replace the model list'), (b'\r', b'ZenMux is not configured'),
            (b'q', b'\x1b[?1049l')])
        assert not Path(home, '.dsh').exists()
        # Codex and DeepSeek Harness share the Claude Code menu: status stays local.
        session(binary, env, ['dsh'], [(None, b'Browse all models'),
            (b'\x1b[A', b'Inspect the local configuration'), (b'\r', b'DeepSeek Harness status'),
            (b'q', b'\x1b[?1049l')])
        session(binary, env, ['codex'], [(None, b'Browse all models'),
            (b'\x1b[A', b'Inspect the local configuration'), (b'\r', b'Codex status'),
            (b'q', b'\x1b[?1049l')])
        assert not Path(home, '.dsh').exists()
        profile = Path(home, 'alternate settings.json')
        profile.write_text('{"modelPicker":{"options":[{"model":"custom"}]}}')
        session(binary, env, ['claude', '--settings-file', str(profile)], [(None, b'Browse all models'),
            (b'\x1b[A', b'Inspect the local configuration'), (b'\r', b'model count: 1'),
            (b'q', b'\x1b[?1049l')])
        assert not Path(home, '.claude').exists()
        test_skills(binary, env)
    print('Terminal smoke tests passed.')


if __name__ == '__main__':
    main()
