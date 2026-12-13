#!/usr/bin/env python3
"""
MaternalCare — VPS deployment helper.

All credentials are read from environment variables. Nothing is hard-coded,
so this file is safe to commit.

Required environment variables:
    VPS_PASSWORD      SSH password for the VPS root user
Optional (with defaults):
    VPS_HOST          default: 169.58.246.126
    VPS_PORT          default: 20245
    VPS_USER          default: root
    MC_DB_PASSWORD    default: generated value shown in docs, NOT committed
    MC_JWT_SECRET     default: generated value shown in docs, NOT committed

Usage:
    VPS_PASSWORD=... python scripts/deploy.py

Steps performed
---------------
 1. Build the linux/amd64 API binary locally
 2. Upload it and restart the maternalcare-api systemd unit
 3. Upload the Next.js standalone bundle and restart maternalcare-web
 4. Reload nginx
"""
import os
import subprocess
import sys
import tarfile
import time

import paramiko

REQUIRED = ('VPS_PASSWORD',)
missing = [k for k in REQUIRED if not os.environ.get(k)]
if missing:
    sys.exit(f'missing env var(s): {", ".join(missing)}')

HOST = os.environ.get('VPS_HOST', '169.58.246.126')
PORT = int(os.environ.get('VPS_PORT', '20245'))
USER = os.environ.get('VPS_USER', 'root')
PASSWORD = os.environ['VPS_PASSWORD']

API_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB_DIR = os.path.abspath(os.path.join(API_DIR, '..', '..', 'next', 'maternalcare'))


def step(n: int, title: str) -> None:
    print(f'\n[{n}] {title}')


def main() -> None:
    sys.stdout.reconfigure(encoding='utf-8')

    step(1, 'Building linux/amd64 API binary')
    binary = os.path.join(API_DIR, 'maternalcare-api-linux-amd64')
    env = dict(os.environ, CGO_ENABLED='0', GOOS='linux', GOARCH='amd64')
    r = subprocess.run(
        ['go', 'build', '-ldflags=-s -w', '-o', binary, '.'],
        cwd=API_DIR, env=env, capture_output=True, text=True,
    )
    if r.returncode != 0:
        sys.exit(f'  go build failed:\n{r.stderr}')
    print(f'  {os.path.getsize(binary)//1024//1024} MB')

    step(2, 'Connecting to VPS')
    cli = paramiko.SSHClient()
    cli.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    cli.connect(HOST, PORT, USER, PASSWORD, timeout=25)

    def run(cmd: str, t: int = 180):
        _, o, e = cli.exec_command(cmd, timeout=t)
        return (o.read().decode('utf-8', 'replace').strip(),
                e.read().decode('utf-8', 'replace').strip())

    print('  connected')

    step(3, 'Uploading API binary')
    sftp = cli.open_sftp()
    try:
        sftp.remove('/opt/maternalcare/api/maternalcare-api.new')
    except IOError:
        pass
    sftp.put(binary, '/opt/maternalcare/api/maternalcare-api.new')
    sftp.close()
    run('systemctl stop maternalcare-api; '
        'mv -f /opt/maternalcare/api/maternalcare-api.new /opt/maternalcare/api/maternalcare-api; '
        'chmod +x /opt/maternalcare/api/maternalcare-api; '
        'systemctl start maternalcare-api')
    time.sleep(5)
    print(f"  api: {run('systemctl is-active maternalcare-api')[0]}")

    step(4, 'Building and uploading web bundle')
    standalone = os.path.join(WEB_DIR, '.next', 'standalone')
    static_dir = os.path.join(WEB_DIR, '.next', 'static')
    public_dir = os.path.join(WEB_DIR, 'public')
    if not os.path.isdir(standalone):
        print('  skipped: run `npm run build` in the web project first')
    else:
        # `output: 'standalone'` copies only the server files. Next.js does not
        # include the client chunks or public/ in that folder, so both must be
        # added to the tarball explicitly or every asset request 404s.
        tarball = os.path.join(WEB_DIR, 'web-standalone.tar.gz')
        with tarfile.open(tarball, 'w:gz') as tar:
            tar.add(standalone, arcname='web')
            tar.add(static_dir, arcname='web/.next/static')
            if os.path.isdir(public_dir):
                tar.add(public_dir, arcname='web/public')
        sftp = cli.open_sftp()
        sftp.put(tarball, '/tmp/web-standalone.tar.gz')
        sftp.close()
        run('rm -rf /opt/maternalcare/web && mkdir -p /opt/maternalcare/web && '
            'tar xzf /tmp/web-standalone.tar.gz -C /opt/maternalcare')
        run('systemctl restart maternalcare-web')
        time.sleep(5)
        print(f"  web: {run('systemctl is-active maternalcare-web')[0]}")

    step(5, 'Reloading nginx')
    o, _ = run('nginx -t 2>&1')
    if 'successful' in o:
        run('systemctl reload nginx')
        print('  reloaded')
    else:
        print(f'  config error, not reloading:\n{o}')

    step(6, 'Verifying')
    for label, url in [
        ('api /health', 'http://127.0.0.1:8090/health'),
        ('api /pasien (no token)', 'http://127.0.0.1:8090/api/v1/pasien'),
        ('web /auth/login', 'http://127.0.0.1:3010/auth/login'),
    ]:
        code, _ = run(f'curl -s -o /dev/null -w "%{{http_code}}" --max-time 8 "{url}"')
        print(f'  {label}: HTTP {code}')

    # Every client chunk referenced by the login page must resolve, otherwise
    # the page renders but never hydrates.
    pages = run(
        'page=$(curl -s --max-time 8 http://127.0.0.1:3010/auth/login); '
        'echo "$page" | grep -o \'/_next/static/[^"\\ ]*\' | sort -u | '
        'while read -r a; do '
        'c=$(curl -s -o /dev/null -w "%{http_code}" --max-time 8 "http://127.0.0.1:3010$a"); '
        '[ "$c" = "200" ] || echo "MISSING $c $a"; '
        'done; echo checked'
    )[0]
    bad = [line for line in pages.splitlines() if line.startswith('MISSING')]
    print(f'  static assets: {"all 200" if not bad else "; ".join(bad)}')

    cli.close()
    print('\nDone.')


if __name__ == '__main__':
    main()
